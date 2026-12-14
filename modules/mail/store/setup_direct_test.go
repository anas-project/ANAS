// TEST_CASES: MAILMOD-T-005, MAILMOD-T-020, MAILMOD-T-037
package store

import (
	"encoding/json"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"strings"
	"testing"
	"time"
)

// Controlled private values test consumption; no external/public success is claimed.
func directStoreFixture(t *testing.T) (SetupReadinessEvidence, SetupDirectPublicationClaim, application.MailPublicationBindingResult) {
	t.Helper()
	state, gate, run, b := readinessGateFixture()
	now := run.now
	state.Draft.Inbound = "direct"
	state.Draft.SourceURL = ""
	state.Draft.IngressSecretRef = ""
	b.Sources = []application.MailVerificationSource{}
	id := "10000000-0000-4000-8000-000000000001"
	hash := strings.Repeat("a", 64)
	b.NativeDirect = &application.MailVerificationNativeDirect{Generation: id, SMTPHost: "mx.example.net"}
	pin := sourceproof.NativeRecipientPin{Address: "owner@example.net", Managed: true, ClaimVersion: id, MailboxID: id, OwnerAnchor: id, ProtocolLogin: "mbx_" + strings.Repeat("b", 32), StorageRef: "store_" + strings.Repeat("c", 32), Revision: id, Fingerprint: hash, Epoch: 1, Generation: id}
	created := now.Add(-10 * time.Minute)
	_, raw, _, err := inboundMaterial(id, pin.Address, pin.Address, created)
	if err != nil {
		t.Fatal(err)
	}
	q := sourceproof.DirectQuery{Schema: "anas.native-direct-canary-query/v1", CanaryID: id, Mode: sourceproof.DirectExternalEML, Policy: sourceproof.DirectPolicy{Generation: id, ConfigurationSHA256: hash, SMTPHost: b.NativeDirect.SMTPHost}, Pin: pin, CreatedAt: created, ExpiresAt: created.Add(4 * time.Minute), Raw: raw}
	peer := sourceproof.NativeQueuePeer{Process: sourceproof.NativeProcessIdentity{PID: 30, Birth: "300", Executable: "/usr/lib/postfix/sbin/smtpd", SHA256: hash}, Master: sourceproof.NativeProcessIdentity{PID: 20, Birth: "200", Executable: "/usr/lib/postfix/sbin/master", SHA256: hash}, Instance: "pid:[123]:100", Service: "smtp/inet", RuntimeSHA256: hash}
	native := sourceproof.DirectReceipt{Schema: "anas.native-direct-stored-receipt/v1", Query: q, QueueID: "QUEUEFIXTURE1", Sequence: 1, AdmissionNonceSHA256: hash, WireSHA256: hash, Peer: peer, ServerTLS: sourceproof.DirectSMTP{Peer: "8.8.8.8", PeerPort: 32000, TLSVersion: "TLSv1.3", Cipher: "TLS_AES_256_GCM_SHA384", CipherBits: 256, ConnectedAt: created.Add(time.Second), ReceivedAt: created.Add(2 * time.Second)}, GUID: "direct-fixture-guid", Raw: append([]byte("Received: by controlled-unit\r\n"), raw...), CheckedAt: created.Add(3 * time.Second)}
	native.RawSHA256 = sourceproof.DirectDigest(native.Raw)
	public := func(start time.Time) sourceproof.DirectPublic {
		return sourceproof.DirectPublic{Domain: state.Draft.Domain, Host: q.Policy.SMTPHost, MX: []sourceproof.DirectMX{{Host: q.Policy.SMTPHost, Preference: 10, TTL: 300}}, Addresses: []sourceproof.DirectAddress{{Address: "1.1.1.1", TTL: 300, SMTP: "smtp-greeting", TLS: "verified", CheckedAt: start.Add(time.Second)}}, StartedAt: start, CheckedAt: start.Add(time.Second), ExpiresAt: start.Add(4 * time.Minute)}
	}
	e := SetupReadinessEvidence{Setup: state, Binding: b, CheckedAt: now, ExpiresAt: now.Add(50 * time.Second), ProbeVersion: 1, RunVersion: run.version, Reason: "current-direct-proof", InboundProofAt: &native.ServerTLS.ReceivedAt, NativeProofAt: &native.CheckedAt}
	direct := &SetupDirectEvidence{Query: q, Native: native, BeforePublic: public(created.Add(-2 * time.Second)), OriginalPublic: public(created.Add(4 * time.Second)), CurrentPublic: public(now.Add(-2 * time.Second)), CurrentNative: sourceproof.DirectRuntimeObservation{Schema: "anas.native-direct-runtime-observation/v1", Query: native.RuntimeQuery(), CheckedAt: now}}
	e.Direct = direct
	e.PublicProofAt = &direct.CurrentPublic.CheckedAt
	claim := SetupDirectPublicationClaim{CanaryID: id, RunID: run.id, OperationID: run.operation, Handle: gate.handle, Version: 1, RunVersion: run.version, Binding: b, Policy: q.Policy, Domain: state.Draft.Domain, OriginalPublic: direct.OriginalPublic, NativeQuery: native.RuntimeQuery()}
	until := now.Add(time.Minute)
	result := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", Handle: gate.handle, Binding: b, CheckedAt: now, ExpiresAt: &until}
	if !e.Current(state, now) {
		t.Fatal("controlled direct fixture invalid")
	}
	return e, claim, result
}
func TestSetupDirectReadinessConsumesRealTupleWithoutCloudOrOutboundSubstitution(t *testing.T) {
	for _, mode := range []string{"complete", "manual-only", "missing-native", "configuration", "cloud-source", "changed-draft", "stale-runtime", "known-local-peer", "mapped-known-local-peer", "mime-changed", "source-invented"} {
		t.Run(mode, func(t *testing.T) {
			e, _, _ := directStoreFixture(t)
			state := e.Setup
			switch mode {
			case "manual-only":
				e.Direct = nil
			case "missing-native":
				e.Direct.Native.Raw = nil
			case "configuration":
				e.Binding.NativeDirect.Generation = "20000000-0000-4000-8000-000000000002"
			case "cloud-source":
				e.Binding.Sources = []application.MailVerificationSource{{ID: "10000000-0000-4000-8000-000000000001"}}
			case "changed-draft":
				state.Draft.Limits.MailboxBytes++
			case "stale-runtime":
				e.Direct.CurrentNative.CheckedAt = e.CheckedAt.Add(-61 * time.Second)
			case "known-local-peer":
				e.Direct.Native.ServerTLS.Peer = "1.1.1.1"
			case "mapped-known-local-peer":
				e.Direct.Native.ServerTLS.Peer = "::ffff:1.1.1.1"
			case "mime-changed":
				e.Direct.Native.Raw = append(e.Direct.Native.Raw, 'x')
			case "source-invented":
				e.SourceID = e.Direct.Query.Policy.Generation
			}
			if e.Current(state, e.CheckedAt) != (mode == "complete") {
				t.Fatal("direct readiness gate", mode)
			}
			if e.OutboundProofAt != nil {
				t.Fatal("inbound manufactured final receiver proof")
			}
		})
	}
}
func TestSetupDirectPublicationBindsOriginalHandleAndCurrentNative(t *testing.T) {
	e, c, r := directStoreFixture(t)
	p, n := e.Direct.CurrentPublic, e.Direct.CurrentNative
	if !ValidSetupDirectPublication(c, r, p, n, e.CheckedAt) {
		t.Fatal("current direct continuation rejected")
	}
	for _, mode := range []string{"handle", "old-host", "extended-expiry", "native-master", "route", "native-time"} {
		t.Run(mode, func(t *testing.T) {
			e, c, r := directStoreFixture(t)
			p, n := e.Direct.CurrentPublic, e.Direct.CurrentNative
			switch mode {
			case "handle":
				r.Handle = "mpb-" + strings.Repeat("b", 64)
			case "old-host":
				r.CheckedAt = r.CheckedAt.Add(-time.Minute)
			case "extended-expiry":
				v := r.ExpiresAt.Add(time.Second)
				r.ExpiresAt = &v
			case "native-master":
				n.Query.Peer.Master.Birth = "201"
			case "route":
				p.Addresses[0].Address = "9.9.9.9"
			case "native-time":
				n.CheckedAt = p.CheckedAt.Add(-time.Second)
			}
			if ValidSetupDirectPublication(c, r, p, n, e.CheckedAt) {
				t.Fatal("changed continuation accepted", mode)
			}
		})
	}
}
func TestSetupDirectSchemaAppendsWithoutOldMigrationMutation(t *testing.T) {
	if len(migrations) != 44 || migrations[43] != forwardRuleHandoverSchema || migrations[40] != setupReceiverSchema || migrations[41] != setupNotificationSchema || migrations[42] != setupDirectSchema {
		t.Fatal("direct schema registration")
	}
	if strings.Contains(setupDirectSchema, "ALTER TABLE") || strings.Contains(setupDirectSchema, "INSERT INTO") || !strings.Contains(setupDirectSchema, "current_native jsonb") {
		t.Fatal("migration minted or rewrote historical facts")
	}
	e, _, _ := directStoreFixture(t)
	raw, err := json.Marshal(e)
	if err != nil || string(raw) != "{}" {
		t.Fatal("private proof escaped public serialization")
	}
}
