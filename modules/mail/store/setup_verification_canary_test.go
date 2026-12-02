// TEST_CASES: MAILMOD-T-115
// Reserved isolated D contracts. Real PG requires the actual registered35+36.
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/anas-project/ANAS/internal/application"
	"os"
	"strings"
	"testing"
	"time"
)

func canaryTestDispatch(t *testing.T) SetupVerificationCanaryDispatch {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond)
	material, e := newVerificationCanaryMaterial("10000000-0000-4000-8000-000000000001", "sender@example.test", "recipient@example.test", now.Add(-time.Second))
	if e != nil {
		t.Fatal("create fixture material")
	}
	binding := verificationTestResult(now)
	host := SetupVerificationClaim{RunID: "20000000-0000-4000-8000-000000000002", OperationID: "verify-" + strings.Repeat("a", 32), Version: 4, Lease: "30000000-0000-4000-8000-000000000003", LeaseUntil: now.Add(time.Minute), Action: "revalidate", Receipt: binding.Receipt, Binding: binding.Binding, BindingExpiresAt: binding.ExpiresAt}
	return SetupVerificationCanaryDispatch{Effect: SetupVerificationEffectClaim{RunID: host.RunID, EffectID: material.EffectID, OperationID: host.OperationID, Kind: "outbound-canary", Version: 5, Lease: "40000000-0000-4000-8000-000000000004", LeaseUntil: now.Add(time.Minute)}, Host: host, Grant: MailboxGrant{SessionID: "50000000-0000-4000-8000-000000000005", MailboxID: "60000000-0000-4000-8000-000000000006", OwnerAnchor: "70000000-0000-4000-8000-000000000007", Issuer: "https://identity.example.test", AuthorizationEpoch: 2}, Target: SetupVerificationTarget{MailboxID: "60000000-0000-4000-8000-000000000006", Address: material.Sender, AuthorizationEpoch: 2}, CredentialID: "80000000-0000-4000-8000-000000000008", SMTPUsername: "sub_" + strings.Repeat("a", 32), SMTPToken: "smt_" + strings.Repeat("b", 64), CredentialExpires: now.Add(90 * time.Second), StartedAt: now, Material: material}
}
func TestSetupVerificationCanaryMaterialAndPrivateDispatch(t *testing.T) {
	good := canaryTestDispatch(t)
	if !ValidSetupVerificationCanaryDispatch(good, good.StartedAt) || !bytes.Contains(good.Material.Raw, []byte("\r\n\r\n")) {
		t.Fatal("valid private material rejected")
	}
	for _, mutate := range []struct {
		name string
		f    func(*SetupVerificationCanaryDispatch)
	}{
		{"raw-rewrite", func(v *SetupVerificationCanaryDispatch) { v.Material.Raw = []byte("rewritten") }},
		{"header-injection", func(v *SetupVerificationCanaryDispatch) {
			v.Material.Sender = "sender@example.test\r\nBcc: other@example.test"
		}},
		{"recipient-rewrite", func(v *SetupVerificationCanaryDispatch) { v.Material.Recipient = "other@example.test" }},
		{"nonce-rewrite", func(v *SetupVerificationCanaryDispatch) { v.Material.Nonce = strings.Repeat("c", 64) }},
		{"hash-rewrite", func(v *SetupVerificationCanaryDispatch) { v.Material.SHA256 = strings.Repeat("c", 64) }},
		{"wrong-effect", func(v *SetupVerificationCanaryDispatch) { v.Effect.EffectID = v.Host.RunID }},
		{"wrong-operation", func(v *SetupVerificationCanaryDispatch) { v.Effect.OperationID = "verify-" + strings.Repeat("c", 32) }},
		{"wrong-version", func(v *SetupVerificationCanaryDispatch) { v.Effect.Version++ }},
		{"wrong-mailbox", func(v *SetupVerificationCanaryDispatch) { v.Grant.MailboxID = v.Host.RunID }},
		{"wrong-epoch", func(v *SetupVerificationCanaryDispatch) { v.Grant.AuthorizationEpoch++ }},
		{"expired", func(v *SetupVerificationCanaryDispatch) { v.Effect.LeaseUntil = v.StartedAt }},
		{"extended-lease", func(v *SetupVerificationCanaryDispatch) { v.Effect.LeaseUntil = v.StartedAt.Add(61 * time.Second) }},
		{"credential-short", func(v *SetupVerificationCanaryDispatch) { v.CredentialExpires = v.StartedAt.Add(time.Second) }},
		{"receipt-expired", func(v *SetupVerificationCanaryDispatch) {
			x := v.StartedAt.Add(time.Second)
			v.Host.BindingExpiresAt = &x
		}},
		{"browser-credential", func(v *SetupVerificationCanaryDispatch) { v.SMTPUsername = v.CredentialID }},
		{"wrong-token-kind", func(v *SetupVerificationCanaryDispatch) { v.SMTPToken = "acc_" + strings.Repeat("b", 64) }},
	} {
		t.Run(mutate.name, func(t *testing.T) {
			v := good
			mutate.f(&v)
			if ValidSetupVerificationCanaryDispatch(v, good.StartedAt) {
				t.Fatal("invalid private dispatch accepted")
			}
		})
	}
	for _, v := range []any{good, good.Material, SetupVerificationCanaryCredential{CredentialID: good.CredentialID}} {
		raw, e := json.Marshal(v)
		if e != nil || string(raw) != "{}" {
			t.Fatal("private material serialized")
		}
		printed := fmt.Sprintf("%#v %v", v, v)
		for _, secret := range []string{good.SMTPToken, good.Material.Nonce, good.Material.SHA256, good.CredentialID} {
			if strings.Contains(printed, secret) {
				t.Fatal("private formatter exposed material")
			}
		}
	}
}
func TestSetupVerificationCanaryResultIsNativeOnly(t *testing.T) {
	d := canaryTestDispatch(t)
	good := SetupVerificationCanarySMTPResult{State: "accepted", Reason: "native-smtp-accepted", Stage: "ack", SMTPCode: 250, StartedAt: d.StartedAt, FinishedAt: d.StartedAt.Add(time.Second), Bytes: int64(len(d.Material.Raw))}
	if !ValidSetupVerificationCanarySMTPResult(good, d) {
		t.Fatal("actual shaped response rejected")
	}
	for _, mutate := range []struct {
		name string
		f    func(*SetupVerificationCanarySMTPResult)
	}{
		{"final-delivered", func(v *SetupVerificationCanarySMTPResult) { v.State = "delivered" }},
		{"raw-reply", func(v *SetupVerificationCanarySMTPResult) { v.Reason = "250 private peer response" }},
		{"auth250", func(v *SetupVerificationCanarySMTPResult) { v.Stage = "authentication" }},
		{"short-body", func(v *SetupVerificationCanarySMTPResult) { v.Bytes-- }},
		{"future-stage", func(v *SetupVerificationCanarySMTPResult) { v.Stage = "delivery" }},
		{"negative-time", func(v *SetupVerificationCanarySMTPResult) { v.FinishedAt = v.StartedAt.Add(-time.Second) }},
		{"unbounded-time", func(v *SetupVerificationCanarySMTPResult) { v.FinishedAt = v.StartedAt.Add(22 * time.Second) }},
		{"invented-code", func(v *SetupVerificationCanarySMTPResult) { v.SMTPCode = 299 }},
		{"postDATA-not-submitted", func(v *SetupVerificationCanarySMTPResult) {
			v.State = "not-submitted"
			v.Reason = "native-smtp-unavailable"
			v.Bytes = 0
		}},
	} {
		t.Run(mutate.name, func(t *testing.T) {
			v := good
			mutate.f(&v)
			if ValidSetupVerificationCanarySMTPResult(v, d) {
				t.Fatal("invalid observation accepted")
			}
		})
	}
	unknown := good
	unknown.State, unknown.Reason, unknown.SMTPCode = "unknown", "native-smtp-outcome-unknown", 0
	if !ValidSetupVerificationCanarySMTPResult(unknown, d) {
		t.Fatal("lost DATA acknowledgement must remain representable")
	}
	view := SetupVerificationCanaryView{State: "observed", RunState: "waiting-producers", Historical: true, SMTP: &good}
	raw, e := json.Marshal(view)
	if e != nil || !strings.Contains(string(raw), `"enabled":false`) || !strings.Contains(string(raw), `"can_enable":false`) || strings.Contains(string(raw), "delivered") {
		t.Fatal("native observation implied ready/final delivery")
	}
	proof := verificationTestResult(d.StartedAt)
	proof.Receipt = d.Host.Receipt
	proof.ExpiresAt = d.Host.BindingExpiresAt
	if !SetupVerificationCanaryHostValid(d.Host, proof, d.StartedAt) {
		t.Fatal("same original host proof rejected")
	}
	proof.Receipt = "mvr-" + strings.Repeat("c", 64)
	if SetupVerificationCanaryHostValid(d.Host, proof, d.StartedAt) {
		t.Fatal("foreign receipt accepted")
	}
}

