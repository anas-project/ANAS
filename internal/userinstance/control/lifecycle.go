package control

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

var ErrLifecycleConfig = errors.New("invalid user instance lifecycle wiring")

// Admission must check current IAM admission AND local account revocation.
// It is not satisfied by a browser-provided anchor or an old signed ID token.
type Admission func(context.Context, string) error

// EnginePreparation applies the Module's fixed application policy and confirms
// API readiness.
type EnginePreparation func(context.Context, string) error

// Binding is private wiring supplied by Core. The instance ID is opaque;
// neither configuration record names nor request headers select an instance.
type Binding struct{ Anchor, Instance string }

type managedUser struct {
	gate               chan struct{}
	instance           string
	enabled            bool
	runPolicy          string
	lastReport         time.Time // serialized by gate
	activityMu         sync.Mutex
	lastRequest        time.Time
	observationStarted time.Time
	leases             map[*Lease]context.CancelFunc
	operationCancel    context.CancelFunc
	observed           engineRuntime.Result
	verified           bool
	nextObservation    time.Time
	notify             func()
}

type Lifecycle struct {
	preferences         PreferenceAccess
	api                 engineRuntime.API
	admit               Admission
	users               map[string]*managedUser
	capacity            *Capacity
	startup, stop, idle int64
	mu                  sync.Mutex
	revoked             map[string]bool
	revocationVersion   map[string]uint64
	changes             chan struct{}
	prepare             EnginePreparation
}

// NewLifecycle inspects every registered instance before admitting traffic.
// Failed observations reserve capacity as unknown, including disabled users.
// Recovery never starts an instance. IAM admission must be wired before use.
func NewLifecycle(ctx context.Context, c Settings, bindings []Binding, api engineRuntime.API, admit Admission) (*Lifecycle, error) {
	return NewLifecycleWithEngine(ctx, c, bindings, api, admit, nil)
}

// prepare configures/checks the fixed private engine only during a wake, never
// for a steady request. Its success is scoped to the observed generation.
func NewLifecycleWithEngine(ctx context.Context, c Settings, bindings []Binding, api engineRuntime.API, admit Admission, prepare EnginePreparation) (*Lifecycle, error) {
	if c.Validate() != nil || api == nil || admit == nil || len(bindings) != len(c.Users) {
		return nil, ErrLifecycleConfig
	}
	l := &Lifecycle{api: api, admit: admit, users: map[string]*managedUser{}, revoked: map[string]bool{}, revocationVersion: map[string]uint64{}, startup: c.StartupTimeoutSeconds, stop: c.StopTimeoutSeconds, idle: c.IdleTimeoutSeconds, changes: make(chan struct{}, 1), prepare: prepare}
	seen := map[string]bool{}
	for _, b := range bindings {
		configured, exists := c.user(b.Anchor)
		if !exists || l.users[b.Anchor] != nil || !deployment.ValidManagedInstanceID(b.Instance) || seen[b.Instance] {
			return nil, ErrLifecycleConfig
		}
		seen[b.Instance] = true
		l.users[b.Anchor] = l.newUser(configured, b.Instance)
	}
	anchors := make([]string, 0, len(l.users))
	for anchor := range l.users {
		anchors = append(anchors, anchor)
	}
	sort.Strings(anchors)
	var observations []Allocation
	for _, anchor := range anchors {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		u := l.users[anchor]
		r, err := l.inspect(ctx, u)
		if err == nil {
			u.observed = r
		}
		if err == nil && r.Stopped() {
			continue
		}
		l.users[anchor].observationStarted = time.Now()
		phase := Unknown
		if err == nil && r.Ready() {
			phase = Running
		}
		configured, _ := c.user(anchor)
		observations = append(observations, Allocation{anchor, phase, configured.MemoryLimitBytes})
	}
	var err error
	l.capacity, err = NewCapacity(c, observations)
	if err != nil {
		return nil, err
	}
	return l, nil
}

func (l *Lifecycle) newUser(u User, id string) *managedUser {
	return &managedUser{gate: make(chan struct{}, 1), instance: id, enabled: u.Enabled, runPolicy: u.RunPolicy, leases: map[*Lease]context.CancelFunc{}, notify: l.changed}
}

