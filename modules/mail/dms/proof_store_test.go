// TEST_CASES: MAILMOD-T-007
package dms

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func proofFixture(t *testing.T) (*nativeProof, intakeRecord, string, []byte, [][]byte, []byte) {
	t.Helper()
	_, metadata, original := intakeFixture(t)
	token, err := newIntakeDeliveryToken()
	if err != nil {
		t.Fatal(err)
	}
	p := &nativeProof{root: filepath.Join(t.TempDir(), "proof"), capacity: 8 << 20}
	record := intakeRecord{Schema: "anas.mail-intake/v1", Metadata: metadata, DeliveryToken: token, State: "queued"}
	target := "mbx_" + strings.Repeat("a", 32) + "@" + ProtocolRealm
	transport, err := p.prepare(record, target, []byte(original))
	if err != nil {
		t.Fatal(err)
	}
	headers, body, err := splitProofMessage(transport)
	if err != nil {
		t.Fatal(err)
	}
	frames := [][]byte{}
	for _, header := range headers {
		name, value, _ := bytes.Cut(header, []byte(":"))
		frame := append(append(bytes.Clone(name), 0), bytes.ReplaceAll(value, []byte("\r\n"), []byte{'\n'})...)
		frames = append(frames, append(frame, 0))
	}
	return p, record, target, transport, frames, body
}

func TestProofStoreCompletionRequiresActualPrivateDelivery(t *testing.T) {
	p, record, target, transport, frames, body := proofFixture(t)
	if bytes.Count(transport, []byte(intakeHeader+":")) != 1 || !bytes.Contains(transport, []byte(intakeHeader+": "+record.DeliveryToken)) || bytes.Contains(transport, []byte("continued-forgery")) {
		t.Fatal("private transport did not replace all untrusted correlation fields")
	}
	if p.filtered(record.DeliveryToken, target, frames, []byte("changed body\r\n"), nil, false) == nil {
		t.Fatal("filter accepted bytes different from the private original")
	}
	if err := p.filtered(record.DeliveryToken, target, frames, body, nil, false); err != nil {
		t.Fatal(err)
	}
	incoming := append([]byte("Received: untrusted local trace\r\n"), transport...)
	var sends atomic.Int32
	send := func(to string, raw []byte) proofNativeResult {
		sends.Add(1)
		if to != target || bytes.Contains(raw, []byte("untrusted local trace")) || !bytes.Contains(raw, []byte("Received: by anas-controlled-intake (")) {
			t.Error("unverified bytes reached native delivery")
		}
		return proofNativeResult{250, "processed", false}
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if code := p.deliver(record.DeliveryToken, target, incoming, send); code != 250 && code != 451 {
				t.Error("unexpected concurrent reply", code)
			}
		})
	}
	wg.Wait()
	restarted := &nativeProof{root: p.root, capacity: p.capacity}
	if code := restarted.deliver(record.DeliveryToken, target, incoming, send); code != 250 || sends.Load() != 1 {
		t.Fatal("restart or concurrency repeated delivery", code, sends.Load())
	}
	if code := restarted.deliver(record.DeliveryToken, target, bytes.Replace(incoming, []byte("Original body"), []byte("Forged body"), 1), send); code != 550 || sends.Load() != 1 {
		t.Fatal("completed proof accepted changed replay", code)
	}
	changed := record
	changed.Metadata.AcceptedAddress = "other@example.test"
	p.mu.Lock()
	_, _, _, err := p.completion(changed, target)
	p.mu.Unlock()
	if err == nil {
		t.Fatal("final proof accepted different historical envelope metadata")
	}
	dir := filepath.Join(p.root, record.DeliveryToken)
	if err := os.Remove(filepath.Join(dir, "completed.json")); err != nil {
		t.Fatal(err)
	}
	if code := restarted.deliver(record.DeliveryToken, target, incoming, send); code != 250 || sends.Load() != 1 {
		t.Fatal("durable native 250 did not recover without redelivery", code)
	}
}

