package runner

// This fixture has no sleeps or rate limiter on its payload path. It is a
// separate saturated source; the recovery/ratio peers retain their old timing.
import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const bandwidthSize = 8 << 20
const bandwidthRoot = "/fixture/bandwidth-source"
const bandwidthBlock = 16384

var bandwidthNames = []string{"bw-http-a.bin", "bw-http-b.bin", "bw-bt-a.bin", "bw-bt-b.bin"}

func bandwidthFixture() bool { return os.Getenv("ANAS_GOPEED_BANDWIDTH") == "1" }

func bandwidthContent(name string) []byte {
	b := make([]byte, bandwidthSize)
	salt := sha1.Sum([]byte(name))
	for i := range b {
		b[i] = byte(i*31+i/997) ^ salt[i%len(salt)]
	}
	return b
}

func bandwidthInfo(name string, b []byte) []byte {
	var pieces []byte
	for i := 0; i < len(b); i += btFixturePiece {
		h := sha1.Sum(b[i : i+btFixturePiece])
		pieces = append(pieces, h[:]...)
	}
	return btEncode(map[string]any{"length": len(b), "name": name, "piece length": btFixturePiece, "pieces": pieces, "private": 1})
}

func bandwidthTorrent(name string) string {
	info := bandwidthInfo(name, bandwidthContent(name))
	meta := btEncode(map[string]any{"announce": "http://11.254.91.2:18080/bw/announce"})
	meta = append(meta[:len(meta)-1], btEncode("info")...)
	meta = append(append(meta, info...), 'e')
	return "data:application/x-bittorrent;base64," + base64.StdEncoding.EncodeToString(meta)
}

type bandwidthPayload struct {
	data, info []byte
	hash       [20]byte
	upload     atomic.Uint64
	download   atomic.Uint64
	invalid    atomic.Uint64
	// Bounded protocol-stage counters diagnose a missing upload witness
	// without logging addresses, task credentials or arbitrary peer payloads.
	handshakes atomic.Uint64
	leechHands atomic.Uint64
	unchokes   atomic.Uint64
	chokes     atomic.Uint64
	requests   atomic.Uint64
}

type bandwidthSource struct {
	root  string
	files map[string]*bandwidthPayload
}

func newBandwidthSource(root string) *bandwidthSource {
	s := &bandwidthSource{root: root, files: map[string]*bandwidthPayload{}}
	for _, name := range bandwidthNames {
		b := bandwidthContent(name)
		info := bandwidthInfo(name, b)
		s.files[name] = &bandwidthPayload{data: b, info: info, hash: sha1.Sum(info)}
	}
	return s
}

func (s *bandwidthSource) leech() bool {
	_, e := os.Stat(filepath.Join(s.root, "leech"))
	return e == nil
}

func (s *bandwidthSource) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "HEAD" {
		w.WriteHeader(405)
		return
	}
	if r.URL.Path == "/bw/stats" {
		stats := map[string]map[string]uint64{}
		for name, p := range s.files {
			stats[name] = map[string]uint64{"verified_upload": p.upload.Load(), "served_bt": p.download.Load(), "invalid": p.invalid.Load(),
				"handshakes": p.handshakes.Load(), "leech_handshakes": p.leechHands.Load(), "chokes": p.chokes.Load(), "unchokes": p.unchokes.Load(), "upload_requests": p.requests.Load()}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(stats)
		return
	}
	if r.URL.Path == "/bw/announce" {
		valid := false
		for _, p := range s.files {
			valid = valid || r.URL.Query().Get("info_hash") == string(p.hash[:])
		}
		if !valid {
			w.WriteHeader(400)
			return
		}
		peer := []byte{11, 254, 91, 2, byte(16882 >> 8), byte(16882 & 255)}
		_, _ = w.Write(btEncode(map[string]any{"interval": 2, "min interval": 1, "complete": 1, "incomplete": 1, "peers": peer}))
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/bw/")
	p := s.files[name]
	if p == nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, name, time.Unix(1, 0), bytes.NewReader(p.data))
}

