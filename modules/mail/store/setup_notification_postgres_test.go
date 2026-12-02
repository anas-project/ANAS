// TEST_CASES: MAILMOD-T-005 MAILMOD-T-039 MAILMOD-T-115
// PostgreSQL-only contract. Host/provider/DNS/SMTP/native/IMAP and HMAC key
// inputs are explicitly controlled fixtures. No external delivery is claimed.
package store

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

func notificationPG42Reads(t *testing.T, f *activationPGFixture, c SetupVerificationInboundClaim) IngressActivationRead {
	r := f.read(t, c)
	r.Notifications = "configured" // controlled source-status prerequisite only
	return r
}

func notificationPG42Prepare(t *testing.T, f *activationPGFixture) {
	c := f.claim(t, "prepare")
	f.prepare = c
	view, err := f.s.RecordSetupVerificationInboundPreparation(f.ctx, f.authority, c, notificationPG42Reads(t, f, c), f.host(t, c))
	if err != nil || view.CanaryID != c.CanaryID || view.SourceChainVerified || view.PublicPathVerified || view.Enabled || !activationPGHas(view.PermittedActions, "source-route") {
		t.Fatal("notification fixture preparation", err)
	}
	f.view = view
}

func setupNotificationPG41(t *testing.T, s Store, ctx context.Context) *activationPGFixture {
	t.Helper()
	resource, projection, authority := activationPGPerson(t, s, ctx)
	f := &activationPGFixture{s: s, ctx: ctx, authority: authority, resource: resource, projection: projection, source: activationPGID(t), generation: activationPGID(t)}
	draft := SetupDraft{Inbound: "vps-direct", Domain: "example.com", SourceURL: "https://source.example.com", IngressSecretRef: "secrets.MAIL_INGRESS_SOURCES", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10, CloudBytes: 1 << 30, DeliveredDays: 7}}
	draft.NotificationURL = verificationTestResult(activationPGNow(t, s, ctx)).Binding.MailOrigin
	draft.NotificationSecretRef = "secrets.MAIL_NOTIFY"
	state, err := s.SaveSetupDraft(ctx, authority.Session, authority.Owner, authority.Group, 0, draft)
	if err != nil {
		t.Fatal("schema41 controlled draft", err)
	}
	reservation := IngressReservation{SourceID: f.source, Generation: f.generation, IdentityFingerprint: strings.Repeat("a", 64), CapacityBytes: 1 << 30}
	if err = s.ReserveIngressSources(ctx, 1<<30, []IngressReservation{reservation}); err != nil {
		t.Fatal("schema41 controlled source", err)
	}
	f.request = SetupVerificationRequest{OperationID: "verify-" + strings.ReplaceAll(activationPGID(t), "-", ""), Revision: state.Revision, SourceID: f.source, MailboxID: resource.ID, Address: resource.DefaultAddress, Effects: []SetupVerificationConsent{{Kind: "inbound-canary", Sender: resource.DefaultAddress, Recipient: resource.DefaultAddress, StimulusMode: InboundAutomaticPublic}}}
	view, created, err := s.StartSetupVerification(ctx, authority, f.request)
	if err != nil || !created {
		t.Fatal("schema41 controlled inbound start", err)
	}
	claim, err := s.ClaimSetupVerification(ctx, authority, f.request.OperationID, view.Version)
	if err != nil {
		t.Fatal("schema41 controlled inbound claim", err)
	}
	f.originalHostClaim = claim
	f.binding = verificationTestResult(activationPGNow(t, s, ctx))
	f.binding.Binding.Limits.Domains = []string{draft.Domain}
	f.binding.Binding.IngressCapacityBytes = draft.Limits.CloudBytes
	f.binding.Binding.Sources = []application.MailVerificationSource{{ID: f.source, Generation: f.generation, Provider: "cloud-relay", Mode: "active", Origin: draft.SourceURL, Domains: []string{draft.Domain}, CapacityBytes: 1 << 30, DeliveredDays: 7, Notifications: true}}
	if _, err = s.RecordSetupVerificationBinding(ctx, authority, claim, f.binding); err != nil {
		t.Fatal("schema41 controlled inbound host binding", err)
	}
	notificationPG42Prepare(t, f)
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
	task := f.claimMessage(t, f.observation(t, dispatch.Raw, "controlled-notification42-original-copy", 1, true))
	task = f.native(t, task, dispatch.Raw)
	if err = s.RecordIngressCanaryDelivery(ctx, task, f.nativeObservation(t, task, "stored")); err != nil {
		t.Fatal("controlled native stored observation", err)
	}
	f.complete(t, task, "stored")
	activate := f.claim(t, "activate")
	viewInbound, err := s.ActivateSetupVerificationInbound(ctx, authority, activate, notificationPG42Reads(t, f, activate), f.public(t, activate), f.publication(t, activate))
	if err != nil || viewInbound.State != "activated" || !viewInbound.SourceChainVerified || !viewInbound.PublicPathVerified {
		t.Fatal("schema41 controlled original activated chain", err)
	}
	return f
}

