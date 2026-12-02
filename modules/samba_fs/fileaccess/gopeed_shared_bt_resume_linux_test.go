//go:build linux

package fileaccess

// TEST_CASES: GPD-T-038

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"golang.org/x/sys/unix"
)

// Fixed, private v1 torrents only. File boundaries intentionally cross piece
// boundaries. This is a real BT/metadata source, not an HTTP webseed or a task
// status stub, and it only listens inside the engine's network=none namespace.
var publicResumeFiles = []struct {
	Path string
	Size int
}{{"alpha.bin", 192<<10 + 19}, {"nested/beta.bin", 128<<10 + 37}, {"nested/deeper/gamma.bin", 192<<10 - 56}}

func publicResumeName(protocol string) string { return "public-" + protocol + "-tree" }

func publicResumeBody(protocol string) []byte {
	body := publicBTBody()
	salt := sha256.Sum256([]byte(protocol))
	for i := range body {
		body[i] ^= salt[i%len(salt)]
	}
	return body
}

func publicResumeInfo(protocol string) []byte {
	body := publicResumeBody(protocol)
	pieces := []byte{}
	for offset := 0; offset < len(body); offset += publicBTPiece {
		hash := sha1.Sum(body[offset : offset+publicBTPiece])
		pieces = append(pieces, hash[:]...)
	}
	files := []any{}
	for _, f := range publicResumeFiles {
		parts := []any{}
		for _, part := range strings.Split(f.Path, "/") {
			parts = append(parts, part)
		}
		files = append(files, map[string]any{"length": f.Size, "path": parts})
	}
	return publicBTEncode(map[string]any{"files": files, "name": publicResumeName(protocol), "piece length": publicBTPiece, "pieces": pieces, "private": 1})
}

func publicResumeURL(protocol string) string {
	info := publicResumeInfo(protocol)
	if protocol == "magnet" {
		hash := sha1.Sum(info)
		q := url.Values{"xt": {"urn:btih:" + hex.EncodeToString(hash[:])}, "tr": {"http://127.0.0.1:18080/bt/announce"}, "dn": {publicResumeName(protocol)}}
		return "magnet:?" + q.Encode()
	}
	meta := publicBTEncode(map[string]any{"announce": "http://127.0.0.1:18080/bt/announce"})
	meta = append(meta[:len(meta)-1], publicBTEncode("info")...)
	meta = append(append(meta, info...), 'e')
	return "data:application/x-bittorrent;base64," + base64.StdEncoding.EncodeToString(meta)
}

