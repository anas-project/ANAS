// TEST_CASES: MAILMOD-T-120
package main

// MAILMOD-T-120 reservation: independent readback dispatch and history boundary.
// This exercises the real controller. Store, LDAP, Core and provider receipts
// are controlled here; actual PostgreSQL and provider acceptance stay separate.

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

type switchReadbackReviewCounts struct {
	prepares, records, failures int
	reason                      string
	recorded                    store.IngressSwitchExternalResult
	deployment                  store.IngressSwitchDeployment
	independentFailureContext   bool
}
type switchReadbackReviewData struct {
	*switchReviewData
	readMu                sync.Mutex
	readClaim             store.IngressSwitchReadbackClaim
	readCounts            switchReadbackReviewCounts
	exists                bool
	prepareErr, recordErr error
	prepareBarrier        func(context.Context) error
	failureBarrier        func(context.Context)
}

func newSwitchReadbackReviewData() *switchReadbackReviewData {
	data := newSwitchReviewData()
	old := data.claim
	data.claim.LeaseUntil = time.Now().UTC().Add(-time.Hour)
	now := time.Now().UTC()
	claim := store.IngressSwitchReadbackClaim{ID: "99999999-9999-4999-8999-999999999999", RequestID: old.RequestID, OperationID: old.OperationID,
		StepID: old.StepID, StepOperationID: old.StepOperationID, ChildID: old.ChildID, Version: 2,
		FromSource: old.FromSource, FromGeneration: old.FromGeneration, TargetSource: old.TargetSource, TargetGeneration: old.TargetGeneration,
		SourceID: old.SourceID, Generation: old.Generation, Action: old.Action, Target: old.Target,
		OriginalOperationID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", Kind: "source", SourceRevision: 7, SourceFingerprint: "original-fingerprint",
		StartedAt: now, Deadline: now.Add(store.IngressSwitchReadbackWindow)}
	return &switchReadbackReviewData{switchReviewData: data, readClaim: claim}
}
func (d *switchReadbackReviewData) PrepareIngressSwitchReadback(ctx context.Context, a store.SetupVerificationAuthority, input store.IngressSwitchStepRequest) (store.IngressSwitchReadbackClaim, store.IngressSwitchView, bool, error) {
	d.readMu.Lock()
	d.readCounts.prepares++
	barrier := d.prepareBarrier
	d.readMu.Unlock()
	if barrier != nil {
		if err := barrier(ctx); err != nil {
			return store.IngressSwitchReadbackClaim{}, store.IngressSwitchView{}, false, err
		}
	}
	d.readMu.Lock()
	defer d.readMu.Unlock()
	if input.OperationID != d.readClaim.OperationID || input.StepOperationID != d.readClaim.StepOperationID || input.Address != d.readClaim.Target.Address || input.Version != 1 || input.Action != "reconcile" {
		return store.IngressSwitchReadbackClaim{}, store.IngressSwitchView{}, false, store.ErrIngressSwitchConflict
	}
	if d.exists {
		return store.IngressSwitchReadbackClaim{}, switchReviewCopyView(d.view), false, nil
	}
	d.exists = true
	return d.readClaim, switchReviewCopyView(d.view), true, d.prepareErr
}
func (d *switchReadbackReviewData) RecordIngressSwitchReadback(ctx context.Context, claim store.IngressSwitchReadbackClaim, result store.IngressSwitchExternalResult, deployment store.IngressSwitchDeployment) (store.IngressSwitchView, error) {
	d.readMu.Lock()
	defer d.readMu.Unlock()
	d.readCounts.records++
	d.readCounts.recorded = result
	d.readCounts.deployment = deployment
	if !reflect.DeepEqual(claim, d.readClaim) {
		return store.IngressSwitchView{}, store.ErrIngressSwitchConflict
	}
	return switchReviewCopyView(d.view), d.recordErr
}
func (d *switchReadbackReviewData) FailIngressSwitchReadback(ctx context.Context, claim store.IngressSwitchReadbackClaim, reason string) error {
	d.readMu.Lock()
	d.readCounts.failures++
	d.readCounts.reason = reason
	deadline, hasDeadline := ctx.Deadline()
	d.readCounts.independentFailureContext = ctx.Err() == nil && hasDeadline && time.Until(deadline) > 0 && time.Until(deadline) <= 3*time.Second
	barrier := d.failureBarrier
	d.readMu.Unlock()
	if barrier != nil {
		barrier(ctx)
	}
	return nil
}
func (d *switchReadbackReviewData) readSnapshot() switchReadbackReviewCounts {
	d.readMu.Lock()
	defer d.readMu.Unlock()
	return d.readCounts
}