func (l *Lifecycle) lookup(anchor string) *managedUser {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.users[anchor]
}

// RegisterProvisioned adds a newly created, stopped instance from Core. No
// traffic is admitted here. Acquire rechecks admission, runtime and health.
// Repeated replies must never replace a live gate or clear a revocation.
func (l *Lifecycle) RegisterProvisioned(u User, id string) error {
	return l.register(u, id, nil)
}

// ReplaceDeleted requires a fresh, authenticated Core registration with a
// different ID for the same owner. Missing local files alone never prove a
// container has stopped and cannot release capacity.
func (l *Lifecycle) ReplaceDeleted(ctx context.Context, u User, previous, id string) error {
	old, unlock, err := l.lock(ctx, u.Anchor)
	if err != nil {
		return err
	}
	defer unlock()
	if old.instance != previous || previous == id || ctx.Err() != nil {
		return ErrTransition
	}
	return l.register(u, id, old)
}

func (l *Lifecycle) register(u User, id string, old *managedUser) error {
	if !userinstance.ValidAnchor(u.Anchor) || !userinstance.ValidID(id) || !u.Enabled {
		return ErrLifecycleConfig
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.revoked[u.Anchor] {
		return ErrDenied
	}
	p := l.capacity
	p.mu.Lock()
	defer p.mu.Unlock()
	if !u.valid(p.budget - p.controller) {
		return ErrLifecycleConfig
	}
	current := l.users[u.Anchor]
	if old != nil && current != old {
		return ErrTransition
	}
	if old == nil && current != nil {
		if current.instance != id || p.users[u.Anchor] != u {
			return ErrLifecycleConfig
		}
		return nil
	}
	for _, other := range l.users {
		if other.instance == id {
			return ErrLifecycleConfig
		}
	}
	if old != nil {
		old.activityMu.Lock()
		for _, cancel := range old.leases {
			cancel()
		}
		old.verified = false
		old.activityMu.Unlock()
		delete(p.active, u.Anchor)
		l.changed()
	}
	p.users[u.Anchor] = u
	l.users[u.Anchor] = l.newUser(u, id)
	return nil
}

func (l *Lifecycle) lock(ctx context.Context, anchor string) (*managedUser, func(), error) {
	u := l.lookup(anchor)
	if u == nil {
		return nil, nil, ErrDenied
	}
	select {
	case u.gate <- struct{}{}:
		if l.lookup(anchor) != u {
			<-u.gate
			return nil, nil, ErrTransition
		}
		return u, func() { <-u.gate }, nil
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
}

func (l *Lifecycle) authorized(ctx context.Context, anchor string, u *managedUser) error {
	return l.checkAdmission(ctx, anchor, u, l.admit)
}
func (l *Lifecycle) checkAdmission(ctx context.Context, anchor string, u *managedUser, admit Admission) error {
	l.mu.Lock()
	blocked := l.revoked[anchor]
	l.mu.Unlock()
	if !u.enabled || blocked || admit(ctx, anchor) != nil {
		return ErrDenied
	}
	return nil
}

func (l *Lifecycle) inspect(ctx context.Context, u *managedUser) (engineRuntime.Result, error) {
	r, err := l.api.Control(ctx, u.instance, "inspect", "", l.startup)
	if err != nil || r.Instance != u.instance || !engineRuntime.ValidResult(r) {
		return engineRuntime.Result{}, engineRuntime.ErrUnknown
	}
	return r, nil
}

// Lease covers one complete proxied response, including streaming/file reads.
// The gateway must use Context for upstream I/O and defer Close. It must never
// retain a lease as an authorization credential for a later browser request.
type Lease struct {
	dashboardEndpoint, generation string
	ctx                           context.Context
	u                             *managedUser
	once                          sync.Once
}

// DashboardRoute is the immutable Core observation for this lease only.
func (r *Lease) DashboardRoute() (string, string) {
	if r == nil || r.ctx.Err() != nil {
		return "", ""
	}
	return r.dashboardEndpoint, r.generation
}

func (r *Lease) Context() context.Context { return r.ctx }
func (r *Lease) Close() {
	r.once.Do(func() {
		r.u.activityMu.Lock()
		defer r.u.activityMu.Unlock()
		if cancel, exists := r.u.leases[r]; exists {
			cancel()
			delete(r.u.leases, r)
			if r.u.notify != nil {
				r.u.notify()
			}
		}
	})
}

// Acquire serializes transitions per user and atomically registers response
// activity before releasing the idle-stop gate. Different users share only
// capacity admission. Health and fresh admission are both required; no public
// backend URL or credential is returned. The caller selects its frozen binding.
// Ready reports, without locking, waking or probing, whether the person's
// engine is currently verified. It only chooses between the cold-start page
// and the official UI; Acquire remains the authority for every request.
func (l *Lifecycle) Ready(anchor string) bool {
	u := l.lookup(anchor)
	if u == nil {
		return false
	}
	u.activityMu.Lock()
	defer u.activityMu.Unlock()
	return u.verified
}

func (l *Lifecycle) Acquire(ctx context.Context, anchor string) (*Lease, error) {
	u, unlock, err := l.lock(ctx, anchor)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := l.wake(ctx, anchor, u); err != nil {
		return nil, err
	}
	// Serialize publication with Revoke, which blocks access before waiting
	// for an outstanding runtime action to finish.
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.revoked[anchor] || ctx.Err() != nil {
		return nil, ErrDenied
	}
	leaseCtx, cancel := context.WithCancel(ctx)
	r := &Lease{ctx: leaseCtx, u: u}
	u.activityMu.Lock()
	u.lastRequest = time.Now()
	if u.verified && u.observed.Ready() {
		r.dashboardEndpoint, r.generation = u.observed.DashboardEndpoint, u.observed.Generation
	}
	u.leases[r] = cancel
	u.activityMu.Unlock()
	l.changed()
	return r, nil
}

func (l *Lifecycle) wake(ctx context.Context, anchor string, u *managedUser) error {
	ready := l.Ready(anchor)
	if l.preferences != nil && (!ready || time.Since(u.lastReport) >= time.Minute) {
		if l.authorized(ctx, anchor, u) != nil {
			return ErrDenied
		}
		action := "visit"
		if ready {
			action = "activity"
		}
		if _, err := l.preference(ctx, anchor, u, action); err != nil {
			return err
		}
		u.lastReport = time.Now()
	}
	return l.wakeWithAdmission(ctx, anchor, u, l.admit)
}
func (l *Lifecycle) wakeWithAdmission(ctx context.Context, anchor string, u *managedUser, admit Admission) error {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(l.startup)*time.Second)
	u.activityMu.Lock()
	u.operationCancel = cancel
	u.activityMu.Unlock()
	defer func() {
		cancel()
		u.activityMu.Lock()
		u.operationCancel = nil
		u.activityMu.Unlock()
	}()
	if err := l.checkAdmission(ctx, anchor, u, admit); err != nil {
		return err
	}
	u.activityMu.Lock()
	ready := u.verified
	u.activityMu.Unlock()
	if ready {
		return nil
	}
	// A cached running observation can predate a failed readiness check.
	// Reconcile unverified instances before reserving capacity so an unknown
	// slot stays occupied until we observe the actual engine again.
	r, err := l.reconcile(ctx, anchor, u)
	if err != nil {
		return err
	}
	ticket, _, err := l.capacity.Reserve(anchor)
	if err != nil {
		return err
	}
	if r.Stopped() {
		if err := l.checkAdmission(ctx, anchor, u, admit); err != nil {
			_ = l.capacity.MarkUnknown(ticket)
			_ = l.capacity.ConfirmStopped(ticket)
			return err
		}
		generation := r.Generation
		l.Invalidate(anchor)
		r, err = l.api.Control(ctx, u.instance, "start", generation, l.startup)
		if err != nil {
			// Even a denied or timed-out mutation may have reached the runtime.
			_ = l.capacity.MarkUnknown(ticket)
			return engineRuntime.ErrUnknown
		}
		if r.Instance != u.instance || !engineRuntime.ValidResult(r) {
			_ = l.capacity.MarkUnknown(ticket)
			return engineRuntime.ErrUnknown
		}
	}
	delay := 100 * time.Millisecond
	for {
		if err := l.checkAdmission(ctx, anchor, u, admit); err != nil {
			_ = l.capacity.MarkUnknown(ticket)
			return err
		}
		if r.Ready() && ((l.prepare == nil && r.Health == "healthy") || (l.prepare != nil && l.prepare(ctx, anchor) == nil)) {
			// Applying native settings can involve network I/O. A healthy reply
			// does not preserve the authorization that preceded that I/O. Recheck
			// before publishing; retain the slot until exit is actually confirmed.
			if err := l.checkAdmission(ctx, anchor, u, admit); err != nil {
				_ = l.capacity.MarkUnknown(ticket)
				return err
			}
			if err := l.capacity.confirmRunning(ticket); err != nil {
				return err
			}
			u.activityMu.Lock()
			u.observed = r
			u.verified = true
			u.observationStarted = time.Now()
			u.activityMu.Unlock()
			l.changed()
			return nil
		}
		if r.Stopped() || r.State == "dead" || r.State == "removing" || r.Health == "unhealthy" {
			_ = l.capacity.MarkUnknown(ticket)
			// Exit is the only observation that can release a failed startup.
			if r.Stopped() {
				_ = l.capacity.ConfirmStopped(ticket)
			}
			return engineRuntime.ErrUnknown
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			_ = l.capacity.MarkUnknown(ticket)
			return engineRuntime.ErrUnknown
		case <-timer.C:
		}
		delay = min(time.Second, delay*2)
		// With no Docker healthcheck, the bounded wake waits on the native API.
		// It does not repeatedly run the complete host observation path.
		if r.Ready() {
			continue
		}
		r, err = l.inspect(ctx, u)
		if err != nil {
			_ = l.capacity.MarkUnknown(ticket)
			return engineRuntime.ErrUnknown
		}
	}
}

func (l *Lifecycle) reconcile(ctx context.Context, anchor string, u *managedUser) (engineRuntime.Result, error) {
	ticket, active := l.capacity.ReservationForStop(anchor)
	l.Invalidate(anchor)
	r, err := l.inspect(ctx, u)
	if err != nil {
		if !active {
			ticket, _ = l.capacity.trackObserved(anchor)
		}
		_ = l.capacity.MarkUnknown(ticket)
		return engineRuntime.Result{}, engineRuntime.ErrUnknown
	}
	u.activityMu.Lock()
	u.observed = r
	u.activityMu.Unlock()
	if r.Stopped() {
		if !active {
			return r, nil
		}
		_ = l.capacity.MarkUnknown(ticket)
		return r, l.capacity.ConfirmStopped(ticket)
	}
	if !active {
		ticket, err = l.capacity.trackObserved(anchor)
		if err != nil {
			return r, err
		}
	}
	if r.Ready() {
		return r, l.capacity.confirmRunning(ticket)
	}
	_ = l.capacity.MarkUnknown(ticket)
	return r, ErrTransition
}

// Reconcile resolves an uncertain outcome without replaying a mutation.
func (l *Lifecycle) Reconcile(ctx context.Context, anchor string) error {
	u, unlock, err := l.lock(ctx, anchor)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = l.reconcile(ctx, anchor, u)
	return err
}

// Revoke immediately prevents further wakes in this controller, then stops
// only this user's registered instance. The IAM/session layer must durably
// revoke access and cancel open streams BEFORE calling this method. Ordinary
// logout must not call Revoke. Readmission uses an explicit fresh-check action;
// an ordinary old request cannot clear the stop latch.
func (l *Lifecycle) Revoke(ctx context.Context, anchor string) error {
	l.mu.Lock()
	if !userinstance.ValidAnchor(anchor) {
		l.mu.Unlock()
		return ErrDenied
	}
	l.revoked[anchor] = true
	l.revocationVersion[anchor]++
	u := l.users[anchor]
	if u == nil {
		// During initial provisioning or restore Core can only create a
		// stopped container. Block its late registration until fresh consent.
		l.mu.Unlock()
		return nil
	}
	u.activityMu.Lock()
	for _, cancel := range u.leases {
		cancel()
	}
	if u.operationCancel != nil {
		u.operationCancel()
	}
	u.activityMu.Unlock()
	l.mu.Unlock()
	u, unlock, err := l.lock(ctx, anchor)
	if err != nil {
		return err
	}
	defer unlock()
	return l.stopUser(ctx, anchor, u)
}

func (l *Lifecycle) stopUser(ctx context.Context, anchor string, u *managedUser) error {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(l.stop)*time.Second)
	defer cancel()
	ticket, active := l.capacity.ReservationForStop(anchor)
	u.activityMu.Lock()
	r := u.observed
	u.activityMu.Unlock()
	var err error
	if !engineRuntime.ValidResult(r) {
		r, err = l.inspect(ctx, u)
	}
	if err != nil {
		if !active {
			ticket, _ = l.capacity.trackObserved(anchor)
		}
		_ = l.capacity.MarkUnknown(ticket)
		return engineRuntime.ErrUnknown
	}
	if r.Stopped() {
		u.activityMu.Lock()
		u.observed = r
		u.verified = false
		u.activityMu.Unlock()
		if active {
			_ = l.capacity.MarkUnknown(ticket)
			return l.capacity.ConfirmStopped(ticket)
		}
		return nil
	}
	if !active {
		ticket, err = l.capacity.trackObserved(anchor)
		if err != nil {
			return err
		}
	}
	if err := l.capacity.BeginStop(ticket); err != nil {
		return err
	}
	generation := r.Generation
	l.Invalidate(anchor)
	r, err = l.api.Control(ctx, u.instance, "stop", generation, l.stop)
	if err != nil || r.Instance != u.instance || !engineRuntime.ValidResult(r) || !r.Stopped() {
		_ = l.capacity.MarkUnknown(ticket)
		return engineRuntime.ErrUnknown
	}
	u.activityMu.Lock()
	u.observed = r
	u.activityMu.Unlock()
	l.changed()
	return l.capacity.ConfirmStopped(ticket)
}