func canaryPGFixture(t *testing.T) (Store, context.Context, SetupVerificationAuthority, SetupVerificationRequest, MailboxGrant) {
	t.Helper()
	if os.Getenv("MAIL_SETUP_VERIFICATION_CANARY_TEST") != "1" {
		t.Skip("requires fresh isolated real schema36 with actual35")
	}
	db, ctx := testDatabase(t)
	var name string
	var absent bool
	if e := db.QueryRowContext(ctx, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&name, &absent); e != nil || name != "anas_mail_model_1025" || !absent || len(migrations) < 39 {
		t.Fatal("T115 requires fresh model DB and exact real schema36")
	}
	if e := db.Close(); e != nil {
		t.Fatal("preflight close")
	}
	s, ctx, g, session := credentialFixture(t)
	group, _ := mailboxID()
	if e := s.PinAdmissionGroup(ctx, "administrator", group); e != nil {
		t.Fatal(e)
	}
	a := SetupVerificationAuthority{Session: session, Owner: g.OwnerAnchor, Group: group}
	draft := SetupDraft{Inbound: "direct", Domain: "example.test", Outbound: SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10}}
	v, e := s.SaveSetupDraft(ctx, session, a.Owner, a.Group, 0, draft)
	if e != nil {
		t.Fatal(e)
	}
	op, _ := token("")
	r := SetupVerificationRequest{OperationID: "verify-" + op, Revision: v.Revision, MailboxID: g.MailboxID, Address: g.DefaultAddress, Effects: []SetupVerificationConsent{{Kind: "outbound-canary", Sender: g.DefaultAddress, Recipient: "owned-observer@example.test"}}}
	t.Cleanup(func() {
		work, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		if _, e := s.DB.ExecContext(work, `DELETE FROM mail.setup_verification_run WHERE owner_anchor=$1`, a.Owner); e != nil {
			t.Error("canary cleanup")
		}
		if _, e := s.DB.ExecContext(work, `DELETE FROM mail.setup_draft`); e != nil {
			t.Error("draft cleanup")
		}
	})
	return s, ctx, a, r, g
}
func canaryPGPlan(t *testing.T, s Store, ctx context.Context, a SetupVerificationAuthority, r SetupVerificationRequest) (SetupVerificationCanaryView, SetupVerificationClaim, application.MailVerificationBindingResult) {
	t.Helper()
	v, _, proof := verificationPGBind(t, s, ctx, a, r)
	plan, e := s.PrepareSetupVerificationCanary(ctx, a, r.OperationID, v.Version)
	if e != nil {
		t.Fatal("prepare", e)
	}
	claim, e := s.ClaimSetupVerification(ctx, a, r.OperationID, plan.Version)
	if e != nil {
		t.Fatal("host claim", e)
	}
	proof.CheckedAt = time.Now().UTC()
	return plan, claim, proof
}
func TestPostgreSQLSetupVerificationCanaryOnceAndNativeReceipt(t *testing.T) {
	s, ctx, a, r, g := canaryPGFixture(t)
	plan, claim, proof := canaryPGPlan(t, s, ctx, a, r)
	d, e := s.BeginSetupVerificationCanary(ctx, a, claim, g, proof)
	if e != nil {
		t.Fatal("begin", e)
	}
	if d.Effect.EffectID != plan.EffectID || !ValidSetupVerificationCanaryDispatch(d, time.Now().UTC()) {
		t.Fatal("exact dispatch invalid")
	}
	actual, e := s.IntrospectCredential(ctx, d.SMTPToken, "smtp")
	if e != nil || actual.CredentialID != d.CredentialID || actual.SMTPLogin != d.SMTPUsername || actual.Grant.SessionID != g.SessionID {
		t.Fatal("real protocol credential association absent")
	}
	binding, found, e := s.SetupVerificationCanaryCredential(ctx, actual.CredentialID)
	if e != nil || !found || binding.EffectID != d.Effect.EffectID || binding.Recipient != d.Material.Recipient {
		t.Fatal("private occurrence join absent")
	}
	if duplicate, e := s.BeginSetupVerificationCanary(ctx, a, claim, g, proof); e == nil || duplicate.SMTPToken != "" {
		t.Fatal("duplicate dispatch returned credentials")
	}
	if e = s.CheckCanarySubmission(ctx, actual, strings.Repeat("a", 32), d.Material.Sender, d.Material.Sender, []string{d.Material.Recipient}); e != nil {
		t.Fatal("native scan reservation", e)
	}
	if e = s.CheckCanarySubmission(ctx, actual, strings.Repeat("a", 32), d.Material.Sender, d.Material.Sender, []string{d.Material.Recipient}); e != nil {
		t.Fatal("same scan replay", e)
	}
	if e = s.CheckCanarySubmission(ctx, actual, strings.Repeat("b", 32), d.Material.Sender, d.Material.Sender, []string{d.Material.Recipient}); !errors.Is(e, ErrCredentialDenied) {
		t.Fatal("second scan authorized")
	}
	result := SetupVerificationCanarySMTPResult{State: "accepted", Reason: "native-smtp-accepted", Stage: "ack", SMTPCode: 250, StartedAt: time.Now().UTC(), FinishedAt: time.Now().UTC(), Bytes: int64(len(d.Material.Raw))}
	proof.CheckedAt = time.Now().UTC()
	view, e := s.RecordSetupVerificationCanary(ctx, a, d, result, proof)
	if e != nil || view.State != "observed" || view.RunState != "waiting-producers" || view.CanEnable || view.Enabled || view.SMTP == nil {
		t.Fatal("native receipt", e)
	}
	if _, e = s.IntrospectCredential(ctx, d.SMTPToken, "smtp"); !errors.Is(e, ErrCredentialDenied) {
		t.Fatal("dedicated credential remained reusable")
	}
	read, e := s.SetupVerificationCanary(ctx, a, r.OperationID)
	if e != nil || read.SMTP == nil || read.SMTP.State != "accepted" || read.State != "observed" {
		t.Fatal("historical native result missing")
	}
	run, e := s.SetupVerification(ctx, a, r.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	for _, step := range run.Steps {
		if (step.Name == "final-delivery" || step.Name == "upstream-acceptance") && step.State == "passed" {
			t.Fatal("DATA250 promoted to final delivery")
		}
	}
	if _, e = s.SetupVerificationCanaryTarget(ctx, a, r.OperationID, read.Version); !errors.Is(e, ErrSetupVerificationTerminal) {
		t.Fatal("consumed effect replayable")
	}
}
func TestPostgreSQLSetupVerificationCanaryUnknownAndRestoreFence(t *testing.T) {
	s, ctx, a, r, g := canaryPGFixture(t)
	_, claim, proof := canaryPGPlan(t, s, ctx, a, r)
	d, e := s.BeginSetupVerificationCanary(ctx, a, claim, g, proof)
	if e != nil {
		t.Fatal(e)
	}
	unknown := SetupVerificationCanarySMTPResult{State: "unknown", Reason: "native-smtp-outcome-unknown", Stage: "ack", StartedAt: time.Now().UTC(), FinishedAt: time.Now().UTC(), Bytes: int64(len(d.Material.Raw))}
	if e = s.FailSetupVerificationCanary(ctx, d, &unknown, "effect-outcome-unknown"); e != nil {
		t.Fatal(e)
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal("normal reconnect", e)
	}
	view, e := s.SetupVerificationCanary(ctx, a, r.OperationID)
	if e != nil || view.State != "unknown" || view.RunState != "unknown" || view.SMTP == nil || view.SMTP.State != "unknown" {
		t.Fatal("unknown result not durable")
	}
	if duplicate, e := s.BeginSetupVerificationCanary(ctx, a, claim, g, proof); e == nil || duplicate.CredentialID != "" {
		t.Fatal("unknown replayed")
	}
	if _, e = s.IntrospectCredential(ctx, d.SMTPToken, "smtp"); !errors.Is(e, ErrCredentialDenied) {
		t.Fatal("unknown credential remained valid")
	}
	// Second independent consent enters started, then the actual production
	// recovery fence sees a changed recorded start. No SMTP is executed here.
	op, _ := token("")
	r.OperationID = "verify-" + op
	_, claim, proof = canaryPGPlan(t, s, ctx, a, r)
	second, e := s.BeginSetupVerificationCanary(ctx, a, claim, g, proof)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.DB.ExecContext(ctx, `UPDATE mail.runtime_start SET postgres_started_at=postgres_started_at-interval '1 second' WHERE singleton`); e != nil {
		t.Fatal(e)
	}
	if e = s.Migrate(ctx); e != nil {
		t.Fatal("recovery producer", e)
	}
	var effectState, runState string
	if e = s.DB.QueryRowContext(ctx, `SELECT e.state,r.state FROM mail.setup_verification_effect e JOIN mail.setup_verification_run r ON r.id=e.run_id WHERE e.id=$1`, second.Effect.EffectID).Scan(&effectState, &runState); e != nil || effectState != "unknown" || runState != "invalidated" {
		t.Fatal("recovery revived effect")
	}
	if duplicate, e := s.BeginSetupVerificationCanary(ctx, a, claim, g, proof); e == nil || duplicate.SMTPToken != "" {
		t.Fatal("recovery dispatch revived")
	}
}
func TestPostgreSQLSetupVerificationCanaryHostPurposeAndConcurrentBegin(t *testing.T) {
	s, ctx, a, r, g := canaryPGFixture(t)
	_, claim, proof := canaryPGPlan(t, s, ctx, a, r)
	bad := claim
	bad.Lease = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	if v, e := s.BeginSetupVerificationCanary(ctx, a, bad, g, proof); e == nil || v.SMTPToken != "" {
		t.Fatal("foreign observation accepted")
	}
	var before int
	if e := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.protocol_credential`).Scan(&before); e != nil {
		t.Fatal(e)
	}
	old := proof
	old.CheckedAt = time.Now().Add(-6 * time.Second)
	if v, e := s.BeginSetupVerificationCanary(ctx, a, claim, g, old); e == nil || v.SMTPToken != "" {
		t.Fatal("old five-second dispatch proof accepted")
	}
	var count int
	if e := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.protocol_credential`).Scan(&count); e != nil || count != before {
		t.Fatal("rejected proof minted credentials")
	}
	type answer struct {
		d SetupVerificationCanaryDispatch
		e error
	}
	result := make(chan answer, 2)
	for i := 0; i < 2; i++ {
		go func() { d, e := s.BeginSetupVerificationCanary(ctx, a, claim, g, proof); result <- answer{d, e} }()
	}
	success := 0
	var chosen SetupVerificationCanaryDispatch
	for i := 0; i < 2; i++ {
		v := <-result
		if v.d.CredentialID != "" {
			chosen = v.d
			success++
		}
		if v.e == nil && v.d.CredentialID == "" {
			t.Fatal("empty successful dispatch")
		}
	}
	if success != 1 {
		t.Fatal("concurrent begin did not consume exactly one effect")
	}
	identity, e := s.IntrospectCredential(ctx, chosen.SMTPToken, "smtp")
	if e != nil {
		t.Fatal(e)
	}
	errorsOut := make(chan error, 2)
	for _, id := range []string{strings.Repeat("a", 32), strings.Repeat("b", 32)} {
		go func(id string) {
			errorsOut <- s.CheckCanarySubmission(ctx, identity, id, chosen.Material.Sender, chosen.Material.Sender, []string{chosen.Material.Recipient})
		}(id)
	}
	permitted := 0
	for i := 0; i < 2; i++ {
		e := <-errorsOut
		if e == nil {
			permitted++
		} else if !errors.Is(e, ErrCredentialDenied) {
			t.Fatal("scan CAS database error")
		}
	}
	if permitted != 1 {
		t.Fatal("two different actual scans consumed one credential")
	}
	if e := s.FailSetupVerificationCanary(ctx, chosen, nil, "effect-outcome-unknown"); e != nil {
		t.Fatal(e)
	}
}

