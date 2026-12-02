// TEST_CASES: MAILMOD-T-020, MAILMOD-T-021, MAILMOD-T-037
package main

import (
	"encoding/json"
	"fmt"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func directReadinessFixture(t *testing.T) (*loginHandler, *readinessHTTPStore) {
	t.Helper()
	h, data, _, _ := readinessProofFixture(t)
	draft := data.state.Draft
	draft.Inbound = "direct"
	draft.SourceURL = ""
	draft.IngressSecretRef = ""
	data.state.Draft = draft
	id := "10000000-0000-4000-8000-000000000001"
	hash := strings.Repeat("a", 64)
	cfg := &dms.NativeInboundConfig{Schema: "anas.mail-native-admission-runtime/v1", Generation: id, SMTPHost: "mx.example.net", ReceivingMode: "direct", SMTPDServices: []string{"smtp/inet"}, QueueRouteVersion: "protocol-login-target/v1", AdmissionVersion: "rcpt-eom-atomic/v1", MaxAdmissions: 8, Domains: []string{draft.Domain}}
	// Use the existing production descriptor schema from the actual source.
	policy, err := nativeDirectPolicy(cfg)
	if err != nil {
		t.Fatal("controlled native policy", err)
	}
	h.nativeInbound = cfg
	h.sources = &ingressRuntime{entries: map[string]ingressEntry{}, directPolicy: &policy}
	now := time.Now().UTC()
	created := now.Add(-10 * time.Minute)
	pin := sourceproof.NativeRecipientPin{Address: "person@" + draft.Domain, Managed: true, ClaimVersion: id, MailboxID: id, OwnerAnchor: id, ProtocolLogin: "mbx_" + strings.Repeat("b", 32), StorageRef: "store_" + strings.Repeat("c", 32), Revision: id, Fingerprint: hash, Epoch: 1, Generation: id}
	q := sourceproof.DirectQuery{Schema: "anas.native-direct-canary-query/v1", CanaryID: id, Mode: sourceproof.DirectExternalEML, Policy: policy, Pin: pin, CreatedAt: created, ExpiresAt: created.Add(4 * time.Minute)}
	q.Raw = []byte(fmt.Sprintf("From: <%s>\r\nTo: <%s>\r\nDate: %s\r\nMessage-Id: <anas-inbound-%s@verification.invalid>\r\nMime-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 7bit\r\nSubject: controlled direct test\r\n\r\nnonce=%s\r\n", pin.Address, pin.Address, created.Format(time.RFC1123Z), id, strings.Repeat("b", 64)))
	peer := sourceproof.NativeQueuePeer{Process: sourceproof.NativeProcessIdentity{PID: 30, Birth: "300", Executable: "/usr/lib/postfix/sbin/smtpd", SHA256: hash}, Master: sourceproof.NativeProcessIdentity{PID: 20, Birth: "200", Executable: "/usr/lib/postfix/sbin/master", SHA256: hash}, Instance: "pid:[123]:100", Service: "smtp/inet", RuntimeSHA256: hash}
	native := sourceproof.DirectReceipt{Schema: "anas.native-direct-stored-receipt/v1", Query: q, QueueID: "QUEUEFIXTURE1", Sequence: 1, AdmissionNonceSHA256: hash, WireSHA256: hash, Peer: peer, ServerTLS: sourceproof.DirectSMTP{Peer: "8.8.8.8", PeerPort: 32000, TLSVersion: "TLSv1.3", Cipher: "TLS_AES_256_GCM_SHA384", CipherBits: 256, ConnectedAt: created.Add(time.Second), ReceivedAt: created.Add(2 * time.Second)}, GUID: "controlled-direct-guid", Raw: append([]byte("Received: by unit-fixture\r\n"), q.Raw...), CheckedAt: created.Add(3 * time.Second)}
	native.RawSHA256 = sourceproof.DirectDigest(native.Raw)
	public := func(start time.Time) sourceproof.DirectPublic {
		return sourceproof.DirectPublic{Domain: draft.Domain, Host: policy.SMTPHost, MX: []sourceproof.DirectMX{{Host: policy.SMTPHost, Preference: 10, TTL: 300}}, Addresses: []sourceproof.DirectAddress{{Address: "1.1.1.1", TTL: 300, SMTP: "smtp-greeting", TLS: "verified", CheckedAt: start.Add(time.Second)}}, StartedAt: start, CheckedAt: start.Add(time.Second), ExpiresAt: start.Add(4 * time.Minute)}
	}
	d := &store.SetupDirectEvidence{Query: q, Native: native, BeforePublic: public(created.Add(-2 * time.Second)), OriginalPublic: public(created.Add(4 * time.Second)), CurrentPublic: public(now.Add(-2 * time.Second)), CurrentNative: sourceproof.DirectRuntimeObservation{Schema: "anas.native-direct-runtime-observation/v1", Query: native.RuntimeQuery(), CheckedAt: now}}
	e := &data.evidence
	e.Setup = data.state
	e.Binding.Sources = []application.MailVerificationSource{}
	e.Binding.NativeDirect = &application.MailVerificationNativeDirect{Generation: id, SMTPHost: policy.SMTPHost}
	e.SourceID = ""
	e.Generation = ""
	e.GateVersion = 0
	e.Reason = "current-direct-proof"
	e.Direct = d
	e.CheckedAt = now
	e.ExpiresAt = now.Add(50 * time.Second)
	e.InboundProofAt = &native.ServerTLS.ReceivedAt
	e.NativeProofAt = &native.CheckedAt
	e.PublicProofAt = &d.CurrentPublic.CheckedAt
	if !e.Current(data.state, now) {
		t.Fatal("controlled direct readiness tuple invalid")
	}
	return h, data
}
func TestDirectReadinessProjectsInboundWithoutCloudOrInventedOutbound(t *testing.T) {
	h, data := directReadinessFixture(t)
	w := verificationRequest(h, `{"revision":3}`, nil)
	var result setupVerification
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal("direct verification response", w.Code)
	}
	if !result.InboundEnabled || result.OutboundVerified || result.Enabled || result.CanEnable {
		t.Fatal("independent inbound/outbound verdict", result.InboundEnabled, result.OutboundVerified, result.Enabled, result.CanEnable)
	}
	for _, id := range []string{"source_access", "cloud_storage"} {
		if verificationCheck(t, result, id).State != "not-applicable" {
			t.Fatal("invented cloud proof", id)
		}
	}
	for _, id := range []string{"inbound_configuration", "public_smtp", "tls", "routing", "local_delivery", "activation", "dns", "limits"} {
		if verificationCheck(t, result, id).State != "passed" {
			t.Fatal("direct proof not consumed", id, verificationCheck(t, result, id).Reason)
		}
	}
	if data.saves != 0 || data.reads != 1 {
		t.Fatal("read-only projection wrote or repeated producer")
	}
}
func TestDirectReadinessRejectsDeploymentAndLiveDNSDrift(t *testing.T) {
	for _, mode := range []string{"declaration", "runtime-config", "historical-only", "dns-drift", "missing-receipt"} {
		t.Run(mode, func(t *testing.T) {
			h, data := directReadinessFixture(t)
			switch mode {
			case "declaration":
				h.nativeInbound.ReceivingMode = ""
			case "runtime-config":
				h.nativeInbound.MaxAdmissions++
			case "historical-only":
				data.evidence.Direct.CurrentNative.CheckedAt = time.Now().Add(-2 * time.Minute)
			case "dns-drift":
				data.evidence.Direct.CurrentPublic.Addresses[0].Address = "9.9.9.9"
			case "missing-receipt":
				data.evidence.Direct.Native.Raw = nil
			}
			w := verificationRequest(h, `{"revision":3}`, nil)
			var result setupVerification
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal("direct response")
			}
			if result.InboundEnabled || result.Enabled {
				t.Fatal("direct drift retained enabled", mode)
			}
			// A missing deployment is unconfigured; a deployed runtime without
			// current receiving proof is still pending verification.
			want := "pending"
			if mode == "declaration" || mode == "runtime-config" {
				want = "missing"
			}
			if got := verificationCheck(t, result, "inbound_configuration").State; got != want {
				t.Fatal("direct configuration state", mode, got)
			}
		})
	}
}
func TestDirectPrivateCommandRejectsReportImportAndUnsafeFiles(t *testing.T) {
	dir, pathErr := filepath.EvalSymlinks(t.TempDir())
	if pathErr != nil {
		t.Fatal(pathErr)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "input.json")
	input := setupDirectCommandInput{OperationID: "verify-" + strings.Repeat("a", 32), Revision: 3, Session: "controlled-private-session", MailboxID: "10000000-0000-4000-8000-000000000001", Address: "owner@example.net", Mode: sourceproof.DirectExternalEML, MessageFile: filepath.Join(dir, "canary.eml")}
	raw, _ := json.Marshal(input)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := readSetupDirectCommand("prepare", path); e != nil {
		t.Fatal("original private prepare rejected")
	}
	forged := append([]byte(nil), raw[:len(raw)-1]...)
	forged = append(forged, []byte(`,"receipt":{"state":"passed"}}`)...)
	if e := os.WriteFile(path, forged, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := readSetupDirectCommand("prepare", path); e == nil {
		t.Fatal("report import accepted")
	}
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.Chmod(path, 0644); e != nil {
		t.Fatal(e)
	}
	if _, e := readSetupDirectCommand("prepare", path); e == nil {
		t.Fatal("public session file accepted")
	}
	if e := writeDirectEML(input.MessageFile, []byte("controlled")); e != nil {
		t.Fatal(e)
	}
	if e := writeDirectEML(input.MessageFile, []byte("replacement")); e == nil {
		t.Fatal("original message overwritten")
	}
}
