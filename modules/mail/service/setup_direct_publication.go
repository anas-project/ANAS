package main

import (
	"context"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"sync"
	"time"
)

// Reuses the original coordinator and process-local publication registry. It
// reads an already authorized direct proof and never creates or sends a canary.
// Original receipt times remain unchanged. Failure terminates this handle.
func (r *ingressRuntime) observeDirectPublication(ctx context.Context) error {
	db, done := context.WithTimeout(ctx, 3*time.Second)
	claim, e := r.store.SetupDirectPublicationClaim(db)
	done()
	if e != nil {
		return e
	}
	if claim == nil {
		return nil
	}
	success := false
	defer func() {
		if !success {
			tail, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer stop()
			_ = r.store.FailSetupDirectPublication(tail, *claim)
		}
	}()
	if r.directPolicy == nil || *r.directPolicy != claim.Policy || r.directNative == nil || r.publicationHost == nil || len(r.entries) != 0 {
		return errSetupDirect
	}
	dns, stop := context.WithTimeout(ctx, 25*time.Second)
	public, e := observeSetupDirectPublic(dns, claim.Domain, claim.Policy.SMTPHost)
	stop()
	if e != nil {
		return errSetupDirect
	}
	var host application.MailPublicationBindingResult
	var native sourceproof.DirectRuntimeObservation
	var hostErr, nativeErr error
	var work sync.WaitGroup
	work.Add(2)
	go func() {
		defer work.Done()
		read, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		host, hostErr = r.publicationHost.ObserveMailPublicationBinding(read, application.MailPublicationBindingRequest{Action: "observe", Mode: "nas-direct", OperationID: claim.OperationID, Handle: claim.Handle})
	}()
	go func() {
		defer work.Done()
		read, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		native, nativeErr = r.directNative.ReadNativeDirectRuntime(read, claim.NativeQuery)
	}()
	work.Wait()
	if hostErr != nil || nativeErr != nil || !store.ValidSetupDirectPublication(*claim, host, public, native, time.Now().UTC()) {
		return errSetupDirect
	}
	record, finish := context.WithTimeout(ctx, 3*time.Second)
	e = r.store.RecordSetupDirectPublication(record, *claim, host, public, native)
	finish()
	if e != nil {
		return e
	}
	success = true
	return nil
}
