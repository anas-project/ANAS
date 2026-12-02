// TEST_CASES: MAILMOD-T-020, MAILMOD-T-021, MAILMOD-T-037
package dms

import (
	"context"
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

// Exercise the actual two-direction proxy. The upstream deliberately sends no
// intermediate replies; only its real EOM verdict may finish the transaction.
func nativeNoReplyMilter(t *testing.T, a *Adapter, protocol uint32, verdict byte) (net.Conn, <-chan []byte, chan<- struct{}) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	postfix, client := net.Pipe()
	server, rspamd := net.Pipe()
	seen := make(chan []byte, 1)
	release := make(chan struct{})
	done := make(chan struct{})
	upstreamDone := make(chan struct{})
	go func() {
		defer close(done)
		a.proxyNativeMilter(ctx, client, server, func(context.Context) error { return nil })
	}()
	go func() {
		defer close(upstreamDone)
		defer rspamd.Close()
		var tags []byte
		for {
			tag, data, err := readProofFrame(rspamd)
			if err != nil {
				return
			}
			tags = append(tags, tag)
			switch tag {
			case 'O':
				if len(data) != 12 || binary.BigEndian.Uint32(data[8:]) != 0 {
					return
				}
				binary.BigEndian.PutUint32(data[8:], protocol)
				if writeProofFrame(rspamd, 'O', data) != nil {
					return
				}
			case 'E':
				seen <- tags
				select {
				case <-release:
				case <-ctx.Done():
					return
				}
				if verdict == '2' {
					if writeProofFrame(rspamd, 'c', nil) != nil || writeProofFrame(rspamd, 'c', nil) != nil {
						return
					}
				} else if verdict == 0 || writeProofFrame(rspamd, verdict, nil) != nil {
					return
				}
			case 'M':
				if verdict == '!' {
					writeProofFrame(rspamd, 'c', nil)
					return
				}
			case 'Q':
				return
			}
		}
	}()
	t.Cleanup(func() { cancel(); postfix.Close(); rspamd.Close(); <-done; <-upstreamDone })
	return postfix, seen, release
}

func nativeNoReplyOffer(t *testing.T, c net.Conn) {
	t.Helper()
	offer := binary.BigEndian.AppendUint32(nil, 6)
	offer = binary.BigEndian.AppendUint32(offer, 511)
	offer = binary.BigEndian.AppendUint32(offer, 0xffffffff)
	if err := writeProofFrame(c, 'O', offer); err != nil {
		t.Fatal(err)
	}
	tag, data, err := readProofFrame(c)
	if err != nil || tag != 'O' || len(data) != 12 || binary.BigEndian.Uint32(data[8:]) != proofLeadingSpace {
		t.Fatalf("Postfix callback/reply suppression negotiated: %q %x %v", tag, data, err)
	}
}