func bandwidthSend(c net.Conn, kind byte, body []byte) error {
	v := make([]byte, 5+len(body))
	binary.BigEndian.PutUint32(v[:4], uint32(len(body)+1))
	v[4] = kind
	copy(v[5:], body)
	_, err := io.Copy(c, bytes.NewReader(v))
	return err
}

func (s *bandwidthSource) serve(ctx context.Context, l net.Listener) {
	stop := context.AfterFunc(ctx, func() { _ = l.Close() })
	defer stop()
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		go s.peer(ctx, c)
	}
}

func (s *bandwidthSource) peer(parent context.Context, c net.Conn) {
	defer c.Close()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(15 * time.Minute))
	h := make([]byte, 68)
	if _, e := io.ReadFull(c, h); e != nil || !bytes.Equal(h[:20], []byte("\x13BitTorrent protocol")) {
		return
	}
	var p *bandwidthPayload
	for _, candidate := range s.files {
		if bytes.Equal(h[28:48], candidate.hash[:]) {
			p = candidate
		}
	}
	if p == nil {
		return
	}
	reply := append([]byte("\x13BitTorrent protocol"), make([]byte, 8)...)
	reply = append(reply, h[28:48]...)
	reply = append(reply, []byte("-ANBW01-000000000000")...)
	if len(reply) != 68 {
		panic("fixed bandwidth peer ID")
	}
	if _, e := io.Copy(c, bytes.NewReader(reply)); e != nil {
		return
	}
	leech := s.leech()
	p.handshakes.Add(1)
	if leech {
		p.leechHands.Add(1)
	}
	bits := bytes.Repeat([]byte{255}, bandwidthSize/btFixturePiece/8)
	if leech {
		clear(bits)
	}
	if bandwidthSend(c, 5, bits) != nil || bandwidthSend(c, 1, nil) != nil {
		return
	}
	if leech && bandwidthSend(c, 2, nil) != nil {
		return
	}
	// Only a guest-owned marker changes direction; close existing connections
	// so the next standard tracker/reconnect handshake advertises fresh pieces.
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if s.leech() != leech {
					cancel()
					return
				}
			}
		}
	}()
	pending := map[uint32]bool{}
	next := uint32(0)
	sendRequest := func(offset uint32) error {
		var r [12]byte
		binary.BigEndian.PutUint32(r[:4], offset/btFixturePiece)
		binary.BigEndian.PutUint32(r[4:8], offset%btFixturePiece)
		binary.BigEndian.PutUint32(r[8:], bandwidthBlock)
		if err := bandwidthSend(c, 6, r[:]); err != nil {
			return err
		}
		p.requests.Add(1)
		return nil
	}
	request := func() error {
		pending[next] = true
		offset := next
		next = (next + bandwidthBlock) % bandwidthSize
		return sendRequest(offset)
	}
	started := false
	for {
		msg, e := btReadMessage(c)
		if e != nil {
			return
		}
		if len(msg) == 0 {
			continue
		}
		switch msg[0] {
		case 0:
			p.chokes.Add(1)
			// BEP 3 peers may discard all pending requests while choking.
			// Keep them eligible for late data, but explicitly reissue after
			// unchoke. Request counters never count as verified upload bytes.
			started = false
		case 1:
			p.unchokes.Add(1)
			if leech && !started {
				started = true
				for offset := range pending {
					if sendRequest(offset) != nil {
						return
					}
				}
				for len(pending) < 32 {
					if request() != nil {
						return
					}
				}
			}
		case 6:
			if leech || len(msg) != 13 {
				return
			}
			piece, begin, length := binary.BigEndian.Uint32(msg[1:5]), binary.BigEndian.Uint32(msg[5:9]), binary.BigEndian.Uint32(msg[9:13])
			if piece >= bandwidthSize/btFixturePiece || begin >= btFixturePiece || length == 0 || length > bandwidthBlock || length > btFixturePiece-begin {
				p.invalid.Add(1)
				return
			}
			offset := piece*btFixturePiece + begin
			if bandwidthSend(c, 7, append(append([]byte{}, msg[1:9]...), p.data[offset:offset+length]...)) != nil {
				return
			}
			p.download.Add(uint64(length))
		case 7:
			if !leech || len(msg) != 9+bandwidthBlock {
				p.invalid.Add(1)
				return
			}
			offset := uint64(binary.BigEndian.Uint32(msg[1:5]))*btFixturePiece + uint64(binary.BigEndian.Uint32(msg[5:9]))
			if offset+bandwidthBlock > uint64(len(p.data)) || !pending[uint32(offset)] || !bytes.Equal(msg[9:], p.data[offset:offset+bandwidthBlock]) {
				p.invalid.Add(1)
				return
			}
			delete(pending, uint32(offset))
			p.upload.Add(bandwidthBlock)
			if started && request() != nil {
				return
			}
		}
	}
}

