// TEST_CASES: MAILMOD-T-005 MAILMOD-T-020 MAILMOD-T-037
// PostgreSQL integration only. Host, DNS, TLS, native peer/GUID/MIME and current
// runtime observations are controlled typed inputs. Real migration, production
// Store transactions, durable replay and invalidation are the only assertions.
// This fixture never attests real public delivery or external certificate checks.
package store

import (
	"bytes"
	"encoding/json"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPostgreSQLSetupDirectSchema42To43Readiness(t *testing.T) {
	if os.Getenv("MAIL_SETUP_DIRECT_TEST") != "1" {
		t.Skip("requires isolated schema43 PostgreSQL contract; no database execution or acceptance")
	}
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	var database string
	var absent bool
	if e := db.QueryRowContext(ctx, "SELECT current_database(),to_regnamespace('mail') IS NULL").Scan(&database, &absent); e != nil || database != "anas_mail_model_1025" || !absent || len(migrations) < 43 || migrations[41] != setupNotificationSchema || migrations[42] != setupDirectSchema {
		t.Fatal("direct43 requires fresh isolated model DB and exact schema43", e)
	}
	activationPGPrefix(t, s, ctx, 42)
	resource, _, authority := activationPGPerson(t, s, ctx)
	draft := SetupDraft{Inbound: "direct", Domain: "example.com", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10}}
	state, e := s.SaveSetupDraft(ctx, authority.Session, authority.Owner, authority.Group, 0, draft)
	if e != nil {
		t.Fatal("schema42 original direct draft", e)
	}
	request := SetupVerificationRequest{OperationID: "verify-" + strings.ReplaceAll(activationPGID(t), "-", ""), Revision: state.Revision, MailboxID: resource.ID, Address: resource.DefaultAddress, Effects: []SetupVerificationConsent{{Kind: "outbound-canary", Sender: resource.DefaultAddress, Recipient: "one@example.invalid"}}}
	run, created, e := s.StartSetupVerification(ctx, authority, request)
	if e != nil || !created {
		t.Fatal("schema42 original outbound consent history (no send)", e)
	}
	hostClaim, e := s.ClaimSetupVerification(ctx, authority, request.OperationID, run.Version)
	if e != nil {
		t.Fatal("schema42 original host claim", e)
	}
	binding := verificationTestResult(activationPGNow(t, s, ctx))
	policy := sourceproof.DirectPolicy{Generation: activationPGID(t), ConfigurationSHA256: strings.Repeat("a", 64), SMTPHost: "mx.example.com"}
	binding.Binding.Limits = application.MailVerificationLimits{Domains: []string{draft.Domain}, MaxAdditional: draft.Limits.AdditionalMailboxes, MaxAliases: draft.Limits.Aliases, CapacityBytes: draft.Limits.MailboxBytes, SendPerMinute: draft.Limits.MessagesPerMinute}
	binding.Binding.IngressCapacityBytes = 0
	binding.Binding.Sources = []application.MailVerificationSource{}
	binding.Binding.Outbound = application.MailVerificationOutbound{Default: "direct", Domains: map[string]string{}, Profiles: []application.MailVerificationOutboundProfile{{ID: "direct", Provider: "direct"}}}
	run, e = s.RecordSetupVerificationBinding(ctx, authority, hostClaim, binding)
	if e != nil {
		t.Fatal("schema42 original protected-binding fixture write", e)
	}
	// Snapshot every original table/column/row after real API history creation.
	type oldTable struct {
		columns []activationPGColumn
		rows    []string
	}
	tables := activationPGTables(t, s, ctx)
	old := map[string]oldTable{}
	for _, table := range tables {
		columns := activationPGColumns(t, s, ctx, table)
		if table != "schema_migration" {
			old[table] = oldTable{columns, activationPGRows(t, s, ctx, table, columns, false)}
		}
	}
	var oldChecksums string
	if e = db.QueryRowContext(ctx, "SELECT string_agg(version::text||':'||checksum,',' ORDER BY version) FROM mail.schema_migration WHERE version<=42").Scan(&oldChecksums); e != nil {
		t.Fatal(e)
	}
	migrateThrough(t, s, ctx, 43) // actual 42 to 43 migration
	afterTables := activationPGTables(t, s, ctx)
	originalTables := []string{}
	newTables := 0
	for _, table := range afterTables {
		if table == "setup_verification_direct" {
			newTables++
		} else {
			originalTables = append(originalTables, table)
		}
	}
	if newTables != 1 || !reflect.DeepEqual(tables, originalTables) {
		t.Fatal("schema43 did not add exactly the direct child")
	}
	for table, before := range old {
		columns := activationPGColumns(t, s, ctx, table)
		if !reflect.DeepEqual(columns, before.columns) || !reflect.DeepEqual(before.rows, activationPGRows(t, s, ctx, table, before.columns, false)) {
			t.Fatal("schema42 historical table changed", table)
		}
	}
	var count, maximum, empty int
	var afterChecksums, lastChecksum string
	if e = db.QueryRowContext(ctx, "SELECT count(*),max(version),string_agg(version::text||':'||checksum,',' ORDER BY version) FILTER(WHERE version<=42),max(checksum) FILTER(WHERE version=43) FROM mail.schema_migration").Scan(&count, &maximum, &afterChecksums, &lastChecksum); e != nil || count != 43 || maximum != 43 || afterChecksums != oldChecksums || lastChecksum != migrationChecksum(setupDirectSchema) {
		t.Fatal("schema43 ledger failed to preserve exact42 prefix", e)
	}
	if e = db.QueryRowContext(ctx, "SELECT count(*) FROM mail.setup_verification_direct").Scan(&empty); e != nil || empty != 0 {
		t.Fatal("migration manufactured direct receipt", e)
	}
	assertReadiness := func(want bool) SetupReadinessEvidence {
		t.Helper()
		out, e := (Store{DB: db}).SetupRuntimeReadiness(ctx)
		if e != nil || out.Current(out.Setup, activationPGNow(t, s, ctx)) != want || out.OutboundProofAt != nil {
			t.Fatalf("direct DB readiness want=%t reason=%s err=%v", want, out.Reason, e)
		}
		return out
	}
	assertReadiness(false)
	// Create the new direct intent only after migration. The preserved42 history
	// uses the old optional-free binding and original outbound consent (no send).
	request.OperationID = "verify-" + strings.ReplaceAll(activationPGID(t), "-", "")
	request.Effects = []SetupVerificationConsent{{Kind: "inbound-canary", Sender: resource.DefaultAddress, Recipient: resource.DefaultAddress, StimulusMode: InboundDirectExternalEML}}
	run, created, e = s.StartSetupVerification(ctx, authority, request)
	if e != nil || !created {
		t.Fatal("schema43 direct intent", e)
	}
	hostClaim, e = s.ClaimSetupVerification(ctx, authority, request.OperationID, run.Version)
	if e != nil {
		t.Fatal(e)
	}
	binding.CheckedAt = activationPGNow(t, s, ctx)
	binding.Binding.NativeDirect = &application.MailVerificationNativeDirect{Generation: policy.Generation, SMTPHost: policy.SMTPHost}
	binding.Binding.DesiredConfigVersion = "cfgv-" + strings.Repeat("d", 64)
	run, e = s.RecordSetupVerificationBinding(ctx, authority, hostClaim, binding)
	if e != nil {
		t.Fatal("schema43 actual declaration fixture binding", e)
	}
	public := func() sourceproof.DirectPublic {
		at := activationPGNow(t, s, ctx)
		return sourceproof.DirectPublic{Domain: draft.Domain, Host: policy.SMTPHost, MX: []sourceproof.DirectMX{{Host: policy.SMTPHost, Preference: 10, TTL: 300}}, Addresses: []sourceproof.DirectAddress{{Address: "1.1.1.1", TTL: 300, SMTP: "smtp-greeting", TLS: "verified", CheckedAt: at}}, StartedAt: at, CheckedAt: at, ExpiresAt: at.Add(4*time.Minute + 449*time.Nanosecond)}
	}
	prepared, e := s.PrepareSetupDirect(ctx, authority, request.OperationID, run.Version, policy, public())
	if e != nil {
		t.Fatal("production direct prepare", e)
	}
	if !prepared.Query.ExpiresAt.Equal(prepared.Query.ExpiresAt.Truncate(time.Microsecond)) {
		t.Fatal("sub-microsecond deadline not normalized")
	}
	assertReadiness(false)
	claim, e := s.ClaimSetupDirectObservation(ctx, authority, request.OperationID, prepared.Host.Version)
	if e != nil {
		t.Fatal("production direct observation claim", e)
	}
	before := binding
	before.CheckedAt = activationPGNow(t, s, ctx)
	before.Receipt, before.Binding, before.ExpiresAt = claim.Host.Receipt, claim.Host.Binding, claim.Host.BindingExpiresAt
	received := activationPGNow(t, s, ctx)
	hash := strings.Repeat("b", 64)
	peer := sourceproof.NativeQueuePeer{Process: sourceproof.NativeProcessIdentity{PID: 30, Birth: "300", Executable: "/usr/lib/postfix/sbin/smtpd", SHA256: hash}, Master: sourceproof.NativeProcessIdentity{PID: 20, Birth: "200", Executable: "/usr/lib/postfix/sbin/master", SHA256: hash}, Instance: "pid:[123]:100", Service: "smtp/inet", RuntimeSHA256: hash}
	native := sourceproof.DirectReceipt{Schema: "anas.native-direct-stored-receipt/v1", Query: claim.Query, QueueID: "DIRECTPG43QUEUE", Sequence: 1, AdmissionNonceSHA256: hash, WireSHA256: hash, Peer: peer, ServerTLS: sourceproof.DirectSMTP{Peer: "8.8.8.8", PeerPort: 32000, TLSVersion: "TLSv1.3", Cipher: "TLS_AES_256_GCM_SHA384", CipherBits: 256, ConnectedAt: received, ReceivedAt: received}, GUID: "controlled-pg43-guid", Raw: append([]byte("Received: by controlled-pg43-fixture\r\n"), claim.Query.Raw...), CheckedAt: activationPGNow(t, s, ctx)}
	native.RawSHA256 = sourceproof.DirectDigest(native.Raw)
	afterPublic := public()
	current := sourceproof.DirectRuntimeObservation{Schema: "anas.native-direct-runtime-observation/v1", Query: native.RuntimeQuery(), CheckedAt: activationPGNow(t, s, ctx)}
	after := before
	after.CheckedAt = activationPGNow(t, s, ctx)
	boundAt := activationPGNow(t, s, ctx)
	boundUntil := boundAt.Add(time.Minute)
	bound := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", Handle: "mpb-" + strings.Repeat("c", 64), Binding: claim.Host.Binding, Verification: &after, CheckedAt: boundAt, ExpiresAt: &boundUntil}
	if e = s.RecordSetupDirect(ctx, authority, claim, native, afterPublic, current, before, bound); e != nil {
		t.Fatal("production direct Record transaction", e)
	}
	readProof := func() []byte {
		t.Helper()
		var raw []byte
		if e := db.QueryRowContext(ctx, "SELECT proof::text FROM mail.setup_verification_direct WHERE id=$1", claim.Query.CanaryID).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		return raw
	}
	raw := readProof()
	var persisted setupDirectRecord
	if json.Unmarshal(raw, &persisted) != nil || persisted.Native.Query.Pin != claim.Query.Pin || persisted.Native.GUID != native.GUID || !bytes.Equal(persisted.Native.Raw, native.Raw) || persisted.Native.RawSHA256 != native.RawSHA256 || persisted.Before.Receipt != "" || persisted.After.Receipt != "" {
		t.Fatal("direct durable proof lost original full bytes/pin/GUID or stored live receipt")
	}
	out := assertReadiness(true)
	if out.Direct == nil || out.SourceID != "" || out.Generation != "" || out.GateVersion != 0 || out.Direct.Query.Pin != claim.Query.Pin || !out.NativeProofAt.Equal(native.CheckedAt) || !out.InboundProofAt.Equal(received) {
		t.Fatal("direct current consumption lost original tuple or invented cloud scope")
	}
	run, e = s.SetupVerification(ctx, authority, request.OperationID)
	if e != nil || run.Version != claim.Host.Version+1 {
		t.Fatal("direct atomic original version", e)
	}
	var steps int
	if e = db.QueryRowContext(ctx, "SELECT count(*) FROM mail.setup_verification_step WHERE run_id=$1 AND version=$2 AND state='passed' AND name IN('inbound-route','local-storage','dns')", claim.Host.RunID, run.Version).Scan(&steps); e != nil || steps != 3 {
		t.Fatal("direct proof steps not atomic", e)
	}
	if e = s.RecordSetupDirect(ctx, authority, claim, native, afterPublic, current, before, bound); e == nil || !bytes.Equal(raw, readProof()) {
		t.Fatal("direct original claim replay changed durable proof", e)
	}
	publication, e := s.SetupDirectPublicationClaim(ctx)
	if e != nil || publication == nil {
		t.Fatal("direct original publication claim", e)
	}
	latestPublic := public()
	latestNative := sourceproof.DirectRuntimeObservation{Schema: "anas.native-direct-runtime-observation/v1", Query: publication.NativeQuery, CheckedAt: activationPGNow(t, s, ctx)}
	observedAt := activationPGNow(t, s, ctx)
	observedUntil := observedAt.Add(time.Minute)
	observed := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", Handle: publication.Handle, Binding: publication.Binding, CheckedAt: observedAt, ExpiresAt: &observedUntil}
	if e = s.RecordSetupDirectPublication(ctx, *publication, observed, latestPublic, latestNative); e != nil {
		t.Fatal("actual current direct publication persistence", e)
	}
	assertReadiness(true)
	if !bytes.Equal(raw, readProof()) {
		t.Fatal("current observation retimestamped original receipt")
	}
	if e = s.RecordSetupDirectPublication(ctx, *publication, observed, latestPublic, latestNative); e == nil {
		t.Fatal("old publication version replay accepted")
	}
	publication, e = s.SetupDirectPublicationClaim(ctx)
	if e != nil || publication == nil {
		t.Fatal(e)
	}
	if e = s.FailSetupDirectPublication(ctx, *publication); e != nil {
		t.Fatal("original negative publication completion", e)
	}
	assertReadiness(false)
	if e = s.RecordSetupDirectPublication(ctx, *publication, observed, latestPublic, latestNative); e == nil || !bytes.Equal(raw, readProof()) {
		t.Fatal("terminal publication revived or rewrote original proof", e)
	}
	draft.Limits.MailboxBytes++
	state, e = s.SaveSetupDraft(ctx, authority.Session, authority.Owner, authority.Group, state.Revision, draft)
	if e != nil {
		t.Fatal("normal draft revision change", e)
	}
	assertReadiness(false)
	if !bytes.Equal(raw, readProof()) {
		t.Fatal("normal configuration change rewrote historical direct receipt")
	}
}