func notificationPG42Raw(n IngressNotice, endpoint string) []byte {
	if endpoint == "" {
		return []byte(fmt.Sprintf(`{"schema":"anas.mail-notification/v1","source_id":%q,"generation":%q,"notification_id":%q,"message_id":%q,"mailbox_id":%q}`,
			n.SourceID, n.Generation, n.ID, n.MessageID, n.MailboxID))
	}
	return []byte(fmt.Sprintf(`{"schema":"anas.mail-notification/v2","source_id":%q,"generation":%q,"notification_id":%q,"message_id":%q,"mailbox_id":%q,"endpoint":%q}`,
		n.SourceID, n.Generation, n.ID, n.MessageID, n.MailboxID, endpoint))
}

func notificationPG42Signed(t *testing.T, n IngressNotice, endpoint string, now time.Time) IngressNotice {
	t.Helper()
	raw := notificationPG42Raw(n, endpoint)
	ts := strconv.FormatInt(now.Unix(), 10)
	secret := strings.Repeat("c", 64)
	key, _ := hex.DecodeString(secret)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(raw)
	proof, err := sourceproof.AuthenticateNotificationV2(raw, ts, hex.EncodeToString(mac.Sum(nil)), secret, endpoint, now)
	if err != nil {
		t.Fatal("controlled signed producer", err)
	}
	sum := sha256.Sum256(raw)
	n.BodySHA256 = hex.EncodeToString(sum[:])
	n.Receipt = &proof
	return n
}