// Independent unsaturated TCP BT download witness. Requests pipeline real
// blocks and check every byte; connection/protocol failure cannot count as a
// fast source. No engine speed API or preallocated file length is consulted.
func bandwidthSupply(ctx context.Context, address, name string) (int64, time.Duration, error) {
	want := bandwidthContent(name)
	hash := sha1.Sum(bandwidthInfo(name, want))
	c, e := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", address)
	if e != nil {
		return 0, 0, e
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	_ = c.SetDeadline(time.Now().Add(25 * time.Second))
	h := append([]byte("\x13BitTorrent protocol"), make([]byte, 8)...)
	h = append(append(h, hash[:]...), bytes.Repeat([]byte{'W'}, 20)...)
	if _, e = io.Copy(c, bytes.NewReader(h)); e != nil {
		return 0, 0, e
	}
	if _, e = io.ReadFull(c, h); e != nil || !bytes.Equal(h[28:48], hash[:]) {
		return 0, 0, errors.New("unexpected bandwidth peer")
	}
	if bandwidthSend(c, 2, nil) != nil {
		return 0, 0, errors.New("bandwidth interest")
	}
	started := time.Now()
	pending := map[int]bool{}
	next, received := 0, int64(0)
	for received < bandwidthSize {
		for next < bandwidthSize && len(pending) < 32 {
			var r [12]byte
			binary.BigEndian.PutUint32(r[:4], uint32(next/btFixturePiece))
			binary.BigEndian.PutUint32(r[4:8], uint32(next%btFixturePiece))
			binary.BigEndian.PutUint32(r[8:], bandwidthBlock)
			if bandwidthSend(c, 6, r[:]) != nil {
				return 0, 0, errors.New("bandwidth request")
			}
			pending[next] = true
			next += bandwidthBlock
		}
		msg, e := btReadMessage(c)
		if e != nil {
			return 0, 0, e
		}
		if len(msg) == 0 || msg[0] != 7 {
			continue
		}
		if len(msg) != 9+bandwidthBlock {
			return 0, 0, errors.New("bad bandwidth block")
		}
		offset := uint64(binary.BigEndian.Uint32(msg[1:5]))*btFixturePiece + uint64(binary.BigEndian.Uint32(msg[5:9]))
		if offset+bandwidthBlock > bandwidthSize || !pending[int(offset)] || !bytes.Equal(msg[9:], want[offset:offset+bandwidthBlock]) {
			return 0, 0, errors.New("corrupt or unsolicited bandwidth block")
		}
		delete(pending, int(offset))
		received += bandwidthBlock
	}
	return received, time.Since(started), nil
}

func TestBandwidthSourceTransfersRealUnthrottledBT(t *testing.T) {
	s := newBandwidthSource(t.TempDir())
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go s.serve(ctx, l)
	var wg sync.WaitGroup
	for _, name := range bandwidthNames[2:] {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			n, d, e := bandwidthSupply(ctx, l.Addr().String(), name)
			if e != nil || n != bandwidthSize || d <= 0 {
				t.Error("real fixture supply", n, d, e)
			}
		}(name)
	}
	wg.Wait()
}
