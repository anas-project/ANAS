// TEST_CASES: MAILMOD-T-005 MAILMOD-T-115 MAILMOD-T-119
// This is PostgreSQL integration, not external delivery acceptance. Host, DNS,
// SMTP, native and IMAP observations are controlled typed fixture inputs. Only
// migration, production Store writes, durable joins and readiness reads are real.
package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

// setupReceiverPG40 seeds the original schema40 through the existing production
// APIs and lower-level E fixture helpers. Historical 39/40 selectors retain their
// own exact guards; this successor neither calls nor changes those selectors.
func setupReceiverPG40(t *testing.T, s Store, ctx context.Context) *activationPGFixture {
	t.Helper()
	resource, projection, authority := activationPGPerson(t, s, ctx)
	f := &activationPGFixture{s: s, ctx: ctx, authority: authority, resource: resource, projection: projection, source: activationPGID(t), generation: activationPGID(t)}
	draft := SetupDraft{Inbound: "vps-direct", Domain: "example.com", SourceURL: "https://source.example.com", IngressSecretRef: "secrets.MAIL_INGRESS_SOURCES", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10, CloudBytes: 1 << 30, DeliveredDays: 7}}
	state, err := s.SaveSetupDraft(ctx, authority.Session, authority.Owner, authority.Group, 0, draft)
	if err != nil {
		t.Fatal("schema40 draft", err)
	}
	reservation := IngressReservation{SourceID: f.source, Generation: f.generation, IdentityFingerprint: strings.Repeat("a", 64), CapacityBytes: 1 << 30}
	if err = s.ReserveIngressSources(ctx, 1<<30, []IngressReservation{reservation}); err != nil {
		t.Fatal("schema40 source", err)
	}
	f.request = SetupVerificationRequest{OperationID: "verify-" + strings.ReplaceAll(activationPGID(t), "-", ""), Revision: state.Revision, SourceID: f.source, MailboxID: resource.ID, Address: resource.DefaultAddress, Effects: []SetupVerificationConsent{{Kind: "inbound-canary", Sender: resource.DefaultAddress, Recipient: resource.DefaultAddress, StimulusMode: InboundAutomaticPublic}}}
	view, created, err := s.StartSetupVerification(ctx, authority, f.request)
	if err != nil || !created {
		t.Fatal("schema40 inbound start", err)
	}
	claim, err := s.ClaimSetupVerification(ctx, authority, f.request.OperationID, view.Version)
	if err != nil {
		t.Fatal("schema40 inbound claim", err)
	}
	f.originalHostClaim = claim
	f.binding = verificationTestResult(activationPGNow(t, s, ctx))
	f.binding.Binding.Limits.Domains = []string{draft.Domain}
	f.binding.Binding.IngressCapacityBytes = draft.Limits.CloudBytes
	f.binding.Binding.Sources = []application.MailVerificationSource{{ID: f.source, Generation: f.generation, Provider: "cloud-relay", Mode: "active", Origin: draft.SourceURL, Domains: []string{draft.Domain}, CapacityBytes: 1 << 30, DeliveredDays: 7}}
	if _, err = s.RecordSetupVerificationBinding(ctx, authority, claim, f.binding); err != nil {
		t.Fatal("schema40 inbound host binding", err)
	}
	f.prepared(t)
	f.sourceRoute(t)
	f.publicRule(t)
	publicClaim := f.claim(t, "public-send")
	dispatch, err := s.BeginSetupVerificationPublicSend(ctx, authority, publicClaim, f.public(t, publicClaim), f.host(t, publicClaim))
	if err != nil {
		t.Fatal("controlled public intent", err)
	}
	result := SetupVerificationPublicSMTPResult{State: "accepted", Reason: "public-mx-accepted", Stage: "ack", SMTPCode: 250, Bytes: int64(len(dispatch.Raw)), StartedAt: activationPGNow(t, s, ctx), FinishedAt: activationPGNow(t, s, ctx)}
	if err = s.RecordSetupVerificationPublicSMTP(ctx, dispatch, result); err != nil {
		t.Fatal("controlled public SMTP observation", err)
	}
	if _, err = s.CompleteSetupVerificationPublicSend(ctx, authority, dispatch, f.public(t, publicClaim), f.host(t, publicClaim)); err != nil {
		t.Fatal("controlled public after observation", err)
	}
	task := f.claimMessage(t, f.observation(t, dispatch.Raw, "controlled-receiver41-original-copy", 1, true))
	task = f.native(t, task, dispatch.Raw)
	if err = s.RecordIngressCanaryDelivery(ctx, task, f.nativeObservation(t, task, "stored")); err != nil {
		t.Fatal("controlled native stored observation", err)
	}
	f.complete(t, task, "stored")
	activate := f.claim(t, "activate")
	viewInbound, err := s.ActivateSetupVerificationInbound(ctx, authority, activate, f.read(t, activate), f.public(t, activate), f.publication(t, activate))
	if err != nil || viewInbound.State != "activated" || !viewInbound.SourceChainVerified || !viewInbound.PublicPathVerified {
		t.Fatal("schema40 original activated chain", err)
	}
	return f
}

