package control

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestStableRequestsReuseVerifiedGenerationAndFailureReconciles(t *testing.T) {
	f := fakeInstances()
	var prepares atomic.Int64
	l, err := NewLifecycleWithEngine(t.Context(), settings(t), bindings(), f, admitted, func(context.Context, string) error { prepares.Add(1); return nil })
	if err != nil {
		t.Fatal(err)
	}
	lease, err := l.Acquire(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	before := f.count("inspect")
	for range 32 {
		lease, err = l.Acquire(t.Context(), a)
		if err != nil {
			t.Fatal(err)
		}
		lease.Close()
	}
	if f.count("inspect") != before || prepares.Load() != 1 || f.count("start") != 1 {
		t.Fatal("steady traffic repeated runtime checks")
	}
	l.Invalidate(a)
	lease, err = l.Acquire(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	if f.count("inspect") != before+1 || prepares.Load() != 2 || f.count("start") != 1 {
		t.Fatal("real failure did not reconcile the existing generation")
	}
	if err = l.Revoke(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	before = f.count("inspect")
	for range 20 {
		if err = l.Revoke(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	if f.count("inspect") != before || f.count("stop") != 1 {
		t.Fatal("confirmed stopped user caused more runtime work")
	}
}

func TestIdleChecksWaitForActivityAndBackOffBusyWork(t *testing.T) {
	f := fakeInstances()
	l := lifecycle(t, settings(t), f, admitted)
	if _, ok := l.IdleDelay(time.Now()); ok {
		t.Fatal("stopped users scheduled")
	}
	lease, err := l.Acquire(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.IdleDelay(time.Now()); ok {
		t.Fatal("live response scheduled a scan")
	}
	observed := 0
	observe := func(context.Context) (Work, error) {
		observed++
		return Work{Known: true, Hold: "seeding_required"}, nil
	}
	if _, err = l.StopIfIdle(t.Context(), a, observe); err != nil || observed != 0 {
		t.Fatal("inflight response queried engine")
	}
	lease.Close()
	if delay, ok := l.IdleDelay(time.Now()); !ok || delay <= 0 {
		t.Fatal("recent activity did not defer idle work")
	}
	if _, err = l.StopIfIdle(t.Context(), a, observe); err != nil || observed != 0 {
		t.Fatal("recent activity queried engine")
	}
	u := l.users[a]
	u.activityMu.Lock()
	u.lastRequest = time.Now().Add(-time.Hour)
	u.observationStarted = u.lastRequest
	u.activityMu.Unlock()
	if !l.IdleDue(a, time.Now()) {
		t.Fatal("idle candidate not due")
	}
	if _, err = l.StopIfIdle(t.Context(), a, observe); err != nil || observed != 1 {
		t.Fatal("due work not observed")
	}
	if l.IdleDue(a, time.Now()) {
		t.Fatal("busy background work immediately queried again")
	}
	if delay, ok := l.IdleDelay(time.Now()); !ok || delay < time.Duration(l.idle-1)*time.Second {
		t.Fatal("busy retry used a short fixed poll")
	}
}

func TestNativeReadinessWaitDoesNotPollHostHealth(t *testing.T) {
	f := fakeInstances()
	f.startHealth = "none"
	attempts := 0
	l, err := NewLifecycleWithEngine(t.Context(), settings(t), bindings(), f, admitted, func(context.Context, string) error {
		attempts++
		if attempts < 3 {
			return ErrTransition
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	before := f.count("inspect")
	lease, err := l.Acquire(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	// One fresh observation is required before a cold wake, but repeated native
	// API readiness attempts must not repeat the expensive host observation.
	if attempts != 3 || f.count("inspect") != before+1 {
		t.Fatal("native startup did not use exactly one cold-wake observation", attempts, f.count("inspect")-before)
	}
}
func TestNoHealthResultNeedsNativeReadinessCheck(t *testing.T) {
	cfg := settings(t)
	cfg.StartupTimeoutSeconds = 1
	f := fakeInstances()
	f.startHealth = "none"
	l := lifecycle(t, cfg, f, admitted)
	if lease, err := l.Acquire(t.Context(), a); err == nil {
		lease.Close()
		t.Fatal("missing native readiness check published an unprobed engine")
	}
}
