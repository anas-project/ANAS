package main

import (
	"context"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// Readback uses its own durable, finite GET intent. These interfaces deliberately
// exclude the mutation claim, authorization callback and Execute method.
type ingressSwitchReadbackStore interface {
	PrepareIngressSwitchReadback(context.Context, store.SetupVerificationAuthority, store.IngressSwitchStepRequest) (store.IngressSwitchReadbackClaim, store.IngressSwitchView, bool, error)
	RecordIngressSwitchReadback(context.Context, store.IngressSwitchReadbackClaim, store.IngressSwitchExternalResult, store.IngressSwitchDeployment) (store.IngressSwitchView, error)
	FailIngressSwitchReadback(context.Context, store.IngressSwitchReadbackClaim, string) error
}

type ingressSwitchReadbackDriver interface {
	ReadbackIngressSwitchStep(context.Context, store.IngressSwitchReadbackClaim) (store.IngressSwitchExternalResult, error)
}

func (s *ingressSwitchService) reconcileOriginal(ctx context.Context, a store.SetupVerificationAuthority, input store.IngressSwitchStepRequest, check func(context.Context) error) (store.IngressSwitchView, bool, error) {
	var view store.IngressSwitchView
	data, dataOK := s.data.(ingressSwitchReadbackStore)
	driver, driverOK := s.driver.(ingressSwitchReadbackDriver)
	if !dataOK || !driverOK || check == nil || input.Action != "reconcile" || !ingressSwitchStepInput(input) {
		return view, false, store.ErrIngressSwitchRequired
	}
	if s.base.Err() != nil {
		return view, false, store.ErrIngressSwitchRequired
	}
	select {
	case s.slots <- struct{}{}:
	default:
		return view, false, store.ErrSetupVerificationCapacity
	}
	enqueued := false
	defer func() {
		if !enqueued {
			<-s.slots
		}
	}()
	if err := check(ctx); err != nil {
		return view, false, err
	}
	var claim store.IngressSwitchReadbackClaim
	created := false
	err := inboundDB(ctx, func(work context.Context) error {
		var e error
		claim, view, created, e = data.PrepareIngressSwitchReadback(work, a, input)
		return e
	})
	if err != nil || !created {
		// A retry returns durable history only. An unacknowledged commit never
		// dispatches a GET worker or repeats the original external mutation.
		return view, false, err
	}
	s.workerMu.Lock()
	if s.closed {
		s.workerMu.Unlock()
		negative, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = data.FailIngressSwitchReadback(negative, claim, "external-unavailable")
		return view, false, store.ErrIngressSwitchRequired
	}
	enqueued = true
	s.workers.Add(1)
	go s.executeReadback(data, driver, claim, check)
	s.workerMu.Unlock()
	return view, true, nil
}

func (s *ingressSwitchService) executeReadback(data ingressSwitchReadbackStore, driver ingressSwitchReadbackDriver, claim store.IngressSwitchReadbackClaim, check func(context.Context) error) {
	defer s.workers.Done()
	defer func() { <-s.slots }()
	// This is the stored readback deadline, independent of the original effect's
	// expired/unknown lease. It is never recalculated from time.Now.
	ctx, cancel := context.WithDeadline(s.base, claim.Deadline)
	defer cancel()
	resolved := false
	reason := "original-outcome-unknown"
	defer func() {
		if !resolved {
			negative, done := context.WithTimeout(context.Background(), 3*time.Second)
			defer done()
			_ = data.FailIngressSwitchReadback(negative, claim, reason)
		}
	}()
	if check(ctx) != nil {
		reason = "authorization-changed"
		return
	}
	result, err := driver.ReadbackIngressSwitchStep(ctx, claim)
	if err != nil {
		return
	}
	if check(ctx) != nil {
		reason = "authorization-changed"
		return
	}
	var deployment store.IngressSwitchDeployment
	if s.observe != nil {
		observed, release, err := s.observe(ctx, claim.FromSource, claim.FromGeneration, claim.TargetSource, claim.TargetGeneration)
		if err == nil {
			deployment = observed
			defer release()
		}
	}
	// A missing current Core proof must not discard an actual original-ID GET.
	// The store accepts zero deployment as history only, never as authority to
	// confirm a provider mutation, advance a child or renew the original lease.
	if check(ctx) != nil {
		reason = "authorization-changed"
		return
	}
	err = inboundDB(ctx, func(work context.Context) error {
		_, e := data.RecordIngressSwitchReadback(work, claim, result, deployment)
		return e
	})
	if err == nil {
		resolved = true
	}
}

func (d *ingressSwitchRuntimeDriver) ReadbackIngressSwitchStep(ctx context.Context, claim store.IngressSwitchReadbackClaim) (store.IngressSwitchExternalResult, error) {
	var empty store.IngressSwitchExternalResult
	if d == nil || d.runtime == nil {
		return empty, store.ErrIngressSwitchRequired
	}
	entry, ok := d.runtime.entries[claim.SourceID]
	if !ok || entry.spec.ID != claim.SourceID || entry.spec.Generation != claim.Generation {
		return empty, store.ErrIngressSwitchConflict
	}
	switch claim.Action {
	case "close-old-local", "close-old-public":
		if claim.SourceID != claim.FromSource || claim.Generation != claim.FromGeneration {
			return empty, store.ErrIngressSwitchConflict
		}
	case "target-local", "destination", "target-public", "verify-public":
		if claim.SourceID != claim.TargetSource || claim.Generation != claim.TargetGeneration {
			return empty, store.ErrIngressSwitchConflict
		}
	default:
		return empty, store.ErrSetupVerificationInvalid
	}
	// Mode or Core changes can still permit observation of an original object.
	// Only the store's independently current deployment can authorize progress.
	executor := ingress.SwitchExecutor{Store: d.runtime.store, Source: entry.client, Worker: entry.public, Forward: entry.forwardReader, Public: entry.publicObserver, Spec: entry.spec}
	return executor.Readback(ctx, claim)
}
