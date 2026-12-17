// TEST_CASES: MAILMOD-T-020, MAILMOD-T-021, MAILMOD-T-037
package dms

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNativeDirectConnectAndTLSRequireOneActualTransaction(t *testing.T) {
	now := time.Now().UTC()
	connect := func(ip string) []byte {
		b := append([]byte("smtp-peer\x004"), 0, 0)
		binary.BigEndian.PutUint16(b[len(b)-2:], 32000)
		return append(append(b, []byte(ip)...), 0)
	}
	peer := parseNativeDirectConnect(connect("8.8.8.8"), now)
	if peer == nil {
		t.Fatal("numeric public peer rejected")
	}
	for _, ip := range []string{"127.0.0.1", "192.168.1.1", "169.254.1.1", "100.64.0.1", "224.0.0.1"} {
		if parseNativeDirectConnect(connect(ip), now) != nil {
			t.Fatal("nonpublic peer", ip)
		}
	}
	state := &nativeMilterMessage{directConnect: peer, directTLSVersion: "TLSv1.3", directCipher: "TLS_AES_256_GCM_SHA384", directCipherBits: "256"}
	if nativeDirectSMTPAtEOM(state, now.Add(time.Second)) == nil {
		t.Fatal("complete EOM TLS rejected")
	}
	state.directTLSVersion = ""
	if nativeDirectSMTPAtEOM(state, now.Add(time.Second)) != nil {
		t.Fatal("old or missing TLS promoted")
	}
	state.directTLSVersion = "TLSv1.3"
	state.directCipherBits = "0256"
	if nativeDirectSMTPAtEOM(state, now.Add(time.Second)) != nil {
		t.Fatal("noncanonical TLS bits accepted")
	}
}
func TestNativeDirectDeploymentDisablesPeerAddressDelegation(t *testing.T) {
	legacy := nativeTestConfig()
	raw, err := json.Marshal(legacy)
	if err != nil || strings.Contains(string(raw), "receiving_mode") {
		t.Fatal("legacy descriptor encoding changed")
	}
	cfg := *legacy
	cfg.ReceivingMode = "direct"
	if cfg.Validate() != nil {
		t.Fatal("normal direct declaration rejected")
	}
	parameters := nativeServiceParameters(&cfg)
	for _, name := range nativeDirectPeerParameters {
		v, ok := parameters["smtp/inet/"+name]
		if !ok || v != "" {
			t.Fatal("direct inherited delegated peer address", name)
		}
	}
	if slices.Contains(nativeAdmissionMacros(legacy)["milter_mail_macros"], "{tls_version}") || !slices.Contains(nativeAdmissionMacros(&cfg)["milter_mail_macros"], "{tls_version}") {
		t.Fatal("legacy/direct macro boundary")
	}
	cfg.SMTPDServices = []string{"submission/inet"}
	if cfg.Validate() == nil {
		t.Fatal("direct without real smtp/inet accepted")
	}
}
func directAdapterFixture(t *testing.T) (*Adapter, sourceproof.DirectQuery, nativeAdmission) {
	t.Helper()
	a, in := fixture(t)
	in.Projection.Mailbox.State = "pending"
	a.NativeInbound = nativeTestConfig()
	a.NativeInbound.ReceivingMode = "direct"
	spool := filepath.Join(t.TempDir(), "spool")
	for _, name := range []string{"active", "deferred", "hold", "incoming", "maildrop"} {
		if e := os.MkdirAll(filepath.Join(spool, name), 0700); e != nil {
			t.Fatal(e)
		}
	}
	if e := a.prepareNativeAdmission([]string{spool}); e != nil {
		t.Fatal(e)
	}
	a.probe = func(context.Context, map[string]entry) error { return nil }
	if _, e := a.Apply(t.Context(), in); e != nil {
		t.Fatal(e)
	}
	pin, e := a.nativeRecipient("alice@example.test")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	id := "10000000-0000-4000-8000-000000000001"
	q := sourceproof.DirectQuery{Schema: "anas.native-direct-canary-query/v1", CanaryID: id, Mode: sourceproof.DirectExternalEML, Policy: sourceproof.DirectPolicy{Generation: a.NativeInbound.Generation, ConfigurationSHA256: nativeConfigDigest(a.NativeInbound), SMTPHost: a.NativeInbound.SMTPHost}, Pin: pin, CreatedAt: now.Add(-5 * time.Second), ExpiresAt: now.Add(time.Minute)}
	q.Raw = []byte(fmt.Sprintf("From: <%s>\r\nTo: <%s>\r\nDate: %s\r\nMessage-Id: <anas-inbound-%s@verification.invalid>\r\nMime-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 7bit\r\nSubject: controlled direct test\r\n\r\nnonce=%s\r\n", pin.Address, pin.Address, q.CreatedAt.Format(time.RFC1123Z), id, strings.Repeat("b", 64)))
	body, e := sourceproof.DirectBody(q.Raw)
	if e != nil {
		t.Fatal(e)
	}
	peer := nativeQueuePeer{Process: nativeProcessIdentity{PID: 32, Birth: "300", Executable: "/usr/lib/postfix/sbin/smtpd", SHA256: strings.Repeat("a", 64)}, Master: nativeProcessIdentity{PID: 20, Birth: "200", Executable: "/usr/lib/postfix/sbin/master", SHA256: strings.Repeat("b", 64)}, Instance: "pid:[123]:100", Service: "smtp/inet", RuntimeSHA256: strings.Repeat("c", 64)}
	input := nativeQueueInput{Peer: peer, Sender: "sender@example.org", FilteredBodySHA256: proofDigest(body), Direct: &sourceproof.DirectSMTP{Peer: "8.8.8.8", PeerPort: 32000, TLSVersion: "TLSv1.3", Cipher: "TLS_AES_256_GCM_SHA384", CipherBits: 256, ConnectedAt: now.Add(-4 * time.Second), ReceivedAt: now.Add(-time.Second)}}
	if e := a.registerDirect(q); e != nil {
		t.Fatal(e)
	}
	record, e := a.reserveNative("QUEUEDIRECT1", strings.Repeat("d", 64), []nativeRecipientPin{pin}, input)
	if e != nil {
		t.Fatal(e)
	}
	return a, q, record
}
func TestNativeDirectOriginalAdmissionRejectsDuplicateAndProjectionDrift(t *testing.T) {
	a, q, record := directAdapterFixture(t)
	state, e := a.load()
	if e != nil {
		t.Fatal(e)
	}
	if _, got, e := a.nativeDirectStateRecord(state, q); e != nil || got.Sequence != record.Sequence {
		t.Fatal("original exact admission rejected", e)
	}
	changed := q
	changed.Pin.Epoch++
	if _, _, e := a.nativeDirectStateRecord(state, changed); e == nil {
		t.Fatal("new mailbox epoch inherited old canary")
	}
	if _, e := a.reserveNative("QUEUEDIRECT2", strings.Repeat("e", 64), []nativeRecipientPin{q.Pin}, record.Queue.Input); e != nil {
		t.Fatal(e)
	}
	state, e = a.load()
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := a.nativeDirectStateRecord(state, q); e == nil {
		t.Fatal("duplicate admitted canary selected a good copy")
	}
	if _, e := directUniqueGUID(`[{"guid":"same"},{"guid":"same"}]`); e == nil {
		t.Fatal("duplicate native GUID rows deduplicated")
	}
	if guid, e := directUniqueGUID(`[{"guid":"unique-guid"}]`); e != nil || guid != "unique-guid" {
		t.Fatal("single original GUID rejected")
	}
}

