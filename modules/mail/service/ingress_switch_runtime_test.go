// TEST_CASES: MAILMOD-T-120
package main

// MAILMOD-T-120 reservation: new controlled controller/publication contracts.
// These tests do not run PostgreSQL, Core, LDAP, a source, or a provider.

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

var switchReviewUnknown = errors.New("controlled acknowledgement unavailable")

func switchReviewOperation(ch string) string { return "verify-" + strings.Repeat(ch, 32) }
func switchReviewView() store.IngressSwitchView {
	return store.IngressSwitchView{OperationID: switchReviewOperation("a"), Version: 1,
		FromSource: "11111111-1111-4111-8111-111111111111", FromGeneration: "22222222-2222-4222-8222-222222222222",
		TargetSource: "33333333-3333-4333-8333-333333333333", TargetGeneration: "44444444-4444-4444-8444-444444444444",
		State: "pending", Children: []store.IngressSwitchChildView{{Address: "selected@example.test", State: "target-local-pending", Steps: []store.IngressSwitchStepView{}}}}
}
func switchReviewCopyView(v store.IngressSwitchView) store.IngressSwitchView {
	v.Children = append([]store.IngressSwitchChildView{}, v.Children...)
	for i := range v.Children {
		v.Children[i].Steps = append([]store.IngressSwitchStepView{}, v.Children[i].Steps...)
	}
	return v
}
func switchReviewRequest(v store.IngressSwitchView) store.IngressSwitchRequest {
	return store.IngressSwitchRequest{OperationID: v.OperationID, FromSource: v.FromSource, FromGeneration: v.FromGeneration, TargetSource: v.TargetSource, TargetGeneration: v.TargetGeneration, Addresses: []string{v.Children[0].Address}}
}
func switchReviewStep(v store.IngressSwitchView) store.IngressSwitchStepRequest {
	return store.IngressSwitchStepRequest{OperationID: v.OperationID, Version: v.Version, Address: v.Children[0].Address, Action: "target-local", StepOperationID: switchReviewOperation("b")}
}
func switchReviewClaim(v store.IngressSwitchView) store.IngressSwitchClaim {
	now := time.Now().UTC()
	return store.IngressSwitchClaim{OperationID: v.OperationID, StepOperationID: switchReviewOperation("b"),
		RequestID: "55555555-5555-4555-8555-555555555555", StepID: "66666666-6666-4666-8666-666666666666", ChildID: "77777777-7777-4777-8777-777777777777", Version: 2,
		FromSource: v.FromSource, FromGeneration: v.FromGeneration, TargetSource: v.TargetSource, TargetGeneration: v.TargetGeneration,
		SourceID: v.TargetSource, Generation: v.TargetGeneration, Action: "target-local", Target: store.IngressRoute{Address: v.Children[0].Address}, StartedAt: now, LeaseUntil: now.Add(store.IngressSwitchActionWindow("target-local")), LeaseToken: "88888888-8888-4888-8888-888888888888"}
}

type switchReviewCounts struct {
	reads, starts, prepares, authorizes, finishes, failures int
	reason                                                  string
}
type switchReviewData struct {
	mu                                  sync.Mutex
	view                                store.IngressSwitchView
	claim                               store.IngressSwitchClaim
	counts                              switchReviewCounts
	missing                             bool
	duplicate                           bool
	prepareErr, authorizeErr, finishErr error
	prepareBarrier                      func(context.Context) error
	failureBarrier                      func(context.Context)
}

