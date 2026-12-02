package store

import (
	"context"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// The full source CAS preserves every unselected current route. Only the fixed
// original child may be added or withdrawn; a later directory enumeration is
// never used to expand the administrator's selection.
func (s Store) IngressSwitchRoutes(ctx context.Context, c IngressSwitchClaim) ([]IngressRoute, error) {
	if !ingressSwitchClaimValid(c) {
		return nil, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	g, e := lockIngressMutationGate(ctxWithSwitch(ctx, c), tx, c.SourceID, c.Generation)
	if e != nil {
		return nil, e
	}
	known, e := knownIngressRoutes(ctx, tx, c.SourceID, c.Generation)
	if e != nil {
		return nil, e
	}
	if e = lockIngressMutationTargets(ctxWithSwitch(ctx, c), tx, g, known); e != nil {
		return nil, e
	}
	child, step, e := lockIngressSwitchChild(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	if e = ingressSwitchStepCurrent(ctx, tx, c, child, step, false); e != nil {
		return nil, e
	}
	closing := c.Action == "close-old-local" || c.Action == "close-old-public"
	routes := []IngressRoute{}
	found := false
	for _, route := range known {
		if route.Address == c.Target.Address {
			if route != c.Target {
				return nil, ErrIngressSwitchConflict
			}
			found = true
			if closing {
				continue
			}
		}
		routes = append(routes, route)
	}
	if !closing && !found {
		routes = append(routes, c.Target)
	}
	_, _, e = IngressRoutesFingerprint(routes)
	if e != nil {
		return nil, e
	}
	return routes, tx.Commit()
}

func (s Store) IngressSwitchPublicScope(ctx context.Context, c IngressSwitchClaim) (sourceproof.Scope, error) {
	var out sourceproof.Scope
	if !ingressSwitchClaimValid(c) || c.Action != "verify-public" || c.SourceID != c.TargetSource || c.Generation != c.TargetGeneration {
		return out, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = lockIngressMutationGate(ctxWithSwitch(ctx, c), tx, c.SourceID, c.Generation); e != nil {
		return out, e
	}
	if e = lockIngressTargets(ctx, tx, []string{c.Target.MailboxID}); e != nil {
		return out, e
	}
	child, step, e := lockIngressSwitchChild(ctx, tx, c)
	if e != nil {
		return out, e
	}
	if e = ingressSwitchStepCurrent(ctx, tx, c, child, step, false); e != nil {
		return out, e
	}
	request, e := scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, c.RequestID))
	if e != nil {
		return out, e
	}
	out, e = ingressSwitchPublicScope(ctx, tx, request, child, nil)
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}
