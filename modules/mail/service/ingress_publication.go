package main

import (
	"context"
	"errors"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/store"
	"sync"
	"time"
)

type ingressPublicationHost interface {
	ObserveMailPublicationBinding(context.Context, application.MailPublicationBindingRequest) (application.MailPublicationBindingResult, error)
}

// claims3 + at most8 independent(host25 + immediate record3) + original45
// reconcile is76s. A separate failure3 tail fits the outer80s. Fast responses
// are recorded immediately; joining a slow peer never retimestamps their proof.
func (r *ingressRuntime) ObservePublicationBindings(ctx context.Context) error {
	if r == nil {
		return nil
	}
	if !r.publicationMu.TryLock() {
		return store.ErrIngressActivationRequired
	}
	defer r.publicationMu.Unlock()
	if r.directPolicy != nil {
		return r.observeDirectPublication(ctx)
	}
	db, done := context.WithTimeout(ctx, 3*time.Second)
	claims, e := r.store.IngressPublicationClaims(db)
	done()
	if e != nil {
		return e
	}
	if len(claims) == 0 {
		return nil
	}
	type result struct {
		claim  store.IngressPublicationClaim
		err    error
		reason string
	}
	results := make([]result, len(claims))
	var group sync.WaitGroup
	for index, claim := range claims {
		group.Add(1)
		go func(index int, claim store.IngressPublicationClaim) {
			defer group.Done()
			results[index].claim = claim
			// No usable Core answer (timeout, transport, stale timestamp) is
			// transient; only a reason Core itself returned can end the handle.
			results[index].reason = "observation_unavailable"
			if r.publicationHost == nil {
				results[index].err = store.ErrIngressActivationRequired
				return
			}
			host, stop := context.WithTimeout(ctx, 25*time.Second)
			observation, err := r.publicationHost.ObserveMailPublicationBinding(host, application.MailPublicationBindingRequest{Action: "observe", OperationID: claim.OperationID, SourceID: claim.SourceID, Generation: claim.Generation, Handle: claim.Handle})
			stop()
			if err != nil || !store.ValidateIngressPublicationResult(claim, observation, time.Now().UTC()) {
				results[index].err = store.ErrIngressActivationRequired
				if application.MailPublicationBindingReason(observation.Reason) && observation.Reason != "bound" {
					results[index].reason = observation.Reason
				}
				return
			}
			record, finish := context.WithTimeout(ctx, 3*time.Second)
			results[index].err = r.store.RecordIngressPublicationObservation(record, claim, observation)
			finish()
		}(index, claim)
	}
	group.Wait()
	var failures []error
	// Every failure terminates only that exact handle. All tails run in the same
	// independent3s window; no failed handle is automatically recaptured.
	failed, finish := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer finish()
	for index := range results {
		if results[index].err != nil {
			failures = append(failures, results[index].err)
			group.Add(1)
			go func(v result) {
				defer group.Done()
				_ = r.store.FailIngressPublicationObservation(failed, v.claim, v.reason)
			}(results[index])
		}
	}
	group.Wait()
	return errors.Join(failures...)
}
