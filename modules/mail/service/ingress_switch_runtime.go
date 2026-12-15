package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"sort"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// The exact normally parsed public SourceSpec determines structural identity.
// Credentials are absent from this type; their current identity remains bound
// by Core's private publication handle and original configuration version.
func ingressSwitchSourceSpec(spec ingress.SourceSpec) (store.IngressSwitchSource, error) {
	raw, err := json.Marshal(spec)
	if err != nil {
		return store.IngressSwitchSource{}, err
	}
	sum := sha256.Sum256(raw)
	return store.IngressSwitchSource{ID: spec.ID, Generation: spec.Generation, Mode: spec.Mode, Provider: spec.Provider, Domains: append([]string(nil), spec.Domains...), Structure: hex.EncodeToString(sum[:])}, nil
}

func ingressSwitchSourceSpecs(runtime *ingressRuntime) ([]store.IngressSwitchSource, error) {
	if runtime == nil {
		return []store.IngressSwitchSource{}, nil
	}
	ids := make([]string, 0, len(runtime.entries))
	for id := range runtime.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]store.IngressSwitchSource, 0, len(ids))
	for _, id := range ids {
		entry := runtime.entries[id]
		if entry.spec.ID != id {
			return nil, store.ErrIngressSwitchConflict
		}
		value, err := ingressSwitchSourceSpec(entry.spec)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}

func ingressSwitchBindingSource(binding *application.MailVerificationPublicBinding, spec ingress.SourceSpec) bool {
	if binding == nil {
		return false
	}
	expected := application.MailVerificationSource{ID: spec.ID, Generation: spec.Generation, Provider: spec.Provider, Mode: spec.Mode, Origin: spec.Origin, Domains: spec.Domains, CapacityBytes: spec.CapacityBytes, DeliveredDays: spec.DeliveredDays, Notifications: spec.Notifications}
	count := 0
	for _, source := range binding.Sources {
		if source.ID == spec.ID {
			count++
			if !reflect.DeepEqual(source, expected) {
				return false
			}
		}
	}
	return count == 1
}

type ingressSwitchPublicationStore interface {
	IngressPublicationClaims(context.Context) ([]store.IngressPublicationClaim, error)
	RecordIngressPublicationObservation(context.Context, store.IngressPublicationClaim, application.MailPublicationBindingResult) error
	FailIngressPublicationObservation(context.Context, store.IngressPublicationClaim, string) error
}

// This is one bounded real observation of an existing private handle. It does
// not capture a new handle, install, apply configuration, or renew a human
// claim. A busy observer fails closed instead of waiting or retrying.
//
// On success the caller must call release after the store write that uses the
// deployment. Until then no coordinator probe can advance the probe version the
// deployment carries.
func (s *loginHandler) observeIngressSwitchDeployment(ctx context.Context, fromID, fromGeneration, targetID, targetGeneration string) (store.IngressSwitchDeployment, func(), error) {
	var empty store.IngressSwitchDeployment
	runtime, ok := s.sources.(*ingressRuntime)
	if !ok || runtime == nil || runtime.publicationHost == nil || fromID == targetID {
		return empty, nil, store.ErrIngressSwitchRequired
	}
	// The background publication observer holds this lock for one pass (each
	// host call up to 25s). Wait for it instead of refusing the switch: a busy
	// lock is not a changed precondition. The wait is bounded so the
	// observation itself still fits the 80s switch request window.
	if err := waitIngressPublicationLock(ctx, &runtime.publicationMu, ingressSwitchLockWait); err != nil {
		return empty, nil, err
	}
	from, fromOK := runtime.entries[fromID]
	target, targetOK := runtime.entries[targetID]
	if !fromOK || !targetOK || from.spec.ID != fromID || target.spec.ID != targetID || from.spec.Generation != fromGeneration || target.spec.Generation != targetGeneration || from.spec.Mode != "draining" || target.spec.Mode != "active" {
		runtime.publicationMu.Unlock()
		return empty, nil, store.ErrIngressSwitchConflict
	}
	d, err := observeIngressSwitchPublication(ctx, from.spec, target.spec, s.origin.String(), runtime.store, runtime.publicationHost)
	if err != nil {
		runtime.publicationMu.Unlock()
		return empty, nil, err
	}
	return d, sync.OnceFunc(runtime.publicationMu.Unlock), nil
}

