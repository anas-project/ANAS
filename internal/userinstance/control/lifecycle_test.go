package control

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

type runtimeCall struct{ instance, action, generation string }
type fakeRuntime struct {
	mu          sync.Mutex
	state       map[string]engineRuntime.Result
	calls       []runtimeCall
	fail        map[string]bool
	lostReply   map[string]bool
	startHook   func(context.Context) error
	startHealth string
	started     chan struct{}
}

func fakeInstances() *fakeRuntime {
	f := &fakeRuntime{state: map[string]engineRuntime.Result{}, fail: map[string]bool{}, lostReply: map[string]bool{}}
	for _, id := range []string{"private-1", "private-2"} {
		f.state[id] = engineRuntime.Result{DeploymentID: "dep-001", Instance: id, State: "created", Health: "none", LimitsPrepared: true, Generation: strings.Repeat("a", 64)}
	}
	return f
}

func (f *fakeRuntime) Control(ctx context.Context, id, action, generation string, _ int64) (engineRuntime.Result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, runtimeCall{id, action, generation})
	r := f.state[id]
	fail, lost, hook := f.fail[action], f.lostReply[action], f.startHook
	f.mu.Unlock()
	if fail {
		return engineRuntime.Result{}, engineRuntime.ErrUnknown
	}
	if action != "inspect" && generation != r.Generation {
		return engineRuntime.Result{}, engineRuntime.ErrUnknown
	}
	if action == "start" && hook != nil {
		if err := hook(ctx); err != nil {
			return engineRuntime.Result{}, err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch action {
	case "start":
		r.LimitsReady = true
		r.State = "running"
		r.Health = "healthy"
		if f.startHealth != "" {
			r.Health = f.startHealth
		}
		r.Generation = strings.Repeat("b", 64)
	case "stop":
		r.LimitsReady = false
		r.State = "exited"
		r.Health = "none"
	}
	f.state[id] = r
	if action == "start" && f.started != nil {
		close(f.started)
	}
	if lost {
		return engineRuntime.Result{}, engineRuntime.ErrUnknown
	}
	return r, nil
}

func (f *fakeRuntime) count(action string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c.action == action {
			n++
		}
	}
	return n
}
func (f *fakeRuntime) set(id, state, health string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.state[id]
	r.State = state
	r.LimitsReady = state == "running"
	r.Health = health
	f.state[id] = r
}
func bindings() []Binding                    { return []Binding{{a, "private-1"}, {b, "private-2"}} }
func admitted(context.Context, string) error { return nil }
func lifecycle(t *testing.T, cfg Settings, f engineRuntime.API, admit Admission) *Lifecycle {
	t.Helper()
	l, err := NewLifecycle(t.Context(), cfg, bindings(), f, admit)
	if err != nil {
		t.Fatal(err)
	}
	return l
}
func acquire(t *testing.T, l *Lifecycle, anchor string) *Lease {
	t.Helper()
	r, err := l.Acquire(t.Context(), anchor)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func TestLifecycleConcurrentRequestsStartOneInstance(t *testing.T) {
	f := fakeInstances()
	l := lifecycle(t, settings(t), f, admitted)
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			r, err := l.Acquire(t.Context(), a)
			if err != nil {
				t.Error(err)
				return
			}
			defer r.Close()
		})
	}
	wg.Wait()
	if f.count("start") != 1 || l.Snapshot().RunningUsers != 1 {
		t.Fatal("duplicate wake or slot")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c.action == "start" && (c.instance != "private-1" || c.generation != strings.Repeat("a", 64)) {
			t.Fatal("wrong user or stale start generation")
		}
	}
}