func newSwitchReviewData() *switchReviewData {
	v := switchReviewView()
	return &switchReviewData{view: v, claim: switchReviewClaim(v)}
}
func (s *switchReviewData) snapshot() switchReviewCounts {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts
}
func (s *switchReviewData) StartIngressSwitch(ctx context.Context, a store.SetupVerificationAuthority, r store.IngressSwitchRequest, d store.IngressSwitchDeployment) (store.IngressSwitchView, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts.starts++
	s.missing = false
	return switchReviewCopyView(s.view), true, nil
}
func (s *switchReviewData) PrepareIngressSwitchStep(ctx context.Context, a store.SetupVerificationAuthority, r store.IngressSwitchStepRequest, d store.IngressSwitchDeployment) (store.IngressSwitchClaim, store.IngressSwitchView, bool, error) {
	s.mu.Lock()
	s.counts.prepares++
	barrier := s.prepareBarrier
	s.mu.Unlock()
	if barrier != nil {
		if err := barrier(ctx); err != nil {
			return store.IngressSwitchClaim{}, store.IngressSwitchView{}, false, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// A commit-unknown case deliberately leaves the row visible, while returning
	// an error. The controller must not turn that row into an executable replay.
	s.view.Children[0].Steps = []store.IngressSwitchStepView{{OperationID: r.StepOperationID, ID: s.claim.StepID, Action: r.Action, State: "prepared"}}
	s.view.Version = 2
	return s.claim, switchReviewCopyView(s.view), !s.duplicate, s.prepareErr
}
func (s *switchReviewData) AuthorizeIngressSwitchStep(ctx context.Context, c store.IngressSwitchClaim, d store.IngressSwitchDeployment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts.authorizes++
	return s.authorizeErr
}
func (s *switchReviewData) FinishIngressSwitchStep(ctx context.Context, c store.IngressSwitchClaim, r store.IngressSwitchExternalResult, d store.IngressSwitchDeployment) (store.IngressSwitchView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts.finishes++
	return switchReviewCopyView(s.view), s.finishErr
}
func (s *switchReviewData) FailIngressSwitchStep(ctx context.Context, c store.IngressSwitchClaim, reason string) error {
	s.mu.Lock()
	s.counts.failures++
	s.counts.reason = reason
	barrier := s.failureBarrier
	s.mu.Unlock()
	if barrier != nil {
		barrier(ctx)
	}
	return nil
}
func (s *switchReviewData) IngressSwitch(ctx context.Context, a store.SetupVerificationAuthority, op string) (store.IngressSwitchView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts.reads++
	if s.missing {
		return store.IngressSwitchView{}, store.ErrIngressSwitchNotFound
	}
	return switchReviewCopyView(s.view), nil
}
func (s *switchReviewData) IngressSwitchHistory(ctx context.Context, a store.SetupVerificationAuthority) ([]store.IngressSwitchView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts.reads++
	return []store.IngressSwitchView{switchReviewCopyView(s.view)}, nil
}

type switchReviewDriver struct {
	mu             sync.Mutex
	calls, effects int
	deadlineEqual  bool
	err            error
	barrier        func(context.Context) error
}

func (d *switchReviewDriver) ExecuteIngressSwitchStep(ctx context.Context, c store.IngressSwitchClaim, authorize func(context.Context) error) (store.IngressSwitchExternalResult, error) {
	d.mu.Lock()
	d.calls++
	deadline, ok := ctx.Deadline()
	d.deadlineEqual = ok && deadline.Equal(c.LeaseUntil)
	d.mu.Unlock()
	if err := authorize(ctx); err != nil {
		return store.IngressSwitchExternalResult{}, err
	}
	d.mu.Lock()
	d.effects++
	barrier, err := d.barrier, d.err
	d.mu.Unlock()
	if barrier != nil {
		if e := barrier(ctx); e != nil {
			return store.IngressSwitchExternalResult{}, e
		}
	}
	if err != nil {
		return store.IngressSwitchExternalResult{}, err
	}
	return store.IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, StartedAt: c.StartedAt, CheckedAt: time.Now().UTC()}, nil
}
func (d *switchReviewDriver) snapshot() (int, int, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.calls, d.effects, d.deadlineEqual
}
func switchReviewWait(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("controlled synchronization did not finish")
	}
}
func switchReviewJoin(t *testing.T, s *ingressSwitchService) {
	t.Helper()
	done := make(chan struct{})
	go func() { s.workers.Wait(); close(done) }()
	switchReviewWait(t, done)
}