func observeIngressSwitchPublication(ctx context.Context, from, target ingress.SourceSpec, origin string, data ingressSwitchPublicationStore, publication ingressPublicationHost) (store.IngressSwitchDeployment, error) {
	var empty store.IngressSwitchDeployment
	var claims []store.IngressPublicationClaim
	err := inboundDB(ctx, func(work context.Context) error {
		var e error
		claims, e = data.IngressPublicationClaims(work)
		return e
	})
	if err != nil {
		return empty, err
	}
	var claim store.IngressPublicationClaim
	matches := 0
	for _, value := range claims {
		if value.SourceID == target.ID && value.Generation == target.Generation {
			claim = value
			matches++
		}
	}
	if matches != 1 || !ingressSwitchBindingSource(claim.Binding, from) || !ingressSwitchBindingSource(claim.Binding, target) || claim.Binding.MailOrigin != origin {
		return empty, store.ErrIngressSwitchConflict
	}
	resolved := false
	failure := "observation_unavailable" // transient unless Core returns a reason
	defer func() {
		if !resolved {
			negative, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			_ = data.FailIngressPublicationObservation(negative, claim, failure)
		}
	}()
	host, cancel := context.WithTimeout(ctx, 25*time.Second)
	observation, err := publication.ObserveMailPublicationBinding(host, application.MailPublicationBindingRequest{Action: "observe", OperationID: claim.OperationID, SourceID: claim.SourceID, Generation: claim.Generation, Handle: claim.Handle})
	cancel()
	if err != nil || !store.ValidateIngressPublicationResult(claim, observation, time.Now().UTC()) {
		if application.MailPublicationBindingReason(observation.Reason) && observation.Reason != "bound" {
			failure = observation.Reason
		}
		return empty, store.ErrIngressSwitchConflict
	}
	if err = inboundDB(ctx, func(work context.Context) error {
		return data.RecordIngressPublicationObservation(work, claim, observation)
	}); err != nil {
		return empty, err
	}
	// Re-read the committed current claim. Never manufacture ProbeVersion+1 or
	// substitute time.Now for the timestamp returned by the actual Core read.
	if err = inboundDB(ctx, func(work context.Context) error {
		var e error
		claims, e = data.IngressPublicationClaims(work)
		return e
	}); err != nil {
		return empty, err
	}
	var current store.IngressPublicationClaim
	matches = 0
	for _, value := range claims {
		if value.SourceID == target.ID && value.Generation == target.Generation {
			current = value
			matches++
		}
	}
	if matches != 1 || current.OperationID != claim.OperationID || current.Handle != claim.Handle || current.GateVersion != claim.GateVersion || current.ProbeVersion != claim.ProbeVersion+1 || !reflect.DeepEqual(current.Binding, claim.Binding) || !store.ValidateIngressPublicationResult(current, observation, time.Now().UTC()) {
		return empty, store.ErrIngressSwitchConflict
	}
	fromSpec, err := ingressSwitchSourceSpec(from)
	if err != nil {
		return empty, err
	}
	targetSpec, err := ingressSwitchSourceSpec(target)
	if err != nil {
		return empty, err
	}
	resolved = true
	return store.IngressSwitchDeployment{From: fromSpec, Target: targetSpec, Publication: current, Binding: observation.Binding, CheckedAt: observation.CheckedAt}, nil
}

type ingressSwitchStore interface {
	StartIngressSwitch(context.Context, store.SetupVerificationAuthority, store.IngressSwitchRequest, store.IngressSwitchDeployment) (store.IngressSwitchView, bool, error)
	PrepareIngressSwitchStep(context.Context, store.SetupVerificationAuthority, store.IngressSwitchStepRequest, store.IngressSwitchDeployment) (store.IngressSwitchClaim, store.IngressSwitchView, bool, error)
	AuthorizeIngressSwitchStep(context.Context, store.IngressSwitchClaim, store.IngressSwitchDeployment) error
	FinishIngressSwitchStep(context.Context, store.IngressSwitchClaim, store.IngressSwitchExternalResult, store.IngressSwitchDeployment) (store.IngressSwitchView, error)
	FailIngressSwitchStep(context.Context, store.IngressSwitchClaim, string) error
	IngressSwitch(context.Context, store.SetupVerificationAuthority, string) (store.IngressSwitchView, error)
	IngressSwitchHistory(context.Context, store.SetupVerificationAuthority) ([]store.IngressSwitchView, error)
}

type ingressSwitchDriver interface {
	ExecuteIngressSwitchStep(context.Context, store.IngressSwitchClaim, func(context.Context) error) (store.IngressSwitchExternalResult, error)
}