type switchReadbackReviewDriver struct {
	*switchReviewDriver
	readMu     sync.Mutex
	reads      int
	deadlineOK bool
	claim      store.IngressSwitchReadbackClaim
	result     store.IngressSwitchExternalResult
	err        error
	barrier    func(context.Context) error
}

func newSwitchReadbackReviewDriver(claim store.IngressSwitchReadbackClaim) *switchReadbackReviewDriver {
	return &switchReadbackReviewDriver{switchReviewDriver: &switchReviewDriver{}, claim: claim,
		result: store.IngressSwitchExternalResult{SourceID: claim.SourceID, Generation: claim.Generation, Action: claim.Action, Address: claim.Target.Address,
			OperationID: claim.OriginalOperationID, StartedAt: claim.StartedAt, CheckedAt: claim.StartedAt.Add(time.Millisecond)}}
}
func (d *switchReadbackReviewDriver) ReadbackIngressSwitchStep(ctx context.Context, claim store.IngressSwitchReadbackClaim) (store.IngressSwitchExternalResult, error) {
	d.readMu.Lock()
	d.reads++
	deadline, ok := ctx.Deadline()
	d.deadlineOK = ok && deadline.Equal(d.claim.Deadline) && reflect.DeepEqual(claim, d.claim)
	d.readMu.Unlock()
	if d.barrier != nil {
		if err := d.barrier(ctx); err != nil {
			return store.IngressSwitchExternalResult{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return store.IngressSwitchExternalResult{}, err
	}
	return d.result, d.err
}
func (d *switchReadbackReviewDriver) readSnapshot() (int, bool) {
	d.readMu.Lock()
	defer d.readMu.Unlock()
	return d.reads, d.deadlineOK
}
func switchReadbackInput(d *switchReadbackReviewData) store.IngressSwitchStepRequest {
	input := switchReviewStep(d.view)
	input.Action = "reconcile"
	return input
}
func switchReadbackNoMutation(t *testing.T, d *switchReadbackReviewData, driver *switchReadbackReviewDriver) {
	t.Helper()
	c := d.snapshot()
	calls, effects, _ := driver.snapshot()
	if c.starts != 0 || c.prepares != 0 || c.authorizes != 0 || c.finishes != 0 || c.failures != 0 || calls != 0 || effects != 0 {
		t.Fatal("readback crossed into mutation preparation, authorization, execution or settlement")
	}
}

func TestIngressSwitchReadbackOriginalHistory(t *testing.T) {
	cases := []struct {
		name                                                  string
		existing, noCore, coreError, expired                  bool
		prepareErr, driverErr, recordErr                      error
		denyCheck                                             int64
		wantCreated, wantError, zeroDeployment                bool
		wantPrepare, wantRead, wantCore, wantRecord, wantFail int
	}{
		{name: "original-GET-once-current-proof", wantCreated: true, wantPrepare: 1, wantRead: 1, wantCore: 1, wantRecord: 1},
		{name: "Core-failed-actual-GET-history-only", coreError: true, zeroDeployment: true, wantCreated: true, wantPrepare: 1, wantRead: 1, wantCore: 1, wantRecord: 1},
		{name: "Core-absent-actual-GET-history-only", noCore: true, zeroDeployment: true, wantCreated: true, wantPrepare: 1, wantRead: 1, wantRecord: 1},
		{name: "same-intent-duplicate-no-dispatch", existing: true, wantPrepare: 1},
		{name: "prepare-commit-unknown-no-dispatch", prepareErr: switchReviewUnknown, wantError: true, wantPrepare: 1},
		{name: "authority-lost-before-prepare", denyCheck: 1, wantError: true},
		{name: "authority-lost-before-GET", denyCheck: 2, wantCreated: true, wantPrepare: 1, wantFail: 1},
		{name: "authority-lost-after-GET", denyCheck: 3, wantCreated: true, wantPrepare: 1, wantRead: 1, wantFail: 1},
		{name: "authority-lost-after-Core", denyCheck: 4, wantCreated: true, wantPrepare: 1, wantRead: 1, wantCore: 1, wantFail: 1},
		{name: "original-GET-unavailable", driverErr: switchReviewUnknown, wantCreated: true, wantPrepare: 1, wantRead: 1, wantFail: 1},
		{name: "history-commit-unknown-no-repeat", recordErr: switchReviewUnknown, wantCreated: true, wantPrepare: 1, wantRead: 1, wantCore: 1, wantRecord: 1, wantFail: 1},
		{name: "expired-read-intent-no-renewal", expired: true, wantCreated: true, wantPrepare: 1, wantFail: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := newSwitchReadbackReviewData()
			data.exists, data.prepareErr, data.recordErr = tc.existing, tc.prepareErr, tc.recordErr
			if tc.expired {
				data.readClaim.Deadline = time.Now().UTC().Add(-time.Second)
			}
			driver := newSwitchReadbackReviewDriver(data.readClaim)
			driver.err = tc.driverErr
			var checked, observed atomic.Int64
			proof := store.IngressSwitchDeployment{CheckedAt: data.readClaim.StartedAt.Add(2 * time.Millisecond)}
			observer := ingressSwitchDeploymentObserver(func(ctx context.Context, from, fg, to, tg string) (store.IngressSwitchDeployment, func(), error) {
				observed.Add(1)
				if from != data.readClaim.FromSource || fg != data.readClaim.FromGeneration || to != data.readClaim.TargetSource || tg != data.readClaim.TargetGeneration {
					return store.IngressSwitchDeployment{}, nil, store.ErrIngressSwitchConflict
				}
				if tc.coreError {
					return proof, nil, switchReviewUnknown
				}
				return proof, func() {}, nil
			})
			if tc.noCore {
				observer = nil
			}
			check := func(ctx context.Context) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				if checked.Add(1) == tc.denyCheck {
					return store.ErrSessionDenied
				}
				return nil
			}
			s := newIngressSwitchService(context.Background(), data, observer, driver)
			t.Cleanup(s.close)
			input := switchReadbackInput(data)
			_, created, err := s.Step(context.Background(), store.SetupVerificationAuthority{}, input, check)
			if created != tc.wantCreated || (err != nil) != tc.wantError {
				t.Fatalf("dispatch/error mismatch: created=%v err=%v", created, err != nil)
			}
			switchReviewJoin(t, s)
			c := data.readSnapshot()
			reads, deadlineOK := driver.readSnapshot()
			if c.prepares != tc.wantPrepare || reads != tc.wantRead || int(observed.Load()) != tc.wantCore || c.records != tc.wantRecord || c.failures != tc.wantFail {
				t.Fatalf("read boundary counts: prepare=%d GET=%d Core=%d record=%d fail=%d", c.prepares, reads, observed.Load(), c.records, c.failures)
			}
			if reads > 0 && !deadlineOK {
				t.Fatal("original read intent identity/deadline was changed or mutation lease reused")
			}
			if c.records > 0 {
				if !reflect.DeepEqual(c.recorded, driver.result) {
					t.Fatal("actual original GET result or CheckedAt was replaced")
				}
				want := proof
				if tc.zeroDeployment {
					want = store.IngressSwitchDeployment{}
				}
				if !reflect.DeepEqual(c.deployment, want) {
					t.Fatal("unavailable Core observation supplied partial authority instead of history-only zero proof")
				}
			}
			if c.failures > 0 && !c.independentFailureContext {
				t.Fatal("terminal history did not use an independent bounded failure context")
			}
			if data.exists {
				beforeCore := observed.Load()
				if _, again, e := s.Step(context.Background(), store.SetupVerificationAuthority{}, input, func(context.Context) error { return nil }); e != nil || again {
					t.Fatal("original read intent retry was not a history-only response")
				}
				switchReviewJoin(t, s)
				after := data.readSnapshot()
				afterReads, _ := driver.readSnapshot()
				if afterReads != reads || observed.Load() != beforeCore || after.records != c.records || after.failures != c.failures {
					t.Fatal("duplicate/unknown intent retry repeated a GET, observation or settlement")
				}
			}
			switchReadbackNoMutation(t, data, driver)
		})
	}
}

