// TEST_CASES: MAILMOD-T-113
// Reserved focused C contracts; PostgreSQL cases require a separate fresh DB.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

func checksTestClaim(now time.Time) SetupVerificationChecksClaim {
	before := verificationTestResult(now)
	return SetupVerificationChecksClaim{Host: SetupVerificationClaim{RunID: "10000000-0000-4000-8000-000000000001", OperationID: "verify-" + strings.Repeat("a", 32), Version: 4, Lease: "20000000-0000-4000-8000-000000000002", LeaseUntil: now.Add(120 * time.Second), Action: "revalidate", Receipt: before.Receipt, BindingExpiresAt: before.ExpiresAt, Binding: before.Binding}, Attempt: 1, StartedAt: now, Input: SetupVerificationChecksInput{Owner: "30000000-0000-4000-8000-000000000003", Draft: SetupDraft{Inbound: "direct"}, Target: SetupVerificationTarget{MailboxID: "40000000-0000-4000-8000-000000000004", Address: "one@example.test", ClaimVersion: "50000000-0000-4000-8000-000000000005", ProjectionRevision: "60000000-0000-4000-8000-000000000006", AuthorizationEpoch: 1}, ProjectionFingerprint: strings.Repeat("c", 64)}}
}
func checksTestResult(c SetupVerificationChecksClaim, now time.Time) SetupVerificationChecksResult {
	before := application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "complete", Reason: "bound", Receipt: c.Host.Receipt, ExpiresAt: c.Host.BindingExpiresAt, Binding: c.Host.Binding, CheckedAt: now}
	r := SetupVerificationChecksResult{Before: before, After: before, Checks: []SetupVerificationCheckObservation{}}
	for _, name := range []string{"policy", "source-access", "source-status", "source-route", "provider-route", "native-projection", "dns", "dependencies", "authorization", "notification"} {
		x := SetupVerificationCheckObservation{Name: name, Layer: verificationCheckLayers[name], State: "unknown", Reason: "checks-unavailable", StartedAt: now, CheckedAt: now}
		switch name {
		case "policy":
			x.State, x.Reason = "passed", "policy-observed"
		case "source-access", "source-status", "source-route", "provider-route":
			x.State, x.Reason = "not-applicable", "direct-no-cloud-source"
		case "native-projection":
			x.State, x.Reason, x.ProjectionRevision = "passed", "native-projection-observed", c.Input.Target.ProjectionRevision
		case "authorization":
			x.State, x.Reason = "passed", "authorization-observed"
		case "notification":
			x.State, x.Reason = "not-applicable", "notification-not-selected"
		}
		r.Checks = append(r.Checks, x)
	}
	return r
}
func TestSetupVerificationChecksProofAndPurposeBoundaries(t *testing.T) {
	now := time.Now().UTC()
	c := checksTestClaim(now)
	r := checksTestResult(c, now)
	if !ValidateSetupVerificationChecks(c, r, now) {
		t.Fatal("valid scoped read proof rejected")
	}
	for _, tc := range []struct {
		name   string
		change func(*SetupVerificationChecksClaim, *SetupVerificationChecksResult)
	}{
		{"no-attempt", func(c *SetupVerificationChecksClaim, _ *SetupVerificationChecksResult) { c.Attempt = 0 }},
		{"capacity", func(c *SetupVerificationChecksClaim, _ *SetupVerificationChecksResult) { c.Attempt = 129 }},
		{"host-capture-purpose", func(c *SetupVerificationChecksClaim, _ *SetupVerificationChecksResult) { c.Host.Action = "capture" }},
		{"lease-extension", func(c *SetupVerificationChecksClaim, _ *SetupVerificationChecksResult) {
			c.Host.LeaseUntil = c.StartedAt.Add(121 * time.Second)
		}},
		{"lease-expired", func(c *SetupVerificationChecksClaim, _ *SetupVerificationChecksResult) { c.Host.LeaseUntil = now }},
		{"different-receipt", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.After.Receipt = "mvr-" + strings.Repeat("d", 64)
		}},
		{"renewed-receipt", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			v := r.After.ExpiresAt.Add(time.Second)
			r.After.ExpiresAt = &v
		}},
		{"before-another-attempt", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.Before.CheckedAt = now.Add(-10 * time.Second)
		}},
		{"after-regressed", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.After.CheckedAt = now.Add(-time.Second)
		}},
		{"raw-error", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.Checks[0].Reason = "private provider failure"
		}},
		{"unknown-name", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.Checks[0].Name = "invented"
			r.Checks[0].Layer = ""
		}},
		{"duplicate", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) { r.Checks[1] = r.Checks[0] }},
		{"missing", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) { r.Checks = r.Checks[:9] }},
		{"fake-ready", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) { r.Checks[0].State = "ready" }},
		{"notification-not-sent", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) { r.Checks[9].State = "passed" }},
		{"direct-has-cloud-proof", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.Checks[1].State = "passed"
			r.Checks[1].Reason = "source-access-observed"
		}},
		{"wrong-native-revision", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.Checks[5].ProjectionRevision = "70000000-0000-4000-8000-000000000007"
		}},
		{"future-read", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.Checks[0].CheckedAt = now.Add(time.Minute)
		}},
		{"reversed-read", func(_ *SetupVerificationChecksClaim, r *SetupVerificationChecksResult) {
			r.Checks[0].CheckedAt = now.Add(-time.Second)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := checksTestClaim(now)
			bad := checksTestResult(copy, now)
			tc.change(&copy, &bad)
			if ValidateSetupVerificationChecks(copy, bad, now) {
				t.Fatal("unsupported proof accepted")
			}
		})
	}
	// The25+30+25 bounded sequence may make the pre-read observation older than
	// B's60s response window. C accepts it only within its exact private attempt.
	later := now.Add(85 * time.Second)
	r.After.CheckedAt = later
	r.Checks[8].StartedAt, r.Checks[8].CheckedAt = later, later
	if !ValidateSetupVerificationChecks(c, r, later) {
		t.Fatal("bounded before observation incorrectly expired")
	}
	t.Run("authorization-after-second-host-read", func(t *testing.T) {
		r.Checks[8].StartedAt, r.Checks[8].CheckedAt = later.Add(time.Second), later.Add(8*time.Second)
		if !ValidateSetupVerificationChecks(c, r, later.Add(9*time.Second)) {
			t.Fatal("actual bounded administrator check after host read rejected")
		}
		r.Checks[8].StartedAt = now
		if ValidateSetupVerificationChecks(c, r, later.Add(9*time.Second)) {
			t.Fatal("earlier administrator check reused as later authority")
		}
	})
	raw, _ := json.Marshal(c)
	if string(raw) != "{}" || strings.Contains(fmt.Sprintf("%v %#v", c, c), c.Host.Receipt) {
		t.Fatal("private C claim escaped")
	}
	raw, _ = json.Marshal(r)
	if strings.Contains(string(raw), "mvr-") || strings.Contains(string(raw), "binding") {
		t.Fatal("private A result escaped")
	}
	if SetupVerificationLeaseDuration != time.Minute || SetupVerificationChecksLeaseDuration != 2*time.Minute {
		t.Fatal("B lease changed")
	}
}