type ingressSwitchDeploymentObserver func(context.Context, string, string, string, string) (store.IngressSwitchDeployment, func(), error)

type ingressSwitchService struct {
	data     ingressSwitchStore
	observe  ingressSwitchDeploymentObserver
	driver   ingressSwitchDriver
	base     context.Context
	cancel   context.CancelFunc
	slots    chan struct{}
	workers  sync.WaitGroup
	workerMu sync.Mutex
	closed   bool
	// Set only by the separately reviewed exact-original readback adapter.
	// It must never delegate to ExecuteIngressSwitchStep.
	reconcile func(context.Context, store.SetupVerificationAuthority, store.IngressSwitchStepRequest, func(context.Context) error) (store.IngressSwitchView, bool, error)
}

func newIngressSwitchService(ctx context.Context, data ingressSwitchStore, observe ingressSwitchDeploymentObserver, driver ingressSwitchDriver) *ingressSwitchService {
	base, cancel := context.WithCancel(ctx)
	s := &ingressSwitchService{data: data, observe: observe, driver: driver, base: base, cancel: cancel, slots: make(chan struct{}, 8)}
	if _, ok := data.(ingressSwitchReadbackStore); ok {
		if _, ok := driver.(ingressSwitchReadbackDriver); ok {
			s.reconcile = s.reconcileOriginal
		}
	}
	return s
}

func (s *ingressSwitchService) close() {
	if s == nil {
		return
	}
	s.workerMu.Lock()
	s.closed = true
	s.cancel()
	s.workerMu.Unlock()
	s.workers.Wait()
}
func (s *ingressSwitchService) Read(ctx context.Context, a store.SetupVerificationAuthority, operation string) (store.IngressSwitchView, error) {
	return s.data.IngressSwitch(ctx, a, operation)
}
func (s *ingressSwitchService) History(ctx context.Context, a store.SetupVerificationAuthority) ([]store.IngressSwitchView, error) {
	return s.data.IngressSwitchHistory(ctx, a)
}

func sameIngressSwitchRequest(view store.IngressSwitchView, input store.IngressSwitchRequest) bool {
	if view.OperationID != input.OperationID || view.FromSource != input.FromSource || view.FromGeneration != input.FromGeneration || view.TargetSource != input.TargetSource || view.TargetGeneration != input.TargetGeneration || len(view.Children) != len(input.Addresses) {
		return false
	}
	addresses := append([]string(nil), input.Addresses...)
	old := make([]string, 0, len(view.Children))
	for _, child := range view.Children {
		old = append(old, child.Address)
	}
	sort.Strings(addresses)
	sort.Strings(old)
	return reflect.DeepEqual(addresses, old)
}

func (s *ingressSwitchService) Start(ctx context.Context, a store.SetupVerificationAuthority, input store.IngressSwitchRequest, check func(context.Context) error) (store.IngressSwitchView, bool, error) {
	var view store.IngressSwitchView
	if !ingressSwitchStartInput(input) || check == nil {
		return view, false, store.ErrSetupVerificationInvalid
	}
	err := inboundDB(ctx, func(work context.Context) error {
		var e error
		view, e = s.data.IngressSwitch(work, a, input.OperationID)
		return e
	})
	if err == nil {
		if !sameIngressSwitchRequest(view, input) {
			return store.IngressSwitchView{}, false, store.ErrIngressSwitchConflict
		}
		return view, false, check(ctx)
	}
	if !errors.Is(err, store.ErrIngressSwitchNotFound) {
		return view, false, err
	}
	if s.observe == nil || s.driver == nil || s.base.Err() != nil {
		return view, false, store.ErrIngressSwitchRequired
	}
	deployment, release, err := s.observe(ctx, input.FromSource, input.FromGeneration, input.TargetSource, input.TargetGeneration)
	if err != nil {
		return view, false, err
	}
	if err = check(ctx); err != nil {
		release()
		return view, false, err
	}
	created := false
	err = inboundDB(ctx, func(work context.Context) error {
		var e error
		view, created, e = s.data.StartIngressSwitch(work, a, input, deployment)
		return e
	})
	release()
	return view, created, err
}