func TestIngressSwitchReadbackWorkerLifetime(t *testing.T) {
	t.Run("accepted-GET-outlives-cancelled-HTTP-only", func(t *testing.T) {
		data := newSwitchReadbackReviewData()
		driver := newSwitchReadbackReviewDriver(data.readClaim)
		entered, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		defer once.Do(func() { close(release) })
		driver.barrier = func(ctx context.Context) error {
			close(entered)
			select {
			case <-release:
				return ctx.Err()
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		s := newIngressSwitchService(context.Background(), data, nil, driver)
		t.Cleanup(s.close)
		request, cancel := context.WithCancel(context.Background())
		defer cancel()
		if _, created, err := s.Step(request, store.SetupVerificationAuthority{}, switchReadbackInput(data), func(ctx context.Context) error { return ctx.Err() }); err != nil || !created {
			t.Fatal("new durable read was not accepted")
		}
		switchReviewWait(t, entered)
		cancel()
		once.Do(func() { close(release) })
		switchReviewJoin(t, s)
		c := data.readSnapshot()
		if c.records != 1 || c.failures != 0 {
			t.Fatal("HTTP cancellation killed accepted read or lost actual history")
		}
		switchReadbackNoMutation(t, data, driver)
	})
	t.Run("close-before-prepare-ack-cannot-add-worker", func(t *testing.T) {
		data := newSwitchReadbackReviewData()
		driver := newSwitchReadbackReviewDriver(data.readClaim)
		entered, release := make(chan struct{}), make(chan struct{})
		var once sync.Once
		defer once.Do(func() { close(release) })
		data.prepareBarrier = func(ctx context.Context) error {
			close(entered)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		s := newIngressSwitchService(context.Background(), data, nil, driver)
		t.Cleanup(s.close)
		returned := make(chan error, 1)
		go func() {
			_, created, err := s.Step(context.Background(), store.SetupVerificationAuthority{}, switchReadbackInput(data), func(context.Context) error { return nil })
			if created {
				returned <- errors.New("worker accepted after close")
				return
			}
			returned <- err
		}()
		switchReviewWait(t, entered)
		s.close()
		once.Do(func() { close(release) })
		select {
		case err := <-returned:
			if !errors.Is(err, store.ErrIngressSwitchRequired) {
				t.Fatal("close race did not fail closed")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("prepare did not finish")
		}
		reads, _ := driver.readSnapshot()
		c := data.readSnapshot()
		if reads != 0 || c.failures != 1 || !c.independentFailureContext || len(s.slots) != 0 {
			t.Fatal("close race dispatched or leaked capacity")
		}
		switchReadbackNoMutation(t, data, driver)
	})
	t.Run("close-waits-for-independent-unknown-history", func(t *testing.T) {
		data := newSwitchReadbackReviewData()
		driver := newSwitchReadbackReviewDriver(data.readClaim)
		entered, failing, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
		var once sync.Once
		defer once.Do(func() { close(release) })
		driver.barrier = func(ctx context.Context) error { close(entered); <-ctx.Done(); return ctx.Err() }
		data.failureBarrier = func(ctx context.Context) {
			close(failing)
			select {
			case <-release:
			case <-ctx.Done():
			}
		}
		s := newIngressSwitchService(context.Background(), data, nil, driver)
		t.Cleanup(s.close)
		if _, created, err := s.Step(context.Background(), store.SetupVerificationAuthority{}, switchReadbackInput(data), func(ctx context.Context) error { return ctx.Err() }); err != nil || !created {
			t.Fatal("read not accepted")
		}
		switchReviewWait(t, entered)
		closed := make(chan struct{})
		go func() { s.close(); close(closed) }()
		switchReviewWait(t, failing)
		select {
		case <-closed:
			t.Fatal("close returned before failure history settled")
		default:
		}
		once.Do(func() { close(release) })
		switchReviewWait(t, closed)
		c := data.readSnapshot()
		if c.records != 0 || c.failures != 1 || !c.independentFailureContext || len(s.slots) != 0 {
			t.Fatal("close lost unknown result or worker capacity")
		}
		switchReadbackNoMutation(t, data, driver)
	})
	t.Run("shared-capacity-and-closed-service-refuse-new-intent", func(t *testing.T) {
		data := newSwitchReadbackReviewData()
		driver := newSwitchReadbackReviewDriver(data.readClaim)
		s := newIngressSwitchService(context.Background(), data, nil, driver)
		for i := 0; i < cap(s.slots); i++ {
			s.slots <- struct{}{}
		}
		if _, created, err := s.Step(context.Background(), store.SetupVerificationAuthority{}, switchReadbackInput(data), func(context.Context) error { return nil }); created || !errors.Is(err, store.ErrSetupVerificationCapacity) {
			t.Fatal("shared bound bypassed")
		}
		for len(s.slots) > 0 {
			<-s.slots
		}
		s.close()
		if _, created, err := s.Step(context.Background(), store.SetupVerificationAuthority{}, switchReadbackInput(data), func(context.Context) error { return nil }); created || !errors.Is(err, store.ErrIngressSwitchRequired) {
			t.Fatal("closed service accepted read")
		}
		if data.readSnapshot().prepares != 0 {
			t.Fatal("refused read wrote an intent")
		}
		switchReadbackNoMutation(t, data, driver)
	})
}