// The bounded decoder accepts only the fixture's metadata/extension input.
// Duplicate keys, noncanonical integers, oversized values and deep input fail.
func publicResumeDecode(body []byte, depth int) (any, int, error) {
	invalid := errors.New("invalid public BT fixture message")
	if len(body) == 0 || len(body) > 65536 || depth > 6 {
		return nil, 0, invalid
	}
	if body[0] == 'd' || body[0] == 'l' {
		dict, list := map[string]any{}, []any{}
		offset := 1
		for offset < len(body) && body[offset] != 'e' {
			v, n, err := publicResumeDecode(body[offset:], depth+1)
			if err != nil {
				return nil, 0, invalid
			}
			offset += n
			if body[0] == 'l' {
				list = append(list, v)
				if len(list) > 64 {
					return nil, 0, invalid
				}
				continue
			}
			key, ok := v.([]byte)
			if !ok || len(key) > 128 || len(dict) >= 64 {
				return nil, 0, invalid
			}
			if _, exists := dict[string(key)]; exists {
				return nil, 0, invalid
			}
			v, n, err = publicResumeDecode(body[offset:], depth+1)
			if err != nil {
				return nil, 0, invalid
			}
			offset += n
			dict[string(key)] = v
		}
		if offset >= len(body) {
			return nil, 0, invalid
		}
		if body[0] == 'l' {
			return list, offset + 1, nil
		}
		return dict, offset + 1, nil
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

type publicResumeEvent struct {
	Epoch, Kind, Protocol string
	Connection            uint64
	Value                 int
}

func startPublicBTResumePeer(t *testing.T) http.HandlerFunc {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:16881")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	var entropy [8]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		t.Fatal(err)
	}
	epoch := hex.EncodeToString(entropy[:])
	if err := os.WriteFile("/run/gopeed/bt-resume-epoch", []byte(epoch), 0600); err != nil {
		t.Fatal(err)
	}
	events, err := os.OpenFile("/run/gopeed/bt-resume-events.jsonl", os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { events.Close() })
	var eventMu sync.Mutex
	var count atomic.Uint64
	record := func(connection uint64, protocol, kind string, value int) bool {
		row, err := json.Marshal(publicResumeEvent{epoch, kind, protocol, connection, value})
		if err != nil {
			return false
		}
		eventMu.Lock()
		defer eventMu.Unlock()
		_, err = events.Write(append(row, '\n'))
		return err == nil
	}
	released := func() bool { _, err := os.Stat("/run/gopeed/bt-resume-release"); return err == nil }
	protocols := map[[20]byte]string{}
	for _, protocol := range []string{"torrent", "magnet"} {
		protocols[sha1.Sum(publicResumeInfo(protocol))] = protocol
	}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(105 * time.Second))
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				hello := make([]byte, 68)
				if _, err := io.ReadFull(conn, hello); err != nil || hello[0] != 19 || string(hello[1:20]) != "BitTorrent protocol" {
					return
				}
				var hash [20]byte
				copy(hash[:], hello[28:48])
				protocol, ok := protocols[hash]
				if !ok {
					return
				}
				connection := count.Add(1)
				clear(hello[20:28])
				hello[25] = 0x10
				copy(hello[48:], []byte("-ANPUB2-0123456789012"))
				if _, err := conn.Write(hello); err != nil || !record(connection, protocol, "handshake", 0) {
					return
				}
				var writeMu sync.Mutex
				send := func(payload []byte) error {
					writeMu.Lock()
					defer writeMu.Unlock()
					frame := make([]byte, 4+len(payload))
					binary.BigEndian.PutUint32(frame, uint32(len(payload)))
					copy(frame[4:], payload)
					_, err := io.Copy(conn, bytes.NewReader(frame))
					return err
				}
				bits := byte(0xc0)
				alreadyReleased := released()
				if alreadyReleased {
					bits = 0xff
				}
				info, content := publicResumeInfo(protocol), publicResumeBody(protocol)
				if send([]byte{5, bits}) != nil || send([]byte{1}) != nil || send(append([]byte{20, 0}, publicBTEncode(map[string]any{"m": map[string]any{"ut_metadata": 1}, "metadata_size": len(info), "reqq": 32})...)) != nil {
					return
				}
				go func() {
					tick := time.NewTicker(200 * time.Millisecond)
					defer tick.Stop()
					for {
						select {
						case <-ctx.Done():
							return
						case <-tick.C:
						}
						if alreadyReleased || !released() {
							continue
						}
						for piece := 2; piece < 8; piece++ {
							var index [4]byte
							binary.BigEndian.PutUint32(index[:], uint32(piece))
							if send(append([]byte{4}, index[:]...)) != nil {
								return
							}
						}
						alreadyReleased = true
					}
				}()
				metadataID := 0
				for {
					var header [4]byte
					if _, err := io.ReadFull(conn, header[:]); err != nil {
						return
					}
					n := binary.BigEndian.Uint32(header[:])
					if n == 0 {
						continue
					}
					if n > 65536 {
						return
					}
					message := make([]byte, n)
					if _, err := io.ReadFull(conn, message); err != nil {
						return
					}
					switch message[0] {
					case 5:
						if len(message) != 2 || !record(connection, protocol, "bitfield", int(message[1])) {
							return
						}
					case 4:
						if len(message) != 5 || !record(connection, protocol, "have", int(binary.BigEndian.Uint32(message[1:]))) {
							return
						}
					case 6:
						if len(message) != 13 {
							return
						}
						piece, begin, length := binary.BigEndian.Uint32(message[1:5]), binary.BigEndian.Uint32(message[5:9]), binary.BigEndian.Uint32(message[9:13])
						if piece >= 8 || begin >= publicBTPiece || length == 0 || length > 16384 || length > publicBTPiece-begin || (piece >= 2 && !released()) {
							return
						}
						offset := int(piece)*publicBTPiece + int(begin)
						payload := append(append([]byte{7}, message[1:9]...), content[offset:offset+int(length)]...)
						if send(payload) != nil || !record(connection, protocol, "piece", int(piece)) {
							return
						}
					case 20:
						if len(message) < 3 {
							return
						}
						value, n, err := publicResumeDecode(message[2:], 0)
						fields, ok := value.(map[string]any)
						if err != nil || !ok || n != len(message)-2 {
							return
						}
						if message[1] == 0 {
							if mapping, ok := fields["m"].(map[string]any); ok {
								metadataID, _ = mapping["ut_metadata"].(int)
							}
							continue
						}
						if message[1] != 1 || fields["msg_type"] != 0 || fields["piece"] != 0 || metadataID < 1 || metadataID > 255 {
							return
						}
						payload := append([]byte{20, byte(metadataID)}, publicBTEncode(map[string]any{"msg_type": 1, "piece": 0, "total_size": len(info)})...)
						if send(append(payload, info...)) != nil || !record(connection, protocol, "metadata", len(info)) {
							return
						}
					}
				}
			}()
		}
	}()
	return func(w http.ResponseWriter, r *http.Request) {
		value := []byte(r.URL.Query().Get("info_hash"))
		var hash [20]byte
		copy(hash[:], value)
		if _, ok := protocols[hash]; len(value) != 20 || !ok {
			http.Error(w, "unknown fixture torrent", 400)
			return
		}
		w.Header().Set("Content-Type", "application/x-bittorrent")
		_, _ = w.Write(publicBTEncode(map[string]any{"interval": 1, "complete": 1, "incomplete": 0, "peers": []byte{127, 0, 0, 1, byte(16881 >> 8), byte(16881 & 255)}}))
	}
}