func TestDirectProofSurvivesQueueReleaseWithoutRetainingOrdinaryMail(t *testing.T) {
	a, q, r := directAdapterFixture(t)
	if err := a.releaseNativeAdmissions(map[string]bool{r.QueueID: true}); err != nil {
		t.Fatal(err)
	}
	input := r.Queue.Input
	input.FilteredBodySHA256 = proofDigest([]byte("ordinary"))
	for i := 0; i < 12; i++ {
		id := fmt.Sprintf("QOTHER%04d", i)
		if _, err := a.reserveNative(id, strings.Repeat("d", 64), r.Recipients, input); err != nil {
			t.Fatal(err)
		}
		if err := a.releaseNativeAdmissions(map[string]bool{id: true}); err != nil {
			t.Fatal(err)
		}
	}
	state, err := a.load()
	if err != nil || len(state.NativeAdmission.Admissions) != 0 {
		t.Fatal("finished queues retained", err)
	}
	if _, got, e := a.nativeDirectStateRecord(state, q); e != nil || got.Sequence != r.Sequence {
		t.Fatal("lost original admission", e)
	}
	if e := a.registerDirect(q); e != nil {
		t.Fatal(e)
	}
	if _, e := a.reserveNative("QDUPLICATE1", strings.Repeat("d", 64), r.Recipients, r.Queue.Input); e != nil {
		t.Fatal(e)
	}
	if e := a.releaseNativeAdmissions(map[string]bool{"QDUPLICATE1": true}); e != nil {
		t.Fatal(e)
	}
	if e := a.registerDirect(q); e != nil {
		t.Fatal(e)
	}
	state, err = a.load()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, e := a.nativeDirectStateRecord(state, q); e == nil {
		t.Fatal("duplicate cleared by queue release")
	}
}

func TestDirectWatchRequiresAppliedLiveRecipient(t *testing.T) {
	a, q, _ := directAdapterFixture(t)
	s, err := a.load()
	if err != nil {
		t.Fatal(err)
	}
	box := s.Boxes[q.Pin.MailboxID]
	for _, v := range []struct {
		applied bool
		state   string
	}{{false, "pending"}, {true, "disabled"}, {true, ""}} {
		b := box
		b.Applied = v.applied
		b.Projection.Mailbox.State = v.state
		s.Boxes[q.Pin.MailboxID] = b
		if _, _, e := a.nativeDirectStateRecord(s, q); e == nil {
			t.Fatal("inactive or unapplied snapshot accepted", v)
		}
	}
	s.Boxes[q.Pin.MailboxID] = box
	a.directPending = directWatch{}
	if _, _, e := a.nativeDirectStateRecord(s, q); e == nil {
		t.Fatal("restart inherited old proof")
	}
}

func TestDirectTLSMacrosRequireOneMAILGroup(t *testing.T) {
	fields := [][]byte{[]byte("{cipher_bits}"), []byte("256"), []byte("{cipher}"), []byte("TLS_AES_256_GCM_SHA384"), []byte("{tls_version}"), []byte("TLSv1.3")}
	got, ok := nativeMailTLS(fields)
	if !ok || got != [3]string{"TLSv1.3", "TLS_AES_256_GCM_SHA384", "256"} {
		t.Fatal("MAIL TLS macros", got)
	}
	if _, ok := nativeMailTLS(append(fields, fields...)); ok {
		t.Fatal("duplicate TLS macro")
	}
	empty, ok := nativeMailTLS(nil)
	if !ok || empty != [3]string{} {
		t.Fatal("plaintext inherited TLS")
	}
}