func TestIngressSwitchRuntimeOnceAndUnknown(t *testing.T) {
	cases := []struct {
		name                                                                      string
		duplicate                                                                 bool
		prepareErr, authorizeErr, finishErr, driverErr                            error
		denyCheck, failObserve                                                    int64
		wantCreated, wantError                                                    bool
		wantPrepare, wantDriver, wantEffects, wantAuthorize, wantFinish, wantFail int
	}{
		{name: "complete-once", wantCreated: true, wantPrepare: 1, wantDriver: 1, wantEffects: 1, wantAuthorize: 1, wantFinish: 1},
		{name: "prepare-raced-duplicate", duplicate: true, wantPrepare: 1},
		{name: "commit-unknown-no-dispatch", prepareErr: switchReviewUnknown, wantError: true, wantPrepare: 1},
		{name: "initial-observation-refused", failObserve: 1, wantError: true},
		{name: "authority-lost-before-prepare", denyCheck: 1, wantError: true},
		{name: "authority-lost-before-driver", denyCheck: 2, wantCreated: true, wantPrepare: 1, wantFail: 1},
		{name: "authority-lost-before-effect-observation", denyCheck: 3, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantFail: 1},
		{name: "authority-lost-after-effect-observation", denyCheck: 4, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantFail: 1},
		{name: "effect-observation-refused", failObserve: 2, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantFail: 1},
		{name: "durable-authorization-refused", authorizeErr: store.ErrIngressSwitchConflict, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantAuthorize: 1, wantFail: 1},
		{name: "driver-outcome-unknown", driverErr: switchReviewUnknown, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantEffects: 1, wantAuthorize: 1, wantFail: 1},
		{name: "authority-lost-after-effect", denyCheck: 5, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantEffects: 1, wantAuthorize: 1, wantFail: 1},
		{name: "post-effect-observation-refused", failObserve: 3, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantEffects: 1, wantAuthorize: 1, wantFail: 1},
		{name: "authority-lost-after-final-observation", denyCheck: 6, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantEffects: 1, wantAuthorize: 1, wantFail: 1},
		{name: "finish-acknowledgement-unknown", finishErr: switchReviewUnknown, wantCreated: true, wantPrepare: 1, wantDriver: 1, wantEffects: 1, wantAuthorize: 1, wantFinish: 1, wantFail: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := newSwitchReviewData()
			data.duplicate = tc.duplicate
			data.prepareErr = tc.prepareErr
			data.authorizeErr = tc.authorizeErr
			data.finishErr = tc.finishErr
			driver := &switchReviewDriver{err: tc.driverErr}
			var observed, checked atomic.Int64
			observer := func(ctx context.Context, f, fg, to, tg string) (store.IngressSwitchDeployment, func(), error) {
				if observed.Add(1) == tc.failObserve {
					return store.IngressSwitchDeployment{}, nil, store.ErrIngressSwitchConflict
				}
				return store.IngressSwitchDeployment{}, func() {}, nil
			}
			check := func(ctx context.Context) error {
				if e := ctx.Err(); e != nil {
					return e
				}
				if checked.Add(1) == tc.denyCheck {
					return store.ErrAdmissionGroupUnknown
				}
				return nil
			}
			s := newIngressSwitchService(context.Background(), data, observer, driver)
			t.Cleanup(s.close)
			input := switchReviewStep(data.view)
			_, created, err := s.Step(context.Background(), store.SetupVerificationAuthority{}, input, check)
			if created != tc.wantCreated || (err != nil) != tc.wantError {
				t.Fatalf("Step dispatch/error mismatch: created=%v error=%v", created, err != nil)
			}
			switchReviewJoin(t, s)
			counts := data.snapshot()
			calls, effects, deadlineEqual := driver.snapshot()
			if counts.prepares != tc.wantPrepare || calls != tc.wantDriver || effects != tc.wantEffects || counts.authorizes != tc.wantAuthorize || counts.finishes != tc.wantFinish || counts.failures != tc.wantFail {
				t.Fatalf("counts mismatch: prepare=%d driver=%d effects=%d authorize=%d finish=%d fail=%d", counts.prepares, calls, effects, counts.authorizes, counts.finishes, counts.failures)
			}
			if calls > 0 && !deadlineEqual {
				t.Fatal("worker replaced the original persisted deadline")
			}
			if tc.prepareErr != nil || tc.wantCreated || tc.duplicate {
				beforeObserve := observed.Load()
				before := data.snapshot()
				beforeCalls, beforeEffects, _ := driver.snapshot()
				_, again, e := s.Step(context.Background(), store.SetupVerificationAuthority{}, input, func(context.Context) error { return nil })
				after := data.snapshot()
				afterCalls, afterEffects, _ := driver.snapshot()
				if e != nil || again || observed.Load() != beforeObserve || after.prepares != before.prepares || after.failures != before.failures || afterCalls != beforeCalls || afterEffects != beforeEffects {
					t.Fatal("original operation replay dispatched, observed, or changed failure state")
				}
			}
		})
	}
	t.Run("observation-lock-held-through-the-store-write", func(t *testing.T) {
		// The coordinator probes under the same lock and advances the probe
		// version; a probe between the observation and the store write would
		// make the store refuse the deployment as changed.
		data := newSwitchReviewData()
		driver := &switchReviewDriver{}
		var probe sync.Mutex
		var unlocked atomic.Int64
		observer := func(context.Context, string, string, string, string) (store.IngressSwitchDeployment, func(), error) {
			if !probe.TryLock() {
				return store.IngressSwitchDeployment{}, nil, store.ErrIngressSwitchRequired
			}
			return store.IngressSwitchDeployment{}, sync.OnceFunc(func() { unlocked.Add(1); probe.Unlock() }), nil
		}
		var heldAtPrepare atomic.Bool
		data.prepareBarrier = func(context.Context) error {
			if probe.TryLock() {
				probe.Unlock()
			} else {
				heldAtPrepare.Store(true)
			}
			return nil
		}
		s := newIngressSwitchService(context.Background(), data, observer, driver)
		check := func(ctx context.Context) error { return ctx.Err() }
		if _, created, e := s.Step(context.Background(), store.SetupVerificationAuthority{}, switchReviewStep(data.view), check); e != nil || !created {
			t.Fatalf("step not created: %v", e)
		}
		s.close()
		if !heldAtPrepare.Load() {
			t.Fatal("observation lock released before the step was prepared")
		}
		if !probe.TryLock() {
			t.Fatal("observation lock never released")
		}
		probe.Unlock()
		if unlocked.Load() < 1 {
			t.Fatal("step observation did not release")
		}
	})
	t.Run("existing-start-and-history-never-observe-or-dispatch", func(t *testing.T) {
		data := newSwitchReviewData()
		driver := &switchReviewDriver{}
		var observations atomic.Int64
		s := newIngressSwitchService(context.Background(), data, func(context.Context, string, string, string, string) (store.IngressSwitchDeployment, func(), error) {
			observations.Add(1)
			return store.IngressSwitchDeployment{}, func() {}, nil
		}, driver)
		defer s.close()
		input := switchReviewRequest(data.view)
		check := func(context.Context) error { return nil }
		if _, created, e := s.Start(context.Background(), store.SetupVerificationAuthority{}, input, check); e != nil || created {
			t.Fatal("matching existing start did not remain a read")
		}
		input.Addresses[0] = "different@example.test"
		if _, created, e := s.Start(context.Background(), store.SetupVerificationAuthority{}, input, check); !errors.Is(e, store.ErrIngressSwitchConflict) || created {
			t.Fatal("changed fixed selection was not refused")
		}
		if _, e := s.Read(context.Background(), store.SetupVerificationAuthority{}, data.view.OperationID); e != nil {
			t.Fatal(e)
		}
		if _, e := s.History(context.Background(), store.SetupVerificationAuthority{}); e != nil {
			t.Fatal(e)
		}
		if _, created, e := s.Step(context.Background(), store.SetupVerificationAuthority{}, store.IngressSwitchStepRequest{OperationID: data.view.OperationID, Version: 1, Address: data.view.Children[0].Address, Action: "reconcile", StepOperationID: switchReviewOperation("b")}, check); !errors.Is(e, store.ErrIngressSwitchRequired) || created {
			t.Fatal("unwired reconcile did not fail closed")
		}
		counts := data.snapshot()
		calls, _, _ := driver.snapshot()
		if observations.Load() != 0 || counts.starts != 0 || counts.prepares != 0 || calls != 0 {
			t.Fatal("read-only path invoked host/preparation/driver")
		}
	})
}