func setupReceiverPGOutbound40(t *testing.T, f *activationPGFixture) SetupVerificationCanaryDispatch {
	t.Helper()
	s, ctx, a := f.s, f.ctx, f.authority
	// Establish the original native observer generation before the submission.
	// A source-change gap is never rewritten into a continuous message proof.
	started := activationPGNow(t, s, ctx)
	initial, err := s.ClaimOutboundDelivery(ctx)
	if err != nil {
		t.Fatal("native observer initial claim", err)
	}
	batch := deliveryStoreBatch(initial, deliveryTestSource, started, []OutboundDeliveryEvent{})
	batch.CheckedAt = activationPGNow(t, s, ctx)
	if err = s.CommitOutboundDelivery(ctx, initial, batch); err != nil {
		t.Fatal("native observer original baseline", err)
	}
	request := f.request
	request.OperationID = "verify-" + strings.ReplaceAll(activationPGID(t), "-", "")
	request.Effects = []SetupVerificationConsent{{Kind: "outbound-canary", Sender: f.resource.DefaultAddress, Recipient: "one@example.invalid"}}
	view, created, err := s.StartSetupVerification(ctx, a, request)
	if err != nil || !created {
		t.Fatal("schema40 outbound start", err)
	}
	claim, err := s.ClaimSetupVerification(ctx, a, request.OperationID, view.Version)
	if err != nil {
		t.Fatal("schema40 outbound host claim", err)
	}
	host := f.binding
	host.CheckedAt = activationPGNow(t, s, ctx)
	view, err = s.RecordSetupVerificationBinding(ctx, a, claim, host)
	if err != nil {
		t.Fatal("schema40 outbound host binding", err)
	}
	plan, err := s.PrepareSetupVerificationCanary(ctx, a, request.OperationID, view.Version)
	if err != nil {
		t.Fatal("schema40 original outbound material", err)
	}
	claim, err = s.ClaimSetupVerification(ctx, a, request.OperationID, plan.Version)
	if err != nil {
		t.Fatal("schema40 dispatch host claim", err)
	}
	grant, err := s.MailboxForSession(ctx, a.Session, f.resource.ID)
	if err != nil {
		t.Fatal("schema40 original mailbox grant", err)
	}
	host.CheckedAt = activationPGNow(t, s, ctx)
	dispatch, err := s.BeginSetupVerificationCanary(ctx, a, claim, grant, host)
	if err != nil {
		t.Fatal("schema40 original dispatch", err)
	}
	identity, err := s.IntrospectCredential(ctx, dispatch.SMTPToken, "smtp")
	if err != nil {
		t.Fatal("schema40 original dedicated credential", err)
	}
	submission := strings.ReplaceAll(activationPGID(t), "-", "")
	if err = s.CheckCanarySubmission(ctx, identity, submission, dispatch.Material.Sender, dispatch.Material.Sender, []string{dispatch.Material.Recipient}); err != nil {
		t.Fatal("schema40 original submission reservation", err)
	}
	binding := deliveryPGBinding(identity, submission, deliveryTestSource, deliveryTestOccurrence)
	at := activationPGNow(t, s, ctx)
	binding.NativeBornAt, binding.CheckedAt = &at, at
	deliveryAuthorize(t, s, ctx, identity, binding)
	nativeClaim, err := s.ClaimOutboundDelivery(ctx)
	if err != nil {
		t.Fatal("native original occurrence claim", err)
	}
	nativeAt := activationPGNow(t, s, ctx)
	batch = deliveryStoreBatch(nativeClaim, binding.SourceID, started, []OutboundDeliveryEvent{
		deliveryStoreEvent(1, "native-born", at),
		deliveryStoreEvent(2, "queued", nativeAt),
		deliveryStoreEvent(3, "upstream-accepted", nativeAt),
		deliveryStoreEvent(4, "removed", nativeAt),
	})
	batch.CheckedAt = activationPGNow(t, s, ctx)
	if err = s.CommitOutboundDelivery(ctx, nativeClaim, batch); err != nil {
		t.Fatal("controlled original native lifecycle", err)
	}
	smtp := SetupVerificationCanarySMTPResult{State: "accepted", Reason: "native-smtp-accepted", Stage: "ack", SMTPCode: 250, Bytes: int64(len(dispatch.Material.Raw)), StartedAt: dispatch.StartedAt, FinishedAt: activationPGNow(t, s, ctx)}
	host.CheckedAt = activationPGNow(t, s, ctx)
	canary, err := s.RecordSetupVerificationCanary(ctx, a, dispatch, smtp, host)
	if err != nil || canary.State != "observed" {
		t.Fatal("schema40 original native SMTP receipt", err)
	}
	return dispatch
}