func TestNativeRspamdNoReplyWaitsForRealEOMVerdict(t *testing.T) {
	for _, mode := range []string{"accept", "reject", "tempfail", "disconnect", "revoked"} {
		t.Run(mode, func(t *testing.T) {
			a, in := nativeFixture(t)
			if _, err := a.Apply(t.Context(), in); err != nil {
				t.Fatal(err)
			}
			verdict := byte('c')
			switch mode {
			case "reject":
				verdict = 'r'
			case "tempfail":
				verdict = 't'
			case "disconnect":
				verdict = 0
			}
			c, seen, release := nativeNoReplyMilter(t, a, nativeRspamdNoReply, verdict)
			nativeNoReplyOffer(t, c)
			nativeMilterSend(t, c, 'C', []byte("test-peer\x00"), 'c')
			nativeMilterSend(t, c, 'H', []byte("test-helo\x00"), 'c')
			nativeMilterSend(t, c, 'M', []byte("<sender@example.org>\x00"), 'c')
			nativeMilterSend(t, c, 'R', []byte("<alice@example.test>\x00"), 'c')
			nativeMilterSend(t, c, 'T', nil, 'c')
			nativeMilterSend(t, c, 'L', []byte("Subject\x00 observed header\x00"), 'c')
			nativeMilterSend(t, c, 'N', nil, 'c')
			nativeMilterSend(t, c, 'B', []byte("complete original body\r\n"), 'c')
			if mode == "revoked" {
				if _, err := a.Apply(t.Context(), nextRequest(t, in, "dddddddd-dddd-4ddd-8ddd-dddddddddddd")); err != nil {
					t.Fatal(err)
				}
			}
			nativeMilterQueue(t, c, "QUEUENOREPLY1")
			nativeMilterSend(t, c, 'E', nil, 0)
			if tags := <-seen; string(tags) != "OCHMRTLNBDE" {
				t.Fatalf("upstream callbacks omitted: %q", tags)
			}
			c.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
			if _, _, err := readProofFrame(c); err == nil {
				t.Fatal("EOM completed before upstream verdict")
			} else if timeout, ok := err.(net.Error); !ok || !timeout.Timeout() {
				t.Fatalf("premature connection failure: %v", err)
			}
			c.SetReadDeadline(time.Time{})
			state, err := a.load()
			if err != nil || state.NativeAdmission.Sequence != 0 {
				t.Fatal("intermediate continue reserved an admission", err)
			}
			close(release)
			var replies []byte
			for {
				tag, _, err := readProofFrame(c)
				if mode == "disconnect" {
					if err == nil {
						t.Fatal("upstream EOF accepted")
					}
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				replies = append(replies, tag)
				if strings.ContainsRune("crt", rune(tag)) {
					break
				}
			}
			want := map[string]string{"accept": "+-c", "reject": "r", "tempfail": "t", "disconnect": "", "revoked": "t"}[mode]
			if string(replies) != want {
				t.Fatalf("verdict changed: %q, want %q", replies, want)
			}
			state, err = a.load()
			wantSequence := int64(0)
			if mode == "accept" {
				wantSequence = 1
			}
			if err != nil || state.NativeAdmission.Sequence != wantSequence {
				t.Fatal("incorrect reservation outcome", err)
			}
		})
	}
}

func TestNativeRspamdNoReplyRejectsOtherProtocolFlags(t *testing.T) {
	for _, flags := range []uint32{1, 0x80, nativeRspamdNoReply | 1} {
		c, _, _ := nativeNoReplyMilter(t, &Adapter{}, flags, 'c')
		offer := binary.BigEndian.AppendUint32(nil, 6)
		offer = binary.BigEndian.AppendUint32(offer, 511)
		offer = binary.BigEndian.AppendUint32(offer, 0xffffffff)
		if err := writeProofFrame(c, 'O', offer); err != nil {
			t.Fatal(err)
		}
		if _, _, err := readProofFrame(c); err == nil {
			t.Fatalf("unreviewed upstream flags accepted: %x", flags)
		}
	}
}

func TestNativeRspamdNoReplyRejectsUnsolicitedReply(t *testing.T) {
	a, in := nativeFixture(t)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	c, _, _ := nativeNoReplyMilter(t, a, nativeRspamdNoReply, '!')
	nativeNoReplyOffer(t, c)
	if err := writeProofFrame(c, 'M', []byte("<sender@example.org>\x00")); err != nil {
		t.Fatal(err)
	}
	if tag, _, err := readProofFrame(c); err == nil {
		if tag != 'c' {
			t.Fatalf("unexpected intermediate response %q", tag)
		}
		if _, _, err := readProofFrame(c); err == nil {
			t.Fatal("unsolicited upstream reply forwarded")
		}
	}
	state, err := a.load()
	if err != nil || state.NativeAdmission.Sequence != 0 {
		t.Fatal("unsolicited response reserved an admission", err)
	}
}

func TestNativeRspamdNoReplyRejectsDuplicateEOMReply(t *testing.T) {
	a, in := nativeFixture(t)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	c, seen, release := nativeNoReplyMilter(t, a, nativeRspamdNoReply, '2')
	nativeNoReplyOffer(t, c)
	nativeMilterSend(t, c, 'M', []byte("<sender@example.org>\x00"), 'c')
	nativeMilterSend(t, c, 'R', []byte("<alice@example.test>\x00"), 'c')
	nativeMilterSend(t, c, 'B', []byte("complete body\r\n"), 'c')
	nativeMilterQueue(t, c, "QUEUEDOUBLEREPLY1")
	nativeMilterSend(t, c, 'E', nil, 0)
	<-seen
	close(release)
	for _, want := range []byte{'+', '-', 'c'} {
		if tag, _, err := readProofFrame(c); err != nil || tag != want {
			t.Fatalf("first verdict %q want %q: %v", tag, want, err)
		}
	}
	if _, _, err := readProofFrame(c); err == nil {
		t.Fatal("duplicate EOM reply accepted")
	}
	state, err := a.load()
	if err != nil || state.NativeAdmission.Sequence != 1 {
		t.Fatal("duplicate EOM changed reservation count", err)
	}
}