func TestProofStoreUnknownCapacityAndAcknowledgedCleanup(t *testing.T) {
	p, record, target, transport, frames, body := proofFixture(t)
	if err := p.filtered(record.DeliveryToken, target, frames, body, nil, false); err != nil {
		t.Fatal(err)
	}
	incoming := append([]byte("Received: discarded trace\r\n"), transport...)
	calls := 0
	if code := p.deliver(record.DeliveryToken, target, incoming, func(string, []byte) proofNativeResult { calls++; return proofNativeResult{452, "quota", false} }); code != 451 {
		t.Fatal("uncertain native delivery succeeded")
	}
	if code := p.deliver(record.DeliveryToken, target, incoming, func(string, []byte) proofNativeResult { calls++; return proofNativeResult{250, "processed", false} }); code != 451 || calls != 1 {
		t.Fatal("uncertain native delivery was blindly retried")
	}
	p2, r2, target2, transport2, frames2, body2 := proofFixture(t)
	if p2.filtered(r2.DeliveryToken, target2, frames2, body2, nil, false) != nil || p2.deliver(r2.DeliveryToken, target2, append([]byte("Received: discarded trace\r\n"), transport2...), func(string, []byte) proofNativeResult { return proofNativeResult{250, "processed", false} }) != 250 {
		t.Fatal("second completion unavailable")
	}
	if p2.release(r2, target2) == nil {
		t.Fatal("original released before durable source acknowledgement")
	}
	r2.ReleaseRequested = true
	for range 2 {
		if err := p2.release(r2, target2); err != nil {
			t.Fatal("acknowledged cleanup not restartable", err)
		}
	}
	for _, name := range []string{"input.eml", "filtered.eml", "delivery.eml"} {
		if _, err := os.Lstat(filepath.Join(p2.root, r2.DeliveryToken, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("acknowledged redundant copy remains")
		}
	}
	p2.mu.Lock()
	_, _, _, err := p2.completion(r2, target2)
	p2.mu.Unlock()
	if err != nil {
		t.Fatal("cleanup lost the permanent completion", err)
	}
	p3, r3, target3, _, frames3, body3 := proofFixture(t)
	p3.capacity = 1
	if p3.filtered(r3.DeliveryToken, target3, frames3, body3, nil, false) == nil {
		t.Fatal("proof capacity exhaustion was hidden")
	}
	if _, err := os.Stat(filepath.Join(p3.root, r3.DeliveryToken, "ready.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("capacity failure published a ready proof")
	}
}

func TestProofSMTPPreservesFramingAndRejectsUnboundedData(t *testing.T) {
	raw, err := readProofSMTPData(bufio.NewReaderSize(strings.NewReader("Subject: a\r\n\r\n..dot\r\n.\r\nQUIT\r\n"), 16))
	if err != nil || string(raw) != "Subject: a\r\n\r\n.dot\r\n" {
		t.Fatal("SMTP framing changed verified bytes", err)
	}
	for _, input := range []string{"Subject: x\n\nbody\n.\n", strings.Repeat("x", proofMessageMax+1), "Subject: x\r\n\r\n.unescaped\r\n.\r\n"} {
		if _, err := readProofSMTPData(bufio.NewReader(strings.NewReader(input))); err == nil {
			t.Fatal("ambiguous or unbounded SMTP data accepted")
		}
	}
}

func TestProofStoreRetriesOnlyDurableBeforeDataRefusal(t *testing.T) {
	p, record, target, transport, frames, body := proofFixture(t)
	if p.filtered(record.DeliveryToken, target, frames, body, nil, false) != nil {
		t.Fatal("filter preparation failed")
	}
	incoming := append([]byte("Received: discarded trace\r\n"), transport...)
	calls, delivered := 0, 0
	send := func(string, []byte) proofNativeResult {
		calls++
		if calls == 1 {
			return proofNativeResult{452, "quota", true}
		}
		delivered++
		return proofNativeResult{250, "processed", false}
	}
	if p.deliver(record.DeliveryToken, target, incoming, send) != 451 {
		t.Fatal("native quota refusal became success")
	}
	restarted := &nativeProof{root: p.root, capacity: p.capacity}
	if restarted.deliver(record.DeliveryToken, target, incoming, send) != 250 || restarted.deliver(record.DeliveryToken, target, incoming, send) != 250 || calls != 2 || delivered != 1 {
		t.Fatal("safe native retry or completed replay repeated a DATA delivery", calls, delivered)
	}
	var attempt proofAttempt
	if readProofJSON(filepath.Join(p.root, record.DeliveryToken), "native-attempt.json", &attempt) != nil || attempt.Number != 2 || attempt.Phase != "complete" {
		t.Fatal("safe retry result did not survive restart")
	}
}

func TestProofAddressFactsRequireMatchingPrivateCompletionAndResource(t *testing.T) {
	p, record, target, transport, frames, body := proofFixture(t)
	if p.filtered(record.DeliveryToken, target, frames, body, nil, false) != nil || p.deliver(record.DeliveryToken, target, append([]byte("Received: discarded trace\r\n"), transport...), func(string, []byte) proofNativeResult { return proofNativeResult{250, "processed", false} }) != 250 {
		t.Fatal("proof fixture failed")
	}
	p.intakeRoot = filepath.Join(t.TempDir(), "intake")
	dir := filepath.Join(p.intakeRoot, record.Metadata.Key())
	if os.MkdirAll(dir, 0700) != nil || saveIntakeDeliveryIntent(dir, record.Metadata, record.DeliveryToken) != nil {
		t.Fatal("private intake fixture failed")
	}
	record.State, record.DeliveryProof = "stored", deliveryProofSchema
	if saveIntake(dir, record) != nil {
		t.Fatal("private receipt fixture failed")
	}
	stored := proofStored{deliveryProofSchema, record.DeliveryToken, "native-guid", proofDigest([]byte("full native bytes")), 17}
	if p.saveJSON(filepath.Join(p.root, record.DeliveryToken), "stored.json", stored) != nil {
		t.Fatal("sealed GUID fixture failed")
	}
	facts := p.addressFacts(record.Metadata.MailboxID)
	if len(facts) != 1 || facts["native-guid"].Address != record.Metadata.AcceptedAddress || facts["native-guid"].Stored.NativeSHA256 != stored.NativeSHA256 {
		t.Fatal("matching native fact unavailable")
	}
	if len(p.addressFacts("ffffffff-ffff-4fff-8fff-ffffffffffff")) != 0 {
		t.Fatal("same native GUID crossed resource boundary")
	}
	record.Metadata.AcceptedAddress = "forged@example.test"
	if saveIntakeDeliveryIntent(dir, record.Metadata, record.DeliveryToken) != nil || saveIntake(dir, record) != nil {
		t.Fatal("metadata mismatch fixture failed")
	}
	if len(p.addressFacts(record.Metadata.MailboxID)) != 0 {
		t.Fatal("changed source metadata granted an address")
	}
}

func TestProofRetryAfterUnpublishedIntentCapacityFailure(t *testing.T) {
	p, r, target, _, _, _ := proofFixture(t)
	dir := filepath.Join(p.root, r.DeliveryToken)
	for _, name := range []string{"intent.json", "input.eml"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".proof-unpublished"), []byte("unpublished"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.discardUnsubmitted(r, target); err != nil {
		t.Fatal("unused intent capacity failure cannot recover", err)
	}
	if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unused intent remained", err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "started.json"), []byte("uncertain"), 0600); err != nil {
		t.Fatal(err)
	}
	if p.discardUnsubmitted(r, target) == nil {
		t.Fatal("missing intent discarded uncertain native start")
	}
}
