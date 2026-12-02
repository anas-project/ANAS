package ingress

import (
	"context"
	"errors"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type SwitchAuthorize func(context.Context) error

// Runtime constructs this private executor from the exact normally deployed
// source entry. No client, route set or credential is decoded from public input.
type SwitchExecutor struct {
	Store   store.Store
	Source  *SourceClient
	Worker  *CloudflareRuleSync
	Forward *CloudflareForwardRules
	Public  *PublicIngressObserver
	Spec    SourceSpec
}

func switchWindow(ctx context.Context, d time.Duration, f func(context.Context) error) error {
	work, done := context.WithTimeout(ctx, d)
	defer done()
	return f(work)
}
func switchDB(ctx context.Context, f func(context.Context) error) error {
	return switchWindow(ctx, 3*time.Second, f)
}
func switchResult(c store.IngressSwitchClaim) store.IngressSwitchExternalResult {
	return store.IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address}
}

func (s SwitchExecutor) Execute(ctx context.Context, c store.IngressSwitchClaim, authorize SwitchAuthorize) (out store.IngressSwitchExternalResult, err error) {
	out = switchResult(c)
	if s.Store.DB == nil || s.Source == nil || authorize == nil || c.SourceID != s.Spec.ID || c.Generation != s.Spec.Generation || c.SourceID != s.Source.cfg.ID || c.Generation != s.Source.cfg.Generation || !time.Now().Before(c.LeaseUntil) {
		return out, ErrConfiguration
	}
	work, done := context.WithDeadline(ctx, c.LeaseUntil)
	defer done()
	switch c.Action {
	case "target-local", "close-old-local":
		return s.applySource(work, c, authorize)
	case "destination":
		if s.Forward != nil {
			return s.applyDestination(work, c, authorize)
		}
		return s.notApplicable(work, c, authorize)
	case "target-public", "close-old-public":
		if s.Worker != nil {
			return s.applyWorker(work, c, authorize)
		}
		if s.Forward != nil {
			return s.applyForward(work, c, authorize)
		}
		if s.Spec.Provider != "cloud-relay" {
			return out, ErrConfiguration
		}
		return s.notApplicable(work, c, authorize)
	case "verify-public":
		return s.observePublic(work, c, authorize)
	default:
		return out, ErrConfiguration
	}
}

func (s SwitchExecutor) notApplicable(ctx context.Context, c store.IngressSwitchClaim, authorize SwitchAuthorize) (out store.IngressSwitchExternalResult, err error) {
	out = switchResult(c)
	if err = authorize(ctx); err != nil {
		return out, err
	}
	if err = switchDB(ctx, func(work context.Context) error { return s.Store.IssueIngressSwitchObservation(work, c) }); err != nil {
		return out, err
	}
	out.OperationID = c.StepID
	out.StartedAt = time.Now().UTC()
	out.NotApplicable = true
	out.Removed = c.Action == "close-old-public"
	out.CheckedAt = time.Now().UTC()
	return out, nil
}

