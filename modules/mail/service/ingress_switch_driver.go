package main

import (
	"context"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// Only the normally prepared runtime supplies clients, credentials, trust and
// provider selectors. Public JSON cannot choose a transport or route receipt.
type ingressSwitchRuntimeDriver struct{ runtime *ingressRuntime }

func (d *ingressSwitchRuntimeDriver) ExecuteIngressSwitchStep(ctx context.Context, claim store.IngressSwitchClaim, authorize func(context.Context) error) (store.IngressSwitchExternalResult, error) {
	var empty store.IngressSwitchExternalResult
	if d == nil || d.runtime == nil || authorize == nil {
		return empty, store.ErrIngressSwitchRequired
	}
	entry, ok := d.runtime.entries[claim.SourceID]
	if !ok || entry.client == nil || entry.spec.ID != claim.SourceID || entry.spec.Generation != claim.Generation {
		return empty, store.ErrIngressSwitchConflict
	}
	switch claim.Action {
	case "close-old-local", "close-old-public":
		if claim.SourceID != claim.FromSource || claim.Generation != claim.FromGeneration || entry.spec.Mode != "draining" {
			return empty, store.ErrIngressSwitchConflict
		}
	case "target-local", "destination", "target-public", "verify-public":
		if claim.SourceID != claim.TargetSource || claim.Generation != claim.TargetGeneration || entry.spec.Mode != "active" {
			return empty, store.ErrIngressSwitchConflict
		}
	default:
		return empty, store.ErrSetupVerificationInvalid
	}
	// Execute performs its read-before-write outside source/gate locks, invokes
	// the private current-authority callback, then uses the original CAS/once
	// ledgers. No ordinary full-source Synchronize or retry is called here.
	executor := ingress.SwitchExecutor{Store: d.runtime.store, Source: entry.client, Worker: entry.public, Forward: entry.forwardReader, Public: entry.publicObserver, Spec: entry.spec}
	return executor.Execute(ctx, claim, ingress.SwitchAuthorize(authorize))
}