func TestPostgreSQLSetupNotificationSchema41To42Readiness(t *testing.T) {
	if os.Getenv("MAIL_SETUP_NOTIFICATION_TEST") != "1" {
		t.Skip("requires isolated schema42 PostgreSQL contract; not external notification acceptance")
	}
	db, ctx := testDatabase(t)
	s := Store{DB: db}
	var database string
	var absent bool
	if err := db.QueryRowContext(ctx, "SELECT current_database(),to_regnamespace('mail') IS NULL").Scan(&database, &absent); err != nil || database != "anas_mail_model_1025" || !absent || len(migrations) < 42 || migrations[40] != setupReceiverSchema || migrations[41] != setupNotificationSchema {
		t.Fatal("notification42 requires fresh isolated model DB and exact schema42", err)
	}
	activationPGPrefix(t, s, ctx, 41)
	f := setupNotificationPG41(t, s, ctx)
	dispatch := setupReceiverPGOutbound40(t, f)
	run, err := s.SetupVerification(ctx, f.authority, dispatch.Effect.OperationID)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := s.PrepareSetupReceiver(ctx, f.authority, dispatch.Effect.OperationID, run.Version)
	if err != nil {
		t.Fatal(err)
	}
	before := f.binding
	before.CheckedAt = activationPGNow(t, s, ctx)
	before.Receipt, before.Binding, before.ExpiresAt = receiver.Host.Receipt, receiver.Host.Binding, receiver.Host.BindingExpiresAt
	observation := SetupReceiverObservation{Host: "receiver.example.net", Account: "owned-observer@example.net", Mailbox: "INBOX", Peer: netip.MustParseAddr("1.1.1.1"),
		UIDValidity: 11, UID: 27, StartedAt: activationPGNow(t, s, ctx), CheckedAt: activationPGNow(t, s, ctx),
		TLSVerified: true, ReadOnly: true, FullMessage: true, StableMailbox: true, Raw: append([]byte("Received: by controlled-notification42.example.net\r\n"), receiver.Material.Raw...)}
	after := before
	after.CheckedAt = activationPGNow(t, s, ctx)
	if err = s.RecordSetupReceiver(ctx, f.authority, receiver, observation, before, after); err != nil {
		t.Fatal("schema41 original receiver writer", err)
	}
	var rawObservation []byte
	if err = db.QueryRowContext(ctx, `SELECT p.observation FROM mail.setup_verification_inbound_proof p
 JOIN mail.setup_verification_inbound c ON c.id=p.canary_id
 JOIN mail.setup_verification_run v ON v.id=c.run_id WHERE v.operation_id=$1`, f.request.OperationID).Scan(&rawObservation); err != nil {
		t.Fatal(err)
	}
	var original IngressObservation
	if json.Unmarshal(rawObservation, &original) != nil || !original.valid() {
		t.Fatal("original chosen canary message")
	}
	legacy := IngressNotice{SourceID: original.SourceID, Generation: original.Generation, ID: activationPGID(t), MessageID: original.MessageID, MailboxID: original.MailboxID}
	legacyRaw := notificationPG42Raw(legacy, "")
	sum := sha256.Sum256(legacyRaw)
	legacy.BodySHA256 = hex.EncodeToString(sum[:])
	// Exact historical v1 producer INSERT, before endpoint columns exist. No
	// ready, activation, publication or delivery fact is seeded by this SQL.
	if _, err = db.ExecContext(ctx, `INSERT INTO mail.ingress_notice(source_id,generation,notification_id,message_id,mailbox_id,body_sha256)
 VALUES($1,$2,$3,$4,$5,$6)`, legacy.SourceID, legacy.Generation, legacy.ID, legacy.MessageID, legacy.MailboxID, legacy.BodySHA256); err != nil {
		t.Fatal("actual v1 history", err)
	}
	finish := func(n IngressNotice, state, code string) {
		t.Helper()
		task, e := s.ClaimIngressNotice(ctx, n.SourceID)
		if e != nil || task.ID != n.ID {
			t.Fatal("exact notification lease", e)
		}
		if e = s.FinishIngressNotice(ctx, task, state, code); e != nil {
			t.Fatal("actual hint completion", e)
		}
	}
	finish(legacy, "accepted", "")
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
	var checksums string
	if err = db.QueryRowContext(ctx, "SELECT string_agg(version::text||':'||checksum,',' ORDER BY version) FROM mail.schema_migration WHERE version<=41").Scan(&checksums); err != nil {
		t.Fatal(err)
	}
	migrateThrough(t, s, ctx, 42)
	if !reflect.DeepEqual(tables, activationPGTables(t, s, ctx)) {
		t.Fatal("migration replaced old tables")
	}
	for table, prior := range old {
		columns := activationPGColumns(t, s, ctx, table)
		if len(columns) < len(prior.columns) || !reflect.DeepEqual(columns[:len(prior.columns)], prior.columns) {
			t.Fatal("schema41 column prefix changed", table)
		}
		if table == "ingress_notice" {
			want := []activationPGColumn{{Name: "endpoint", Type: "text"}, {Name: "endpoint_signed_at", Type: "timestamp with time zone"}}
			if !reflect.DeepEqual(columns[len(prior.columns):], want) {
				t.Fatal("schema42 non-null or unrelated columns")
			}
		} else if len(columns) != len(prior.columns) {
			t.Fatal("unrelated old columns changed", table)
		}
		if !reflect.DeepEqual(prior.rows, activationPGRows(t, s, ctx, table, prior.columns, false)) {
			t.Fatal("schema41 original rows changed", table)
		}
	}
	var count, maximum, nonnull int
	var actualChecksums, lastChecksum string
	if err = db.QueryRowContext(ctx, "SELECT count(*),max(version),string_agg(version::text||':'||checksum,',' ORDER BY version) FILTER(WHERE version<=41),max(checksum) FILTER(WHERE version=42) FROM mail.schema_migration").Scan(&count, &maximum, &actualChecksums, &lastChecksum); err != nil || count != 42 || maximum != 42 || actualChecksums != checksums || lastChecksum != migrationChecksum(setupNotificationSchema) {
		t.Fatal("schema42 changed original41 ledger", err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM mail.ingress_notice WHERE endpoint IS NOT NULL OR endpoint_signed_at IS NOT NULL").Scan(&nonnull); err != nil || nonnull != 0 {
		t.Fatal("migration manufactured endpoint evidence", err)
	}
	if err = s.Migrate(ctx); err != nil {
		t.Fatal("continue to the current schema", err)
	}
	read := func(want string, inbound, outbound bool) SetupReadinessEvidence {
		t.Helper()
		e, err := (Store{DB: db}).SetupRuntimeReadiness(ctx)
		if err != nil || e.Current(e.Setup, activationPGNow(t, s, ctx)) != inbound || (e.OutboundProofAt != nil) != outbound || e.NotificationState != want ||
			(e.NotificationProofAt != nil) != (want == "passed") {
			t.Fatalf("notification durable read: want=%s inbound=%t outbound=%t reason=%s/%s error=%v", want, inbound, outbound, e.Reason, e.NotificationReason, err)
		}
		return e
	}
	base := read("unknown", true, true)
	endpoint, err := sourceproof.NotificationEndpoint(base.Setup.Draft.NotificationURL)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func(n IngressNotice) []byte {
		t.Helper()
		var raw []byte
		if e := db.QueryRowContext(ctx, "SELECT to_jsonb(n)::text FROM mail.ingress_notice n WHERE source_id=$1 AND generation=$2 AND notification_id=$3", n.SourceID, n.Generation, n.ID).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		return raw
	}
	oldLegacy := snapshot(legacy)
	retry := notificationPG42Signed(t, legacy, endpoint, time.Now().UTC())
	if err = s.RecordIngressNotice(ctx, retry); err != nil {
		t.Fatal("v1 lost ACK retry", err)
	}
	if !bytes.Equal(oldLegacy, snapshot(legacy)) {
		t.Fatal("v1 retry upgraded endpoint, body or original times")
	}
	read("unknown", true, true)
	for _, mode := range []string{"wrong-source", "wrong-generation", "wrong-message", "wrong-mailbox", "wrong-endpoint"} {
		n := legacy
		n.ID = activationPGID(t)
		target := endpoint
		switch mode {
		case "wrong-source":
			n.SourceID = activationPGID(t)
		case "wrong-generation":
			n.Generation = activationPGID(t)
		case "wrong-message":
			n.MessageID = "unrelated-notification42-message"
		case "wrong-mailbox":
			n.MailboxID = activationPGID(t)
		case "wrong-endpoint":
			target = "https://other.example.net/api/ingress/notify"
		}
		n = notificationPG42Signed(t, n, target, time.Now().UTC())
		if err = s.RecordIngressNotice(ctx, n); err != nil {
			t.Fatal("controlled non-current historical producer", mode, err)
		}
		finish(n, "accepted", "")
		read("unknown", true, true)
	}
	stale := legacy
	stale.ID = activationPGID(t)
	stale = notificationPG42Signed(t, stale, endpoint, time.Now().UTC().Add(-6*time.Second))
	if err = s.RecordIngressNotice(ctx, stale); err == nil {
		t.Fatal("stale private producer was written")
	}
	var staleCount int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM mail.ingress_notice WHERE source_id=$1 AND generation=$2 AND notification_id=$3", stale.SourceID, stale.Generation, stale.ID).Scan(&staleCount); err != nil || staleCount != 0 {
		t.Fatal("stale receipt created history", err)
	}
	current := legacy
	current.ID = activationPGID(t)
	current = notificationPG42Signed(t, current, endpoint, time.Now().UTC())
	if err = s.RecordIngressNotice(ctx, current); err != nil {
		t.Fatal("actual v2 writer", err)
	}
	finish(current, "accepted", "")
	positive := read("passed", true, true)
	if positive.NotificationEndpoint != endpoint {
		t.Fatal("stored endpoint lost")
	}
	originalCurrent := snapshot(current)
	current = notificationPG42Signed(t, current, endpoint, time.Now().UTC())
	if err = s.RecordIngressNotice(ctx, current); err != nil {
		t.Fatal("same v2 replay", err)
	}
	if !bytes.Equal(originalCurrent, snapshot(current)) {
		t.Fatal("same v2 retry rewrote original receipt")
	}
	read("passed", true, true)
	expired := legacy
	expired.ID = activationPGID(t)
	expired = notificationPG42Signed(t, expired, endpoint, time.Now().UTC())
	if err = s.RecordIngressNotice(ctx, expired); err != nil {
		t.Fatal(err)
	}
	finish(expired, "expired", "source-gone")
	read("failed", true, true)
	if !bytes.Equal(oldLegacy, snapshot(legacy)) || !bytes.Equal(originalCurrent, snapshot(current)) {
		t.Fatal("failed new notice rewrote old receipt")
	}
	changed := positive.Setup.Draft
	changed.NotificationURL = "https://other.example.net"
	if _, err = s.SaveSetupDraft(ctx, f.authority.Session, f.authority.Owner, f.authority.Group, positive.Setup.Revision, changed); err != nil {
		t.Fatal("ordinary draft change", err)
	}
	read("unknown", false, false)
	if !bytes.Equal(oldLegacy, snapshot(legacy)) || !bytes.Equal(originalCurrent, snapshot(current)) {
		t.Fatal("draft invalidation rewrote original notification history")
	}
	t.Log("REAL_POSTGRES_SCHEMA42_NOTIFICATION_MIGRATION_AND_READINESS; controlled external inputs; no external notification acceptance claim")
}
