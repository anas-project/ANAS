// TEST_CASES: MAILMOD-T-112
// T112 is reserved for this candidate; no execution/registration is implied.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

func verificationTestBinding() *application.MailVerificationPublicBinding {
	return &application.MailVerificationPublicBinding{DesiredConfigVersion: "cfgv-" + strings.Repeat("a", 64), DeploymentID: "deploy-20261115-example", MailArtifactID: "deploy-20261115-example", MailVersion: "0.1.0", MailRevision: 1, MailOrigin: "https://mail.example.test", WebmailOrigin: "https://webmail.example.test", Limits: application.MailVerificationLimits{Domains: []string{"example.test"}, MaxAdditional: 2, MaxAliases: 10, CapacityBytes: 1 << 30, SendPerMinute: 10}, Sources: []application.MailVerificationSource{}, Outbound: application.MailVerificationOutbound{Default: "direct", Profiles: []application.MailVerificationOutboundProfile{{ID: "direct", Provider: "direct"}}, Domains: map[string]string{}}}
}
func verificationTestResult(now time.Time) application.MailVerificationBindingResult {
	expiry := now.Add(SetupVerificationLifetime)
	return application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "complete", Reason: "bound", CheckedAt: now, ExpiresAt: &expiry, Receipt: "mvr-" + strings.Repeat("b", 64), Binding: verificationTestBinding()}
}
func TestSetupVerificationTypedBindingAndPrivacy(t *testing.T) {
	now := time.Now().UTC()
	good := verificationTestResult(now)
	if !SetupVerificationBindingResultValid(good, now) {
		t.Fatal("valid typed host observation rejected")
	}
	// Explicit empty source/profile arrays observe no configuration; missing or
	// null arrays are not an A v1 observation and never supply canary evidence.
	empty := verificationTestBinding()
	empty.Sources = []application.MailVerificationSource{}
	empty.Outbound.Default = ""
	empty.Outbound.Profiles = []application.MailVerificationOutboundProfile{}
	if !ValidateSetupVerificationBinding(empty) {
		t.Fatal("typed empty direct/unconfigured binding rejected")
	}
	for _, tc := range []struct {
		name   string
		change func(*application.MailVerificationBindingResult)
	}{
		{"unknown-schema", func(r *application.MailVerificationBindingResult) { r.Schema = "browser/v1" }},
		{"browser-ready", func(r *application.MailVerificationBindingResult) { r.State = "ready" }},
		{"raw-error", func(r *application.MailVerificationBindingResult) { r.Reason = "private provider response" }},
		{"old-observation", func(r *application.MailVerificationBindingResult) { r.CheckedAt = now.Add(-2 * time.Minute) }},
		{"future-observation", func(r *application.MailVerificationBindingResult) { r.CheckedAt = now.Add(time.Minute) }},
		{"extended-receipt", func(r *application.MailVerificationBindingResult) { v := now.Add(16 * time.Minute); r.ExpiresAt = &v }},
		{"missing-receipt", func(r *application.MailVerificationBindingResult) { r.Receipt = "" }},
		{"secret-version", func(r *application.MailVerificationBindingResult) { r.Binding.DesiredConfigVersion = "raw-password" }},
		{"credential-url", func(r *application.MailVerificationBindingResult) {
			r.Binding.MailOrigin = "https://user:secret@mail.example.test"
		}},
		{"duplicate-domain", func(r *application.MailVerificationBindingResult) {
			r.Binding.Limits.Domains = append(r.Binding.Limits.Domains, "example.test")
		}},
		{"fake-source", func(r *application.MailVerificationBindingResult) {
			r.Binding.Sources = []application.MailVerificationSource{{ID: "old-total-count-99"}}
		}},
		{"direct-auth", func(r *application.MailVerificationBindingResult) {
			r.Binding.Outbound.Profiles[0].UsesAuthentication = true
		}},
		{"unknown-carries-receipt", func(r *application.MailVerificationBindingResult) {
			r.State = "unknown"
			r.Reason = "runtime_not_observed"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := verificationTestResult(now)
			tc.change(&bad)
			if SetupVerificationBindingResultValid(bad, now) {
				t.Fatal("unsupported binding accepted")
			}
		})
	}
	private := SetupVerificationClaim{RunID: "private-id", Receipt: "private-receipt", Lease: "private-lease", Binding: good.Binding}
	raw, e := json.Marshal(private)
	if e != nil || string(raw) != "{}" || strings.Contains(fmt.Sprintf("%v %#v", private, private), "private-receipt") {
		t.Fatal("private claim escaped")
	}
	effect := SetupVerificationEffectClaim{RunID: "private-run", Lease: "private-effect-lease"}
	raw, _ = json.Marshal(effect)
	if string(raw) != "{}" || strings.Contains(fmt.Sprintf("%v %#v", effect, effect), "private-effect-lease") {
		t.Fatal("effect claim escaped")
	}
	authority := SetupVerificationAuthority{Session: "private-cookie", Owner: "owner", Group: "group"}
	if strings.Contains(fmt.Sprintf("%v %#v", authority, authority), "private-cookie") {
		t.Fatal("authority escaped")
	}
	for _, step := range verificationInitialSteps(SetupDraft{Inbound: "direct"}) {
		if step.State == "passed" && step.Name != "draft" {
			t.Fatal("ledger fabricated a positive producer")
		}
	}
}
func TestSetupVerificationRequestConsentAndTerminalBoundaries(t *testing.T) {
	request := SetupVerificationRequest{OperationID: "verify-" + strings.Repeat("a", 32), Revision: 1, MailboxID: "00000001-0000-4000-8000-000000000001", Address: "one@example.test", Effects: []SetupVerificationConsent{{Kind: "outbound-canary", Sender: "one@example.test", Recipient: "owned@receiver.test"}}}
	if !verificationRequestValid(request) {
		t.Fatal("exact consent rejected")
	}
	for _, tc := range []struct {
		name   string
		change func(*SetupVerificationRequest)
	}{
		{"client-operation-alias", func(r *SetupVerificationRequest) { r.OperationID = "VERIFY-" + strings.Repeat("a", 32) }},
		{"no-revision", func(r *SetupVerificationRequest) { r.Revision = 0 }},
		{"implicit-consent", func(r *SetupVerificationRequest) { r.Effects = nil }},
		{"foreign-sender", func(r *SetupVerificationRequest) { r.Effects[0].Sender = "foreign@example.test" }},
		{"display-address", func(r *SetupVerificationRequest) { r.Effects[0].Recipient = "Name <owned@receiver.test>" }},
		{"duplicate-effect", func(r *SetupVerificationRequest) { r.Effects = append(r.Effects, r.Effects[0]) }},
		{"dns-write", func(r *SetupVerificationRequest) { r.Effects[0].Kind = "write-dns" }},
		{"no-owned-box", func(r *SetupVerificationRequest) { r.MailboxID = ""; r.Address = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := request
			bad.Effects = append([]SetupVerificationConsent(nil), request.Effects...)
			tc.change(&bad)
			if verificationRequestValid(bad) {
				t.Fatal("implicit/broadened consent accepted")
			}
		})
	}
	now := time.Now().UTC()
	d := SetupDraft{Inbound: "direct"}
	v := verificationRun{group: "group", session: "session", revision: 1, draft: d, postgresStarted: now, livePostgres: now, expires: now.Add(time.Minute), now: now}
	if verificationStale(v, SetupState{Revision: 1, Draft: d}, SetupVerificationAuthority{Group: "group"}, "session", SetupVerificationTarget{}) != "" {
		t.Fatal("valid local identity rejected")
	}
	v.livePostgres = now.Add(time.Nanosecond)
	if verificationStale(v, SetupState{Revision: 1, Draft: d}, SetupVerificationAuthority{Group: "group"}, "session", SetupVerificationTarget{}) != "postgres-restarted" {
		t.Fatal("restore did not fence")
	}
	for _, state := range []string{"failed", "unknown", "expired", "invalidated", "cancelled"} {
		if !verificationTerminal(state) {
			t.Fatal("terminal state made resumable")
		}
	}
	if verificationReason("password=synthetic-sensitive") != "observation_unavailable" {
		t.Fatal("raw failure reason escaped")
	}
}

