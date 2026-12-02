package ingress

import (
	"context"
	"errors"
	"github.com/anas-project/ANAS/modules/mail/store"
	"time"
)

type activationReadbackLedger interface {
	RouteLedger
	activationWorkerLedger
	activationForwardLedger
	IngressActivationSourceOperation(context.Context, store.SetupVerificationInboundClaim) (store.IngressRouteOperation, error)
	IngressActivationWorkerOperation(context.Context, store.SetupVerificationInboundClaim) (store.CloudflareRuleOperation, error)
	RecordIngressActivationWorkerRead(context.Context, store.SetupVerificationInboundClaim, store.CloudflareRuleOperation, string, store.CloudflareRuleFact) error
	IngressActivationForwardStep(context.Context, store.SetupVerificationInboundClaim) error
}

// The fixed normal clients expose only GET/actual observation in this path.
// No Prepare/Issue/Create/Delete/Replace is reachable, even after old expiry.
func ReadActivationReconciliation(ctx context.Context, c *SourceClient, worker *CloudflareRules, forward *CloudflareForwardRules, ledger activationReadbackLedger, claim store.SetupVerificationInboundClaim) (out store.IngressActivationExternalResult, err error) {
	out = activationResult(claim)
	defer func() { out.CheckedAt = time.Now().UTC() }()
	if c == nil || claim.Host.Action != "reconcile-read-only" || claim.SourceID != c.cfg.ID || claim.Generation != c.cfg.Generation || ledger == nil {
		return out, ErrConfiguration
	}
	switch claim.Action {
	case "source-route", "close-source-route":
		var op store.IngressRouteOperation
		if err = activationDB(ctx, func(q context.Context) error {
			var e error
			op, e = ledger.IngressActivationSourceOperation(q, claim)
			return e
		}); err != nil {
			return out, err
		}
		var actual RouteState
		if err = activationWindow(ctx, 30*time.Second, func(q context.Context) error { var e error; actual, e = c.ReadRoutes(q); return e }); err != nil {
			return out, err
		}
		if actual.OperationID != op.ID || actual.Revision != op.ExpectedRevision+1 || actual.Fingerprint != op.Fingerprint {
			return out, ErrRuleUnknown
		}
		result := routeResult(actual)
		if err = activationDB(ctx, func(q context.Context) error { return ledger.ObserveSourceRoutes(q, result) }); err != nil {
			return out, err
		}
		out.Source = &result
		out.Preserved = claim.Action == "close-source-route" && !claim.SourceIntroduced
		return out, nil
	case "public-rule", "close-public-rule":
		if worker != nil {
			var op store.CloudflareRuleOperation
			if err = activationDB(ctx, func(q context.Context) error {
				var e error
				op, e = ledger.IngressActivationWorkerOperation(q, claim)
				return e
			}); err != nil {
				return out, err
			}
			expected := op.Expected
			if op.Action == "create" {
				var id string
				if err = activationDB(ctx, func(q context.Context) error {
					var e error
					id, expected, e = ledger.IngressActivationRuleResponse(q, claim)
					if e != nil {
						return e
					}
					if id != op.ID {
						return store.ErrIngressChanged
					}
					return nil
				}); err != nil {
					return out, err
				}
			}
			if expected.ID == "" {
				return out, ErrRuleUnknown
			}
			var actual CloudflareRule
			err = activationWindow(ctx, 30*time.Second, func(q context.Context) error { var e error; actual, e = worker.Read(q, expected.ID); return e })
			fact := store.CloudflareRuleFact{}
			if op.Action == "delete" {
				if !errors.Is(err, ErrGone) {
					if err == nil {
						err = ErrRuleUnknown
					}
					return out, err
				}
				err = nil
				out.Removed = true
			} else {
				if err != nil {
					return out, err
				}
				if !worker.owns(actual) || !actual.Enabled || ruleFact(actual) != expected {
					return out, ErrRuleConflict
				}
				fact = ruleFact(actual)
			}
			if err = activationDB(ctx, func(q context.Context) error {
				return ledger.RecordIngressActivationWorkerRead(q, claim, op, expected.ID, fact)
			}); err != nil {
				return out, err
			}
			out.Rule = &fact
			return out, nil
		}
		if forward == nil {
			return out, ErrRuleUnknown
		}
		if err = activationDB(ctx, func(q context.Context) error { return ledger.IngressActivationForwardStep(q, claim) }); err != nil {
			return out, err
		}
		var rows []store.ForwardRuleIntent
		if err = activationDB(ctx, func(q context.Context) error {
			var e error
			rows, e = ledger.ForwardRules(q, claim.SourceID, claim.Generation, forward.account, forward.rules.zone, forward.domain)
			return e
		}); err != nil {
			return out, err
		}
		selected := activationRoute(claim)
		var intent *store.ForwardRuleIntent
		for i := range rows {
			if rows[i].Destination.Route == selected {
				if intent != nil {
					return out, ErrRuleConflict
				}
				intent = &rows[i]
			}
		}
		if intent == nil || intent.Fact.ID == "" {
			return out, ErrRuleUnknown
		}
		var actual CloudflareRule
		err = activationWindow(ctx, 30*time.Second, func(q context.Context) error {
			var e error
			actual, e = forward.Read(q, intent.Fact.ID, selected)
			return e
		})
		if claim.Action == "close-public-rule" {
			if intent.State != "delete_issued" && intent.State != "removed" {
				return out, ErrRuleUnknown
			}
			if !errors.Is(err, ErrGone) {
				if err == nil {
					err = ErrRuleUnknown
				}
				return out, err
			}
			err = nil
			if err = activationDB(ctx, func(q context.Context) error { return ledger.ConfirmForwardRuleDelete(q, *intent) }); err != nil {
				return out, err
			}
			fact := store.CloudflareRuleFact{}
			out.Rule = &fact
			out.Removed = true
			return out, nil
		}
		if err != nil {
			return out, err
		}
		if intent.State != "create_responded" && intent.State != "created" || !actual.Enabled || ruleFact(actual) != intent.Fact {
			return out, ErrRuleConflict
		}
		if err = activationWindow(ctx, 30*time.Second, func(q context.Context) error {
			return forward.VerifyDestination(q, intent.Destination.DestinationID, selected)
		}); err != nil {
			return out, err
		}
		if err = activationDB(ctx, func(q context.Context) error { return ledger.ConfirmForwardRuleCreate(q, *intent, ruleFact(actual)) }); err != nil {
			return out, err
		}
		fact := ruleFact(actual)
		out.Rule = &fact
		return out, nil
	case "destination":
		if forward == nil {
			return out, ErrConfiguration
		}
		if err = activationDB(ctx, func(q context.Context) error { return ledger.IngressActivationForwardStep(q, claim) }); err != nil {
			return out, err
		}
		selected := activationRoute(claim)
		var intent store.ForwardDestinationIntent
		if err = activationDB(ctx, func(q context.Context) error {
			var e error
			intent, e = ledger.ReadForwardDestination(q, claim.SourceID, claim.Generation, forward.account, forward.rules.zone, forward.domain, selected)
			return e
		}); err != nil {
			return out, err
		}
		if intent.State != "created" || intent.DestinationID == "" {
			return out, ErrRuleUnknown
		}
		if err = activationWindow(ctx, 30*time.Second, func(q context.Context) error { return forward.VerifyDestination(q, intent.DestinationID, selected) }); err != nil {
			return out, err
		}
		out.DestinationID, out.DestinationVerified = intent.DestinationID, true
		return out, nil
	}
	return out, ErrConfiguration
}