func checksPGFixture(t *testing.T) (Store, context.Context, SetupVerificationAuthority, SetupVerificationRequest) {
	t.Helper()
	if os.Getenv("MAIL_SETUP_VERIFICATION_CHECKS_TEST") != "1" {
		t.Skip("requires isolated schema34 T113 PostgreSQL fixture")
	}
	preflight, guard := testDatabase(t)
	var name string
	var absent bool
	if e := preflight.QueryRowContext(guard, `SELECT current_database(),to_regnamespace('mail') IS NULL`).Scan(&name, &absent); e != nil || name != "anas_mail_model_1025" || !absent || len(migrations) < 39 {
		t.Fatal("T113 requires a fresh exact model DB/schema34")
	}
	if e := preflight.Close(); e != nil {
		t.Fatal("preflight close")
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
		work, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		if _, e := s.DB.ExecContext(work, `DELETE FROM mail.setup_verification_run WHERE owner_anchor=$1`, g.OwnerAnchor); e != nil {
			t.Error("C fixture cleanup")
		}
		if _, e := s.DB.ExecContext(work, `DELETE FROM mail.setup_draft`); e != nil {
			t.Error("C draft cleanup")
		}
	})
	op, _ := token("")
	return s, ctx, a, SetupVerificationRequest{OperationID: "verify-" + op, Revision: state.Revision, MailboxID: g.MailboxID, Address: g.DefaultAddress, Effects: []SetupVerificationConsent{}}
}
func TestPostgreSQLSetupVerificationChecksCASAndHostPurpose(t *testing.T) {
	s, ctx, a, request := checksPGFixture(t)
	view, _, _ := verificationPGBind(t, s, ctx, a, request)
	type answer struct {
		c SetupVerificationChecksClaim
		e error
	}
	results := make(chan answer, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, e := s.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version)
			results <- answer{c, e}
		}()
	}
	wg.Wait()
	close(results)
	var c SetupVerificationChecksClaim
	wins, denied := 0, 0
	for x := range results {
		if x.e == nil {
			c = x.c
			wins++
		} else if errors.Is(x.e, ErrSetupVerificationConflict) || errors.Is(x.e, ErrSetupVerificationBusy) {
			denied++
		} else {
			t.Fatal(x.e)
		}
	}
	if wins != 1 || denied != 1 || c.Host.LeaseUntil.Sub(c.StartedAt) > 120*time.Second || c.Host.LeaseUntil.After(*c.Host.BindingExpiresAt) {
		t.Fatal("C lease bound or single winner violated")
	}
	before := checksTestResult(c, time.Now().UTC())
	if _, e := s.RecordSetupVerificationBinding(ctx, a, c.Host, before.Before); !errors.Is(e, ErrSetupVerificationConflict) {
		t.Fatal("C lease accepted as B host claim", e)
	}
	if _, e := s.ClaimSetupVerification(ctx, a, request.OperationID, c.Host.Version); !errors.Is(e, ErrSetupVerificationBusy) {
		t.Fatal("B bypassed active C lease", e)
	}
	view, e := s.RecordSetupVerificationChecks(ctx, a, c, before)
	if e != nil || view.State != "waiting-producers" || view.CanEnable || view.Enabled {
		t.Fatal("C result or no-ready boundary", e)
	}
	var actual []byte
	var state string
	if e = s.DB.QueryRowContext(ctx, `SELECT state,results FROM mail.setup_verification_checks WHERE run_id=$1 AND attempt=1`, c.Host.RunID).Scan(&state, &actual); e != nil || state != "recorded" {
		t.Fatal("durable C result missing", e)
	}
	var retained []SetupVerificationCheckObservation
	if json.Unmarshal(actual, &retained) != nil || len(retained) != 10 {
		t.Fatal("individual observations not retained")
	}
	reopened := Store{DB: s.DB}
	next, e := reopened.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version)
	if e != nil || next.Attempt != 2 || next.Host.Receipt != c.Host.Receipt || !next.Host.BindingExpiresAt.Equal(*c.Host.BindingExpiresAt) {
		t.Fatal("restart changed receipt or attempt", e)
	}
	if e = s.FailSetupVerificationChecks(ctx, c, "authorization-changed"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.RecordSetupVerificationChecks(ctx, a, next, checksTestResult(next, time.Now().UTC())); !errors.Is(e, ErrSetupVerificationConflict) {
		t.Fatal("late negative outcome resurrected", e)
	}
	var terminal string
	var receipt sql.NullString
	if e = s.DB.QueryRowContext(ctx, `SELECT state,binding_receipt FROM mail.setup_verification_run WHERE id=$1`, c.Host.RunID).Scan(&terminal, &receipt); e != nil || terminal != "unknown" || receipt.Valid {
		t.Fatal("durable terminal receipt invalidation", e)
	}
	if e = s.DB.QueryRowContext(ctx, `SELECT state FROM mail.setup_verification_checks WHERE run_id=$1 AND attempt=2`, c.Host.RunID).Scan(&state); e != nil || state != "unknown" {
		t.Fatal("unfinished C attempt not closed by run fence", e)
	}
}
func TestPostgreSQLSetupVerificationChecksFailureAndRestoreFence(t *testing.T) {
	s, ctx, a, request := checksPGFixture(t)
	// Set a stale epoch before ANY run exists. The existing trigger is never
	// disabled. Only the later actual Migrate revokes the live runs/sessions.
	if _, e := s.DB.ExecContext(ctx, `UPDATE mail.runtime_start SET postgres_started_at=pg_postmaster_start_time()-interval '1 microsecond'`); e != nil {
		t.Fatal("prepare isolated epoch metadata", e)
	}
	view, _, _ := verificationPGBind(t, s, ctx, a, request)
	c, e := s.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version)
	if e != nil {
		t.Fatal(e)
	}
	wrong := checksTestResult(c, time.Now().UTC())
	wrong.After.Receipt = "mvr-" + strings.Repeat("e", 64)
	view, e = s.RecordSetupVerificationChecks(ctx, a, c, wrong)
	if e != nil || view.State != "invalidated" {
		t.Fatal("bad after-host proof not terminal", e)
	}
	// A different operation retains a successful observation and a second open
	// attempt before the real Migrate code executes its deferred restart fence.
	op, _ := token("")
	request.OperationID = "verify-" + op
	view, _, _ = verificationPGBind(t, s, ctx, a, request)
	c, e = s.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version)
	if e != nil {
		t.Fatal(e)
	}
	view, e = s.RecordSetupVerificationChecks(ctx, a, c, checksTestResult(c, time.Now().UTC()))
	if e != nil {
		t.Fatal(e)
	}
	next, e := s.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version)
	if e != nil {
		t.Fatal(e)
	}
	var original []byte
	if e = s.DB.QueryRowContext(ctx, `SELECT results FROM mail.setup_verification_checks WHERE run_id=$1 AND attempt=1`, c.Host.RunID).Scan(&original); e != nil {
		t.Fatal(e)
	}
	// Controlled metadata fault, not a physical restart/cold-backup acceptance.
	if e = s.Migrate(ctx); e != nil {
		t.Fatal("actual migration fence", e)
	}
	var state string
	var retained []byte
	if e = s.DB.QueryRowContext(ctx, `SELECT state FROM mail.setup_verification_checks WHERE run_id=$1 AND attempt=2`, next.Host.RunID).Scan(&state); e != nil || state != "unknown" {
		t.Fatal("restart left an open C attempt", e)
	}
	if e = s.DB.QueryRowContext(ctx, `SELECT results FROM mail.setup_verification_checks WHERE run_id=$1 AND attempt=1`, c.Host.RunID).Scan(&retained); e != nil || string(original) != string(retained) {
		t.Fatal("restart rewrote completed history", e)
	}
	if _, e = s.SetupVerification(ctx, a, request.OperationID); !errors.Is(e, ErrSessionDenied) {
		t.Fatal("actual Migrate session revocation bypassed", e)
	}
}