func (s *ingressSwitchService) Step(ctx context.Context, a store.SetupVerificationAuthority, input store.IngressSwitchStepRequest, check func(context.Context) error) (store.IngressSwitchView, bool, error) {
	var view store.IngressSwitchView
	if !ingressSwitchStepInput(input) || check == nil {
		return view, false, store.ErrSetupVerificationInvalid
	}
	if input.Action == "reconcile" {
		if s.reconcile == nil {
			return view, false, store.ErrIngressSwitchRequired
		}
		return s.reconcile(ctx, a, input, check)
	}
	err := inboundDB(ctx, func(work context.Context) error {
		var e error
		view, e = s.data.IngressSwitch(work, a, input.OperationID)
		return e
	})
	if err != nil {
		return view, false, err
	}
	for _, child := range view.Children {
		for _, step := range child.Steps {
			if step.OperationID == input.StepOperationID {
				if child.Address != input.Address || step.Action != input.Action {
					return store.IngressSwitchView{}, false, store.ErrIngressSwitchConflict
				}
				return view, false, check(ctx)
			}
		}
	}
	if s.observe == nil || s.driver == nil || s.base.Err() != nil {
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
	deployment, release, err := s.observe(ctx, view.FromSource, view.FromGeneration, view.TargetSource, view.TargetGeneration)
	if err != nil {
		return view, false, err
	}
	if err = check(ctx); err != nil {
		release()
		return view, false, err
	}
	var claim store.IngressSwitchClaim
	created := false
	err = inboundDB(ctx, func(work context.Context) error {
		var e error
		claim, view, created, e = s.data.PrepareIngressSwitchStep(work, a, input, deployment)
		return e
	})
	release()
	if err != nil || !created {
		return view, false, err
	}
	// Only the acknowledged newly created durable claim gets one worker. An
	// unknown commit or duplicate request gets no dispatch and no retry.
	s.workerMu.Lock()
	if s.closed {
		s.workerMu.Unlock()
		negative, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.data.FailIngressSwitchStep(negative, claim, "external-unavailable")
		return view, false, store.ErrIngressSwitchRequired
	}
	enqueued = true
	s.workers.Add(1)
	go s.execute(claim, check)
	s.workerMu.Unlock()
	return view, true, nil
}

func (s *ingressSwitchService) execute(claim store.IngressSwitchClaim, check func(context.Context) error) {
	defer s.workers.Done()
	defer func() { <-s.slots }()
	ctx, cancel := context.WithDeadline(s.base, claim.LeaseUntil)
	defer cancel()
	resolved := false
	reason := "original-outcome-unknown"
	defer func() {
		if !resolved {
			negative, done := context.WithTimeout(context.Background(), 3*time.Second)
			defer done()
			_ = s.data.FailIngressSwitchStep(negative, claim, reason)
		}
	}()
	if check(ctx) != nil {
		reason = "authorization-changed"
		return
	}
	authorize := func(work context.Context) error {
		if err := check(work); err != nil {
			return err
		}
		deployment, release, err := s.observe(work, claim.FromSource, claim.FromGeneration, claim.TargetSource, claim.TargetGeneration)
		if err != nil {
			return err
		}
		defer release()
		if err = check(work); err != nil {
			return err
		}
		return inboundDB(work, func(db context.Context) error { return s.data.AuthorizeIngressSwitchStep(db, claim, deployment) })
	}
	result, err := s.driver.ExecuteIngressSwitchStep(ctx, claim, authorize)
	if err != nil {
		// Provider and observation errors carry fixed classes only: no
		// address, token or provider text.
		log.Printf("mail: source switch step %s not confirmed: %v", claim.Action, err)
		return
	}
	if check(ctx) != nil {
		reason = "authorization-changed"
		return
	}
	deployment, release, err := s.observe(ctx, claim.FromSource, claim.FromGeneration, claim.TargetSource, claim.TargetGeneration)
	if err != nil {
		return
	}
	defer release()
	if check(ctx) != nil {
		reason = "authorization-changed"
		return
	}
	err = inboundDB(ctx, func(work context.Context) error {
		_, e := s.data.FinishIngressSwitchStep(work, claim, result, deployment)
		return e
	})
	if err == nil {
		resolved = true
	}
}

const ingressSwitchLockWait = 30 * time.Second

// waitIngressPublicationLock takes mu, waiting at most max or until ctx ends.
func waitIngressPublicationLock(ctx context.Context, mu *sync.Mutex, max time.Duration) error {
	work, done := context.WithTimeout(ctx, max)
	defer done()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !mu.TryLock() {
		select {
		case <-work.Done():
			return fmt.Errorf("mail source publication busy: %w", work.Err())
		case <-tick.C:
		}
	}
	return nil
}