func publicResumeProof(body []byte, epoch, protocol string) bool {
	if len(body) == 0 || len(body) > 1<<20 || len(epoch) != 16 {
		return false
	}
	type proof struct {
		have              int
		resumed, repeated bool
	}
	connections := map[uint64]*proof{}
	repeated := false
	for _, line := range bytes.Split(body, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		var row publicResumeEvent
		if json.Unmarshal(line, &row) != nil {
			return false
		}
		if row.Epoch != epoch || row.Protocol != protocol {
			continue
		}
		if row.Connection == 0 {
			return false
		}
		if row.Kind == "handshake" {
			if connections[row.Connection] != nil {
				return false
			}
			connections[row.Connection] = &proof{}
			continue
		}
		p := connections[row.Connection]
		if p == nil {
			return false
		}
		switch row.Kind {
		case "bitfield":
			if row.Value < 0 || row.Value > 255 {
				return false
			}
			p.have |= row.Value
		case "have":
			if row.Value < 0 || row.Value >= 8 {
				return false
			}
			p.have |= 1 << (7 - row.Value)
		case "piece":
			if row.Value < 0 || row.Value >= 8 {
				return false
			}
			if row.Value < 2 {
				p.repeated = true
				repeated = true
			} else if p.have&0xc0 == 0xc0 {
				p.resumed = true
			}
		}
	}
	if repeated {
		return false
	}
	for _, p := range connections {
		if p.resumed && !p.repeated {
			return true
		}
	}
	return false
}

