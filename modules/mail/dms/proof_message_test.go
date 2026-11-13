// TEST_CASES: MAILMOD-T-007
package dms

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestProofMessageReconstructionAndSieveInput(t *testing.T) {
	frames := [][]byte{
		[]byte("From\x00 sender@example.test\x00"),
		[]byte("X-Duplicate\x00\tfirst\n\tcontinued\x00"),
		[]byte("X-Duplicate\x00 second\x00"),
		[]byte("X-Delete\x00 remove\x00"),
		[]byte("Subject\x00 original\x00"),
	}
	original := []byte("From: sender@example.test\r\nX-Duplicate:\tfirst\r\n\tcontinued\r\nX-Duplicate: second\r\nX-Delete: remove\r\nSubject: original\r\n\r\n.original body\r\n")
	modify := func(index uint32, frame string) []byte {
		return append(binary.BigEndian.AppendUint32(nil, index), []byte(frame)...)
	}
	changes := []proofChange{
		{'m', modify(1, "X-Duplicate\x00changed\x00")},
		{'m', modify(1, "X-Delete\x00\x00")},
		{'m', modify(1, "Subject\x00fileinto\x00")},
		{'h', []byte("X-Added\x00filtered\x00")},
		{'m', modify(1, "X-Missing\x00created\x00")},
		{'b', []byte("Complete replacement ")}, {'b', []byte("body\r\n")},
	}
	filtered, err := reconstructProofMessage(original, frames, []byte(".original body\r\n"), changes, false)
	want := []byte("From: sender@example.test\r\nX-Duplicate: changed\r\nX-Duplicate: second\r\nSubject: fileinto\r\nX-Added: filtered\r\nX-Missing: created\r\n\r\nComplete replacement body\r\n")
	if err != nil || !bytes.Equal(filtered, want) {
		t.Fatal("reconstructed filter changes do not match the native-tested message", err)
	}
	received := []byte("Received: by anas-controlled-intake (private random nonce); Thu, 01 Jan 2026 00:00:00 +0000")
	incoming := append([]byte("Received: caller-supplied trace never reaches Sieve\r\n"), filtered...)
	delivered, err := bindProofDelivery(incoming, filtered, received)
	if err != nil || !bytes.Equal(delivered, append(append(bytes.Clone(received), '\r', '\n'), want...)) {
		t.Fatal("Dovecot must receive only private filtered bytes and the private replacement trace", err)
	}
	for name, forged := range map[string][]byte{
		"body":                bytes.Replace(incoming, []byte("Complete"), []byte("Forged"), 1),
		"sieve-header":        bytes.Replace(incoming, []byte("Subject: fileinto"), []byte("Subject: discard"), 1),
		"original-header":     bytes.Replace(incoming, []byte("From: sender"), []byte("From: attacker"), 1),
		"additional-header":   append([]byte("X-Injection: unverified\r\n"), incoming...),
		"additional-received": append([]byte("Received: unverified extra\r\n"), incoming...),
		"reordered-headers":   bytes.Replace(incoming, []byte("Subject: fileinto\r\nX-Added: filtered"), []byte("X-Added: filtered\r\nSubject: fileinto"), 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := bindProofDelivery(forged, filtered, received); err == nil {
				t.Fatal("changed content was accepted")
			}
		})
	}
	for _, change := range []proofChange{
		{'h', []byte("X-ANAS-Ingress-Key\x00forged\x00")},
		{'i', modify(1, "X-New\x00hidden header index\x00")},
		{'e', []byte("attacker@example.test\x00")},
		{'+', []byte("other@mailboxes.anas.invalid\x00")},
		{'q', []byte("unobserved quarantine\x00")},
		{'b', []byte("unsupported bare newline\n")},
	} {
		if _, err := reconstructProofMessage(original, frames, []byte(".original body\r\n"), []proofChange{change}, false); err == nil {
			t.Fatal("unverified operation was accepted", string(change.tag))
		}
	}
	if _, err := reconstructProofMessage(bytes.Replace(original, []byte("original body"), []byte("archived body"), 1), frames, []byte(".original body\r\n"), nil, false); err == nil {
		t.Fatal("Milter accepted input different from the private original")
	}
	zero, err := reconstructProofMessage(original, frames, []byte(".original body\r\n"), []proofChange{{'m', modify(0, "Subject\x00zero selects first\x00")}}, false)
	if err != nil || !bytes.Contains(zero, []byte("Subject: zero selects first\r\n")) {
		t.Fatal("fixed Postfix zero-index semantics changed", err)
	}
}

func TestProofMessageRejectsAmbiguousFraming(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte("Subject: x\n\nbody\n"), []byte(" folded\r\n\r\nbody\r\n"),
		[]byte("Bad Name: x\r\n\r\nbody\r\n"), []byte("Subject: x\r\n\r\nbody\x00\r\n"),
		bytes.Repeat([]byte{'x'}, proofMessageMax+1),
	} {
		if _, _, err := splitProofMessage(raw); err == nil {
			t.Fatal("ambiguous message accepted")
		}
	}
	for _, frame := range [][]byte{[]byte("X\x00value\nInjected: bad\x00"), []byte("X\x00value\r\n folded\x00"), []byte("X\x00value\x00extra")} {
		if _, err := proofFrameHeader(frame, true); err == nil {
			t.Fatal("ambiguous header frame accepted")
		}
	}
}
