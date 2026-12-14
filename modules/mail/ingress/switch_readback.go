package ingress

import (
	"context"
	"errors"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// Readback has no authorize callback, mutation context, Stage/Issue, Create,
// Replace/Delete, Confirm, or retry. A missing original ID stays unknown.
func (s SwitchExecutor) Readback(ctx context.Context, c store.IngressSwitchReadbackClaim) (out store.IngressSwitchExternalResult, err error) {
	out = store.IngressSwitchExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, OperationID: c.OriginalOperationID}
	if !store.ValidateIngressSwitchReadbackClaim(c) || s.Source == nil || c.SourceID != s.Spec.ID || c.Generation != s.Spec.Generation || c.SourceID != s.Source.cfg.ID || c.Generation != s.Source.cfg.Generation || !time.Now().Before(c.Deadline) {
		return out, ErrConfiguration
	}
	// The total driver cap includes the one actual GET/observation. It does not
	// reset either the finite read intent or the expired original mutation lease.
	work, done := context.WithDeadline(ctx, c.Deadline)
	defer done()
	read, cancel := context.WithTimeout(work, 60*time.Second)
	defer cancel()
	out.StartedAt = time.Now().UTC()
	switch c.Kind {
	case "unavailable":
		return out, ErrRuleUnknown
	case "not-applicable":
		if c.Action == "destination" && s.Forward != nil || c.Action != "destination" && (s.Spec.Provider != "cloud-relay" || s.Forward != nil || s.Worker != nil) {
			return out, ErrConfiguration
		}
		out.NotApplicable = true
		out.Removed = c.Action == "close-old-public"
	case "source":
		if c.Action != "target-local" && c.Action != "close-old-local" {
			return out, ErrConfiguration
		}
		var actual RouteState
		err = switchWindow(read, 30*time.Second, func(w context.Context) error { var e error; actual, e = s.Source.ReadRoutes(w); return e })
		if err != nil {
			return out, err
		}
		value := routeResult(actual)
		out.Source = &value
		out.OperationID = actual.OperationID
		out.Removed = c.Action == "close-old-local"
	case "destination":
		if c.Action != "destination" || s.Forward == nil || c.DestinationID == "" {
			return out, ErrConfiguration
		}
		err = switchWindow(read, 30*time.Second, func(w context.Context) error { return s.Forward.VerifyDestination(w, c.DestinationID, c.Target) })
		if err != nil {
			return out, err
		}
		out.DestinationID = c.DestinationID
		out.DestinationVerified = true
	case "worker", "forward":
		if c.Action != "target-public" && c.Action != "close-old-public" || c.Rule.ID == "" {
			return out, ErrConfiguration
		}
		var actual CloudflareRule
		err = switchWindow(read, 30*time.Second, func(w context.Context) error {
			var e error
			if c.Kind == "worker" {
				if s.Worker == nil || s.Worker.Client == nil {
					return ErrConfiguration
				}
				actual, e = s.Worker.Client.Read(w, c.Rule.ID)
			} else {
				if s.Forward == nil {
					return ErrConfiguration
				}
				if c.Action == "close-old-public" {
					actual, e = s.Forward.readAny(w, c.Rule.ID)
				} else {
					actual, e = s.Forward.Read(w, c.Rule.ID, c.Target)
				}
			}
			return e
		})
		absent := errors.Is(err, ErrGone)
		if err != nil && !absent {
			return out, err
		}
		if !absent && c.Action == "close-old-public" && ruleFact(actual) != c.Rule {
			// Handed over in place by target-public: the old rule is gone and
			// its ID holds exactly the target's confirmed rule.
			var handed store.CloudflareRuleFact
			if err = switchDB(read, func(w context.Context) error {
				var e error
				handed, e = s.Store.IngressSwitchHandedRule(w, c.TargetSource, c.TargetGeneration, c.Target.Address)
				return e
			}); err != nil {
				return out, err
			}
			if handed.ID == "" || handed.ID != actual.ID || ruleFact(actual) != handed {
				return out, ErrRuleConflict
			}
			absent = true
		}
		fact := store.CloudflareRuleFact{}
		if !absent {
			fact = ruleFact(actual)
		}
		out.Rule = &fact
		out.Removed = c.Action == "close-old-public" && absent
	case "public":
		if c.Action != "verify-public" || s.Public == nil || c.PublicScope.Validate() != nil {
			return out, ErrConfiguration
		}
		actual, e := s.Public.ObservePublicIngress(read, c.PublicScope, nil)
		if e != nil {
			return out, e
		}
		out.Public = &actual
		out.CheckedAt = actual.CheckedAt
		return out, nil
	default:
		return out, ErrConfiguration
	}
	out.CheckedAt = time.Now().UTC()
	return out, nil
}