func TestPostgreSQLSetupVerificationCanaryOwnerLockBeforeSession(t *testing.T) {
	s, ctx, a, r, g := canaryPGFixture(t)
	_, claim, proof := canaryPGPlan(t, s, ctx, a, r)
	// Observe the actual owner advisory wait, then revoke this exact session
	// while retaining owner. An inverted session-before-owner Begin would block
	// this UPDATE (the real DenyPerson lock order), not merely a mocked hook.
	worker, _ := testDatabase(t)
	worker.SetMaxOpenConns(1)
	worker.SetMaxIdleConns(1)
	var workerPID int
	if e := worker.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&workerPID); e != nil {
		t.Fatal(e)
	}
	gate, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer gate.Rollback()
	var gatePID int
	if e = gate.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&gatePID); e != nil {
		t.Fatal(e)
	}
	if e = canaryOwnerLock(ctx, gate, a.Owner); e != nil {
		t.Fatal(e)
	}
	type answer struct {
		d SetupVerificationCanaryDispatch
		e error
	}
	result := make(chan answer, 1)
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	pending := true
	defer func() {
		cancel()
		_ = gate.Rollback()
		if pending {
			select {
			case <-result:
			case <-time.After(5 * time.Second):
				t.Error("isolated begin did not stop; owner inspection required")
			}
		}
	}()
	go func() {
		d, e := (Store{DB: worker}).BeginSetupVerificationCanary(work, a, claim, g, proof)
		result <- answer{d, e}
	}()
	wait, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var blocked bool
		e = s.DB.QueryRowContext(wait, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE pid=$1 AND wait_event_type='Lock' AND $2=ANY(pg_blocking_pids($1)) AND query LIKE '%pg_advisory_xact_lock%')`, workerPID, gatePID).Scan(&blocked)
		if e != nil {
			t.Fatal("owner wait observation")
		}
		if blocked {
			break
		}
		select {
		case <-wait.Done():
			t.Fatal("begin did not wait owner first")
		case <-tick.C:
		}
	}
	narrow, finish := context.WithTimeout(ctx, time.Second)
	_, e = gate.ExecContext(narrow, `UPDATE mail.web_session SET revoked_at=clock_timestamp() WHERE id=$1`, g.SessionID)
	finish()
	if e != nil {
		t.Fatal("begin took session lock before owner")
	}
	if e = gate.Commit(); e != nil {
		t.Fatal("gate commit acknowledgement unknown; no retry")
	}
	var v answer
	select {
	case v = <-result:
		pending = false
	case <-ctx.Done():
		t.Fatal("begin did not finish")
	}
	if v.e == nil || v.d.CredentialID != "" {
		t.Fatal("revoked session obtained a dispatch")
	}
	if e = s.DenyPerson(ctx, a.Owner); e != nil {
		t.Fatal("actual owner denial did not finish")
	}
	var count int
	if e = s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.setup_verification_canary WHERE dispatch_token IS NOT NULL`).Scan(&count); e != nil || count != 0 {
		t.Fatal("owner denial left a started dispatch")
	}
}