func verificationPGFixture(t *testing.T) (Store, context.Context, SetupVerificationAuthority, SetupVerificationRequest) {
	t.Helper()
	if os.Getenv("MAIL_SETUP_VERIFICATION_TEST") != "1" {
		t.Skip("requires isolated T112 PostgreSQL contract")
	}
	// Reject every other fixture name and an existing schema BEFORE the reused
	// credential fixture can migrate or seed anything. Each PG top-level test
	// requires its own normally provisioned/removed model database and role.
	preflight, guard := testDatabase(t)
	var dbName string
	var absent bool
	if e := preflight.QueryRowContext(guard, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&dbName, &absent); e != nil || dbName != "anas_mail_model_1025" || !absent || len(migrations) < 39 {
		t.Fatal("T112 requires a fresh model database and schema34 candidate")
	}
	if e := preflight.Close(); e != nil {
		t.Fatal("T112 preflight connection did not close")
	}
	s, ctx, g, session := credentialFixture(t)
	group, _ := mailboxID()
	if e := s.PinAdmissionGroup(ctx, "administrator", group); e != nil {
		t.Fatal(e)
	}
	a := SetupVerificationAuthority{Session: session, Owner: g.OwnerAnchor, Group: group}
	draft := SetupDraft{Inbound: "direct", Domain: "example.test", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10}}
	state, e := s.SaveSetupDraft(ctx, session, g.OwnerAnchor, group, 0, draft)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		work, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, e := s.DB.ExecContext(work, `DELETE FROM mail.setup_verification_run WHERE owner_anchor=$1`, g.OwnerAnchor); e != nil {
			t.Error("verification fixture cleanup failed")
		}
		if _, e := s.DB.ExecContext(work, `DELETE FROM mail.setup_draft`); e != nil {
			t.Error("draft fixture cleanup failed")
		}
	})
	random, _ := token("")
	return s, ctx, a, SetupVerificationRequest{OperationID: "verify-" + random, Revision: state.Revision, MailboxID: g.MailboxID, Address: g.DefaultAddress, Effects: []SetupVerificationConsent{}}
}
func verificationPGBind(t *testing.T, s Store, ctx context.Context, a SetupVerificationAuthority, r SetupVerificationRequest) (SetupVerificationView, SetupVerificationClaim, application.MailVerificationBindingResult) {
	t.Helper()
	v, created, e := s.StartSetupVerification(ctx, a, r)
	if e != nil || !created {
		t.Fatal("start", e)
	}
	c, e := s.ClaimSetupVerification(ctx, a, r.OperationID, v.Version)
	if e != nil {
		t.Fatal("claim", e)
	}
	result := verificationTestResult(time.Now().UTC())
	v, e = s.RecordSetupVerificationBinding(ctx, a, c, result)
	if e != nil || v.State != "waiting-producers" || v.CanEnable || v.Enabled {
		t.Fatal("binding", e)
	}
	return v, c, result
}
func TestPostgreSQLSetupVerificationCASBindingAndLateAuthorization(t *testing.T) {
	s, ctx, a, r := verificationPGFixture(t)
	var wg sync.WaitGroup
	type attempt struct {
		v       SetupVerificationView
		created bool
		e       error
	}
	out := make(chan attempt, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); v, c, e := s.StartSetupVerification(ctx, a, r); out <- attempt{v, c, e} }()
	}
	wg.Wait()
	close(out)
	created := 0
	var view SetupVerificationView
	for x := range out {
		if x.e != nil {
			t.Fatal("duplicate start", x.e)
		}
		if x.created {
			created++
		}
		view = x.v
	}
	if created != 1 {
		t.Fatal("operation had multiple creators")
	}
	claims := make(chan struct {
		c SetupVerificationClaim
		e error
	}, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, e := s.ClaimSetupVerification(ctx, a, r.OperationID, view.Version)
			claims <- struct {
				c SetupVerificationClaim
				e error
			}{c, e}
		}()
	}
	wg.Wait()
	close(claims)
	var c SetupVerificationClaim
	wins, denied := 0, 0
	for x := range claims {
		if x.e == nil {
			c = x.c
			wins++
		} else if errors.Is(x.e, ErrSetupVerificationConflict) || errors.Is(x.e, ErrSetupVerificationBusy) {
			denied++
		} else {
			t.Fatal(x.e)
		}
	}
	if wins != 1 || denied != 1 {
		t.Fatal("lease had multiple winners")
	}
	result := verificationTestResult(time.Now().UTC())
	view, e := s.RecordSetupVerificationBinding(ctx, a, c, result)
	if e != nil {
		t.Fatal(e)
	}
	// Reopening the Store retains the exact nanosecond receipt expiry, while PG
	// timestamps naturally have microsecond resolution. Revalidation cannot renew.
	reopened := Store{DB: s.DB}
	next, e := reopened.ClaimSetupVerification(ctx, a, r.OperationID, view.Version)
	if e != nil || next.Action != "revalidate" || next.Receipt != result.Receipt || next.BindingExpiresAt == nil || !next.BindingExpiresAt.Equal(*result.ExpiresAt) {
		t.Fatal("private binding did not survive reopen", e)
	}
	result.CheckedAt = time.Now().UTC()
	view, e = reopened.RecordSetupVerificationBinding(ctx, a, next, result)
	if e != nil {
		t.Fatal("exact unchanged revalidation", e)
	}
	// An earlier same-operation post-response authorization failure wins over a
	// later readonly revalidation; it cannot be revived by that later success.
	if e = reopened.FailSetupVerification(ctx, c, "authorization-changed"); e != nil {
		t.Fatal(e)
	}
	view, e = reopened.SetupVerification(ctx, a, r.OperationID)
	if e != nil || view.State != "unknown" || view.CanEnable || view.Enabled {
		t.Fatal("late authorization failure not terminal", e)
	}
	var receipt sql.NullString
	var steps int
	if e = s.DB.QueryRowContext(ctx, `SELECT binding_receipt,(SELECT count(*) FROM mail.setup_verification_step WHERE run_id=r.id AND name='runtime-binding') FROM mail.setup_verification_run r WHERE operation_id=$1`, r.OperationID).Scan(&receipt, &steps); e != nil || receipt.Valid || steps < 5 {
		t.Fatal("receipt/history invalidation", e)
	}
	if _, e = reopened.ClaimSetupVerification(ctx, a, r.OperationID, view.Version); !errors.Is(e, ErrSetupVerificationTerminal) {
		t.Fatal("terminal run reclaimed", e)
	}
	duplicate, newRun, e := reopened.StartSetupVerification(ctx, a, r)
	if e != nil || newRun || duplicate.State != "unknown" {
		t.Fatal("unknown operation replayed", e)
	}
}
func TestPostgreSQLSetupVerificationEffectUnknownCannotReplay(t *testing.T) {
	s, ctx, a, r := verificationPGFixture(t)
	r.Effects = []SetupVerificationConsent{{Kind: "outbound-canary", Sender: r.Address, Recipient: "owned@receiver.test"}}
	v, _, _ := verificationPGBind(t, s, ctx, a, r)
	intent, e := s.PrepareSetupVerificationEffect(ctx, a, r.OperationID, v.Version, "outbound-canary")
	if e != nil || intent.State != "planned" {
		t.Fatal("intent", e)
	}
	v, e = s.SetupVerification(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	// No call here sends a message. This contract exercises the once-only marker.
	dispatch, e := s.BeginSetupVerificationEffect(ctx, a, r.OperationID, v.Version, "outbound-canary")
	if e != nil {
		t.Fatal("start marker", e)
	}
	v, e = s.SetupVerification(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.BeginSetupVerificationEffect(ctx, a, r.OperationID, v.Version, "outbound-canary"); e == nil {
		t.Fatal("started effect dispatched twice")
	}
	if _, e = s.ClaimSetupVerification(ctx, a, r.OperationID, v.Version); !errors.Is(e, ErrSetupVerificationBusy) {
		t.Fatal("inflight effect raced a revalidation", e)
	}
	if _, e = s.DB.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1`, dispatch.EffectID); e != nil {
		t.Fatal(e)
	}
	v, e = (Store{DB: s.DB}).SetupVerification(ctx, a, r.OperationID)
	if e != nil || v.State != "unknown" {
		t.Fatal("reopened expired effect not unknown", e)
	}
	if _, e = s.ClaimSetupVerification(ctx, a, r.OperationID, v.Version); !errors.Is(e, ErrSetupVerificationTerminal) {
		t.Fatal("unknown effect reclaimed", e)
	}
	var state string
	var receipt sql.NullString
	if e = s.DB.QueryRowContext(ctx, `SELECT e.state,r.binding_receipt FROM mail.setup_verification_effect e JOIN mail.setup_verification_run r ON r.id=e.run_id WHERE e.id=$1`, dispatch.EffectID).Scan(&state, &receipt); e != nil || state != "unknown" || receipt.Valid {
		t.Fatal("unknown not durable", e)
	}
	v, _ = s.SetupVerification(ctx, a, r.OperationID)
	if _, e = s.PrepareSetupVerificationEffect(ctx, a, r.OperationID, v.Version, "outbound-canary"); !errors.Is(e, ErrSetupVerificationTerminal) {
		t.Fatal("unknown effect became planned", e)
	}
	var count int
	if e = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.setup_verification_effect WHERE run_id=$1`, dispatch.RunID).Scan(&count); e != nil || count != 1 {
		t.Fatal("intent identity duplicated", e)
	}
}
func TestPostgreSQLSetupVerificationUpgrade32AndRestoreFence(t *testing.T) {
	if os.Getenv("MAIL_SETUP_VERIFICATION_TEST") != "1" || os.Getenv("MAIL_SETUP_VERIFICATION_UPGRADE") != "1" {
		t.Skip("requires explicit fresh T112 migration fixture")
	}
	db, ctx := testDatabase(t)
	var dbName string
	var absent bool
	if e := db.QueryRowContext(ctx, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&dbName, &absent); e != nil || dbName != "anas_mail_model_1025" || !absent || len(migrations) < 39 {
		t.Fatal("fresh schema34 candidate fixture required")
	}
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.ExecContext(ctx, `CREATE SCHEMA mail; CREATE TABLE mail.schema_migration(version integer PRIMARY KEY,checksum text NOT NULL)`); e != nil {
		tx.Rollback()
		t.Fatal(e)
	}
	for i, raw := range migrations[:32] {
		if _, e = tx.ExecContext(ctx, raw); e != nil {
			tx.Rollback()
			t.Fatal(e)
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO mail.schema_migration VALUES($1,$2)`, i+1, migrationChecksum(raw)); e != nil {
			tx.Rollback()
			t.Fatal(e)
		}
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO mail.runtime_start VALUES(true,pg_postmaster_start_time())`); e != nil {
		tx.Rollback()
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	s := Store{DB: db}
	resource := projectionResource(t, "primary")
	cleanupProjectionOwner(t, db, resource.OwnerAnchor)
	projection, e := s.StageMailbox(ctx, resource, "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ConfirmMailbox(ctx, resource.ID, projection.Revision, projection.Fingerprint); e != nil {
		t.Fatal(e)
	}
	_, session, e := s.AdmitSession(ctx, VerifiedLogin{OwnerAnchor: resource.OwnerAnchor, Issuer: "https://verification.example.test", SID: resource.ID, AuthenticatedAt: time.Now().Add(-time.Minute), Expires: time.Now().Add(time.Hour)})
	if e != nil {
		t.Fatal(e)
	}
	group, _ := mailboxID()
	if e = s.PinAdmissionGroup(ctx, "administrator", group); e != nil {
		t.Fatal(e)
	}
	draft := SetupDraft{Inbound: "direct", Domain: "example.test", Outbound: SetupOutbound{Provider: "direct"}}
	if _, e = s.SaveSetupDraft(ctx, session, resource.OwnerAnchor, group, 0, draft); e != nil {
		t.Fatal(e)
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal("actual32 to current migration", e)
	}
	t.Cleanup(func() {
		work, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, e := db.ExecContext(work, `DELETE FROM mail.setup_verification_run WHERE owner_anchor=$1`, resource.OwnerAnchor); e != nil {
			t.Error("verification upgrade fixture cleanup failed")
		}
		if _, e := db.ExecContext(work, `DELETE FROM mail.setup_draft`); e != nil {
			t.Error("verification upgrade draft cleanup failed")
		}
	})
	var count, maximum int
	if e = db.QueryRowContext(ctx, `SELECT count(*),max(version) FROM mail.schema_migration`).Scan(&count, &maximum); e != nil || count != len(migrations) || maximum != len(migrations) {
		t.Fatal("schema34 missing", e)
	}
	for i, raw := range migrations[:32] {
		var sum string
		if e = db.QueryRowContext(ctx, `SELECT checksum FROM mail.schema_migration WHERE version=$1`, i+1).Scan(&sum); e != nil || sum != migrationChecksum(raw) {
			t.Fatal("historical migration changed", e)
		}
	}
	old, e := s.SetupDraft(ctx, session, resource.OwnerAnchor, group)
	if e != nil || old.Revision != 1 || old.Draft != draft {
		t.Fatal("old draft/session changed by migration", e)
	}
	random, _ := token("")
	a := SetupVerificationAuthority{Session: session, Owner: resource.OwnerAnchor, Group: group}
	r := SetupVerificationRequest{OperationID: "verify-" + random, Revision: 1, MailboxID: resource.ID, Address: resource.DefaultAddress, Effects: []SetupVerificationConsent{{Kind: "outbound-canary", Sender: resource.DefaultAddress, Recipient: "owned@receiver.test"}}}
	v, _, _ := verificationPGBind(t, s, ctx, a, r)
	if _, e = s.PrepareSetupVerificationEffect(ctx, a, r.OperationID, v.Version, "outbound-canary"); e != nil {
		t.Fatal(e)
	}
	v, _ = s.SetupVerification(ctx, a, r.OperationID)
	claim, e := s.BeginSetupVerificationEffect(ctx, a, r.OperationID, v.Version, "outbound-canary")
	if e != nil {
		t.Fatal(e)
	}
	// Real PG executes the new deferred trigger; this controlled metadata change
	// is NOT a real server restart or a full ANAS cold-restore acceptance claim.
	tx, e = db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.runtime_start SET postgres_started_at=postgres_started_at+interval '1 microsecond'`); e != nil {
		tx.Rollback()
		t.Fatal(e)
	}
	var before string
	if e = tx.QueryRowContext(ctx, `SELECT state FROM mail.setup_verification_run WHERE id=$1`, claim.RunID).Scan(&before); e != nil || before != "waiting-producers" {
		tx.Rollback()
		t.Fatal("restore fence not deferred", e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	var state, effect, reason string
	var receipt sql.NullString
	if e = db.QueryRowContext(ctx, `SELECT r.state,r.reason,r.binding_receipt,e.state FROM mail.setup_verification_run r JOIN mail.setup_verification_effect e ON e.run_id=r.id WHERE r.id=$1`, claim.RunID).Scan(&state, &reason, &receipt, &effect); e != nil || state != "invalidated" || reason != "postgres-restarted" || receipt.Valid || effect != "unknown" {
		t.Fatal("restore fence did not preserve unknown effect", e)
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SetupVerification(ctx, a, r.OperationID); !errors.Is(e, ErrSessionDenied) {
		t.Fatal("existing actual Migrate revocation was bypassed", e)
	}
}

// This is an actual PostgreSQL lock-order contract, not a server restart or
// cold-restore test. A controlled stale runtime_start value makes the real
// Migrate method execute its existing session revocation and deferred trigger.
func TestPostgreSQLSetupVerificationFenceSerializesNegativeOutcome(t *testing.T) {
	s, ctx, a, r := verificationPGFixture(t)
	// There are no verification runs yet, so this setup change fences none.
	if _, e := s.DB.ExecContext(ctx, `UPDATE mail.runtime_start SET postgres_started_at=pg_postmaster_start_time()-interval '1 microsecond'`); e != nil {
		t.Fatal("cannot prepare isolated runtime epoch metadata")
	}
	r.Effects = []SetupVerificationConsent{{Kind: "outbound-canary", Sender: r.Address, Recipient: "owned@receiver.test"}}
	v, originalObservation, _ := verificationPGBind(t, s, ctx, a, r)
	if _, e := s.PrepareSetupVerificationEffect(ctx, a, r.OperationID, v.Version, "outbound-canary"); e != nil {
		t.Fatal("cannot prepare isolated effect intent")
	}
	v, e := s.SetupVerification(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal("cannot read prepared effect")
	}
	dispatch, e := s.BeginSetupVerificationEffect(ctx, a, r.OperationID, v.Version, "outbound-canary")
	if e != nil {
		t.Fatal("cannot commit isolated started marker")
	}
	// No source/SMTP/DNS action follows the marker in this database contract.
	var originalVersion int64
	var originalHistory string
	if e = s.DB.QueryRowContext(ctx, `SELECT version FROM mail.setup_verification_run WHERE id=$1`, dispatch.RunID).Scan(&originalVersion); e != nil {
		t.Fatal("cannot observe original version")
	}
	if e = s.DB.QueryRowContext(ctx, `SELECT jsonb_agg(to_jsonb(x) ORDER BY x.name,x.version)::text FROM mail.setup_verification_step x WHERE run_id=$1`, dispatch.RunID).Scan(&originalHistory); e != nil {
		t.Fatal("cannot observe original history")
	}
	negativeDB, _ := testDatabase(t)
	negativeDB.SetMaxOpenConns(1)
	negativeDB.SetMaxIdleConns(1)
	migrationDB, _ := testDatabase(t)
	migrationDB.SetMaxOpenConns(1)
	migrationDB.SetMaxIdleConns(1)
	var negativePID, migrationPID int
	if negativeDB.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&negativePID) != nil || migrationDB.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&migrationPID) != nil || negativePID == migrationPID {
		t.Fatal("independent PostgreSQL writer connections unavailable")
	}
	gate, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal("cannot open run-row gate")
	}
	work, cancel := context.WithCancel(ctx)
	negativeDone, migrationDone := make(chan error, 1), make(chan error, 1)
	negativePending, migrationPending := false, false
	defer func() {
		cancel()
		_ = gate.Rollback()
		// Release/cancel our own three transactions before fixture row cleanup.
		// Do not retry a transaction whose result was not received.
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, pending := range []struct {
			active bool
			done   <-chan error
		}{{negativePending, negativeDone}, {migrationPending, migrationDone}} {
			if pending.active {
				select {
				case <-pending.done:
				case <-cleanup.Done():
					t.Error("isolated writer did not return after cancellation; owner inspection required")
				}
			}
		}
	}()
	var gatePID int
	var lockedID string
	if gate.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&gatePID) != nil || gate.QueryRowContext(ctx, `SELECT id::text FROM mail.setup_verification_run WHERE id=$1 FOR UPDATE`, dispatch.RunID).Scan(&lockedID) != nil || lockedID != dispatch.RunID {
		t.Fatal("cannot lock exact verification run")
	}
	waitBlocked := func(pid int, requireCommit bool) {
		t.Helper()
		wait, stop := context.WithTimeout(work, 10*time.Second)
		defer stop()
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			var blocked bool
			// The first writer must already wait on our gate. The Migrate
			// writer must be in its actual COMMIT/deferred-trigger, not merely
			// blocked earlier on schema/session work.
			e := s.DB.QueryRowContext(wait, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock' AND CASE WHEN $3 THEN lower(btrim(query))='commit' AND ($2=ANY(pg_blocking_pids($1)) OR $4=ANY(pg_blocking_pids($1))) ELSE $2=ANY(pg_blocking_pids($1)) END)`, pid, gatePID, requireCommit, negativePID).Scan(&blocked)
			if e != nil {
				t.Fatal("could not observe required PostgreSQL lock ordering")
			}
			if blocked {
				return
			}
			select {
			case <-wait.Done():
				t.Fatal("required PostgreSQL lock ordering was not reached")
			case <-tick.C:
			}
		}
	}
	negativePending = true
	go func() {
		negativeDone <- (Store{DB: negativeDB}).FailSetupVerification(work, originalObservation, "authorization-changed")
	}()
	waitBlocked(negativePID, false)
	migrationPending = true
	go func() { migrationDone <- (Store{DB: migrationDB}).Migrate(work) }()
	waitBlocked(migrationPID, true)
	// The negative writer queued for the parent row before the fence. Releasing
	// this gate exposes the former step-unique-key -> parent-row inversion.
	if e = gate.Commit(); e != nil {
		t.Fatal("run-row gate result unknown; no retry")
	}
	select {
	case e = <-negativeDone:
		negativePending = false
		if e != nil {
			t.Fatal("negative producer failed during deferred fence")
		}
	case <-work.Done():
		t.Fatal("negative producer did not complete in original fixture deadline")
	}
	select {
	case e = <-migrationDone:
		migrationPending = false
		if e != nil {
			t.Fatal("actual Migrate failed during negative producer")
		}
	case <-work.Done():
		t.Fatal("actual Migrate did not complete in original fixture deadline")
	}
	var state, reason, effectState, effectReason, effectID string
	var version int64
	var privateCleared, originalSessionRevoked, effectStarted bool
	if e = s.DB.QueryRowContext(ctx, `SELECT r.state,r.reason,r.version,r.binding_receipt IS NULL AND r.binding_expires_at IS NULL AND r.binding_expires_key IS NULL AND r.lease_token IS NULL AND r.lease_until IS NULL,e.state,e.reason,e.id::text,e.started_at IS NOT NULL AND e.lease_token IS NULL AND e.finished_at IS NOT NULL,s.revoked_at IS NOT NULL FROM mail.setup_verification_run r JOIN mail.setup_verification_effect e ON e.run_id=r.id JOIN mail.web_session s ON s.id=r.session_id WHERE r.id=$1`, dispatch.RunID).Scan(&state, &reason, &version, &privateCleared, &effectState, &effectReason, &effectID, &effectStarted, &originalSessionRevoked); e != nil || state != "unknown" || reason != "authorization-changed" || version != originalVersion+1 || !privateCleared || effectState != "unknown" || effectReason != "effect-outcome-unknown" || effectID != dispatch.EffectID || !effectStarted || !originalSessionRevoked {
		t.Fatal("negative terminal result or unknown effect was overwritten by fence")
	}
	var preservedHistory string
	if e = s.DB.QueryRowContext(ctx, `SELECT jsonb_agg(to_jsonb(x) ORDER BY x.name,x.version)::text FROM mail.setup_verification_step x WHERE run_id=$1 AND version<=$2`, dispatch.RunID, originalVersion).Scan(&preservedHistory); e != nil || preservedHistory != originalHistory {
		t.Fatal("previous verification history changed")
	}
	var newSteps, terminalSteps, fenceSteps int
	if e = s.DB.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE version>$2),count(*) FILTER(WHERE version=$2+1 AND name='runtime-binding' AND state='unknown' AND reason='authorization-changed'),count(*) FILTER(WHERE reason='postgres-restarted') FROM mail.setup_verification_step WHERE run_id=$1`, dispatch.RunID, originalVersion).Scan(&newSteps, &terminalSteps, &fenceSteps); e != nil || newSteps != 1 || terminalSteps != 1 || fenceSteps != 0 {
		t.Fatal("terminal history was duplicated or overwritten")
	}
	var recordedActualEpoch bool
	if e = s.DB.QueryRowContext(ctx, `SELECT postgres_started_at=pg_postmaster_start_time() FROM mail.runtime_start WHERE singleton`).Scan(&recordedActualEpoch); e != nil || !recordedActualEpoch {
		t.Fatal("actual Migrate did not restore the real PostgreSQL epoch")
	}
}

// A private lease is not authority to substitute another observation action or
// receipt. These mutations model a producer integration mistake, not a browser
// request: every exported claim field remains excluded from JSON and logging.
func TestSetupVerificationClaimScopeCannotChange(t *testing.T) {
	at := time.Date(2026, 11, 15, 8, 0, 0, 123456789, time.UTC)
	until, expiry := at.Add(time.Minute), at.Add(15*time.Minute)
	makePair := func(revalidate bool) (verificationRun, SetupVerificationClaim) {
		v := verificationRun{id: "00000001-0000-4000-8000-000000000001", operation: "verify-" + strings.Repeat("a", 32), version: 3, lease: "00000002-0000-4000-8000-000000000002", state: "observing", leaseUntil: &until}
		c := SetupVerificationClaim{RunID: v.id, OperationID: v.operation, Version: v.version, Lease: v.lease, LeaseUntil: until, Action: "capture"}
		if revalidate {
			v.receipt, v.binding, v.bindingExpires = "mvr-"+strings.Repeat("b", 64), verificationTestBinding(), &expiry
			c.Action, c.Receipt, c.Binding, c.BindingExpiresAt = "revalidate", v.receipt, verificationTestBinding(), &expiry
		}
		return v, c
	}
	for _, revalidate := range []bool{false, true} {
		v, c := makePair(revalidate)
		if !verificationClaimMatches(v, c) {
			t.Fatal("original persisted claim refused")
		}
	}
	for _, tc := range []struct {
		name   string
		change func(*SetupVerificationClaim)
	}{
		{"run", func(c *SetupVerificationClaim) { c.RunID = "00000003-0000-4000-8000-000000000003" }},
		{"operation", func(c *SetupVerificationClaim) { c.OperationID = "verify-" + strings.Repeat("c", 32) }},
		{"version", func(c *SetupVerificationClaim) { c.Version++ }},
		{"lease", func(c *SetupVerificationClaim) { c.Lease = "00000004-0000-4000-8000-000000000004" }},
		{"lease-deadline", func(c *SetupVerificationClaim) { c.LeaseUntil = c.LeaseUntil.Add(time.Nanosecond) }},
		{"unknown-action", func(c *SetupVerificationClaim) { c.Action = "complete" }},
		{"capture-instead", func(c *SetupVerificationClaim) { c.Action = "capture" }},
		{"receipt", func(c *SetupVerificationClaim) { c.Receipt = "mvr-" + strings.Repeat("d", 64) }},
		{"no-binding", func(c *SetupVerificationClaim) { c.Binding = nil }},
		{"changed-binding", func(c *SetupVerificationClaim) { c.Binding.MailRevision++ }},
		{"no-expiry", func(c *SetupVerificationClaim) { c.BindingExpiresAt = nil }},
		{"expiry-precision", func(c *SetupVerificationClaim) {
			changed := c.BindingExpiresAt.Add(time.Nanosecond)
			c.BindingExpiresAt = &changed
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, c := makePair(true)
			tc.change(&c)
			if verificationClaimMatches(v, c) {
				t.Fatal("changed private claim accepted")
			}
		})
	}
	t.Run("capture-cannot-import-receipt", func(t *testing.T) {
		v, c := makePair(false)
		c.Action, c.Receipt = "revalidate", "mvr-"+strings.Repeat("e", 64)
		if verificationClaimMatches(v, c) {
			t.Fatal("capture imported a private receipt")
		}
	})
	t.Run("capture-cannot-import-expiry", func(t *testing.T) {
		v, c := makePair(false)
		c.BindingExpiresAt = &expiry
		if verificationClaimMatches(v, c) {
			t.Fatal("capture imported receipt expiry")
		}
	})
	t.Run("private-formatting", func(t *testing.T) {
		v, c := makePair(true)
		a := SetupVerificationAuthority{Session: "synthetic-private-session", Owner: "synthetic-private-owner", Group: "synthetic-private-group"}
		for _, private := range []any{a, c, v} {
			raw, err := json.Marshal(private)
			if err != nil || string(raw) != "{}" {
				t.Fatal("private state serialized")
			}
			formatted := fmt.Sprintf("%v %#v", private, private)
			if strings.Contains(formatted, "synthetic-private-") || strings.Contains(formatted, c.Receipt) || strings.Contains(formatted, c.Lease) {
				t.Fatal("private state formatted")
			}
		}
	})
}
