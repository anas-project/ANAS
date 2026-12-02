// TEST_CASES: MAILMOD-T-119
// New, separately provisioned PG contract. This source has not run against PG.
// It retains the original 90s fixture context / 120s process and 3s Store call.
// Only pg_blocking_pids and actual DB clock establish the wait/deadline crossing.
package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgreSQLIngressActivationPostLockClock(t *testing.T) {
	f := activationPGNew(t, InboundExternalEML)
	f.prepared(t)
	f.sourceRoute(t)
	v := f.current(t)
	c, e := f.s.ClaimIngressCanaryCleanup(f.ctx, f.authority, f.request.OperationID, v.GateVersion, "close-source-route")
	if e != nil {
		t.Fatal("current administrator shrink claim", e)
	}
	waiter, waiterPID := activationPGDedicated(t, f.ctx)
	guard, e := f.s.DB.BeginTx(f.ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer guard.Rollback()
	var blockerPID int
	if e = guard.QueryRowContext(f.ctx, `SELECT pg_backend_pid()`).Scan(&blockerPID); e != nil {
		t.Fatal(e)
	}
	var box string
	if e = guard.QueryRowContext(f.ctx, `SELECT id::text FROM mail.mailbox WHERE id=$1 FOR UPDATE`, c.Target.MailboxID).Scan(&box); e != nil {
		t.Fatal(e)
	}
	// A typed component observation is four seconds old before a real target lock
	// wait. It is not an actual Core or external-provider observation claim.
	checked := activationPGNow(t, f.s, f.ctx).Add(-4 * time.Second)
	callCtx, cancel := context.WithTimeout(f.ctx, 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- waiter.AuthorizeIngressCanaryCleanup(callCtx, f.authority, c, checked) }()
	activationPGBlockedBy(t, f.s, callCtx, waiterPID, blockerPID)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var crossed bool
		if e = f.s.DB.QueryRowContext(callCtx, `SELECT clock_timestamp()>$1::timestamptz+interval '5.1 seconds'`, checked).Scan(&crossed); e != nil {
			t.Fatal("DB deadline crossing unavailable", e)
		}
		if crossed {
			break
		}
		select {
		case <-ticker.C:
		case <-callCtx.Done():
			t.Fatal("exact Store 3s window elapsed before DB deadline proof")
		}
	}
	if e = guard.Commit(); e != nil {
		t.Fatal(e)
	}
	select {
	case e = <-done:
		if e == nil || errors.Is(e, context.DeadlineExceeded) || errors.Is(e, context.Canceled) {
			t.Fatal("late authorization must be denied by the original proof deadline, not timeout", e)
		}
	case <-callCtx.Done():
		t.Fatal("blocked Store did not return within original 3s")
	}
	var authorized *time.Time
	var until time.Time
	var state string
	if e = f.s.DB.QueryRowContext(f.ctx, `SELECT authorized_at,lease_until,state FROM mail.ingress_activation_step WHERE id=$1`, c.StepID).Scan(&authorized, &until, &state); e != nil || authorized != nil || !until.Equal(c.Host.LeaseUntil) || state != "prepared" {
		t.Fatal("stale proof wrote authority or changed original lease/state", e)
	}
	// A new typed observation may authorize the same known-not-issued cleanup.
	// The previously expired proof is never retimestamped or accepted on replay.
	fresh := activationPGNow(t, f.s, f.ctx)
	freshCtx, freshCancel := context.WithTimeout(f.ctx, 3*time.Second)
	defer freshCancel()
	if e = f.s.AuthorizeIngressCanaryCleanup(freshCtx, f.authority, c, fresh); e != nil {
		t.Fatal("fresh exact cleanup authorization", e)
	}
	if e = f.s.DB.QueryRowContext(f.ctx, `SELECT authorized_at,lease_until,state FROM mail.ingress_activation_step WHERE id=$1`, c.StepID).Scan(&authorized, &until, &state); e != nil || authorized == nil || !authorized.Equal(fresh) || !until.Equal(c.Host.LeaseUntil) || state != "prepared" {
		t.Fatal("fresh observation did not preserve original once lease", e)
	}
	var issued int
	if e = f.s.DB.QueryRowContext(f.ctx, `SELECT count(*) FROM mail.ingress_activation_step WHERE id=$1 AND (issued_at IS NOT NULL OR operation_id IS NOT NULL)`, c.StepID).Scan(&issued); e != nil || issued != 0 {
		t.Fatal("authorization-only PG test issued an external effect", e)
	}
}