func TestLifecycleDoesNotPublishUntilHealthIsConfirmed(t *testing.T) {
	f := fakeInstances()
	f.startHealth = "starting"
	f.started = make(chan struct{})
	l := lifecycle(t, settings(t), f, admitted)
	ready := make(chan *Lease, 1)
	failed := make(chan error, 1)
	go func() {
		r, err := l.Acquire(t.Context(), a)
		if err != nil {
			failed <- err
			return
		}
		ready <- r
	}()
	select {
	case <-f.started:
	case <-time.After(5 * time.Second):
		t.Fatal("start not observed")
	}
	select {
	case r := <-ready:
		r.Close()
		t.Fatal("unhealthy backend published")
	default:
	}
	f.set("private-1", "running", "healthy")
	select {
	case r := <-ready:
		r.Close()
	case err := <-failed:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("healthy backend not published")
	}
}

// TEST_CASES: GPD-T-005
func TestLifecycleRechecksAdmissionAfterEnginePreparation(t *testing.T) {
	f := fakeInstances()
	var allowed atomic.Bool
	allowed.Store(true)
	admit := func(context.Context, string) error {
		if !allowed.Load() {
			return ErrDenied
		}
		return nil
	}
	l, err := NewLifecycleWithEngine(t.Context(), settings(t), bindings(), f, admit, func(context.Context, string) error {
		// Revocation can arrive while the native API is applying settings.
		// Its successful response proves readiness, not continuing authority.
		allowed.Store(false)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	lease, err := l.Acquire(t.Context(), a)
	if lease != nil {
		lease.Close()
	}
	if !errors.Is(err, ErrDenied) || lease != nil {
		t.Fatal("revoked authorization published a prepared backend", err)
	}
	if l.Snapshot().RunningUsers != 1 || f.count("start") != 1 || f.count("stop") != 0 {
		t.Fatal("uncertain or ordinary session loss must not free capacity or delete background work")
	}
	if err := l.Revoke(t.Context(), a); err != nil || l.Snapshot().RunningUsers != 0 || f.count("stop") != 1 {
		t.Fatal("the independent policy-revocation stop did not confirm exit", err)
	}
}

func TestLifecycleCapacityAcrossUsersAndRecoveredUnknown(t *testing.T) {
	cfg := settings(t)
	cfg.MaxRunningUsers = 1
	f := fakeInstances()
	l := lifecycle(t, cfg, f, admitted)
	acquire(t, l, a)
	if _, err := l.Acquire(t.Context(), b); !errors.Is(err, ErrCapacity) {
		t.Fatalf("capacity bypass: %v", err)
	}
	if f.count("start") != 1 {
		t.Fatal("second user started")
	}
	// A new controller counts an unreadable instance conservatively instead
	// of assuming every registered object is stopped after restart.
	f = fakeInstances()
	f.fail["inspect"] = true
	l = lifecycle(t, cfg, f, admitted)
	if l.Snapshot().RunningUsers != 2 {
		t.Fatal("unknown recovery lost reservations")
	}
	f.mu.Lock()
	f.fail["inspect"] = false
	f.mu.Unlock()
	if err := l.Reconcile(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Acquire(t.Context(), a); !errors.Is(err, ErrCapacity) {
		t.Fatal("other unknown reservation ignored")
	}
	if err := l.Reconcile(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	acquire(t, l, a)
}

func TestLifecycleLostMutationRepliesRequireObservation(t *testing.T) {
	f := fakeInstances()
	l := lifecycle(t, settings(t), f, admitted)
	f.lostReply["start"] = true
	if _, err := l.Acquire(t.Context(), a); !errors.Is(err, engineRuntime.ErrUnknown) || l.Snapshot().RunningUsers != 1 {
		t.Fatal("lost start released reservation")
	}
	f.mu.Lock()
	f.lostReply["start"] = false
	f.mu.Unlock()
	acquire(t, l, a)
	if f.count("start") != 1 {
		t.Fatal("uncertain start blindly replayed")
	}
	f.mu.Lock()
	f.lostReply["stop"] = true
	f.mu.Unlock()
	if err := l.Revoke(t.Context(), a); !errors.Is(err, engineRuntime.ErrUnknown) || l.Snapshot().RunningUsers != 1 {
		t.Fatal("lost stop reply released reservation")
	}
	if err := l.Reconcile(t.Context(), a); err != nil || l.Snapshot().RunningUsers != 0 {
		t.Fatal("confirmed stopped did not release reservation")
	}
	if _, err := l.Acquire(t.Context(), a); !errors.Is(err, ErrDenied) {
		t.Fatal("revoked user woke after reconciliation")
	}
	if f.count("stop") != 1 {
		t.Fatal("stop was replayed")
	}
}

func TestLifecycleAdmissionRevocationAndStreamCancellation(t *testing.T) {
	f := fakeInstances()
	var allow atomic.Bool
	allow.Store(true)
	l := lifecycle(t, settings(t), f, func(context.Context, string) error {
		if !allow.Load() {
			return ErrDenied
		}
		return nil
	})
	r := acquire(t, l, a)
	other := acquire(t, l, b)
	allow.Store(false)
	if _, err := l.Acquire(t.Context(), a); !errors.Is(err, ErrDenied) {
		t.Fatal("old identity used without admission check")
	}
	if err := l.Revoke(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.Context().Done():
	default:
		t.Fatal("revoked stream remains live")
	}
	if other.Context().Err() != nil {
		t.Fatal("other user's stream canceled")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state["private-1"].State != "exited" || f.state["private-2"].State != "running" {
		t.Fatal("revocation crossed user boundary")
	}
}

func TestLifecycleRevocationCancelsPendingStart(t *testing.T) {
	f := fakeInstances()
	entered := make(chan struct{})
	f.startHook = func(ctx context.Context) error { close(entered); <-ctx.Done(); return ctx.Err() }
	l := lifecycle(t, settings(t), f, admitted)
	done := make(chan error, 1)
	go func() { _, err := l.Acquire(t.Context(), a); done <- err }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("start not entered")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := l.Revoke(ctx, a); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("revoked pending start published a lease")
		}
	case <-ctx.Done():
		t.Fatal("pending start ignored cancellation")
	}
	if l.Snapshot().RunningUsers != 0 {
		t.Fatal("stopped pending start leaked reservation")
	}
}

func TestLifecycleAdmissionChangesBeforeMutation(t *testing.T) {
	f := fakeInstances()
	var checks int
	l := lifecycle(t, settings(t), f, func(context.Context, string) error {
		checks++
		if checks > 1 {
			return ErrDenied
		}
		return nil
	})
	if _, err := l.Acquire(t.Context(), a); !errors.Is(err, ErrDenied) || f.count("start") != 0 || l.Snapshot().RunningUsers != 0 {
		t.Fatal("revoked admission still started container")
	}
}

func TestLifecycleLeasesAndEngineWorkPreventIdleStop(t *testing.T) {
	f := fakeInstances()
	l := lifecycle(t, settings(t), f, admitted)
	r := acquire(t, l, a)
	u := l.users[a]
	u.activityMu.Lock()
	u.lastRequest = time.Now().Add(-time.Hour)
	u.observationStarted = u.lastRequest
	u.activityMu.Unlock()
	idle := func(context.Context) (Work, error) { return Work{Known: true}, nil }
	d, err := l.StopIfIdle(t.Context(), a, idle)
	if err != nil || d.Stop || d.Reason != "response_inflight" || f.count("stop") != 0 {
		t.Fatal("active transfer stopped")
	}
	r.Close()
	r.Close()
	for _, work := range []Work{{Known: false}, {Known: true, Hold: "seeding_required"}, {Known: true, Hold: "background_work"}, {Hold: "background_work"}} {
		d, err = l.StopIfIdle(t.Context(), a, func(context.Context) (Work, error) { return work, nil })
		if err != nil || d.Stop {
			t.Fatal("background work stopped")
		}
	}
	d, err = l.StopIfIdle(t.Context(), a, idle)
	if err != nil || !d.Stop || l.Snapshot().RunningUsers != 0 || f.count("stop") != 1 {
		t.Fatal("idle user not stopped")
	}
	acquire(t, l, a)
	if f.count("start") != 2 {
		t.Fatal("idle-stopped user cannot wake")
	}
}

func TestLifecycleUnknownStopAndFailedHealthKeepCapacity(t *testing.T) {
	f := fakeInstances()
	f.set("private-1", "running", "unhealthy")
	l := lifecycle(t, settings(t), f, admitted)
	if _, err := l.Acquire(t.Context(), a); !errors.Is(err, ErrTransition) || l.Snapshot().RunningUsers != 1 {
		t.Fatal("unhealthy engine routed")
	}
	f.mu.Lock()
	f.fail["stop"] = true
	f.mu.Unlock()
	if err := l.Revoke(t.Context(), a); !errors.Is(err, engineRuntime.ErrUnknown) || l.Snapshot().RunningUsers != 1 {
		t.Fatal("failed stop released capacity")
	}
	f.mu.Lock()
	f.fail["stop"] = false
	f.mu.Unlock()
	if err := l.Revoke(t.Context(), a); err != nil || l.Snapshot().RunningUsers != 0 {
		t.Fatal("retry did not converge")
	}
}

func TestLifecycleAdoptsUnexpectedLiveInstanceBeforeMoreAdmission(t *testing.T) {
	cfg := settings(t)
	cfg.MaxRunningUsers = 1
	f := fakeInstances()
	l := lifecycle(t, cfg, f, admitted)
	acquire(t, l, b)
	f.set("private-1", "running", "healthy")
	// External drift is accounted even above budget. It can be stopped but
	// must not create free capacity or be hidden because the user is disabled.
	if err := l.Reconcile(t.Context(), a); err != nil || l.Snapshot().RunningUsers != 2 {
		t.Fatal("external runtime drift not counted")
	}
	if err := l.Revoke(t.Context(), a); err != nil || l.Snapshot().RunningUsers != 1 {
		t.Fatal("unbudgeted user's process not stopped")
	}
}

func TestLifecycleValidatesFrozenBindingsAndDisabledRecovery(t *testing.T) {
	cfg := settings(t)
	for _, bs := range [][]Binding{nil, {{a, "private-1"}, {a, "private-2"}}, {{a, "private-1"}, {b, "private-1"}}, {{a, "../bad"}, {b, "private-2"}}, {{a, "private-1"}, {c, "private-2"}}} {
		f := fakeInstances()
		if _, err := NewLifecycle(t.Context(), cfg, bs, f, admitted); !errors.Is(err, ErrLifecycleConfig) || f.count("inspect") != 0 {
			t.Fatal("invalid binding reached runtime")
		}
	}
	u := cfg.Users["record_a"]
	u.Enabled = false
	cfg.Users["record_a"] = u
	f := fakeInstances()
	f.set("private-1", "running", "healthy")
	l := lifecycle(t, cfg, f, admitted)
	if _, err := l.Acquire(t.Context(), a); !errors.Is(err, ErrDenied) || l.Snapshot().RunningUsers != 1 {
		t.Fatal("disabled recovered instance lost or woke")
	}
	if err := l.Revoke(t.Context(), a); err != nil || l.Snapshot().RunningUsers != 0 {
		t.Fatal("disabled recovered instance cannot stop")
	}
}

func TestLifecycleReadmissionNeedsFreshCheckAndConfirmedStop(t *testing.T) {
	f := fakeInstances()
	l := lifecycle(t, settings(t), f, admitted)
	acquire(t, l, a)
	if err := l.Readmit(t.Context(), a, admitted); !errors.Is(err, ErrTransition) {
		t.Fatal("readmission ignored live work")
	}
	if err := l.Revoke(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if err := l.Readmit(t.Context(), a, func(context.Context, string) error { return ErrDenied }); !errors.Is(err, ErrDenied) {
		t.Fatal("stale authorization cleared revocation")
	}
	if _, err := l.Acquire(t.Context(), a); !errors.Is(err, ErrDenied) {
		t.Fatal("old session resumed work")
	}
	if err := l.Readmit(t.Context(), a, admitted); err != nil {
		t.Fatal(err)
	}
	if f.count("start") != 1 {
		t.Fatal("readmission implicitly started work")
	}
	acquire(t, l, a)
}

func TestRevocationCancelsNativeIdleObservationBeforeWaitingForGate(t *testing.T) {
	cfg := settings(t)
	f := fakeInstances()
	l := lifecycle(t, cfg, f, admitted)
	a := cfg.Users["record_a"].Anchor
	lease, err := l.Acquire(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	u := l.users[a]
	u.activityMu.Lock()
	u.lastRequest = time.Now().Add(-time.Hour)
	u.observationStarted = u.lastRequest
	u.activityMu.Unlock()
	observing := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = l.StopIfIdle(t.Context(), a, func(ctx context.Context) (Work, error) { close(observing); <-ctx.Done(); return Work{}, ctx.Err() })
	}()
	<-observing
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := l.Revoke(ctx, a); err != nil {
		t.Fatal("revocation blocked behind observation", err)
	}
	<-done
	if f.count("stop") != 1 || l.Snapshot().RunningUsers != 0 {
		t.Fatal("revocation failed to stop own instance")
	}
}
func TestRecoveryWaitsFullIdleWindowWithoutFabricatingRequest(t *testing.T) {
	cfg := settings(t)
	f := fakeInstances()
	a := cfg.Users["record_a"].Anchor
	f.mu.Lock()
	v := f.state["private-1"]
	v.State = "running"
	v.Health = "healthy"
	f.state["private-1"] = v
	f.mu.Unlock()
	l := lifecycle(t, cfg, f, admitted)
	observe := func(context.Context) (Work, error) { return Work{Known: true}, nil }
	decision, err := l.StopIfIdle(t.Context(), a, observe)
	if err != nil || decision.Stop || f.count("stop") != 0 {
		t.Fatal("recovery skipped grace window")
	}
	u := l.users[a]
	u.activityMu.Lock()
	if !u.lastRequest.IsZero() {
		t.Fatal("probe became user activity")
	}
	u.observationStarted = time.Now().Add(-time.Hour)
	u.activityMu.Unlock()
	decision, err = l.StopIfIdle(t.Context(), a, observe)
	if err != nil || !decision.Stop || f.count("stop") != 1 {
		t.Fatal("recovered idle instance retained forever", decision, err)
	}
}

func TestFullAdmissionNeverStopsIdlePeer(t *testing.T) {
	cfg := settings(t)
	cfg.MaxRunningUsers = 1
	f := fakeInstances()
	l := lifecycle(t, cfg, f, admitted)
	lease, err := l.Acquire(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	u := l.users[a]
	u.activityMu.Lock()
	u.lastRequest = time.Now().Add(-time.Hour)
	u.observationStarted = u.lastRequest
	u.activityMu.Unlock()
	if _, err := l.Acquire(t.Context(), b); !errors.Is(err, ErrCapacity) || f.count("stop") != 0 {
		t.Fatalf("full admission must refuse without stopping peers: %v", err)
	}
}

func TestRegisterProvisionedSharesGateAndRetainsRevocation(t *testing.T) {
	cfg := settings(t)
	user := cfg.Users["record_a"]
	cfg.Users = map[string]User{}
	f := fakeInstances()
	id := "u-" + strings.Repeat("a", 32)
	r := f.state["private-1"]
	r.Instance = id
	f.state[id] = r
	l, err := NewLifecycle(t.Context(), cfg, nil, f, admitted)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := l.RegisterProvisioned(user, id); err != nil {
				t.Error(err)
				return
			}
			lease, err := l.Acquire(t.Context(), a)
			if err != nil {
				t.Error(err)
				return
			}
			defer lease.Close()
		}()
	}
	wg.Wait()
	if f.count("start") != 1 || !l.Ready(a) {
		t.Fatal("concurrent registration replaced a gate")
	}
	other := user
	other.Anchor = b
	if l.RegisterProvisioned(other, id) == nil || l.RegisterProvisioned(user, "u-"+strings.Repeat("b", 32)) == nil {
		t.Fatal("accepted a conflicting binding")
	}
	if err := l.Revoke(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(l.RegisterProvisioned(user, id), ErrDenied) {
		t.Fatal("registration cleared revocation")
	}
}

func TestRevocationBeforeEnrollmentOrRestore(t *testing.T) {
	cfg := settings(t)
	user := cfg.Users["record_a"]
	cfg.Users = map[string]User{}
	f := fakeInstances()
	id := "u-" + strings.Repeat("c", 32)
	l, err := NewLifecycle(t.Context(), cfg, nil, f, admitted)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Revoke(t.Context(), a); err != nil {
		t.Fatal(err)
	}
	if l.RegisterProvisioned(user, id) != ErrDenied {
		t.Fatal("late registration bypassed cutoff")
	}
	if l.Readmit(t.Context(), a, func(context.Context, string) error { return ErrDenied }) != ErrDenied {
		t.Fatal("stale session accepted")
	}
	if l.Readmit(t.Context(), a, func(ctx context.Context, anchor string) error { return l.Revoke(ctx, anchor) }) != ErrTransition {
		t.Fatal("lost concurrent cutoff")
	}
	if l.RegisterProvisioned(user, id) != ErrDenied {
		t.Fatal("newer cutoff cleared")
	}
	if err := l.Readmit(t.Context(), a, admitted); err != nil {
		t.Fatal(err)
	}
	if err := l.RegisterProvisioned(user, id); err != nil || len(f.calls) != 0 {
		t.Fatal("resume should not run an engine operation", err)
	}
}

func TestReplaceDeletedRequiresFreshRegistration(t *testing.T) {
	cfg := settings(t)
	user := cfg.Users["record_a"]
	cfg.Users = map[string]User{}
	f := fakeInstances()
	old, next := "u-"+strings.Repeat("c", 32), "u-"+strings.Repeat("d", 32)
	r := f.state["private-1"]
	r.Instance = old
	f.state[old] = r
	ctx := t.Context()
	l, err := NewLifecycle(ctx, cfg, nil, f, admitted)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.RegisterProvisioned(user, old); err != nil {
		t.Fatal(err)
	}
	lease, err := l.Acquire(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	if l.ReplaceDeleted(ctx, user, next, old) == nil || l.ReplaceDeleted(ctx, user, old, old) == nil || !l.Ready(a) {
		t.Fatal("accepted stale replacement")
	}
	if err = l.ReplaceDeleted(ctx, user, old, next); err != nil {
		t.Fatal(err)
	}
	if l.Ready(a) || len(l.ActiveAnchors()) != 0 || lease.Context().Err() == nil || l.lookup(a).instance != next {
		t.Fatal("old registration survived")
	}
	l.mu.Lock()
	l.revoked[a] = true
	l.mu.Unlock()
	if !errors.Is(l.ReplaceDeleted(ctx, user, next, old), ErrDenied) {
		t.Fatal("revocation lost")
	}
}

// TEST_CASES: GPD-T-005
func TestLifecycleRechecksRecoveredRunningEngineAfterReadinessFailure(t *testing.T) {
	f := fakeInstances()
	f.set("private-1", "running", "healthy")
	cfg := settings(t)
	cfg.MaxRunningUsers = 1
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var attempts atomic.Int32
	l, err := NewLifecycleWithEngine(t.Context(), cfg, bindings(), f, admitted, func(context.Context, string) error {
		if attempts.Add(1) == 1 {
			cancel()
			return context.Canceled
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if lease, err := l.Acquire(ctx, a); err == nil || lease != nil || l.Ready(a) {
		t.Fatal("failed readiness published route")
	}
	if _, err := l.Acquire(t.Context(), b); !errors.Is(err, ErrCapacity) {
		t.Fatal("uncertain engine lost capacity", err)
	}
	before := f.count("inspect")
	acquire(t, l, a)
	if attempts.Load() != 2 || f.count("inspect") != before+1 || f.count("start") != 0 || f.count("stop") != 0 {
		t.Fatal("expected fresh observation and preparation without mutation")
	}
}