// StopIfIdle samples trusted engine/request activity while holding the same
// per-user gate as Wake. A browser cannot submit an idle assertion. The gateway
// must retain its response leases until streams and file transfers close.
func (l *Lifecycle) StopIfIdle(ctx context.Context, anchor string, observe func(context.Context) (Work, error)) (IdleDecision, error) {
	u, unlock, err := l.lock(ctx, anchor)
	if err != nil {
		return IdleDecision{}, err
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(ctx, time.Duration(l.stop)*time.Second)
	u.activityMu.Lock()
	u.operationCancel = cancel
	u.activityMu.Unlock()
	defer func() { cancel(); u.activityMu.Lock(); u.operationCancel = nil; u.activityMu.Unlock() }()
	switch u.runPolicy {
	case "always":
		return IdleDecision{Reason: "always"}, nil
	case "idle":
		observe = func(context.Context) (Work, error) { return Work{Known: true}, nil }
	}
	if observe == nil {
		return IdleDecision{Reason: "work_unknown"}, nil
	}
	u.activityMu.Lock()
	a := Activity{LastAuthenticatedRequest: u.lastRequest, ObservationStartedAt: u.observationStarted, InflightResponses: int64(len(u.leases)), Work: Work{Known: true}}
	u.activityMu.Unlock()
	if d := EvaluateIdle(time.Now(), time.Duration(l.idle)*time.Second, a); !d.Stop {
		return d, nil
	}
	// Busy/unknown work is revisited no sooner than another full idle window.
	// This is a candidate-only fallback for native versions without full events.
	u.activityMu.Lock()
	u.nextObservation = time.Now().Add(time.Duration(l.idle) * time.Second)
	u.activityMu.Unlock()
	work, err := observe(ctx)
	if err != nil {
		return IdleDecision{Reason: "work_unknown"}, nil
	}
	// Request activity belongs to this lifecycle object, never to the engine.
	// Recovery starts a fresh grace window without fabricating a user request.
	u.activityMu.Lock()
	a = Activity{LastAuthenticatedRequest: u.lastRequest, ObservationStartedAt: u.observationStarted, InflightResponses: int64(len(u.leases)), Work: work}
	u.activityMu.Unlock()
	d := EvaluateIdle(time.Now(), time.Duration(l.idle)*time.Second, a)
	if !d.Stop {
		return d, nil
	}
	if err := l.stopUser(ctx, anchor, u); err != nil {
		return IdleDecision{Reason: "stop_unconfirmed"}, err
	}
	return d, nil
}

func (l *Lifecycle) Snapshot() CapacitySnapshot { return l.capacity.Snapshot() }

func (l *Lifecycle) ActiveAnchors() []string { return l.capacity.ActiveAnchors() }

// Readmit clears only an unchanged local stop latch after the authenticated
// caller explicitly resumes. It never starts a container or a task. The fresh
// check must validate the new OIDC session against the durable policy cutoff;
// the ordinary acquisition check deliberately still rejects resume_required.
func (l *Lifecycle) Readmit(ctx context.Context, anchor string, fresh Admission) error {
	if !userinstance.ValidAnchor(anchor) || fresh == nil {
		return ErrDenied
	}
	l.mu.Lock()
	absent, observed := l.users[anchor] == nil, l.revocationVersion[anchor]
	l.mu.Unlock()
	if absent {
		// The durable policy can outlive a gateway process and its in-memory latch.
		if ctx.Err() != nil || fresh(ctx, anchor) != nil {
			return ErrDenied
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.users[anchor] != nil || l.revocationVersion[anchor] != observed {
			return ErrTransition
		}
		delete(l.revoked, anchor)
		return nil
	}

	u, unlock, err := l.lock(ctx, anchor)
	if err != nil {
		return err
	}
	defer unlock()
	if !u.enabled {
		return ErrDenied
	}
	l.mu.Lock()
	version := l.revocationVersion[anchor]
	l.mu.Unlock()
	if fresh(ctx, anchor) != nil {
		return ErrDenied
	}
	if _, err := l.reconcile(ctx, anchor, u); err != nil {
		return err
	}
	if _, active := l.capacity.ReservationForStop(anchor); active {
		return ErrTransition
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.revocationVersion[anchor] != version {
		return ErrTransition
	}
	delete(l.revoked, anchor)
	return nil
}

// Invalidate is called on a real backend failure, not by a periodic probe.
// Capacity remains reserved until an explicit observation confirms exit.
func (l *Lifecycle) Invalidate(anchor string) {
	if u := l.lookup(anchor); u != nil {
		u.activityMu.Lock()
		u.verified = false
		u.observed = engineRuntime.Result{}
		u.activityMu.Unlock()
		l.changed()
	}
}
func (l *Lifecycle) Generation(anchor string) string {
	if u := l.lookup(anchor); u != nil {
		u.activityMu.Lock()
		defer u.activityMu.Unlock()
		return u.observed.Generation
	}
	return ""
}
func (l *Lifecycle) changed() {
	select {
	case l.changes <- struct{}{}:
	default:
	}
}
func (l *Lifecycle) Changes() <-chan struct{} { return l.changes }

// IdleDelay schedules only instances that could become idle. In-flight
// responses wait for Close, rather than waking a periodic scanner.
func (l *Lifecycle) idleAt(anchor string) time.Time {
	u := l.lookup(anchor)
	if u == nil || !u.enabled {
		return time.Time{}
	}
	u.activityMu.Lock()
	defer u.activityMu.Unlock()
	if u.runPolicy == "always" || len(u.leases) > 0 {
		return time.Time{}
	}
	reference := u.lastRequest
	if u.observationStarted.After(reference) {
		reference = u.observationStarted
	}
	if reference.IsZero() {
		return time.Time{}
	}
	due := reference.Add(time.Duration(l.idle) * time.Second)
	if u.nextObservation.After(due) {
		due = u.nextObservation
	}
	return due
}
func (l *Lifecycle) IdleDue(anchor string, now time.Time) bool {
	due := l.idleAt(anchor)
	return !due.IsZero() && !due.After(now)
}
func (l *Lifecycle) IdleDelay(now time.Time) (time.Duration, bool) {
	var next time.Time
	for _, anchor := range l.ActiveAnchors() {
		due := l.idleAt(anchor)
		if !due.IsZero() && (next.IsZero() || due.Before(next)) {
			next = due
		}
	}
	if next.IsZero() {
		return 0, false
	}
	return max(time.Duration(0), next.Sub(now)), true
}