func TestIngressSwitchRuntimeCloseOrdering(t *testing.T) {
	t.Run("close-before-acknowledged-prepare-cannot-add-worker", func(t *testing.T) {
		data := newSwitchReviewData()
		entered, release := make(chan struct{}), make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(release) })
		data.prepareBarrier = func(ctx context.Context) error {
			close(entered)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		driver := &switchReviewDriver{}
		s := newIngressSwitchService(context.Background(), data, func(context.Context, string, string, string, string) (store.IngressSwitchDeployment, func(), error) {
			return store.IngressSwitchDeployment{}, func() {}, nil
		}, driver)
		t.Cleanup(s.close)
		type response struct {
			created bool
			err     error
		}
		returned := make(chan response, 1)
		go func() {
			_, created, e := s.Step(context.Background(), store.SetupVerificationAuthority{}, switchReviewStep(data.view), func(context.Context) error { return nil })
			returned <- response{created, e}
		}()
		switchReviewWait(t, entered)
		s.close()
		releaseOnce.Do(func() { close(release) })
		var got response
		select {
		case got = <-returned:
		case <-time.After(5 * time.Second):
			t.Fatal("prepared request did not finish after close")
		}
		if got.created || !errors.Is(got.err, store.ErrIngressSwitchRequired) {
			t.Fatal("closed service accepted a new worker")
		}
		switchReviewJoin(t, s)
		counts := data.snapshot()
		calls, effects, _ := driver.snapshot()
		if calls != 0 || effects != 0 || counts.failures != 1 || counts.reason != "external-unavailable" || len(s.slots) != 0 {
			t.Fatal("closed claim was not settled once without dispatch")
		}
	})
	t.Run("close-waits-for-live-worker-and-bounded-failure-tail", func(t *testing.T) {
		data := newSwitchReviewData()
		running, failed, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(release) })
		driver := &switchReviewDriver{barrier: func(ctx context.Context) error { close(running); <-ctx.Done(); return ctx.Err() }}
		var tailBound atomic.Bool
		data.failureBarrier = func(ctx context.Context) {
			tailBound.Store(switchReviewBound(ctx, 3*time.Second) && ctx.Err() == nil)
			close(failed)
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		s := newIngressSwitchService(context.Background(), data, func(context.Context, string, string, string, string) (store.IngressSwitchDeployment, func(), error) {
			return store.IngressSwitchDeployment{}, func() {}, nil
		}, driver)
		t.Cleanup(s.close)
		check := func(ctx context.Context) error { return ctx.Err() }
		if _, created, e := s.Step(context.Background(), store.SetupVerificationAuthority{}, switchReviewStep(data.view), check); e != nil || !created {
			t.Fatal("initial claim was not accepted")
		}
		switchReviewWait(t, running)
		before := data.snapshot()
		calls, _, _ := driver.snapshot()
		if _, again, e := s.Step(context.Background(), store.SetupVerificationAuthority{}, switchReviewStep(switchReviewView()), check); e != nil || again {
			t.Fatal("in-flight duplicate did not stay read-only")
		}
		after := data.snapshot()
		afterCalls, _, _ := driver.snapshot()
		if before.prepares != after.prepares || calls != afterCalls {
			t.Fatal("in-flight duplicate enqueued again")
		}
		closed := make(chan struct{})
		go func() { s.close(); close(closed) }()
		switchReviewWait(t, failed)
		select {
		case <-closed:
			t.Fatal("close returned before worker failure tail")
		default:
		}
		releaseOnce.Do(func() { close(release) })
		switchReviewWait(t, closed)
		counts := data.snapshot()
		if counts.failures != 1 || counts.finishes != 0 || !tailBound.Load() || len(s.slots) != 0 {
			t.Fatal("worker cleanup did not preserve bounded once-only failure")
		}
	})
}

