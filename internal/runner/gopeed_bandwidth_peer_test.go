package runner

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A request alone is never an uploaded-byte witness. Require an outstanding
// exact block and matching contents; even after a valid block, corruption or
// a duplicate response must be rejected rather than increasing throughput.
func TestBandwidthReceiverCountsOnlyRequestedValidPayload(t *testing.T) {
	for _, mode := range []string{"corrupt", "duplicate", "unsolicited"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			if os.WriteFile(filepath.Join(root, "leech"), nil, 0600) != nil {
				t.Fatal("fixture marker")
			}
			s := newBandwidthSource(root)
			p := s.files[bandwidthNames[2]]
			l, e := net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			go s.serve(ctx, l)
			c, e := net.DialTimeout("tcp", l.Addr().String(), time.Second)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(3 * time.Second))
			h := append([]byte("\x13BitTorrent protocol"), make([]byte, 8)...)
			h = append(append(h, p.hash[:]...), bytes.Repeat([]byte{'P'}, 20)...)
			if _, e = c.Write(h); e != nil {
				t.Fatal(e)
			}
			if _, e = io.ReadFull(c, h); e != nil || !bytes.Equal(h[28:48], p.hash[:]) {
				t.Fatal("peer handshake", e)
			}
			if bandwidthSend(c, 1, nil) != nil {
				t.Fatal("unchoke")
			}
			var requests [][]byte
			for len(requests) < 32 {
				msg, e := btReadMessage(c)
				if e != nil {
					t.Fatal(e)
				}
				if len(msg) != 0 && msg[0] == 6 {
					if len(msg) != 13 || binary.BigEndian.Uint32(msg[9:13]) != bandwidthBlock {
						t.Fatal("unbounded request")
					}
					requests = append(requests, msg)
				}
			}
			if p.upload.Load() != 0 {
				t.Fatal("requests counted as received bytes")
			}
			body := func(r []byte) []byte {
				offset := int(binary.BigEndian.Uint32(r[1:5]))*btFixturePiece + int(binary.BigEndian.Uint32(r[5:9]))
				return append(append([]byte{}, r[1:9]...), p.data[offset:offset+bandwidthBlock]...)
			}
			if bandwidthSend(c, 7, body(requests[0])) != nil {
				t.Fatal("valid block")
			}
			// Replenishment is sent only after validation and counter increment.
			next, e := btReadMessage(c)
			if e != nil || len(next) != 13 || next[0] != 6 || p.upload.Load() != bandwidthBlock {
				t.Fatal("valid payload not counted exactly once")
			}
			bad := body(requests[1])
			switch mode {
			case "corrupt":
				bad[len(bad)-1] ^= 255
			case "duplicate":
				bad = body(requests[0])
			case "unsolicited":
				binary.BigEndian.PutUint32(bad[:4], 15)
			}
			if bandwidthSend(c, 7, bad) != nil {
				t.Fatal("counterexample write")
			}
			if _, e = btReadMessage(c); e == nil || p.upload.Load() != bandwidthBlock || p.invalid.Load() != 1 {
				t.Fatal("invalid upload became positive throughput")
			}
		})
	}
}

// A non-fast-extension choke may discard queued requests. The bounded peer
// must reissue outstanding work after unchoke instead of waiting forever for
// requests the remote side no longer has. Reissuing is not received payload.
func TestBandwidthReceiverResumesDiscardedRequestsAfterChoke(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "leech"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	s := newBandwidthSource(root)
	p := s.files[bandwidthNames[2]]
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go s.serve(ctx, l)
	c, err := net.DialTimeout("tcp", l.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	h := append([]byte("\x13BitTorrent protocol"), make([]byte, 8)...)
	h = append(append(h, p.hash[:]...), bytes.Repeat([]byte{'C'}, 20)...)
	if _, err := c.Write(h); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(c, h); err != nil {
		t.Fatal(err)
	}
	readRequests := func() map[uint32][]byte {
		t.Helper()
		out := map[uint32][]byte{}
		for len(out) < 32 {
			msg, err := btReadMessage(c)
			if err != nil {
				t.Fatal("discarded requests were not reissued after unchoke", err)
			}
			if len(msg) == 0 || msg[0] != 6 {
				continue
			}
			if len(msg) != 13 || binary.BigEndian.Uint32(msg[9:]) != bandwidthBlock {
				t.Fatal("invalid receiver request")
			}
			offset := binary.BigEndian.Uint32(msg[1:5])*btFixturePiece + binary.BigEndian.Uint32(msg[5:9])
			if _, exists := out[offset]; exists {
				t.Fatal("duplicate pending request")
			}
			out[offset] = msg
		}
		return out
	}
	if bandwidthSend(c, 1, nil) != nil {
		t.Fatal("initial unchoke")
	}
	first := readRequests()
	if bandwidthSend(c, 0, nil) != nil || bandwidthSend(c, 1, nil) != nil {
		t.Fatal("choke and reopen")
	}
	second := readRequests()
	for offset := range first {
		if second[offset] == nil {
			t.Fatal("lost pending request")
		}
	}
	if p.upload.Load() != 0 {
		t.Fatal("reissued requests counted as received data")
	}
	request := second[0]
	if bandwidthSend(c, 7, append(append([]byte{}, request[1:9]...), p.data[:bandwidthBlock]...)) != nil {
		t.Fatal("actual response")
	}
	if msg, err := btReadMessage(c); err != nil || len(msg) != 13 || msg[0] != 6 || p.upload.Load() != bandwidthBlock {
		t.Fatal("reopened pipeline failed to count actual payload", err)
	}
}
