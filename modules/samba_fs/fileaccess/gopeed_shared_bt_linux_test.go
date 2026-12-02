//go:build linux

package fileaccess

// TEST_CASES: GPD-T-035, GPD-T-038
import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"golang.org/x/sys/unix"
)

const publicBTPiece = 64 << 10

func publicBTBody() []byte {
	content := make([]byte, 512<<10)
	for i := range content {
		content[i] = byte(i*31 + i/997)
	}
	return content
}

func publicBTEncode(value any) []byte {
	switch v := value.(type) {
	case int:
		return []byte("i" + strconv.Itoa(v) + "e")
	case string:
		return publicBTEncode([]byte(v))
	case []byte:
		return append([]byte(strconv.Itoa(len(v))+":"), v...)
	case []any:
		body := []byte{'l'}
		for _, item := range v {
			body = append(body, publicBTEncode(item)...)
		}
		return append(body, 'e')
	case map[string]any:
		keys := []string{}
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		body := []byte{'d'}
		for _, key := range keys {
			body = append(body, publicBTEncode(key)...)
			body = append(body, publicBTEncode(v[key])...)
		}
		return append(body, 'e')
	default:
		panic("unsupported fixed public BT metadata")
	}
}

func publicBTInfo(names ...string) []byte {
	name := "public-bt.bin"
	if len(names) == 1 {
		name = names[0]
	}
	content := publicBTBody()
	pieces := []byte{}
	for offset := 0; offset < len(content); offset += publicBTPiece {
		hash := sha1.Sum(content[offset : offset+publicBTPiece])
		pieces = append(pieces, hash[:]...)
	}
	return publicBTEncode(map[string]any{"length": len(content), "name": name, "piece length": publicBTPiece, "pieces": pieces, "private": 1})
}

func publicBTTorrentURL(names ...string) string {
	meta := publicBTEncode(map[string]any{"announce": "http://127.0.0.1:18080/bt/announce"})
	meta = append(meta[:len(meta)-1], publicBTEncode("info")...)
	meta = append(meta, publicBTInfo(names...)...)
	meta = append(meta, 'e')
	return "data:application/x-bittorrent;base64," + base64.StdEncoding.EncodeToString(meta)
}

// This is an actual private BT peer, not a webseed or simulated completed task.
// The first block is delivered; all further blocks wait for a fixture marker.
// It runs only in the engine's network=none namespace with a verified receipt.
func startPublicBTPeer(t *testing.T) func(http.ResponseWriter, *http.Request) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:16881")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	hashes := map[[20]byte]bool{}
	for _, name := range []string{"public-bt.bin", "personal-bt-all_rw-No.bin", "personal-bt-all_rw-Yes.bin", "personal-bt-all_read_group_write-No.bin", "personal-bt-all_read_group_write-Yes.bin"} {
		hashes[sha1.Sum(publicBTInfo(name))] = true
	}
	content := publicBTBody()
	var mu sync.Mutex
	first := true
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(90 * time.Second))
				hello := make([]byte, 68)
				if _, err := io.ReadFull(c, hello); err != nil || hello[0] != 19 || string(hello[1:20]) != "BitTorrent protocol" {
					return
				}
				var hash [20]byte
				copy(hash[:], hello[28:48])
				if !hashes[hash] {
					return
				}
				copy(hello[48:], []byte("-ANPUB1-0123456789012"))
				clear(hello[20:28])
				if _, err := c.Write(hello); err != nil {
					return
				}
				send := func(payload []byte) error {
					frame := make([]byte, 4+len(payload))
					binary.BigEndian.PutUint32(frame, uint32(len(payload)))
					copy(frame[4:], payload)
					_, err := c.Write(frame)
					return err
				}
				if send([]byte{5, 0xff}) != nil || send([]byte{1}) != nil {
					return
				}
				for {
					var size [4]byte
					if _, err := io.ReadFull(c, size[:]); err != nil {
						return
					}
					n := binary.BigEndian.Uint32(size[:])
					if n == 0 {
						continue
					}
					if n > 65536 {
						return
					}
					message := make([]byte, n)
					if _, err := io.ReadFull(c, message); err != nil {
						return
					}
					if message[0] != 6 {
						continue
					}
					if len(message) != 13 {
						return
					}
					piece, begin, length := binary.BigEndian.Uint32(message[1:5]), binary.BigEndian.Uint32(message[5:9]), binary.BigEndian.Uint32(message[9:13])
					if piece >= 8 || length == 0 || length > 16384 || begin+length > publicBTPiece {
						return
					}
					offset := int(piece)*publicBTPiece + int(begin)
					mu.Lock()
					initial := first
					first = false
					mu.Unlock()
					if !initial {
						deadline := time.Now().Add(45 * time.Second)
						for {
							if _, err := os.Stat("/run/gopeed/bt-release"); err == nil {
								break
							}
							if time.Now().After(deadline) {
								return
							}
							time.Sleep(20 * time.Millisecond)
						}
					}
					payload := append([]byte{7}, message[1:9]...)
					payload = append(payload, content[offset:offset+int(length)]...)
					if send(payload) != nil {
						return
					}
					if initial {
						raw, _ := json.Marshal(map[string]int{"offset": offset, "length": int(length)})
						_ = os.WriteFile("/run/gopeed/bt-first-block.json", raw, 0600)
					}
				}
			}()
		}
	}()
	return func(w http.ResponseWriter, r *http.Request) {
		value := []byte(r.URL.Query().Get("info_hash"))
		var hash [20]byte
		copy(hash[:], value)
		if len(value) != len(hash) || !hashes[hash] {
			http.Error(w, "unknown fixture torrent", 400)
			return
		}
		peer := []byte{127, 0, 0, 1, byte(16881 >> 8), byte(16881 & 255)}
		w.Header().Set("Content-Type", "application/x-bittorrent")
		w.Write(publicBTEncode(map[string]any{"interval": 1, "complete": 1, "incomplete": 0, "peers": peer}))
	}
}

