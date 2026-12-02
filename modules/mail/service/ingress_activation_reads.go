package main

import (
	"context"
	"errors"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"reflect"
	"sync"
	"time"
)

func (s *loginHandler) inboundEntry(c store.SetupVerificationInboundClaim) (ingressEntry, error) {
	runtime, ok := s.sources.(*ingressRuntime)
	if !ok || runtime == nil {
		return ingressEntry{}, store.ErrIngressActivationRequired
	}
	entry, ok := runtime.entries[c.SourceID]
	if !ok || entry.client == nil || entry.spec.ID != c.SourceID || entry.spec.Generation != c.Generation {
		return ingressEntry{}, store.ErrIngressChanged
	}
	if c.Host.Action != "cleanup" && c.Host.Action != "reconcile-read-only" {
		source := c.Input.Source
		if source == nil || entry.spec.Mode != "active" || source.ID != entry.spec.ID || source.Generation != entry.spec.Generation || source.Provider != entry.spec.Provider || source.Origin != entry.spec.Origin || source.Mode != entry.spec.Mode || source.CapacityBytes != entry.spec.CapacityBytes || source.DeliveredDays != entry.spec.DeliveredDays || source.Notifications != entry.spec.Notifications || !reflect.DeepEqual(source.Domains, entry.spec.Domains) {
			return ingressEntry{}, store.ErrIngressChanged
		}
	}
	return entry, nil
}

// Three independent ordinary authenticated reads share the original30s source
// window. They do not call Prepare/Synchronize/Claim/ACK or change a provider.
func (s *loginHandler) readInboundActivation(ctx context.Context, c store.SetupVerificationInboundClaim) (store.IngressActivationRead, error) {
	var out store.IngressActivationRead
	entry, e := s.inboundEntry(c)
	if e != nil {
		return out, e
	}
	if s.dms == nil {
		return out, store.ErrIngressActivationRequired
	}
	out.SourceID, out.Generation = c.SourceID, c.Generation
	if entry.spec.CloudflareForward != nil {
		out.ExpectedForwardDomain = entry.spec.CloudflareForward.Domain
	}
	var failures [3]error
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		out.StatusStarted = time.Now().UTC()
		actual, e := entry.client.Status(ctx)
		out.StatusChecked = time.Now().UTC()
		failures[0] = e
		if e != nil {
			return
		}
		out.CapacityBytes, out.UsedBytes, out.DeliveredDays, out.PendingReservations = actual.CapacityBytes, actual.UsedBytes, actual.DeliveredDays, actual.PendingReservations
		out.Notifications, out.ForwardDomain = actual.Notifications, actual.ForwardDomain
		out.PressureScan, out.Alert = actual.PressureScan, actual.Alert != nil
	}()
	go func() {
		defer wg.Done()
		out.RoutesStarted = time.Now().UTC()
		actual, e := entry.client.ReadRoutes(ctx)
		out.RoutesChecked = time.Now().UTC()
		failures[1] = e
		if e != nil {
			return
		}
		out.Routes = ingressActivationRouteResult(actual)
	}()
	go func() {
		defer wg.Done()
		out.NativeStarted = time.Now().UTC()
		actual, e := s.dms.Read(ctx, c.Target.MailboxID)
		out.NativeChecked = time.Now().UTC()
		failures[2] = e
		if e != nil {
			return
		}
		out.NativeMailboxID, out.NativeRevision, out.NativeFingerprint, out.NativeApplied = actual.MailboxID, actual.Revision, actual.Fingerprint, actual.Applied
	}()
	wg.Wait()
	return out, errors.Join(failures[:]...)
}
func ingressActivationRouteResult(r ingress.RouteState) store.IngressRouteResult {
	out := store.IngressRouteResult{SourceID: r.SourceID, Generation: r.Generation, OperationID: r.OperationID, Revision: r.Revision, Sequence: r.Sequence, Fingerprint: r.Fingerprint, Bindings: []store.IngressRouteBinding{}}
	for _, b := range r.Bindings {
		out.Bindings = append(out.Bindings, store.IngressRouteBinding{IngressBinding: store.IngressBinding{SourceID: r.SourceID, Generation: r.Generation, Address: b.Address, MailboxID: b.MailboxID, OwnerAnchor: b.OwnerAnchor, ClaimVersion: b.ClaimVersion, FirstSequence: b.FirstSequence}, ClosedSequence: b.ClosedSequence})
	}
	return out
}
func (s *loginHandler) observeInboundPublic(ctx context.Context, c store.SetupVerificationInboundClaim, scope sourceproof.Scope, peer *sourceproof.PublicPeer) (sourceproof.PublicObservation, error) {
	entry, e := s.inboundEntry(c)
	if e != nil {
		return sourceproof.PublicObservation{}, e
	}
	if entry.publicObserver == nil {
		return sourceproof.PublicObservation{}, store.ErrIngressActivationRequired
	}
	return entry.publicObserver.ObservePublicIngress(ctx, scope, peer)
}
