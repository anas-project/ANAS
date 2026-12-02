package store

import (
	"context"
	"encoding/json"
)

// Keep a CREATE's own exact response before an independent GET. This writes
// historical evidence only; it neither renews nor returns an execution claim.
func (s Store) RecordIngressSwitchRuleResponse(ctx context.Context, c IngressSwitchClaim, op CloudflareRuleOperation, fact CloudflareRuleFact) error {
	if !ingressSwitchClaimValid(c) || c.Action != "target-public" || op.Action != "create" || op.CutoverStepID != c.StepID || op.ActivationStepID != "" || op.SourceID != c.SourceID || op.Generation != c.Generation || op.Address != c.Target.Address || !fact.valid() || fact.ID == "" {
		return ErrIngressSwitchConflict
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	step, e := scanIngressSwitchStep(tx.QueryRowContext(ctx, ingressSwitchStepSelect+` WHERE id=$1 FOR UPDATE`, c.StepID))
	if e != nil {
		return e
	}
	if !step.matches(c) || step.operation != op.ID || step.readbackKind != "mutation" || step.issued == nil || step.state != "issued" && step.state != "unknown" && step.state != "observed" {
		return ErrIngressSwitchConflict
	}
	var previous []byte
	if e = tx.QueryRowContext(ctx, `SELECT provider_response FROM mail.ingress_switch_step WHERE id=$1`, c.StepID).Scan(&previous); e != nil {
		return e
	}
	if len(previous) != 0 {
		var old CloudflareRuleFact
		if json.Unmarshal(previous, &old) != nil || old != fact {
			return ErrIngressSwitchConflict
		}
		return tx.Commit()
	}
	actual, e := scanCloudflareOperation(tx.QueryRowContext(ctx, cloudflareOperationSelect+` WHERE o.id=$1`, op.ID))
	if e != nil {
		return e
	}
	if actual.SourceID != c.SourceID || actual.Generation != c.Generation || actual.Address != c.Target.Address || actual.CutoverStepID != c.StepID || actual.ActivationStepID != "" || actual.Action != "create" || actual.State != "issued" && actual.State != "superseded" {
		return ErrIngressSwitchConflict
	}
	raw, e := json.Marshal(fact)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET provider_response=$2 WHERE id=$1`, c.StepID, raw); e != nil {
		return e
	}
	return tx.Commit()
}