func TestPostgreSQLSetupReceiverSchema40To41Readiness(t *testing.T) {
	if os.Getenv("MAIL_SETUP_RECEIVER_TEST") != "1" {
		t.Skip("requires isolated schema41 PostgreSQL contract; no database execution or acceptance")
	}
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	var database string
	var absent bool
	if err := db.QueryRowContext(ctx, "SELECT current_database(),to_regnamespace('mail') IS NULL").Scan(&database, &absent); err != nil || database != "anas_mail_model_1025" || !absent || len(migrations) < 41 || migrations[40] != setupReceiverSchema {
		t.Fatal("receiver41 requires a fresh isolated model DB and exact schema41", err)
	}
	activationPGPrefix(t, s, ctx, 40)
	f := setupReceiverPG40(t, s, ctx)
	dispatch := setupReceiverPGOutbound40(t, f)
	// Snapshot every old table, column shape and row before invoking the actual
	// migration. The populated history includes original E and outbound runs.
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
	if err := db.QueryRowContext(ctx, "SELECT string_agg(version::text||':'||checksum,',' ORDER BY version) FROM mail.schema_migration WHERE version<=40").Scan(&oldChecksums); err != nil {
		t.Fatal("schema40 migration history", err)
	}
	migrateThrough(t, s, ctx, 41)
	if !reflect.DeepEqual(tables, activationPGTables(t, s, ctx)) {
		t.Fatal("schema41 unexpectedly replaced original tables")
	}
	for table, before := range old {
		columns := activationPGColumns(t, s, ctx, table)
		if len(columns) < len(before.columns) || !reflect.DeepEqual(columns[:len(before.columns)], before.columns) {
			t.Fatal("schema40 column prefix changed", table)
		}
		extra := len(columns) - len(before.columns)
		if table == "setup_verification_canary" {
			want := []activationPGColumn{{Name: "receiver_result", Type: "jsonb"}, {Name: "receiver_recorded_at", Type: "timestamp with time zone"}}
			if !reflect.DeepEqual(columns[len(before.columns):], want) {
				t.Fatal("schema41 receiver columns are not the exact nullable additions")
			}
		} else if extra != 0 {
			t.Fatal("unrelated schema40 table changed", table)
		}
		if !reflect.DeepEqual(before.rows, activationPGRows(t, s, ctx, table, before.columns, false)) {
			t.Fatal("schema40 historical rows changed during migration", table)
		}
	}
	var count, maximum, nonnull int
	var afterChecksums, lastChecksum string
	if err := db.QueryRowContext(ctx, "SELECT count(*),max(version),string_agg(version::text||':'||checksum,',' ORDER BY version) FILTER(WHERE version<=40),max(checksum) FILTER(WHERE version=41) FROM mail.schema_migration").Scan(&count, &maximum, &afterChecksums, &lastChecksum); err != nil || count != 41 || maximum != 41 || afterChecksums != oldChecksums || lastChecksum != migrationChecksum(setupReceiverSchema) {
		t.Fatal("schema41 migration ledger did not preserve all forty original checksums", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM mail.setup_verification_canary WHERE receiver_result IS NOT NULL OR receiver_recorded_at IS NOT NULL").Scan(&nonnull); err != nil || nonnull != 0 {
		t.Fatal("migration manufactured final receiver evidence", err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatal("continue to the current schema", err)
	}
	assertReadiness := func(inbound, outbound bool) SetupReadinessEvidence {
		t.Helper()
		// A new Store value must consume only the committed database history.
		evidence, err := (Store{DB: db}).SetupRuntimeReadiness(ctx)
		if err != nil || evidence.Current(evidence.Setup, activationPGNow(t, s, ctx)) != inbound || (evidence.OutboundProofAt != nil) != outbound {
			t.Fatalf("durable readiness mismatch (want inbound=%t outbound=%t reason=%s): %v", inbound, outbound, evidence.Reason, err)
		}
		return evidence
	}
	assertReadiness(true, false)
	run, err := s.SetupVerification(ctx, f.authority, dispatch.Effect.OperationID)
	if err != nil {
		t.Fatal("original outbound history after migration", err)
	}
	claim, err := s.PrepareSetupReceiver(ctx, f.authority, dispatch.Effect.OperationID, run.Version)
	if err != nil {
		t.Fatal("production receiver preparation from exact original occurrence", err)
	}
	before := f.binding
	before.CheckedAt = activationPGNow(t, s, ctx)
	before.Receipt, before.Binding, before.ExpiresAt = claim.Host.Receipt, claim.Host.Binding, claim.Host.BindingExpiresAt
	observation := SetupReceiverObservation{Host: "receiver.example.net", Account: "owned-observer@example.net", Mailbox: "INBOX", Peer: netip.MustParseAddr("1.1.1.1"), UIDValidity: 11, UID: 27, StartedAt: activationPGNow(t, s, ctx), CheckedAt: activationPGNow(t, s, ctx), TLSVerified: true, ReadOnly: true, FullMessage: true, StableMailbox: true, Raw: append([]byte("Received: by controlled-receiver.example.net\r\n"), claim.Material.Raw...)}
	after := before
	after.CheckedAt = activationPGNow(t, s, ctx)
	if err = s.RecordSetupReceiver(ctx, f.authority, claim, observation, before, after); err != nil {
		t.Fatal("actual production receiver transaction", err)
	}
	readRecord := func() ([]byte, time.Time) {
		t.Helper()
		var raw []byte
		var recorded time.Time
		if err := db.QueryRowContext(ctx, "SELECT receiver_result::text,receiver_recorded_at FROM mail.setup_verification_canary WHERE effect_id=$1", claim.Material.EffectID).Scan(&raw, &recorded); err != nil {
			t.Fatal("durable receiver record", err)
		}
		return raw, recorded
	}
	raw, recorded := readRecord()
	var persisted setupReceiverRecord
	sum := sha256.Sum256(observation.Raw)
	if err = json.Unmarshal(raw, &persisted); err != nil || persisted.UIDValidity != observation.UIDValidity || persisted.UID != observation.UID || !bytes.Equal(persisted.Raw, observation.Raw) || persisted.OriginalSHA256 != claim.Material.SHA256 || persisted.ReceivedSHA256 != hex.EncodeToString(sum[:]) || persisted.NativeSourceID != deliveryTestSource || persisted.NativeOccurrenceID != deliveryTestOccurrence || persisted.Before.Receipt != "" || persisted.After.Receipt != "" || recorded.Before(observation.CheckedAt) {
		t.Fatal("receiver persistence lost original bytes/UID/native association or stored an authorization receipt", err)
	}
	run, err = s.SetupVerification(ctx, f.authority, dispatch.Effect.OperationID)
	if err != nil || run.Version != claim.Host.Version+1 {
		t.Fatal("receiver transaction version", err)
	}
	var steps int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM mail.setup_verification_step WHERE run_id=$1 AND version=$2 AND state='passed' AND ((name='upstream-acceptance' AND reason='upstream-accepted') OR (name='final-delivery' AND reason='independent-receiver-observed'))", claim.Host.RunID, run.Version).Scan(&steps); err != nil || steps != 2 {
		t.Fatal("receiver transaction did not atomically write both original proof steps", err)
	}
	evidence := assertReadiness(true, true)
	if !evidence.OutboundProofAt.Equal(observation.CheckedAt) {
		t.Fatal("readiness replaced the original receiver observation time")
	}
	if err = s.RecordSetupReceiver(ctx, f.authority, claim, observation, before, after); err == nil {
		t.Fatal("already consumed receiver observation was replayed")
	}
	replayedRaw, replayedAt := readRecord()
	if !bytes.Equal(raw, replayedRaw) || !recorded.Equal(replayedAt) {
		t.Fatal("replay replaced original final receiver history")
	}
	if err = s.InvalidateSetupVerification(ctx, f.authority, dispatch.Effect.OperationID, run.Version); err != nil {
		t.Fatal("normal outbound verification invalidation", err)
	}
	assertReadiness(true, false)
	changed := evidence.Setup.Draft
	changed.Limits.MailboxBytes++
	state, err := s.SaveSetupDraft(ctx, f.authority.Session, f.authority.Owner, f.authority.Group, evidence.Setup.Revision, changed)
	if err != nil || state.Revision != evidence.Setup.Revision+1 {
		t.Fatal("normal configuration revision change", err)
	}
	assertReadiness(false, false)
	finalRaw, finalAt := readRecord()
	if !bytes.Equal(raw, finalRaw) || !recorded.Equal(finalAt) {
		t.Fatal("invalidation rewrote historical receiver bytes")
	}
	t.Log("REAL_POSTGRES_SCHEMA41_MIGRATION_PERSISTENCE_READINESS; controlled external observations; no SMTP/IMAP acceptance claim")
}