func (s SwitchExecutor) applySource(ctx context.Context, c store.IngressSwitchClaim, authorize SwitchAuthorize) (out store.IngressSwitchExternalResult, err error) {
	out = switchResult(c)
	var routes []Route
	if err = switchDB(ctx, func(work context.Context) error {
		var e error
		routes, e = s.Store.IngressSwitchRoutes(work, c)
		return e
	}); err != nil {
		return out, err
	}
	var remote RouteState
	readStart := time.Now().UTC()
	if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; remote, e = s.Source.ReadRoutes(work); return e }); err != nil {
		return out, err
	}
	readCheckedAt := time.Now().UTC()
	if err = switchDB(ctx, func(work context.Context) error { return s.Store.ObserveSourceRoutes(work, routeResult(remote)) }); err != nil {
		return out, err
	}
	expected, e := RouteFingerprint(routes)
	if e != nil {
		return out, e
	}
	existing := remote.Fingerprint == expected
	first := routeResult(remote)
	// This callback is deliberately outside every source/gate SQL transaction
	// and every WithIngressRouteLock closure: it takes its own publication locks.
	if err = authorize(ctx); err != nil {
		return out, err
	}
	var operation store.IngressRouteOperation
	if existing {
		receipt := switchResult(c)
		receipt.OperationID = remote.OperationID
		receipt.StartedAt = readStart
		receipt.CheckedAt = readCheckedAt
		receipt.Source = &first
		receipt.Removed = c.Action == "close-old-local"
		if err = switchDB(ctx, func(work context.Context) error {
			return s.Store.IssueIngressSwitchExistingObservation(work, c, receipt)
		}); err != nil {
			return out, err
		}
		out.OperationID = remote.OperationID
	} else {
		err = switchDB(ctx, func(work context.Context) error {
			var e error
			operation, e = s.Store.StageSourceRoutes(store.IngressSwitchContext(work, c), c.SourceID, c.Generation, routes, nil)
			if e != nil {
				return e
			}
			if operation.State != "prepared" || operation.CutoverStepID != c.StepID || operation.ActivationStepID != "" || operation.ExpectedRevision != remote.Revision {
				return ErrRuleUnknown
			}
			return s.Store.IssueSourceRoutes(store.IngressSwitchContext(work, c), operation)
		})
		if err != nil {
			return out, err
		}
		out.OperationID = operation.ID
	}
	out.StartedAt = time.Now().UTC()
	if !existing {
		err = switchWindow(ctx, 30*time.Second, func(work context.Context) error {
			var e error
			remote, e = s.Source.ReplaceRoutes(work, operation.ExpectedRevision, operation.ID, operation.Routes)
			return e
		})
		if err != nil {
			_ = switchDB(context.WithoutCancel(ctx), func(work context.Context) error {
				return s.Store.SourceRoutesFailed(work, operation, "source-write-unconfirmed")
			})
			return out, errors.Join(ErrRuleUnknown, err)
		}
	}
	if err = switchWindow(ctx, 30*time.Second, func(work context.Context) error { var e error; remote, e = s.Source.ReadRoutes(work); return e }); err != nil {
		return out, err
	}
	out.CheckedAt = time.Now().UTC()
	if remote.OperationID != out.OperationID || remote.Fingerprint != expected || !existing && remote.Revision != operation.ExpectedRevision+1 || existing && remote.Revision != first.Revision {
		return out, ErrIdentity
	}
	if err = switchDB(ctx, func(work context.Context) error { return s.Store.ObserveSourceRoutes(work, routeResult(remote)) }); err != nil {
		return out, err
	}
	actual := routeResult(remote)
	out.Source = &actual
	out.Removed = c.Action == "close-old-local"
	return out, nil
}

func (s SwitchExecutor) observePublic(ctx context.Context, c store.IngressSwitchClaim, authorize SwitchAuthorize) (out store.IngressSwitchExternalResult, err error) {
	out = switchResult(c)
	if s.Public == nil || c.SourceID != c.TargetSource || c.Generation != c.TargetGeneration {
		return out, ErrConfiguration
	}
	var scope sourceproof.Scope
	if err = switchDB(ctx, func(work context.Context) error {
		var e error
		scope, e = s.Store.IngressSwitchPublicScope(work, c)
		return e
	}); err != nil {
		return out, err
	}
	if err = authorize(ctx); err != nil {
		return out, err
	}
	if err = switchDB(ctx, func(work context.Context) error { return s.Store.IssueIngressSwitchObservation(work, c) }); err != nil {
		return out, err
	}
	out.OperationID = c.StepID
	out.StartedAt = time.Now().UTC()
	observation, e := s.Public.ObservePublicIngress(ctx, scope, nil)
	if e != nil {
		return out, e
	}
	out.Public = &observation
	out.CheckedAt = observation.CheckedAt
	return out, nil
}