func TestPublicBTResumeProofAndMetadata(t *testing.T) {
	for _, protocol := range []string{"torrent", "magnet"} {
		info := publicResumeInfo(protocol)
		value, n, err := publicResumeDecode(info, 0)
		dict, ok := value.(map[string]any)
		if err != nil || n != len(info) || !ok || !bytes.Equal(publicBTEncode(dict), info) || dict["private"] != 1 {
			t.Fatal("fixed private metainfo")
		}
		if files, ok := dict["files"].([]any); !ok || len(files) != 3 {
			t.Fatal("multi-file paths missing")
		}
		length := 0
		for _, f := range publicResumeFiles {
			length += f.Size
		}
		if length != len(publicResumeBody(protocol)) {
			t.Fatal("content geometry")
		}
	}
	row := func(kind string, connection uint64, value int) string {
		b, _ := json.Marshal(publicResumeEvent{"0123456789abcdef", kind, "magnet", connection, value})
		return string(b) + "\n"
	}
	valid := row("handshake", 1, 0) + row("bitfield", 1, 0xc0) + row("piece", 1, 2)
	for name, body := range map[string]string{"valid": valid, "post-download-have": row("handshake", 1, 0) + row("piece", 1, 2) + row("bitfield", 1, 0xc0), "redownload": valid + row("piece", 1, 0), "other-connection-redownload": valid + row("handshake", 2, 0) + row("piece", 2, 0), "different-connection": row("handshake", 1, 0) + row("bitfield", 1, 0xc0) + row("handshake", 2, 0) + row("piece", 2, 2), "wrong-epoch": strings.ReplaceAll(valid, "0123456789abcdef", "fedcba9876543210"), "missing-handshake": row("bitfield", 1, 0xc0) + row("piece", 1, 2)} {
		if publicResumeProof([]byte(body), "0123456789abcdef", "magnet") != (name == "valid") {
			t.Fatal("invalid resume oracle", name)
		}
	}
	for _, body := range []string{"d1:ai1e1:ai2ee", "i01e", "999999:a", "llllllli1eeeeeeee"} {
		if _, _, err := publicResumeDecode([]byte(body), 0); err == nil {
			t.Fatal("invalid fixture input accepted")
		}
	}
}

func TestGopeedInstalledPublicBTResume(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_PUBLIC_BT_RESUME") != "1" {
		t.Skip("explicit isolated public BT resume fixture")
	}
	runSambaInstalledSharedMatrix(t, exercisePublicBTResume)
}