func TestGopeedInstalledSharedBTDownloads(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_SHARED_BT_TEST") != "1" {
		t.Skip("explicit new BT shared fixture")
	}
	runSambaInstalledSharedMatrix(t, exerciseSharedBT)
}

func exerciseSharedBT(t *testing.T, root, member, mode, guest string, bindings map[string]access.RuntimeBinding) {
	t.Helper()
	metadata, err := os.ReadFile("/inputs/gopeed-release.json")
	var image struct {
		ID string `json:"image_id"`
	}
	if err != nil || json.Unmarshal(metadata, &image) != nil || image.ID == "" {
		t.Fatal("exact release metadata")
	}
	alice := startSharedEngine(t, root, image.ID, "alice", bindings["alice"])
	raw, err := alice.call("POST", "tasks", map[string]any{"req": map[string]any{"url": publicBTTorrentURL()}, "opts": map[string]any{"path": "/shared"}})
	var task string
	if err != nil || json.Unmarshal(raw, &task) != nil || task == "" {
		t.Fatal("actual torrent creation", err)
	}
	part := filepath.Join(bindings["alice"].Result.Binding.Source, "public-bt.bin.part")
	var first struct{ Offset, Length int }
	sharedEngineWait(t, "actual BT first block unavailable", func() bool {
		b, e := os.ReadFile(alice.ipc + "/bt-first-block.json")
		if e != nil || json.Unmarshal(b, &first) != nil || first.Length <= 0 {
			return false
		}
		body, e := os.ReadFile(part)
		return e == nil && len(body) >= first.Offset+first.Length && bytes.Equal(body[first.Offset:first.Offset+first.Length], publicBTBody()[first.Offset:first.Offset+first.Length])
	})
	if sharedEngineStatus(t, alice, task) == "done" {
		t.Fatal("BT source did not hold incomplete data")
	}
	before, err := os.Stat(part)
	if err != nil {
		t.Fatal(err)
	}
	acl := make([]byte, 4096)
	n, err := unix.Getxattr(part, "system.posix_acl_access", acl)
	if err != nil || n == 0 {
		t.Fatal("BT part file did not inherit sharing ACL")
	}
	acl = acl[:n]
	if os.WriteFile(alice.ipc+"/bt-release", []byte("release"), 0600) != nil {
		t.Fatal("private BT source release")
	}
	sharedEngineWait(t, "native torrent not verified complete", func() bool { return sharedEngineStatus(t, alice, task) == "done" })
	final := filepath.Join(filepath.Dir(part), "public-bt.bin")
	after, err := os.Stat(final)
	body, e := os.ReadFile(final)
	postACL := make([]byte, 4096)
	n, e2 := unix.Getxattr(final, "system.posix_acl_access", postACL)
	if err != nil || e != nil || e2 != nil || !os.SameFile(before, after) || !bytes.Equal(body, publicBTBody()) || !bytes.Equal(acl, postACL[:n]) || before.Mode() != after.Mode() || after.Sys().(*syscall.Stat_t).Uid != bindings["alice"].Result.Identity.UID {
		t.Fatal("BT completion changed object, ACL, owner or bytes")
	}
	share := filepath.Base(filepath.Dir(bindings["alice"].Result.Binding.Source))
	for _, action := range []struct {
		person, command string
		want            bool
	}{
		{"bob", "get Downloads/public-bt.bin /fixture-transfer/bt-complete", true},
		{"guest", "get Downloads/public-bt.bin /fixture-transfer/bt-guest", guest == "Yes"},
		{"guest", "put /fixture-transfer/payload Downloads/public-bt.bin", false},
		{"bob", "put /fixture-transfer/payload Downloads/public-bt.bin", mode == "all_rw"},
		{"jane doe", "put /fixture-transfer/payload Downloads/public-bt.bin", true},
		{"o_brien", "rename Downloads/public-bt.bin Downloads/bt-renamed.bin", true},
		{"alice", "del Downloads/bt-renamed.bin", true},
	} {
		args := []string{"exec", member, "smbclient", "//127.0.0.1/" + share}
		if action.person == "guest" {
			args = append(args, "-U", "anonymous%", "-N")
		} else {
			args = append(args, "-A", "/fixture-auth/"+action.person)
		}
		response, err := sambaInstallDocker(t.Context(), nil, append(args, "-c", action.command)...)
		if (err == nil) != action.want {
			t.Fatalf("BT shared SMB %s operation=%s: %v %s", action.person, strings.Fields(action.command)[0], err, response)
		}
	}
	if body, err := os.ReadFile(root + "/transfer/bt-complete"); err != nil || !bytes.Equal(body, publicBTBody()) {
		t.Fatal("SMB BT body differs")
	}
	_, _ = sambaInstallDocker(context.Background(), nil, "stop", "--time", "5", alice.name)
	t.Logf("GOPEED_SHARED_BT_VERIFIED mode=%s guest=%s bytes=%d sha256=%x actual_pieces=true same_promoted_inode=true inherited_acl=true collaboration=true", mode, guest, len(publicBTBody()), sha256.Sum256(publicBTBody()))
}
