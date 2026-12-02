package dms

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

// TEST_CASES:
// MAILMOD-T-068-NATIVE-MILTER: MAILMOD-R-068 — actual proxy callback ownership,
// early Rspamd acceptance cannot bypass EOM, immutable RCPT pins, atomic fixed
// recipient rewriting, refusal preservation, and per-message queue macros.
// These protocol tests do not establish actual Postfix queue or public proof.
func nativeEarlyMilter(t *testing.T, a *Adapter) (net.Conn, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	postfix, client := net.Pipe()
	server, rspamd := net.Pipe()
	done := make(chan struct{})
	upstream := make(chan error, 1)
	go func() {
		defer close(done)
		a.proxyNativeMilter(ctx, client, server, func(context.Context) error { return nil })
	}()
	go func() {
		defer rspamd.Close()
		for {
			tag, data, err := readProofFrame(rspamd)
			if err != nil {
				upstream <- err
				return
			}
			switch tag {
			case 'O':
				if len(data) != 12 || binary.BigEndian.Uint32(data[8:]) != 0 {
					upstream <- ErrNativeAdmission
					return
				}
				err = writeProofFrame(rspamd, 'O', data)
			case 'M':
				err = writeProofFrame(rspamd, 'a', nil)
			case 'Q':
				upstream <- nil
				return
			default:
				upstream <- ErrNativeAdmission
				return
			}
			if err != nil {
				upstream <- err
				return
			}
		}
	}()
	finish := func() { cancel(); postfix.Close(); <-done; <-upstream }
	t.Cleanup(finish)
	offer := binary.BigEndian.AppendUint32(nil, 6)
	offer = binary.BigEndian.AppendUint32(offer, nativeRecipientActions|1|2|16)
	offer = binary.BigEndian.AppendUint32(offer, 0xffffffff)
	nativeMilterSend(t, postfix, 'O', offer, 'O')
	return postfix, func() { cancel() }
}
func nativeMilterSend(t *testing.T, c net.Conn, tag byte, data []byte, want byte) {
	t.Helper()
	if err := writeProofFrame(c, tag, data); err != nil {
		t.Fatal("client frame", err)
	}
	if want == 0 {
		return
	}
	got, _, err := readProofFrame(c)
	if err != nil || got != want {
		t.Fatalf("reply %q want %q: %v", got, want, err)
	}
}
func nativeMilterQueue(t *testing.T, c net.Conn, queue string) {
	t.Helper()
	macros := append([]byte{'E'}, []byte("i\x00"+queue+"\x00{daemon_name}\x00anas-native-0\x00")...)
	nativeMilterSend(t, c, 'D', macros, 0)
}
func TestNativeMilterEarlyAcceptStillRequiresEOMAndFreshQueue(t *testing.T) {
	a, in := nativeFixture(t)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	c, cancel := nativeEarlyMilter(t, a)
	nativeMilterSend(t, c, 'M', []byte("<sender@example.org>\x00"), 'c')
	nativeMilterSend(t, c, 'R', []byte("<alice@example.test>\x00"), 'c')
	nativeMilterSend(t, c, 'R', []byte("<alice@example.test>\x00"), 'c')
	nativeMilterSend(t, c, 'R', []byte("<other@example.org>\x00"), 'c')
	nativeMilterSend(t, c, 'L', []byte("Subject\x00native boundary\x00"), 'c')
	nativeMilterSend(t, c, 'N', nil, 'c')
	nativeMilterSend(t, c, 'B', []byte("original body\r\n"), 'c')
	nativeMilterQueue(t, c, "QUEUEEARLY1")
	nativeMilterSend(t, c, 'E', nil, 0)
	actions := []byte{}
	values := []string{}
	for {
		tag, data, err := readProofFrame(c)
		if err != nil {
			t.Fatal(err)
		}
		actions = append(actions, tag)
		values = append(values, string(data))
		if tag == 'c' {
			break
		}
	}
	if !bytes.Equal(actions, []byte{'+', '-', 'c'}) ||
		values[0] != "mbx_"+strings.Repeat("a", 32)+"@"+ProtocolRealm+"\x00" ||
		values[1] != "alice@example.test\x00" {
		t.Fatal("fixed target missing or external recipient rewritten", actions, values)
	}
	state, err := a.load()
	if err != nil || state.NativeAdmission.Sequence != 1 ||
		state.NativeAdmission.Admissions[0].Outcome != "reserved-native-outcome-unknown" {
		t.Fatal("durable reservation", err)
	}
	nativeMilterSend(t, c, 'M', []byte("<sender@example.org>\x00"), 'c')
	nativeMilterSend(t, c, 'R', []byte("<alice@example.test>\x00"), 'c')
	nativeMilterSend(t, c, 'B', []byte("second body\r\n"), 'c')
	nativeMilterSend(t, c, 'E', nil, 0)
	if _, _, err = readProofFrame(c); err == nil {
		t.Fatal("old queue macro survived new MAIL")
	}
	cancel()
	state, err = a.load()
	if err != nil || state.NativeAdmission.Sequence != 1 {
		t.Fatal("missing fresh queue macro allocated admission", err)
	}
}
func TestNativeMilterDuplicateRCPTCannotRefreshBinding(t *testing.T) {
	a, in := nativeFixture(t)
	if _, err := a.Apply(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	c, _ := nativeEarlyMilter(t, a)
	nativeMilterSend(t, c, 'M', []byte("<sender@example.org>\x00"), 'c')
	nativeMilterSend(t, c, 'R', []byte("<alice@example.test>\x00"), 'c')
	next := nextRequest(t, in, "dddddddd-dddd-4ddd-8ddd-dddddddddddd")
	if _, err := a.Apply(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	nativeMilterSend(t, c, 'R', []byte("<alice@example.test>\x00"), 'c')
	nativeMilterSend(t, c, 'R', []byte("<other@example.org>\x00"), 'c')
	nativeMilterSend(t, c, 'B', []byte("original message\r\n"), 'c')
	nativeMilterQueue(t, c, "QUEUERACE1")
	nativeMilterSend(t, c, 'E', nil, 't')
	state, err := a.load()
	if err != nil || state.NativeAdmission.Sequence != 0 || len(state.NativeAdmission.Admissions) != 0 {
		t.Fatal("duplicate RCPT refreshed identity or partially reserved", err)
	}
}
func TestNativeMilterPreservesNativeRefusals(t *testing.T) {
	for _, response := range []byte{'r', 't'} {
		t.Run(string(response), func(t *testing.T) {
			a, in := nativeFixture(t)
			if _, err := a.Apply(t.Context(), in); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			postfix, client := net.Pipe()
			server, rspamd := net.Pipe()
			defer postfix.Close()
			defer rspamd.Close()
			done := make(chan struct{})
			go func() {
				defer close(done)
				a.proxyNativeMilter(ctx, client, server, func(context.Context) error { return nil })
			}()
			go func() {
				tag, data, err := readProofFrame(rspamd)
				if err != nil || tag != 'O' {
					return
				}
				_ = writeProofFrame(rspamd, 'O', data)
				tag, _, err = readProofFrame(rspamd)
				if err == nil && tag == 'M' {
					_ = writeProofFrame(rspamd, response, nil)
				}
			}()
			offer := binary.BigEndian.AppendUint32(nil, 6)
			offer = binary.BigEndian.AppendUint32(offer, nativeRecipientActions)
			offer = binary.BigEndian.AppendUint32(offer, proofLeadingSpace)
			nativeMilterSend(t, postfix, 'O', offer, 'O')
			nativeMilterSend(t, postfix, 'M', []byte("<sender@example.org>\x00"), response)
			cancel()
			<-done
			state, err := a.load()
			if err != nil || state.NativeAdmission.Sequence != 0 {
				t.Fatal("refusal created admission", err)
			}
		})
	}
}
