package runner

// TEST_CASES: GPD-T-008, GPD-T-018, GPD-T-020, GPD-T-040

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A bounded, test-only peer for two fixed private v1 torrents. It implements
// actual BT handshakes, piece requests and BEP 9 metadata, not an HTTP payload
// shortcut. It lives in the existing fixture source container, with no host
// or public peers and no dependencies added to product Go modules.
const btFixtureSize = 2 << 20
const btFixturePiece = 256 << 10
const btFixtureSourceRoot = "/fixture/bt-source"
const btReceiverPort = 16883
const btRatioName = "bt-ratio.bin"

var btFixtureNames = []string{"bt-active.bin", "bt-paused.bin"}
var btServedNames = []string{"bt-active.bin", "bt-paused.bin", btRatioName}

func btFixtureContent(name string) []byte {
	content := make([]byte, btFixtureSize)
	salt := sha1.Sum([]byte(name))
	for i := range content {
		content[i] = byte(i*31+i/997) ^ salt[i%len(salt)]
	}
	return content
}

func btEncode(value any) []byte {
	switch v := value.(type) {
	case int:
		return []byte("i" + strconv.Itoa(v) + "e")
	case string:
		return btEncode([]byte(v))
	case []byte:
		return append([]byte(strconv.Itoa(len(v))+":"), v...)
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		out := []byte{'d'}
		for _, k := range keys {
			out = append(out, btEncode(k)...)
			out = append(out, btEncode(v[k])...)
		}
		return append(out, 'e')
	default:
		panic("unsupported fixed BT fixture value")
	}
}

// Only for bounded extended-handshake/metadata dictionaries, never a product
// parser. Reject malformed, duplicate, deep and oversized protocol input.
func btDecode(body []byte, depth int) (any, int, error) {
	invalid := errors.New("invalid bounded BT message")
	if len(body) == 0 || len(body) > 65536 || depth > 6 {
		return nil, 0, invalid
	}
	if body[0] == 'd' {
		out := map[string]any{}
		offset := 1
		for offset < len(body) && body[offset] != 'e' {
			key, n, err := btDecode(body[offset:], depth+1)
			k, ok := key.([]byte)
			if err != nil || !ok || len(k) > 128 || len(out) >= 64 {
				return nil, 0, invalid
			}
			offset += n
			value, n, err := btDecode(body[offset:], depth+1)
			if err != nil {
				return nil, 0, invalid
			}
			if _, exists := out[string(k)]; exists {
				return nil, 0, invalid
			}
			out[string(k)] = value
			offset += n
		}
		if offset >= len(body) {
			return nil, 0, invalid
		}
		return out, offset + 1, nil
	}
	if body[0] == 'i' {
		end := bytes.IndexByte(body, 'e')
		if end < 2 || end > 13 {
			return nil, 0, invalid
		}
		v, err := strconv.Atoi(string(body[1:end]))
		if err != nil || strconv.Itoa(v) != string(body[1:end]) {
			return nil, 0, invalid
		}
		return v, end + 1, nil
	}
	colon := bytes.IndexByte(body, ':')
	if colon < 1 || colon > 6 {
		return nil, 0, invalid
	}
	n, err := strconv.Atoi(string(body[:colon]))
	if err != nil || n < 0 || strconv.Itoa(n) != string(body[:colon]) || n > len(body)-colon-1 {
		return nil, 0, invalid
	}
	return body[colon+1 : colon+1+n], colon + 1 + n, nil
}

func btFixtureInfo(name string) []byte {
	content := btFixtureContent(name)
	pieces := []byte{}
	for offset := 0; offset < len(content); offset += btFixturePiece {
		hash := sha1.Sum(content[offset : offset+btFixturePiece])
		pieces = append(pieces, hash[:]...)
	}
	return btEncode(map[string]any{"length": len(content), "name": name, "piece length": btFixturePiece, "pieces": pieces, "private": 1})
}