func exercisePublicBTResume(t *testing.T, root, member, mode, guest string, bindings map[string]access.RuntimeBinding) {
	t.Helper()
	var release struct {
		ID string `json:"image_id"`
	}
	body, err := os.ReadFile("/inputs/gopeed-release.json")
	if err != nil || json.Unmarshal(body, &release) != nil || !strings.HasPrefix(release.ID, "sha256:") {
		t.Fatal("verified image required")
	}
	for _, protocol := range []string{"torrent", "magnet"} {
		t.Run(protocol, func(t *testing.T) {
			e := startSharedEngine(t, root, release.ID, "alice-"+protocol, bindings["alice"])
			t.Cleanup(func() {
				// Preserve actual peer evidence even when a later assertion
				// fails, before the earlier registered app cleanup removes IPC.
				if body, err := os.ReadFile(e.ipc + "/bt-resume-events.jsonl"); err == nil {
					_ = os.MkdirAll("/fixture/logs/bt-resume", 0700)
					_ = os.WriteFile("/fixture/logs/bt-resume/"+mode+"-"+guest+"-"+protocol+".jsonl", body, 0600)
				}
			})
			parent, err := os.Stat(bindings["alice"].Result.Binding.Source)
			if err != nil {
				t.Fatal(err)
			}
			parentDefault := make([]byte, 4096)
			nDefault, err := unix.Getxattr(bindings["alice"].Result.Binding.Source, "system.posix_acl_default", parentDefault)
			if err != nil || nDefault == 0 {
				t.Fatal("verified shared parent default ACL", err)
			}
			parentDefault = parentDefault[:nDefault]
			raw, err := e.call("POST", "tasks", map[string]any{"req": map[string]any{"url": publicResumeURL(protocol)}, "opts": map[string]any{"path": "/shared"}})
			var task string
			if err != nil || json.Unmarshal(raw, &task) != nil || task == "" {
				t.Fatal("actual multi-file task", err)
			}
			directory := filepath.Join(bindings["alice"].Result.Binding.Source, publicResumeName(protocol))
			partial := filepath.Join(directory, "alpha.bin.part")
			content := publicResumeBody(protocol)
			sharedEngineWait(t, "two actual pieces were not saved", func() bool {
				b, err := os.ReadFile(partial)
				return err == nil && len(b) >= 2*publicBTPiece && bytes.Equal(b[:2*publicBTPiece], content[:2*publicBTPiece])
			})
			if sharedEngineStatus(t, e, task) == "done" {
				t.Fatal("incomplete task declared complete")
			}
			if _, err := e.call("PUT", "tasks/"+task+"/pause", nil); err != nil {
				t.Fatal("manual pause", err)
			}
			sharedEngineWait(t, "manual pause not retained", func() bool { return sharedEngineStatus(t, e, task) == "pause" })
			old, err := os.Stat(partial)
			if err != nil {
				t.Fatal(err)
			}
			oldACL := make([]byte, 4096)
			n, err := unix.Getxattr(partial, "system.posix_acl_access", oldACL)
			if err != nil || n == 0 {
				t.Fatal("part ACL missing")
			}
			oldACL = oldACL[:n]
			run := func(args ...string) []byte {
				t.Helper()
				b, err := sambaInstallDocker(t.Context(), nil, args...)
				if err != nil {
					t.Fatalf("isolated %s: %v %s", args[0], err, b)
				}
				return b
			}
			container := strings.TrimSpace(string(run("inspect", "--format", "{{.Id}}", e.name)))
			oldEpoch, err := os.ReadFile(e.ipc + "/bt-resume-epoch")
			if err != nil {
				t.Fatal(err)
			}
			run("stop", "--time", "5", e.name)
			if strings.TrimSpace(string(run("inspect", "--format", "{{.State.Pid}}", e.name))) != "0" {
				t.Fatal("original engine still running")
			}
			run("start", e.name)
			if strings.TrimSpace(string(run("inspect", "--format", "{{.Id}}", e.name))) != container {
				t.Fatal("restart replaced the container")
			}
			sharedEngineWait(t, "restart API unavailable", func() bool { _, err := e.call("GET", "info", nil); return err == nil })
			startSharedEngineSource(t, e)
			epoch, err := os.ReadFile(e.ipc + "/bt-resume-epoch")
			if err != nil || bytes.Equal(epoch, oldEpoch) {
				t.Fatal("source restart evidence")
			}
			for i := 0; i < 5; i++ {
				if sharedEngineStatus(t, e, task) != "pause" {
					t.Fatal("manual pause auto-started after restart")
				}
				time.Sleep(100 * time.Millisecond)
			}
			retained, err := os.Stat(partial)
			b, e2 := os.ReadFile(partial)
			if err != nil || e2 != nil || !os.SameFile(old, retained) || len(b) < 2*publicBTPiece || !bytes.Equal(b[:2*publicBTPiece], content[:2*publicBTPiece]) {
				t.Fatal("restart discarded verified pieces")
			}
			if os.WriteFile(e.ipc+"/bt-resume-release", []byte("release"), 0600) != nil {
				t.Fatal("fixed source release")
			}
			if _, err := e.call("PUT", "tasks/"+task+"/continue", nil); err != nil {
				t.Fatal("explicit resume", err)
			}
			sharedEngineWait(t, "resumed multi-file torrent never verified complete", func() bool { return sharedEngineStatus(t, e, task) == "done" })
			events, err := os.ReadFile(e.ipc + "/bt-resume-events.jsonl")
			if err != nil || !publicResumeProof(events, string(epoch), protocol) {
				t.Fatal("wire evidence does not prove retained-piece resume")
			}
			if protocol == "magnet" && !bytes.Contains(events, []byte(`"Kind":"metadata"`)) {
				t.Fatal("magnet skipped real metadata transfer")
			}
			share := filepath.Base(filepath.Dir(bindings["alice"].Result.Binding.Source))
			offset := 0
			for _, file := range publicResumeFiles {
				path := filepath.Join(directory, file.Path)
				info, err := os.Stat(path)
				actual, e2 := os.ReadFile(path)
				acl := make([]byte, 4096)
				n, e3 := unix.Getxattr(path, "system.posix_acl_access", acl)
				if err != nil || e2 != nil || e3 != nil || !bytes.Equal(actual, content[offset:offset+file.Size]) || !bytes.Equal(acl[:n], oldACL) {
					t.Fatal("completed multi-file content/ACL", file.Path, err, e2, e3)
				}
				st := info.Sys().(*syscall.Stat_t)
				if st.Uid != bindings["alice"].Result.Identity.UID || st.Gid != parent.Sys().(*syscall.Stat_t).Gid || info.Mode().Perm()&0007 != 0 {
					t.Fatal("wrong shared file identity", file.Path)
				}
				if file.Path == "alpha.bin" && !os.SameFile(old, info) {
					t.Fatal("completion replaced partial inode")
				}
				remote := "Downloads/" + publicResumeName(protocol) + "/" + file.Path
				run("exec", member, "smbclient", "//127.0.0.1/"+share, "-A", "/fixture-auth/bob", "-c", "get "+remote+" /fixture-transfer/bt-resume-read")
				read, e4 := os.ReadFile(root + "/transfer/bt-resume-read")
				if e4 != nil || !bytes.Equal(read, actual) {
					t.Fatal("SMB sees different file")
				}
				t.Logf("PUBLIC_BT_FILE_VERIFIED mode=%s guest=%s protocol=%s path=%s bytes=%d sha256=%x uid=%d gid=%d", mode, guest, protocol, file.Path, len(actual), sha256.Sum256(actual), st.Uid, st.Gid)
				offset += file.Size
			}
			for _, rel := range []string{"", "nested", "nested/deeper"} {
				p := filepath.Join(directory, rel)
				info, err := os.Stat(p)
				acl := make([]byte, 4096)
				n, e2 := unix.Getxattr(p, "system.posix_acl_default", acl)
				if err != nil || !info.IsDir() || info.Mode()&os.ModeSetgid == 0 || e2 != nil || n == 0 || !bytes.Equal(acl[:n], parentDefault) || info.Sys().(*syscall.Stat_t).Gid != parent.Sys().(*syscall.Stat_t).Gid {
					t.Fatal("nested directory lost default ACL/setgid", rel)
				}
			}
			// Another approved writer can modify, rename and delete a nested
			// downloaded file. This is not creator-only ownership policy.
			remote := "Downloads/" + publicResumeName(protocol) + "/nested/deeper/gamma.bin"
			run("exec", member, "smbclient", "//127.0.0.1/"+share, "-A", "/fixture-auth/jane doe", "-c", "put /fixture-transfer/payload "+remote)
			run("exec", member, "smbclient", "//127.0.0.1/"+share, "-A", "/fixture-auth/o_brien", "-c", "rename "+remote+" "+remote+".renamed")
			run("exec", member, "smbclient", "//127.0.0.1/"+share, "-A", "/fixture-auth/alice", "-c", "del "+remote+".renamed")
			_ = os.MkdirAll("/fixture/logs/bt-resume", 0700)
			if os.WriteFile("/fixture/logs/bt-resume/"+mode+"-"+guest+"-"+protocol+".jsonl", events, 0600) != nil {
				t.Fatal("protocol evidence persistence")
			}
			t.Logf("PUBLIC_BT_RESUME_VERIFIED mode=%s guest=%s protocol=%s files=3 bytes=%d same_container=true manual_pause_retained=true saved_pieces_advertised=true retained_pieces_not_downloaded=true inherited_acl=true nested_collaboration=true", mode, guest, protocol, len(content))
		})
	}
}
