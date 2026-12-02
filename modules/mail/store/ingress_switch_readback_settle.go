package store

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Called only inside the second, full-current-proof transaction. These writes
// acknowledge the original GET outcome; there is no provider call, no fresh
// operation/claim, and no replacement of an unknown CREATE identity.
func settleIngressSwitchOriginal(ctx context.Context, tx *sql.Tx, c IngressSwitchReadbackClaim, request ingressSwitchRecord, step ingressSwitchStepRecord, result IngressSwitchExternalResult) error {
	if result.OperationID != c.OriginalOperationID || step.operation != c.OriginalOperationID || step.issued == nil {
		return ErrIngressSwitchConflict
	}
	if c.Kind == "source" {
		if result.Source == nil || result.Source.OperationID != c.OriginalOperationID || result.Source.Revision != c.SourceRevision || result.Source.Fingerprint != c.SourceFingerprint {
			return ErrIngressSwitchConflict
		}
		if step.readbackKind == "existing-state" && !ingressSwitchSameExistingReadback(step.expectedReadback, result) {
			return ErrIngressSwitchConflict
		}
		return observeSourceRoutesTx(ctx, tx, *result.Source)
	}
	if step.readbackKind == "existing-state" {
		if !ingressSwitchSameExistingReadback(step.expectedReadback, result) {
			return ErrIngressSwitchConflict
		}
		return ingressSwitchExistingRecorded(ctx, tx, c.original, request, result)
	}
	if step.readbackKind != "mutation" {
		return ErrIngressSwitchConflict
	}
	switch c.Kind {
	case "worker":
		if result.Rule == nil {
			return ErrIngressSwitchConflict
		}
		op, e := scanCloudflareOperation(tx.QueryRowContext(ctx, cloudflareOperationSelect+` WHERE o.id=$1 FOR UPDATE OF o`, c.OriginalOperationID))
		if e != nil {
			return e
		}
		if op.CutoverStepID != c.StepID || op.ActivationStepID != "" || op.SourceID != c.SourceID || op.Generation != c.Generation || op.Address != c.Target.Address || op.State != "issued" && op.State != "superseded" && op.State != "confirmed" {
			return ErrIngressSwitchConflict
		}
		expectedAction := "create"
		if c.Action == "close-old-public" {
			expectedAction = "delete"
		}
		if op.Action != expectedAction {
			return ErrIngressSwitchConflict
		}
		if op.Action == "create" {
			var response []byte
			var exact CloudflareRuleFact
			if e = tx.QueryRowContext(ctx, `SELECT provider_response FROM mail.ingress_switch_step WHERE id=$1 AND operation_id=$2`, c.StepID, c.OriginalOperationID).Scan(&response); e != nil {
				return e
			}
			if len(response) == 0 || len(response) > 4096 || json.Unmarshal(response, &exact) != nil || exact != c.Rule || *result.Rule != exact || exact.ID == "" {
				return ErrIngressSwitchUnknown
			}
		} else if op.Expected != c.Rule || !result.Removed || *result.Rule != (CloudflareRuleFact{}) {
			return ErrIngressSwitchConflict
		}
		binding, e := scanCloudflareBinding(tx.QueryRowContext(ctx, cloudflareBindingSelect+` WHERE source_id=$1 AND address=$2 FOR UPDATE`, c.SourceID, c.Target.Address))
		if e != nil {
			return e
		}
		if binding.Generation != c.Generation || binding.Worker != op.Worker || binding.Fact != op.Expected && binding.Fact != *result.Rule {
			return ErrIngressSwitchConflict
		}
		if op.State == "confirmed" {
			var id, fp string
			if e = tx.QueryRowContext(ctx, `SELECT COALESCE(result_id,''),COALESCE(result_fingerprint,'') FROM mail.cloudflare_rule_operation WHERE id=$1`, op.ID).Scan(&id, &fp); e != nil {
				return e
			}
			if (CloudflareRuleFact{ID: id, Fingerprint: fp}) != *result.Rule || binding.Fact != *result.Rule {
				return ErrIngressSwitchConflict
			}
			return nil
		}
		if _, e = tx.ExecContext(ctx, `UPDATE mail.cloudflare_rule SET rule_id=NULLIF($3,''),fingerprint=NULLIF($4,''),observed_at=clock_timestamp() WHERE source_id=$1 AND address=$2`, c.SourceID, c.Target.Address, result.Rule.ID, result.Rule.Fingerprint); e != nil {
			return e
		}
		res, e := tx.ExecContext(ctx, `UPDATE mail.cloudflare_rule_operation SET state='confirmed',result_id=NULLIF($3,''),result_fingerprint=NULLIF($4,''),last_error='',confirmed_at=clock_timestamp(),lease_token=NULL,lease_until=NULL WHERE id=$1 AND cutover_step_id=$2 AND state IN('issued','superseded')`, op.ID, c.StepID, result.Rule.ID, result.Rule.Fingerprint)
		if e != nil {
			return e
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			return ErrIngressSwitchConflict
		}
		return nil
	case "forward":
		if result.Rule == nil || c.Rule.ID == "" {
			return ErrIngressSwitchConflict
		}
		var id, fp, state, cutover string
		binding := forwardBinding(c.SourceID, c.Generation, c.Target).Key()
		e := tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),COALESCE(fingerprint,''),state,COALESCE(cutover_step_id::text,'') FROM mail.forward_rule WHERE binding_id=$1 AND source_id=$2 FOR UPDATE`, binding, c.SourceID).Scan(&id, &fp, &state, &cutover)
		if e != nil {
			return e
		}
		if cutover != c.StepID || (CloudflareRuleFact{ID: id, Fingerprint: fp}) != c.Rule {
			return ErrIngressSwitchConflict
		}
		desired := "created"
		if c.Action == "target-public" {
			if state != "create_responded" && state != "created" || *result.Rule != c.Rule {
				return ErrIngressSwitchConflict
			}
		} else {
			if c.Action != "close-old-public" || state != "delete_issued" && state != "removed" || !result.Removed || *result.Rule != (CloudflareRuleFact{}) {
				return ErrIngressSwitchConflict
			}
			desired = "removed"
		}
		res, e := tx.ExecContext(ctx, `UPDATE mail.forward_rule SET state=$3,updated_at=clock_timestamp() WHERE binding_id=$1 AND cutover_step_id=$2 AND rule_id=$4 AND fingerprint=$5`, binding, c.StepID, desired, c.Rule.ID, c.Rule.Fingerprint)
		if e != nil {
			return e
		}
		if n, e := res.RowsAffected(); e != nil || n != 1 {
			return ErrIngressSwitchConflict
		}
		return nil
	case "destination":
		if result.DestinationID != c.DestinationID || !result.DestinationVerified {
			return ErrIngressSwitchConflict
		}
		return nil // The original response, if any, was persisted before Verify GET.
	case "public":
		if result.Public == nil || result.Public.Scope != c.PublicScope {
			return ErrIngressSwitchConflict
		}
		return nil
	case "not-applicable":
		if !result.NotApplicable {
			return ErrIngressSwitchConflict
		}
		return nil
	default:
		return ErrIngressSwitchUnknown
	}
}
