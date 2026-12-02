// Controlled HTTP(S), tracker and BEP 9 seed for the Gopeed isolation experiment.
// TEST_CASES: GPPOC-T-001, GPPOC-T-002
package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

func enc(v any) []byte {
	var b bytes.Buffer
	switch x := v.(type) {
	case int:
		fmt.Fprintf(&b, "i%de", x)
	case string:
		fmt.Fprintf(&b, "%d:%s", len(x), x)
	case []byte:
		fmt.Fprintf(&b, "%d:", len(x))
		b.Write(x)
	case map[string]any:
		b.WriteByte('d')
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			b.Write(enc(k))
			b.Write(enc(x[k]))
		}
		b.WriteByte('e')
	default:
		panic("unsupported fixture bencode type")
	}
	return b.Bytes()
}

func dec(b []byte, at *int) any {
	if *at >= len(b) {
		panic("short bencode")
	}
	c := b[*at]
	*at++
	if c == 'i' {
		end := bytes.IndexByte(b[*at:], 'e')
		if end < 0 {
			panic("bad int")
		}
		n, err := strconv.Atoi(string(b[*at : *at+end]))
		if err != nil {
			panic(err)
		}
		*at += end + 1
		return n
	}
	if c == 'd' {
		m := map[string]any{}
		for b[*at] != 'e' {
			k := dec(b, at).(string)
			m[k] = dec(b, at)
		}
		*at++
		return m
	}
	if c < '0' || c > '9' {
		panic("unsupported bencode")
	}
	*at--
	end := bytes.IndexByte(b[*at:], ':')
	if end < 0 {
		panic("bad string")
	}
	n, err := strconv.Atoi(string(b[*at : *at+end]))
	if err != nil {
		panic(err)
	}
	*at += end + 1
	if n < 0 || n > len(b)-*at {
		panic("bad length")
	}
	s := string(b[*at : *at+n])
	*at += n
	return s
}

type seed struct {
	info, payload           []byte
	peers, metadata, pieces atomic.Int64
}

var seeds = map[string]*seed{}

func send(c net.Conn, id byte, data []byte) error {
	b := make([]byte, 5+len(data))
	binary.BigEndian.PutUint32(b, uint32(len(data)+1))
	b[4] = id
	copy(b[5:], data)
	_, err := c.Write(b)
	return err
}

func servePeer(c net.Conn) {
	defer c.Close()
	defer func() {
		if recover() != nil {
			log.Print("malformed peer request")
		}
	}()
	c.SetDeadline(time.Now().Add(3 * time.Minute))
	h := make([]byte, 68)
	if _, err := io.ReadFull(c, h); err != nil {
		return
	}
	if h[0] != 19 || string(h[1:20]) != "BitTorrent protocol" {
		return
	}
	s := seeds[string(h[28:48])]
	if s == nil {
		return
	}
	s.peers.Add(1)
	h[25] |= 0x10
	copy(h[48:], []byte("-POC001-000000000001"))
	if _, err := c.Write(h); err != nil {
		return
	}
	npieces := (len(s.payload) + 16383) / 16384
	bits := bytes.Repeat([]byte{255}, (npieces+7)/8)
	if npieces%8 != 0 {
		bits[len(bits)-1] = 255 << (8 - npieces%8)
	}
	send(c, 5, bits)
	send(c, 1, nil)
	send(c, 20, append([]byte{0}, enc(map[string]any{"m": map[string]any{"ut_metadata": 1}, "metadata_size": len(s.info), "v": "ANAS controlled seed"})...))
	metaID := byte(1)
	for {
		nb := make([]byte, 4)
		if _, err := io.ReadFull(c, nb); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(nb)
		if n == 0 {
			continue
		}
		if n > 1<<20 {
			return
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(c, b); err != nil {
			return
		}
		switch b[0] {
		case 2:
			send(c, 1, nil)
		case 6:
			if len(b) != 13 {
				return
			}
			i, off, size := binary.BigEndian.Uint32(b[1:]), binary.BigEndian.Uint32(b[5:]), binary.BigEndian.Uint32(b[9:])
			start := int(i)*16384 + int(off)
			end := start + int(size)
			if start < 0 || size > 16384 || end > len(s.payload) {
				return
			}
			p := append(append([]byte{}, b[1:9]...), s.payload[start:end]...)
			if send(c, 7, p) != nil {
				return
			}
			s.pieces.Add(1)
		case 20:
			if len(b) < 3 {
				continue
			}
			at := 0
			d := dec(b[2:], &at).(map[string]any)
			if b[1] == 0 {
				if m, ok := d["m"].(map[string]any); ok {
					if id, ok := m["ut_metadata"].(int); ok {
						metaID = byte(id)
					}
				}
				continue
			}
			if d["msg_type"] != 0 {
				continue
			}
			piece, ok := d["piece"].(int)
			if !ok || piece != 0 {
				continue
			}
			p := append(enc(map[string]any{"msg_type": 1, "piece": 0, "total_size": len(s.info)}), s.info...)
			send(c, 20, append([]byte{metaID}, p...))
			send(c, 5, bits)
			send(c, 1, nil)
			s.metadata.Add(1)
		}
	}
}

func main() {
	root := os.Args[1]
	if socket := os.Getenv("POC_RELAY_SOCKET"); socket != "" {
		upstream, _ := url.Parse("http://127.0.0.1:9999")
		listener, err := net.Listen("unix", socket)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.Chmod(socket, 0600); err != nil {
			log.Fatal(err)
		}
		go func() { log.Fatal(http.Serve(listener, httputil.NewSingleHostReverseProxy(upstream))) }()
	}
	for _, name := range []string{"torrent.bin", "magnet.bin"} {
		info, err := os.ReadFile(filepath.Join(root, name+".info"))
		if err != nil {
			log.Fatal(err)
		}
		payload, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			log.Fatal(err)
		}
		h := sha1.Sum(info)
		seeds[string(h[:])] = &seed{info: info, payload: payload}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/announce", func(w http.ResponseWriter, r *http.Request) {
		if seeds[r.URL.Query().Get("info_hash")] == nil {
			http.Error(w, "unknown torrent", 400)
			return
		}
		peer := net.ParseIP("10.247.74.10").To4()
		if strings.HasPrefix(r.RemoteAddr, "10.247.75.") {
			peer = net.ParseIP("10.247.75.10").To4()
		}
		if override := os.Getenv("POC_SEED_IP"); override != "" {
			peer = net.ParseIP(override).To4()
		}
		compact := append(append([]byte{}, peer...), 0x1a, 0xe1)
		w.Header().Set("Content-Type", "text/plain")
		w.Write(enc(map[string]any{"interval": 5, "complete": 1, "incomplete": 0, "peers": compact}))
	})
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		for _, s := range seeds {
			fmt.Fprintf(w, "peers=%d metadata=%d pieces=%d\n", s.peers.Load(), s.metadata.Load(), s.pieces.Load())
		}
	})
	mux.Handle("/", http.FileServer(http.Dir(root)))
	go func() { log.Fatal(http.ListenAndServe(":8080", mux)) }()
	go func() {
		log.Fatal(http.ListenAndServeTLS(":8443", filepath.Join(root, "ca.crt"), filepath.Join(root, "server.key"), mux))
	}()
	l, err := net.Listen("tcp", ":6881")
	if err != nil {
		log.Fatal(err)
	}
	for {
		c, err := l.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go servePeer(c)
	}
}