func TestPostgreSQLSetupVerificationChecksBoundedAttemptsAndHistory(t *testing.T) {
	s, ctx, a, request := checksPGFixture(t)
	view, _, _ := verificationPGBind(t, s, ctx, a, request)
	var first []byte
	for i := 1; i <= SetupVerificationMaximumCheckAttempts; i++ {
		c, e := s.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version)
		if e != nil || c.Attempt != i {
			t.Fatal("bounded next attempt", i, e)
		}
		view, e = s.RecordSetupVerificationChecks(ctx, a, c, checksTestResult(c, time.Now().UTC()))
		if e != nil {
			t.Fatal("record read", e)
		}
		if i == 1 {
			if e = s.DB.QueryRowContext(ctx, `SELECT results FROM mail.setup_verification_checks WHERE run_id=$1 AND attempt=1`, c.Host.RunID).Scan(&first); e != nil {
				t.Fatal(e)
			}
		}
	}
	if _, e := s.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version); !errors.Is(e, ErrSetupVerificationCapacity) {
		t.Fatal("C attempt bound not enforced", e)
	}
	var count int
	var last []byte
	if e := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM mail.setup_verification_checks c JOIN mail.setup_verification_run r ON r.id=c.run_id WHERE r.operation_id=$1`, request.OperationID).Scan(&count); e != nil || count != 128 {
		t.Fatal("unexpected attempt count", e)
	}
	if e := s.DB.QueryRowContext(ctx, `SELECT c.results FROM mail.setup_verification_checks c JOIN mail.setup_verification_run r ON r.id=c.run_id WHERE r.operation_id=$1 AND c.attempt=1`, request.OperationID).Scan(&last); e != nil || string(first) != string(last) {
		t.Fatal("new reads rewrote old evidence", e)
	}
	// Actual schema34 has the exact untouched old33 checksums; no old matrix is run.
	for i, raw := range migrations[:33] {
		var checksum string
		if e := s.DB.QueryRowContext(ctx, `SELECT checksum FROM mail.schema_migration WHERE version=$1`, i+1).Scan(&checksum); e != nil || checksum != migrationChecksum(raw) {
			t.Fatal("historical schema changed", e)
		}
	}
}

func TestSetupVerificationChecksPublicHistoryJSON(t *testing.T) {
	now := time.Now().UTC()
	c := checksTestClaim(now)
	result := checksTestResult(c, now)
	finished := now.Add(time.Second)
	base := SetupVerificationChecksView{Attempt: 1, Version: 4, State: "recorded", Reason: "checks-recorded", StartedAt: now, FinishedAt: &finished}
	raw, _ := json.Marshal(result.Checks)
	t.Run("complete-historical-results", func(t *testing.T) {
		out, e := verificationChecksPublic(base, raw)
		if e != nil || !out.Historical || !reflect.DeepEqual(out.Checks, result.Checks) {
			t.Fatal("historical public checks lost", e)
		}
		view := SetupVerificationView{State: "invalidated", PersistedState: "invalidated", ObservedChecks: out}
		wire, e := json.Marshal(view)
		if e != nil || view.Enabled || view.CanEnable {
			t.Fatal("history implied readiness", e)
		}
		for _, private := range []string{"mvr-", "lease_token", "binding_receipt", "projection_fingerprint", "owner_anchor", "\"input\""} {
			if strings.Contains(string(wire), private) {
				t.Fatal("private evidence projected")
			}
		}
		var decoded SetupVerificationView
		if json.Unmarshal(wire, &decoded) != nil || decoded.ObservedChecks == nil || len(decoded.ObservedChecks.Checks) != 10 || !decoded.ObservedChecks.StartedAt.Equal(now) || decoded.State != "invalidated" {
			t.Fatal("refresh cannot retain exact historical checks")
		}
	})
	t.Run("pending-does-not-become-empty-pass", func(t *testing.T) {
		in := base
		in.State = "observing"
		in.FinishedAt = nil
		in.Reason = "checks-pending"
		out, e := verificationChecksPublic(in, nil)
		if e != nil || out.State != "observing" || out.Checks == nil || len(out.Checks) != 0 || !out.Historical {
			t.Fatal("pending projection", e)
		}
	})
	t.Run("later-negative-retains-history", func(t *testing.T) {
		in := base
		in.State = "unknown"
		in.Reason = "authorization-changed"
		out, e := verificationChecksPublic(in, raw)
		if e != nil || out.State != "unknown" || !reflect.DeepEqual(out.Checks, result.Checks) {
			t.Fatal("negative history lost", e)
		}
	})
	t.Run("unknown-metadata-reason-redacted", func(t *testing.T) {
		in := base
		in.Reason = "private provider input"
		out, e := verificationChecksPublic(in, raw)
		if e != nil || out.Reason != "observation_unavailable" {
			t.Fatal("unsafe metadata reason escaped", e)
		}
	})
	for _, mode := range []string{"missing-results", "null-results", "nine-results", "duplicate", "private-reason", "private-source", "private-generation", "private-projection", "unknown-field", "wrong-layer", "fake-ready", "notification-passed", "reversed-time", "future-time", "partial-identity", "invalid-capacity", "observing-with-results", "unknown-state"} {
		t.Run(mode, func(t *testing.T) {
			in := base
			items := checksTestResult(c, now).Checks
			var bad []byte
			switch mode {
			case "duplicate":
				items[1] = items[0]
			case "private-reason":
				items[0].Reason = "sensitive untrusted text"
			case "private-source":
				items[1].SourceID = "private-reader"
				items[1].Generation = c.Host.RunID
			case "private-generation":
				items[1].SourceID = c.Host.RunID
				items[1].Generation = "private-reader"
			case "private-projection":
				items[5].ProjectionRevision = "private-value"
			case "wrong-layer":
				items[0].Layer = "private-value"
			case "fake-ready":
				items[0].State = "ready"
			case "notification-passed":
				items[9].State = "passed"
			case "reversed-time":
				items[0].CheckedAt = now.Add(-time.Second)
			case "future-time":
				items[0].CheckedAt = finished.Add(time.Minute)
			case "partial-identity":
				items[1].SourceID = c.Host.RunID
			case "invalid-capacity":
				n := int64(-1)
				items[2].CapacityBytes = &n
			case "observing-with-results":
				in.State = "observing"
				in.FinishedAt = nil
			case "unknown-state":
				in.State = "ready"
			}
			bad, _ = json.Marshal(items)
			switch mode {
			case "missing-results":
				bad = nil
			case "null-results":
				bad = []byte("null")
			case "nine-results":
				bad, _ = json.Marshal(items[:9])
			case "unknown-field":
				bad = []byte(strings.Replace(string(bad), "[{", "[{\"private_receipt\":\"private-value\",", 1))
			}
			if out, e := verificationChecksPublic(in, bad); e == nil || out != nil {
				t.Fatal("invalid public history accepted")
			}
		})
	}
}

func TestPostgreSQLSetupVerificationChecksPublicHistory(t *testing.T) {
	s, ctx, a, request := checksPGFixture(t)
	view, _, _ := verificationPGBind(t, s, ctx, a, request)
	initial, e := s.SetupVerification(ctx, a, request.OperationID)
	if e != nil || initial.ObservedChecks != nil {
		t.Fatal("unexecuted read fabricated history", e)
	}
	claim, e := s.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version)
	if e != nil {
		t.Fatal(e)
	}
	pending, e := s.SetupVerification(ctx, a, request.OperationID)
	if e != nil || pending.ObservedChecks == nil || pending.ObservedChecks.State != "observing" || len(pending.ObservedChecks.Checks) != 0 {
		t.Fatal("pending history", e)
	}
	proof := checksTestResult(claim, time.Now().UTC())
	view, e = s.RecordSetupVerificationChecks(ctx, a, claim, proof)
	if e != nil || view.ObservedChecks == nil || view.ObservedChecks.Attempt != 1 || !reflect.DeepEqual(view.ObservedChecks.Checks, proof.Checks) {
		t.Fatal("committed projection", e)
	}
	snapshot := func() string {
		t.Helper()
		var raw string
		if e := s.DB.QueryRowContext(ctx, `SELECT jsonb_build_object('run',to_jsonb(r),'checks',(SELECT jsonb_agg(to_jsonb(c) ORDER BY attempt) FROM mail.setup_verification_checks c WHERE c.run_id=r.id),'steps',(SELECT jsonb_agg(to_jsonb(x) ORDER BY version,name) FROM mail.setup_verification_step x WHERE x.run_id=r.id))::text FROM mail.setup_verification_run r WHERE r.id=$1`, claim.Host.RunID).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		return raw
	}
	before := snapshot()
	reopened := Store{DB: s.DB}
	history, e := reopened.SetupVerification(ctx, a, request.OperationID)
	if e != nil || history.ObservedChecks == nil || !reflect.DeepEqual(history.ObservedChecks, view.ObservedChecks) || history.Enabled || history.CanEnable || snapshot() != before {
		t.Fatal("GET changed or lost durable history", e)
	}
	// The actor remains the same admitted administrator. Only the mailbox's
	// real authorization epoch changes between the last producer read/commit.
	next, e := s.ClaimSetupVerificationChecks(ctx, a, request.OperationID, view.Version)
	if e != nil {
		t.Fatal(e)
	}
	nextProof := checksTestResult(next, time.Now().UTC())
	if _, e = s.DB.ExecContext(ctx, `UPDATE mail.mailbox SET authorization_epoch=authorization_epoch+1 WHERE id=$1`, next.Input.Target.MailboxID); e != nil {
		t.Fatal(e)
	}
	terminal, e := s.RecordSetupVerificationChecks(ctx, a, next, nextProof)
	if e != nil || !verificationTerminal(terminal.State) || terminal.ObservedChecks == nil || terminal.ObservedChecks.Attempt != 2 || terminal.ObservedChecks.State != "unknown" || len(terminal.ObservedChecks.Checks) != 0 {
		t.Fatal("uncommitted positive result exposed", e)
	}
	before = snapshot()
	terminalAgain, e := reopened.SetupVerification(ctx, a, request.OperationID)
	if e != nil || !reflect.DeepEqual(terminalAgain.ObservedChecks, terminal.ObservedChecks) || terminalAgain.Enabled || terminalAgain.CanEnable || snapshot() != before {
		t.Fatal("terminal history read mutated state", e)
	}
	var saved []byte
	if e = s.DB.QueryRowContext(ctx, `SELECT results FROM mail.setup_verification_checks WHERE run_id=$1 AND attempt=1`, claim.Host.RunID).Scan(&saved); e != nil {
		t.Fatal(e)
	}
	var old []SetupVerificationCheckObservation
	if json.Unmarshal(saved, &old) != nil || !reflect.DeepEqual(old, proof.Checks) {
		t.Fatal("new terminal attempt rewrote earlier observations")
	}
}