func TestSetupVerificationCanaryExactStartAndFailureClasses(t *testing.T) {
	original := canaryTestDispatch(t)
	if !ValidSetupVerificationCanaryDispatch(original, original.StartedAt) {
		t.Fatal("real shaped private dispatch rejected")
	}
	for _, item := range []struct {
		name   string
		change func(*SetupVerificationCanaryDispatch)
	}{
		{"missing-start", func(v *SetupVerificationCanaryDispatch) { v.StartedAt = time.Time{} }},
		{"material-after-dispatch", func(v *SetupVerificationCanaryDispatch) { v.Material.CreatedAt = v.StartedAt.Add(time.Second) }},
		{"unknown-host-token", func(v *SetupVerificationCanaryDispatch) { v.Host.Lease = "" }},
		{"host-lease-expired-at-begin", func(v *SetupVerificationCanaryDispatch) { v.Host.LeaseUntil = v.StartedAt }},
		{"zero-owner", func(v *SetupVerificationCanaryDispatch) { v.Grant.OwnerAnchor = "00000000-0000-0000-0000-000000000000" }},
		{"zero-session", func(v *SetupVerificationCanaryDispatch) { v.Grant.SessionID = "00000000-0000-0000-0000-000000000000" }},
	} {
		t.Run(item.name, func(t *testing.T) {
			d := original
			item.change(&d)
			if ValidSetupVerificationCanaryDispatch(d, original.StartedAt) {
				t.Fatal("dispatch scope mutation accepted")
			}
		})
	}
	for _, item := range []struct{ state, reason, step, stepReason, run, runReason string }{
		{"accepted", "native-smtp-accepted", "passed", "native-smtp-accepted", "waiting-producers", "binding-recorded"},
		{"rejected", "native-smtp-rejected", "failed", "native-smtp-rejected", "failed", "effect-rejected"},
		{"not-submitted", "native-tls-unverified", "unknown", "native-tls-unverified", "failed", "effect-rejected"},
		{"not-submitted", "native-smtp-unavailable", "unknown", "native-smtp-unavailable", "failed", "effect-rejected"},
		{"unknown", "native-smtp-outcome-unknown", "unknown", "native-smtp-outcome-unknown", "unknown", "effect-outcome-unknown"},
	} {
		t.Run(item.state+"-"+item.reason, func(t *testing.T) {
			v, ok := verificationCanaryDisposition(SetupVerificationCanarySMTPResult{State: item.state, Reason: item.reason})
			if !ok || v.StepState != item.step || v.StepReason != item.stepReason || v.RunState != item.run || v.RunReason != item.runReason {
				t.Fatal("missing response became an actual rejection or ready")
			}
		})
	}
	if _, ok := verificationCanaryDisposition(SetupVerificationCanarySMTPResult{State: "delivered"}); ok {
		t.Fatal("future positive state silently promoted")
	}
}