func switchReviewBound(ctx context.Context, maximum time.Duration) bool {
	d, ok := ctx.Deadline()
	remaining := time.Until(d)
	return ok && remaining > 0 && remaining <= maximum
}
func switchReviewCopyBinding(v *application.MailVerificationPublicBinding) *application.MailVerificationPublicBinding {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out *application.MailVerificationPublicBinding
	if err = json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}
func switchReviewCopyClaim(v store.IngressPublicationClaim) store.IngressPublicationClaim {
	v.Binding = switchReviewCopyBinding(v.Binding)
	return v
}

type switchReviewPublication struct {
	first, after                     []store.IngressPublicationClaim
	result                           application.MailPublicationBindingResult
	hostErr, recordErr               error
	firstErr, afterErr               error
	reads, hosts, records, failures  int
	allDBBound, hostBound, tailAlive bool
	request                          application.MailPublicationBindingRequest
	recordedAt                       time.Time
	original                         store.IngressPublicationClaim
	failureClaim                     store.IngressPublicationClaim
	failureReason                    string
	afterMutation                    func(*store.IngressPublicationClaim)
	hostHook                         func()
}

func (p *switchReviewPublication) IngressPublicationClaims(ctx context.Context) ([]store.IngressPublicationClaim, error) {
	p.reads++
	p.allDBBound = p.allDBBound && switchReviewBound(ctx, 3*time.Second)
	values, err := p.first, p.firstErr
	if p.reads > 1 {
		values, err = p.after, p.afterErr
	}
	out := make([]store.IngressPublicationClaim, len(values))
	for i, v := range values {
		out[i] = switchReviewCopyClaim(v)
	}
	return out, err
}
func (p *switchReviewPublication) RecordIngressPublicationObservation(ctx context.Context, c store.IngressPublicationClaim, r application.MailPublicationBindingResult) error {
	p.records++
	p.allDBBound = p.allDBBound && switchReviewBound(ctx, 3*time.Second)
	p.recordedAt = r.CheckedAt
	if p.recordErr != nil {
		return p.recordErr
	}
	next := switchReviewCopyClaim(c)
	next.ProbeVersion++
	if p.afterMutation != nil {
		p.afterMutation(&next)
	}
	p.after = []store.IngressPublicationClaim{next}
	return nil
}
func (p *switchReviewPublication) FailIngressPublicationObservation(ctx context.Context, c store.IngressPublicationClaim, reason string) error {
	p.failures++
	p.tailAlive = ctx.Err() == nil && switchReviewBound(ctx, 3*time.Second)
	p.failureClaim = c
	p.failureReason = reason
	return nil
}
func (p *switchReviewPublication) ObserveMailPublicationBinding(ctx context.Context, r application.MailPublicationBindingRequest) (application.MailPublicationBindingResult, error) {
	p.hosts++
	p.hostBound = switchReviewBound(ctx, 25*time.Second)
	p.request = r
	if p.hostHook != nil {
		p.hostHook()
	}
	return p.result, p.hostErr
}
func switchReviewPublicationFixture() (*switchReviewPublication, ingress.SourceSpec, ingress.SourceSpec) {
	v := switchReviewView()
	from := ingress.SourceSpec{ID: v.FromSource, Generation: v.FromGeneration, Provider: "cloud-relay", Mode: "draining", Origin: "https://old-source.example.test", Domains: []string{"example.test"}, CapacityBytes: 1024, DeliveredDays: 7, Notifications: true}
	target := ingress.SourceSpec{ID: v.TargetSource, Generation: v.TargetGeneration, Provider: "cloud-relay", Mode: "active", Origin: "https://new-source.example.test", Domains: []string{"example.test"}, CapacityBytes: 1024, DeliveredDays: 7, Notifications: true}
	binding := &application.MailVerificationPublicBinding{DesiredConfigVersion: "cfgv-" + strings.Repeat("a", 64), DeploymentID: "deploy-fixture", MailArtifactID: "deploy-fixture", MailVersion: "0.1.0", MailRevision: 1, MailOrigin: "https://mail.example.test", WebmailOrigin: "https://webmail.example.test", Limits: application.MailVerificationLimits{Domains: []string{"example.test"}, CapacityBytes: 1024, SendPerMinute: 10}, IngressCapacityBytes: 2048, Sources: []application.MailVerificationSource{}, Outbound: application.MailVerificationOutbound{Default: "direct", Domains: map[string]string{}, Profiles: []application.MailVerificationOutboundProfile{{ID: "direct", Provider: "direct"}}}}
	for _, s := range []ingress.SourceSpec{from, target} {
		binding.Sources = append(binding.Sources, application.MailVerificationSource{ID: s.ID, Generation: s.Generation, Provider: s.Provider, Mode: s.Mode, Origin: s.Origin, Domains: append([]string{}, s.Domains...), CapacityBytes: s.CapacityBytes, DeliveredDays: s.DeliveredDays, Notifications: s.Notifications})
	}
	claim := store.IngressPublicationClaim{SourceID: target.ID, Generation: target.Generation, OperationID: switchReviewOperation("c"), Handle: "mpb-" + strings.Repeat("d", 64), GateVersion: 5, ProbeVersion: 7, Binding: binding}
	checked := time.Now().UTC().Add(-500 * time.Millisecond)
	expires := checked.Add(time.Minute)
	p := &switchReviewPublication{first: []store.IngressPublicationClaim{switchReviewCopyClaim(claim)}, allDBBound: true, original: claim, result: application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", Handle: claim.Handle, CheckedAt: checked, ExpiresAt: &expires, Binding: switchReviewCopyBinding(binding)}}
	return p, from, target
}

func TestIngressSwitchPublicationObserverExactReadback(t *testing.T) {
	cases := []struct {
		name                                 string
		change                               func(*switchReviewPublication)
		wantHosts, wantRecords, wantFailures int
		success                              bool
	}{
		{name: "original-time-and-exact-committed-probe", wantHosts: 1, wantRecords: 1, success: true},
		{name: "missing-activated-claim", change: func(p *switchReviewPublication) { p.first = nil }},
		{name: "ambiguous-activated-claim", change: func(p *switchReviewPublication) { p.first = append(p.first, switchReviewCopyClaim(p.first[0])) }},
		{name: "actual-from-mode-mismatch", change: func(p *switchReviewPublication) { p.first[0].Binding.Sources[0].Mode = "active" }},
		{name: "actual-source-capacity-mismatch", change: func(p *switchReviewPublication) { p.first[0].Binding.Sources[1].CapacityBytes++ }},
		{name: "mail-origin-mismatch", change: func(p *switchReviewPublication) { p.first[0].Binding.MailOrigin = "https://other.example.test" }},
		{name: "claims-read-failed", change: func(p *switchReviewPublication) { p.firstErr = switchReviewUnknown }},
		{name: "Core-response-unknown", change: func(p *switchReviewPublication) { p.hostErr = switchReviewUnknown }, wantHosts: 1, wantFailures: 1},
		{name: "Core-handle-changed", change: func(p *switchReviewPublication) { p.result.Handle = "mpb-" + strings.Repeat("e", 64) }, wantHosts: 1, wantFailures: 1},
		{name: "Core-private-binding-mismatch", change: func(p *switchReviewPublication) {
			p.result.Binding.DesiredConfigVersion = "cfgv-" + strings.Repeat("e", 64)
		}, wantHosts: 1, wantFailures: 1},
		{name: "Core-timestamp-expired", change: func(p *switchReviewPublication) {
			p.result.CheckedAt = time.Now().UTC().Add(-10 * time.Second)
			v := p.result.CheckedAt.Add(time.Minute)
			p.result.ExpiresAt = &v
		}, wantHosts: 1, wantFailures: 1},
		{name: "Core-timestamp-future", change: func(p *switchReviewPublication) {
			p.result.CheckedAt = time.Now().UTC().Add(10 * time.Second)
			v := p.result.CheckedAt.Add(time.Minute)
			p.result.ExpiresAt = &v
		}, wantHosts: 1, wantFailures: 1},
		{name: "Core-expiry-renewed", change: func(p *switchReviewPublication) {
			v := p.result.CheckedAt.Add(2 * time.Minute)
			p.result.ExpiresAt = &v
		}, wantHosts: 1, wantFailures: 1},
		{name: "Core-missing-binding", change: func(p *switchReviewPublication) { p.result.Binding = nil }, wantHosts: 1, wantFailures: 1},
		{name: "observation-commit-unknown", change: func(p *switchReviewPublication) { p.recordErr = switchReviewUnknown }, wantHosts: 1, wantRecords: 1, wantFailures: 1},
		{name: "committed-readback-unavailable", change: func(p *switchReviewPublication) { p.afterErr = switchReviewUnknown }, wantHosts: 1, wantRecords: 1, wantFailures: 1},
		{name: "readback-probe-did-not-advance", change: func(p *switchReviewPublication) {
			p.afterMutation = func(c *store.IngressPublicationClaim) { c.ProbeVersion-- }
		}, wantHosts: 1, wantRecords: 1, wantFailures: 1},
		{name: "readback-probe-advanced-twice", change: func(p *switchReviewPublication) {
			p.afterMutation = func(c *store.IngressPublicationClaim) { c.ProbeVersion++ }
		}, wantHosts: 1, wantRecords: 1, wantFailures: 1},
		{name: "readback-gate-changed", change: func(p *switchReviewPublication) {
			p.afterMutation = func(c *store.IngressPublicationClaim) { c.GateVersion++ }
		}, wantHosts: 1, wantRecords: 1, wantFailures: 1},
		{name: "readback-operation-changed", change: func(p *switchReviewPublication) {
			p.afterMutation = func(c *store.IngressPublicationClaim) { c.OperationID = switchReviewOperation("e") }
		}, wantHosts: 1, wantRecords: 1, wantFailures: 1},
		{name: "readback-handle-changed", change: func(p *switchReviewPublication) {
			p.afterMutation = func(c *store.IngressPublicationClaim) { c.Handle = "mpb-" + strings.Repeat("e", 64) }
		}, wantHosts: 1, wantRecords: 1, wantFailures: 1},
		{name: "readback-binding-changed", change: func(p *switchReviewPublication) {
			p.afterMutation = func(c *store.IngressPublicationClaim) { c.Binding.MailRevision++ }
		}, wantHosts: 1, wantRecords: 1, wantFailures: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, from, target := switchReviewPublicationFixture()
			if tc.change != nil {
				tc.change(p)
			}
			got, err := observeIngressSwitchPublication(context.Background(), from, target, "https://mail.example.test", p, p)
			if (err == nil) != tc.success || p.hosts != tc.wantHosts || p.records != tc.wantRecords || p.failures != tc.wantFailures {
				t.Fatalf("observer result/call counts mismatch: success=%v hosts=%d records=%d failure=%d", err == nil, p.hosts, p.records, p.failures)
			}
			if !p.allDBBound || (p.hosts > 0 && !p.hostBound) || (p.failures > 0 && !p.tailAlive) {
				t.Fatal("observer changed atomic DB/Core/failure bounds")
			}
			if p.hosts > 0 {
				want := application.MailPublicationBindingRequest{Action: "observe", OperationID: p.original.OperationID, SourceID: p.original.SourceID, Generation: p.original.Generation, Handle: p.original.Handle}
				if !reflect.DeepEqual(p.request, want) {
					t.Fatal("observer captured/renewed or changed the original Core scope")
				}
			}
			// Without a reason returned by Core the failure is transient.
			wantReason := "observation_unavailable"
			if application.MailPublicationBindingReason(p.result.Reason) && p.result.Reason != "bound" && (p.hostErr != nil || !store.ValidateIngressPublicationResult(p.original, p.result, time.Now().UTC())) {
				wantReason = p.result.Reason
			}
			if p.failures > 0 && (p.failureClaim.OperationID != p.original.OperationID || p.failureClaim.Handle != p.original.Handle || p.failureReason != wantReason) {
				t.Fatal("failure was not attached to the original private handle")
			}
			if tc.success {
				if !got.CheckedAt.Equal(p.result.CheckedAt) || !p.recordedAt.Equal(p.result.CheckedAt) || got.Publication.ProbeVersion != p.original.ProbeVersion+1 || got.Publication.GateVersion != p.original.GateVersion || !reflect.DeepEqual(got.Binding, p.result.Binding) {
					t.Fatal("Core timestamp/binding or committed probe was synthesized")
				}
				oldFrom, e := ingressSwitchSourceSpec(from)
				if e != nil || !reflect.DeepEqual(got.From, oldFrom) {
					t.Fatal("deployed old-source structure changed")
				}
			} else if !got.CheckedAt.IsZero() || got.Binding != nil || got.Publication.Handle != "" {
				t.Fatal("failure exposed a positive deployment observation")
			}
		})
	}
	t.Run("cancelled-host-request-still-has-one-bounded-terminal-tail", func(t *testing.T) {
		p, from, target := switchReviewPublicationFixture()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		p.hostHook = cancel
		p.hostErr = context.Canceled
		if _, e := observeIngressSwitchPublication(ctx, from, target, "https://mail.example.test", p, p); e == nil || p.failures != 1 || !p.tailAlive || p.records != 0 {
			t.Fatal("cancelled response skipped bounded terminal recording or accepted proof")
		}
	})
	t.Run("public-structure-includes-descriptor-without-claiming-secret-version", func(t *testing.T) {
		_, from, target := switchReviewPublicationFixture()
		before, e := ingressSwitchSourceSpec(target)
		if e != nil {
			t.Fatal(e)
		}
		target.PublicIngress = &ingress.PublicIngressSpec{SMTPHost: "smtp.example.test"}
		after, e := ingressSwitchSourceSpec(target)
		if e != nil || before.Structure == after.Structure {
			t.Fatal("public deployment descriptor missing from structural identity")
		}
		beforeFrom, e := ingressSwitchSourceSpec(from)
		if e != nil || beforeFrom.ID != from.ID || beforeFrom.Generation != from.Generation || beforeFrom.Mode != "draining" {
			t.Fatal("old source tuple was not preserved")
		}
	})
}