func btFixtureURL(name string, magnet bool) string {
	return btFixtureURLAt(name, magnet, "11.254.91.2")
}

func btFixtureURLAt(name string, magnet bool, host string) string {
	info := btFixtureInfo(name)
	tracker := "http://" + host + ":18080/bt/announce"
	if magnet {
		hash := sha1.Sum(info)
		return "magnet:?" + url.Values{"xt": {"urn:btih:" + hex.EncodeToString(hash[:])}, "dn": {name}, "tr": {tracker}, "x.pe": {host + ":16881"}}.Encode()
	}
	meta := append(btEncode(map[string]any{"announce": tracker})[:len(btEncode(map[string]any{"announce": tracker}))-1], btEncode("info")...)
	meta = append(meta, info...)
	meta = append(meta, 'e')
	return "data:application/x-bittorrent;base64," + base64.StdEncoding.EncodeToString(meta)
}

type btFixtureSource struct {
	root                  string
	seeding               bool
	inbound               bool
	activeOnce, ratioOnce sync.Once
	mu                    sync.Mutex
	next                  atomic.Uint64
	// The ratio witness allows only 256 KiB across all connections before
	// the guest explicitly releases the remaining upload requests.
	ratioMu       sync.Mutex
	ratioReserved int
}

func (s *btFixtureSource) waitRatioRequest(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := os.Stat(filepath.Join(s.root, "ratio-release")); err == nil {
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		s.ratioMu.Lock()
		allowed := s.ratioReserved < 256<<10
		if allowed {
			s.ratioReserved += 16384
		}
		s.ratioMu.Unlock()
		if allowed {
			return nil
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *btFixtureSource) leeching() bool {
	_, err := os.Stat(filepath.Join(s.root, "leech"))
	return s.seeding && err == nil
}

func (s *btFixtureSource) released() bool {
	_, err := os.Stat(filepath.Join(s.root, "release"))
	return err == nil
}

func (s *btFixtureSource) record(value map[string]any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(s.root, "requests.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(value)
}

func (s *btFixtureSource) tracker(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || r.URL.Path != "/bt/announce" {
		http.NotFound(w, r)
		return
	}
	valid := false
	for _, name := range btServedNames {
		h := sha1.Sum(btFixtureInfo(name))
		if r.URL.Query().Get("info_hash") == string(h[:]) {
			valid = true

			break
		}
	}
	if !valid {
		http.Error(w, "unknown fixture torrent", 400)
		return
	}

	if s.record(map[string]any{"kind": "announce", "released": s.released()}) != nil {
		http.Error(w, "unavailable", 503)
		return
	}
	peer := binary.BigEndian.AppendUint16([]byte{11, 254, 91, 2}, 16881)
	if os.Getenv("ANAS_RELEASE_SEED") == "1" {
		peer[2] = 92
	}
	w.Header().Set("Content-Type", "text/plain")
	w.Write(btEncode(map[string]any{"interval": 5, "min interval": 1, "complete": 1, "incomplete": 0, "peers": peer}))
}

func btReadMessage(conn net.Conn) ([]byte, error) {
	var length [4]byte
	if _, err := io.ReadFull(conn, length[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(length[:])
	if n > 65536 {
		return nil, errors.New("oversized BT message")
	}
	body := make([]byte, n)
	_, err := io.ReadFull(conn, body)
	return body, err
}

func (s *btFixtureSource) serve(ctx context.Context, listener net.Listener) {
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		go s.peer(ctx, conn, "")
	}
}

// Connect only to the original engine on the internal test network. The
// receiver joins after logout, without depending on tracker refresh timing.
func (s *btFixtureSource) receive(ctx context.Context, ip net.IP, name string) {
	v := ip.To4()
	if v == nil || !bytes.Equal(v[:3], []byte{11, 254, 91}) || v[3] < 3 || v[3] == 255 {
		return
	}
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for !s.leeching() {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
	dial := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dial.DialContext(ctx, "tcp4", net.JoinHostPort(v.String(), strconv.Itoa(btReceiverPort)))
	if err != nil {
		s.record(map[string]any{"kind": "receiver-connect-failed", "target": name})
		return
	}
	s.record(map[string]any{"kind": "receiver-connected", "target": name})
	s.peer(ctx, conn, name)
}

func (s *btFixtureSource) peer(parent context.Context, conn net.Conn, target string) {
	defer conn.Close()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetDeadline(time.Now().Add(10 * time.Minute))
	receiver := target != ""
	if receiver {
		hash := sha1.Sum(btFixtureInfo(target))
		request := append([]byte("\x13BitTorrent protocol"), make([]byte, 8)...)
		request = append(request, hash[:]...)
		request = append(request, "-ANBT01-000000000001"...)
		if _, err := conn.Write(request); err != nil {
			return
		}
	}
	handshake := make([]byte, 68)
	if _, err := io.ReadFull(conn, handshake); err != nil || !bytes.Equal(handshake[:20], []byte("\x13BitTorrent protocol")) {
		return
	}
	name := ""
	var info []byte
	for _, candidate := range btServedNames {
		raw := btFixtureInfo(candidate)
		hash := sha1.Sum(raw)
		if bytes.Equal(handshake[28:48], hash[:]) {
			name, info = candidate, raw
		}
	}
	if name == "" || receiver && target != name {
		return
	}
	if !receiver && s.inbound {
		if remote, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
			join := func() { go s.receive(parent, remote.IP, name) }
			switch name {
			case "bt-active.bin":
				s.activeOnce.Do(join)
			case btRatioName:
				s.ratioOnce.Do(join)
			}
		}
	}
	id := s.next.Add(1)
	record := func(kind string, more map[string]any) bool {
		if more == nil {
			more = map[string]any{}
		}
		more["kind"], more["file"], more["connection"], more["released"] = kind, name, id, s.released()
		return s.record(more) == nil
	}
	var writeMu sync.Mutex
	send := func(kind byte, body []byte) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		message := make([]byte, 5+len(body))
		binary.BigEndian.PutUint32(message[:4], uint32(len(body)+1))
		message[4] = kind
		copy(message[5:], body)
		_, err := conn.Write(message)
		return err
	}
	reply := append([]byte("\x13BitTorrent protocol"), make([]byte, 8)...)
	reply[25] = 0x10
	reply = append(reply, handshake[28:48]...)
	if !receiver {
		reply = append(reply, "-ANBT01-000000000000"...)
		if _, err := conn.Write(reply); err != nil {
			return
		}
	}
	if !record("handshake", map[string]any{"receiver": receiver}) {
		return
	}
	released := s.released()
	switchRole := !s.inbound && !receiver
	leeching := receiver || switchRole && s.leeching()
	bits := byte(0xc0)
	if released {
		bits = 0xff
	}
	if leeching {
		bits = 0
	}
	if send(5, []byte{bits}) != nil {
		return
	}
	if leeching {
		if send(2, nil) != nil {
			return
		}
	} else if send(1, nil) != nil {
		return
	}
	if !receiver && handshake[25]&0x10 != 0 {
		if send(20, append([]byte{0}, btEncode(map[string]any{"m": map[string]any{"ut_metadata": 1}, "metadata_size": len(info), "reqq": 32, "v": "ANAS isolated BT fixture"})...)) != nil {
			return
		}
	}
	// Initially advertise only two pieces. A test-owned filesystem marker
	// later announces the remaining six; no privileged remote control exists.
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		count := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if (switchRole && s.leeching() != leeching) || (receiver && !s.leeching()) {
					cancel()
					return
				}
				if !receiver && !released && s.released() {
					for i := 2; i < 8; i++ {
						var p [4]byte
						binary.BigEndian.PutUint32(p[:], uint32(i))
						if send(4, p[:]) != nil {
							cancel()
							return
						}
					}
					released = true
				}
				count++
				if count%10 == 0 {
					writeMu.Lock()
					_, err := conn.Write([]byte{0, 0, 0, 0})
					writeMu.Unlock()
					if err != nil {
						cancel()
						return
					}
				}
			}
		}
	}()
	content := btFixtureContent(name)
	metadataID := 0
	uploadOffset := 0
	uploadRequested := false
	requestUpload := func() error {
		if name == btRatioName {
			if err := s.waitRatioRequest(ctx); err != nil {
				return err
			}
			if !record("ratio-request", map[string]any{"offset": uploadOffset, "length": 16384}) {
				return errors.New("ratio request evidence unavailable")
			}
		}
		var request [12]byte
		binary.BigEndian.PutUint32(request[:4], uint32(uploadOffset/btFixturePiece))
		binary.BigEndian.PutUint32(request[4:8], uint32(uploadOffset%btFixturePiece))
		binary.BigEndian.PutUint32(request[8:], 16384)
		uploadRequested = true
		return send(6, request[:])
	}
	for {
		message, err := btReadMessage(conn)
		if err != nil {
			return
		}
		if len(message) == 0 {
			continue
		}
		switch message[0] {
		case 1:
			if leeching && !uploadRequested && s.leeching() {
				if requestUpload() != nil {
					return
				}
			}
		case 7:
			if !leeching || !uploadRequested || len(message) != 9+16384 ||
				int(binary.BigEndian.Uint32(message[1:5])) != uploadOffset/btFixturePiece ||
				int(binary.BigEndian.Uint32(message[5:9])) != uploadOffset%btFixturePiece ||
				!bytes.Equal(message[9:], content[uploadOffset:uploadOffset+16384]) {
				record("invalid-upload", nil)
				return
			}
			if !record("received-upload", map[string]any{"offset": uploadOffset, "length": 16384}) {
				return
			}
			uploadOffset = (uploadOffset + 16384) % len(content)
			// In the release rate test, request the next block immediately.
			if os.Getenv("ANAS_RELEASE_SEED") == "1" {
				if requestUpload() != nil {
					return
				}
				continue
			}
			timer := time.NewTimer(100 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			if requestUpload() != nil {
				return
			}
		case 5:
			if len(message) != 2 || !record("client-bitfield", map[string]any{"bits": int(message[1])}) {
				return
			}
		case 4:
			if len(message) != 5 {
				return
			}
			if !record("client-have", map[string]any{"piece": binary.BigEndian.Uint32(message[1:])}) {
				return
			}
		case 6:
			if receiver || len(message) != 13 {
				return
			}
			piece, begin, length := binary.BigEndian.Uint32(message[1:5]), binary.BigEndian.Uint32(message[5:9]), binary.BigEndian.Uint32(message[9:13])
			if piece >= 8 || length == 0 || length > 16384 || begin >= btFixturePiece || length > btFixturePiece-begin || (!s.released() && piece >= 2) {
				record("invalid-request", nil)
				return
			}
			offset := int(piece)*btFixturePiece + int(begin)
			if send(7, append(append([]byte{}, message[1:9]...), content[offset:offset+int(length)]...)) != nil {
				return
			}
			if !record("piece", map[string]any{"piece": piece, "begin": begin, "length": length}) {
				return
			}
		case 20:
			if len(message) < 3 {
				return
			}
			value, n, err := btDecode(message[2:], 0)
			fields, ok := value.(map[string]any)
			if err != nil || !ok {
				return
			}
			if message[1] == 0 {
				mapping, ok := fields["m"].(map[string]any)
				if !ok {
					continue
				}
				metadataID, _ = mapping["ut_metadata"].(int)
			} else if message[1] == 1 {
				if fields["msg_type"] != 0 || fields["piece"] != 0 || n != len(message)-2 || metadataID < 1 || metadataID > 255 {
					return
				}
				if _, err := os.Stat(filepath.Join(s.root, "hold-metadata")); err == nil {
					if !record("metadata-wait", nil) {
						return
					}
					timeout := time.After(35 * time.Second)
					for !s.released() {
						select {
						case <-ctx.Done():
							return
						case <-timeout:
							return
						case <-time.After(50 * time.Millisecond):
						}
					}
				}
				body := append([]byte{byte(metadataID)}, btEncode(map[string]any{"msg_type": 1, "piece": 0, "total_size": len(info)})...)
				body = append(body, info...)
				if send(20, body) != nil || !record("metadata", nil) {
					return
				}
			}
		}
	}
}

// TEST_CASES: GPD-T-016, GPD-T-017
func TestBTFixtureProtocolAndValidation(t *testing.T) {
	for _, name := range btFixtureNames {
		info := btFixtureInfo(name)
		value, n, err := btDecode(info, 0)
		fields, ok := value.(map[string]any)
		if err != nil || !ok || n != len(info) || fields["length"] != btFixtureSize || fields["piece length"] != btFixturePiece || fields["private"] != 1 {
			t.Fatal("invalid fixture metainfo")
		}
		pieces := fields["pieces"].([]byte)
		if len(pieces) != 8*20 {
			t.Fatal("piece count")
		}
		content := btFixtureContent(name)
		for piece := 0; piece < 8; piece++ {
			sum := sha1.Sum(content[piece*btFixturePiece : (piece+1)*btFixturePiece])
			if !bytes.Equal(pieces[piece*20:(piece+1)*20], sum[:]) {
				t.Fatal("wrong piece digest")
			}
		}
	}
	for _, raw := range []string{"i01e", "i-0e", "d1:ai1e1:ai2ee", "1000000:x", "d1:adi1eee"} {
		if _, _, err := btDecode([]byte(raw), 0); err == nil {
			t.Fatal("malformed message accepted")
		}
	}
	root := t.TempDir()
	source := &btFixtureSource{root: root}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go source.serve(ctx, listener)
	connect := func(hash []byte) net.Conn {
		t.Helper()
		c, err := net.DialTimeout("tcp", listener.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		c.SetDeadline(time.Now().Add(4 * time.Second))
		h := append([]byte("\x13BitTorrent protocol"), make([]byte, 8)...)
		h[25] = 0x10
		h = append(h, hash...)
		h = append(h, bytes.Repeat([]byte{'T'}, 20)...)
		if _, err := c.Write(h); err != nil {
			t.Fatal(err)
		}
		return c
	}
	info := btFixtureInfo(btFixtureNames[1])
	hash := sha1.Sum(info)
	c := connect(hash[:])
	defer c.Close()
	h := make([]byte, 68)
	if _, err := io.ReadFull(c, h); err != nil || !bytes.Equal(h[28:48], hash[:]) {
		t.Fatal("actual handshake", err)
	}
	for i, want := range []byte{5, 1, 20} {
		msg, err := btReadMessage(c)
		if err != nil || len(msg) == 0 || msg[0] != want || (i == 0 && msg[1] != 0xc0) {
			t.Fatal("wrong initial availability", err)
		}
	}
	send := func(kind byte, body []byte) {
		t.Helper()
		msg := make([]byte, 5)
		binary.BigEndian.PutUint32(msg[:4], uint32(1+len(body)))
		msg[4] = kind
		_, err := c.Write(append(msg, body...))
		if err != nil {
			t.Fatal(err)
		}
	}
	send(20, append([]byte{0}, btEncode(map[string]any{"m": map[string]any{"ut_metadata": 3}})...))
	send(20, append([]byte{1}, btEncode(map[string]any{"msg_type": 0, "piece": 0})...))
	msg, err := btReadMessage(c)
	if err != nil || len(msg) < 3 || msg[0] != 20 || msg[1] != 3 {
		t.Fatal("metadata exchange", err)
	}
	_, n, err := btDecode(msg[2:], 0)
	if err != nil || !bytes.Equal(msg[2+n:], info) {
		t.Fatal("magnet info bytes changed")
	}
	request := func(piece, offset, size uint32) []byte {
		var b [12]byte
		binary.BigEndian.PutUint32(b[:4], piece)
		binary.BigEndian.PutUint32(b[4:8], offset)
		binary.BigEndian.PutUint32(b[8:], size)
		return b[:]
	}
	send(6, request(0, 16384, 16384))
	msg, err = btReadMessage(c)
	if err != nil || len(msg) != 9+16384 || msg[0] != 7 || !bytes.Equal(msg[9:], btFixtureContent(btFixtureNames[1])[16384:32768]) {
		t.Fatal("actual piece transfer", err)
	}
	if os.WriteFile(filepath.Join(root, "release"), nil, 0600) != nil {
		t.Fatal("fixture release")
	}
	for i := 2; i < 8; i++ {
		msg, err = btReadMessage(c)
		if err != nil || len(msg) != 5 || msg[0] != 4 || binary.BigEndian.Uint32(msg[1:]) != uint32(i) {
			t.Fatal("remaining pieces not announced", err)
		}
	}
	send(6, request(7, 0, 16384))
	msg, err = btReadMessage(c)
	if err != nil || len(msg) != 9+16384 || !bytes.Equal(msg[9:], btFixtureContent(btFixtureNames[1])[7*btFixturePiece:7*btFixturePiece+16384]) {
		t.Fatal("released transfer", err)
	}
	send(6, request(8, 0, 16384))
	if _, err = btReadMessage(c); err == nil {
		t.Fatal("out of range block accepted")
	}
	wrong := connect(bytes.Repeat([]byte{'X'}, 20))
	defer wrong.Close()
	if _, err = io.ReadFull(wrong, h); err == nil {
		t.Fatal("unknown torrent accepted")
	}
}

// A file can be preallocated: completeness is established by checking its
// actual piece hashes, not its length, task status or alleged byte count.
func btVerifiedPieces(name string, body []byte) int {
	want := btFixtureContent(name)
	count := 0
	for start := 0; start+btFixturePiece <= len(body) && start+btFixturePiece <= len(want); start += btFixturePiece {
		if bytes.Equal(body[start:start+btFixturePiece], want[start:start+btFixturePiece]) {
			count++
		}
	}
	return count
}

func btFixtureResumeProof(root, name string) bool {
	body, err := os.ReadFile(filepath.Join(root, "requests.jsonl"))
	if err != nil {
		return false
	}
	return btFixtureResumeProofBody(body, name)
}

// A post-completion HAVE is not proof of a saved piece. Require the peer to
// announce both retained pieces on the same newly observed connection BEFORE
// it requests a missing piece. Reject a connection that downloaded either
// supposedly retained piece again. This is only an observation of test-source
// wire records; it never changes the engine or grants a file binding.
func btFixtureResumeProofBody(body []byte, name string) bool {
	if len(body) == 0 || len(body) > 1<<20 || !slices.Contains(btFixtureNames, name) {
		return false
	}
	type connectionProof struct {
		have     int
		resumed  bool
		repeated bool
	}
	connections := map[uint64]*connectionProof{}
	for _, line := range bytes.Split(body, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row struct {
			Kind, File  string
			Connection  uint64
			Released    bool
			Bits, Piece int
		}
		if json.Unmarshal(line, &row) != nil {
			return false
		}
		if row.File != name || !row.Released {
			continue
		}
		if row.Connection == 0 {
			return false
		}
		if row.Kind == "handshake" {
			if connections[row.Connection] != nil {
				return false
			}
			connections[row.Connection] = &connectionProof{}
			continue
		}
		connection := connections[row.Connection]
		if connection == nil {
			return false
		}
		switch row.Kind {
		case "client-bitfield":
			if row.Bits < 0 || row.Bits > 255 {
				return false
			}
			connection.have |= row.Bits
		case "client-have":
			if row.Piece < 0 || row.Piece >= 8 {
				return false
			}
			connection.have |= 1 << (7 - row.Piece)
		case "piece":
			if row.Piece < 0 || row.Piece >= 8 {
				return false
			}
			if row.Piece < 2 {
				connection.repeated = true
			} else if connection.have&0xc0 == 0xc0 {
				connection.resumed = true
			}
		}
	}
	for _, connection := range connections {
		if connection.resumed && !connection.repeated {
			return true
		}
	}
	return false
}

// TEST_CASES: GPD-T-016
func TestBTResumeProofRequiresPriorSameConnectionPieces(t *testing.T) {
	row := func(kind string, connection uint64, value int) string {
		data := map[string]any{"kind": kind, "file": btFixtureNames[0], "connection": connection, "released": true}
		if kind == "client-bitfield" {
			data["bits"] = value
		} else if kind == "client-have" || kind == "piece" {
			data["piece"] = value
		}
		body, _ := json.Marshal(data)
		return string(body) + "\n"
	}
	handshake := row("handshake", 1, 0)
	bitfield := row("client-bitfield", 1, 192)
	haves := row("client-have", 1, 0) + row("client-have", 1, 1)
	missingPiece := row("piece", 1, 2)
	for name, test := range map[string]struct {
		body string
		want bool
	}{
		"initial bitfield":                {handshake + bitfield + missingPiece, true},
		"magnet retained HAVEs":           {handshake + haves + missingPiece, true},
		"late bitfield":                   {handshake + missingPiece + bitfield, false},
		"late HAVE messages":              {handshake + missingPiece + haves, false},
		"only one retained piece":         {handshake + row("client-have", 1, 0) + missingPiece, false},
		"different connections":           {handshake + bitfield + row("handshake", 2, 0) + row("piece", 2, 2), false},
		"retained piece downloaded again": {handshake + row("piece", 1, 0) + haves + missingPiece, false},
		"later redownload":                {handshake + bitfield + missingPiece + row("piece", 1, 1), false},
		"no handshake":                    {bitfield + missingPiece, false},
		"duplicate connection":            {handshake + bitfield + missingPiece + handshake, false},
		"invalid bitfield":                {handshake + row("client-bitfield", 1, 448) + missingPiece, false},
		"invalid piece":                   {handshake + bitfield + row("piece", 1, 8), false},
		"truncated record":                {handshake + bitfield + missingPiece + `{"kind":`, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := btFixtureResumeProofBody([]byte(test.body), btFixtureNames[0]); got != test.want {
				t.Fatalf("wire witness accepted=%t, want %t", got, test.want)
			}
			if btFixtureResumeProofBody([]byte(test.body), btFixtureNames[1]) {
				t.Fatal("one file's records proved another file")
			}
		})
	}
}

// TEST_CASES: GPD-T-016
// Optional replay is read-only. A passing recorded witness is not a new live
// installation run; the original run's binaries and files remain separate.
func TestBTRecordedRecoveryWitness(t *testing.T) {
	name := os.Getenv("ANAS_BT_RECORDED_WIRE_LOG")
	if name == "" {
		t.Skip("explicit existing BT fixture wire evidence required")
	}
	if !filepath.IsAbs(name) || filepath.Base(name) != "bt-source-requests.jsonl" {
		t.Fatal("not a named BT wire evidence file")
	}
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || len(body) > 1<<20 {
		t.Fatal("recorded wire evidence is unavailable or oversized")
	}
	for _, name := range btFixtureNames {
		if !btFixtureResumeProofBody(body, name) {
			t.Fatal("recorded connection did not prove prior verified pieces", name)
		}
	}
}

func btFixtureDescription() string {
	return fmt.Sprintf("%d-byte private torrents; %d-byte pieces", btFixtureSize, btFixturePiece)
}