// A background publication pass holding the lock must delay, not refuse, a
// switch observation (nans T-127 got 409 source-switch-precondition-changed).
func TestSwitchObservationWaitsForBusyPublicationLock(t *testing.T) {
	runtime := &ingressRuntime{entries: map[string]ingressEntry{}, publicationHost: &switchReviewPublication{}}
	h := &loginHandler{sources: runtime}
	runtime.publicationMu.Lock()
	go func() { time.Sleep(200 * time.Millisecond); runtime.publicationMu.Unlock() }()
	// Past the lock the unknown sources are a conflict, never "switch required".
	if _, _, err := h.observeIngressSwitchDeployment(t.Context(), "a", "1", "b", "1"); !errors.Is(err, store.ErrIngressSwitchConflict) {
		t.Fatalf("busy lock refused the switch: %v", err)
	}
	runtime.publicationMu.Lock()
	defer runtime.publicationMu.Unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, _, err := h.observeIngressSwitchDeployment(ctx, "a", "1", "b", "1"); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, store.ErrIngressSwitchRequired) {
		t.Fatalf("lock wait not bounded by the request: %v", err)
	}
}

// Busy or restarting Core answers keep the handle; binding-level answers end it.
func TestTransientPublicationReasons(t *testing.T) {
	for _, r := range []string{"observation_unavailable", "workspace_busy", "runtime_not_healthy", "runtime_transition", "configuration_transaction"} {
		if !store.TransientPublicationReason(r) {
			t.Errorf("%s ended the publication handle", r)
		}
	}
	for _, r := range []string{"publication_binding_unknown", "publication_binding_revoked", "publication_binding_changed", "runtime_binding_mismatch", "runtime_changed", "deployment_changed", "authorization_changed"} {
		if store.TransientPublicationReason(r) {
			t.Errorf("%s kept the publication handle", r)
		}
	}
}
