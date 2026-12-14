package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

func ingressSwitchProvider(ctx context.Context, tx *sql.Tx, r ingressSwitchRecord, source, generation string) (string, bool, error) {
	provider := ""
	found := 0
	for _, v := range r.binding.Sources {
		if v.ID == source && v.Generation == generation {
			provider = v.Provider
			found++
		}
	}
	if found != 1 {
		return "", false, ErrIngressSwitchConflict
	}
	var forward bool
	e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.forward_source WHERE source_id=$1 AND generation=$2)`, source, generation).Scan(&forward)
	if e != nil {
		return "", false, e
	}
	return provider, forward, nil
}

// Read back only the original issued ledgers. A matching textual address or a
// current desired flag cannot stand in for its exact operation and binding.
func ingressSwitchResultRecorded(ctx context.Context, tx *sql.Tx, c IngressSwitchClaim, request ingressSwitchRecord, step ingressSwitchStepRecord, r IngressSwitchExternalResult, now time.Time) error {
	if step.operation != r.OperationID || step.issued == nil || r.StartedAt.Before(*step.issued) {
		return ErrIngressSwitchConflict
	}
	if step.readbackKind == "existing-state" {
		if !ingressSwitchSameExistingReadback(step.expectedReadback, r) {
			return ErrIngressSwitchConflict
		}
		return ingressSwitchExistingRecorded(ctx, tx, c, request, r)
	}
	if step.readbackKind != "mutation" {
		return ErrIngressSwitchConflict
	}
	binding := forwardBinding(c.SourceID, c.Generation, c.Target).Key()
	provider, forward, e := ingressSwitchProvider(ctx, tx, request, c.SourceID, c.Generation)
	if e != nil {
		return e
	}
	switch c.Action {
	case "target-local", "close-old-local":
		op, e := scanIngressOperation(tx.QueryRowContext(ctx, ingressOperationSelect+` WHERE id=$1 AND source_id=$2 AND generation=$3`, r.OperationID, c.SourceID, c.Generation))
		if e != nil {
			return e
		}
		if op.State != "confirmed" || op.CutoverStepID != c.StepID || op.ActivationStepID != "" || op.ExpectedRevision+1 != r.Source.Revision || op.Fingerprint != r.Source.Fingerprint {
			return ErrIngressSwitchConflict
		}
		var revision, sequence int64
		var fp string
		e = tx.QueryRowContext(ctx, `SELECT revision,sequence,fingerprint FROM mail.ingress_route_state WHERE source_id=$1 AND generation=$2`, c.SourceID, c.Generation).Scan(&revision, &sequence, &fp)
		if e != nil {
			return e
		}
		if revision != r.Source.Revision || sequence != r.Source.Sequence || fp != r.Source.Fingerprint {
			return ErrIngressSwitchConflict
		}
		rows, e := tx.QueryContext(ctx, `SELECT id,first_sequence,closed_sequence FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 ORDER BY id`, c.SourceID, c.Generation)
		if e != nil {
			return e
		}
		type saved struct {
			first  int64
			closed sql.NullInt64
		}
		actual := map[string]saved{}
		for rows.Next() {
			var id string
			var v saved
			if e = rows.Scan(&id, &v.first, &v.closed); e != nil {
				rows.Close()
				return e
			}
			actual[id] = v
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		if len(actual) != len(r.Source.Bindings) {
			return ErrIngressSwitchConflict
		}
		seen := map[string]bool{}
		for _, v := range r.Source.Bindings {
			a, ok := actual[v.Key()]
			if !ok || seen[v.Key()] || !v.IngressBinding.valid() || v.SourceID != c.SourceID || v.Generation != c.Generation || a.first != v.FirstSequence || a.closed.Valid != (v.ClosedSequence != nil) || a.closed.Valid && a.closed.Int64 != *v.ClosedSequence {
				return ErrIngressSwitchConflict
			}
			seen[v.Key()] = true
		}
		selected, ok := actual[binding]
		if !ok || selected.closed.Valid != (c.Action == "close-old-local") {
			return ErrIngressSwitchConflict
		}
	case "destination":
		if !forward {
			if !r.NotApplicable || step.operation != c.StepID {
				return ErrIngressSwitchConflict
			}
			return nil
		}
		var id, cutover, state string
		e = tx.QueryRowContext(ctx, `SELECT COALESCE(destination_id,''),COALESCE(cutover_step_id::text,''),state FROM mail.forward_destination WHERE binding_id=$1 AND source_id=$2`, binding, c.SourceID).Scan(&id, &cutover, &state)
		if e != nil {
			return e
		}
		if r.NotApplicable || id != r.DestinationID || state != "created" || cutover != c.StepID || step.operation != c.StepID {
			return ErrIngressSwitchConflict
		}
	case "target-public", "close-old-public":
		if provider == "cloud-relay" && !forward {
			if !r.NotApplicable || step.operation != c.StepID {
				return ErrIngressSwitchConflict
			}
			return nil
		}
		if r.NotApplicable {
			return ErrIngressSwitchConflict
		}
		if provider == "worker-r2" {
			op, e := scanCloudflareOperation(tx.QueryRowContext(ctx, cloudflareOperationSelect+` WHERE o.id=$1 AND o.source_id=$2 AND o.address=$3`, r.OperationID, c.SourceID, c.Target.Address))
			if e != nil {
				return e
			}
			expectedAction := "create"
			if c.Action == "close-old-public" {
				expectedAction = "delete"
			}
			if op.CutoverStepID != c.StepID || op.ActivationStepID != "" || op.State != "confirmed" || op.Action != expectedAction || op.Generation != c.Generation {
				return ErrIngressSwitchConflict
			}
			var id, fp string
			e = tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),COALESCE(fingerprint,'') FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3`, c.SourceID, c.Generation, c.Target.Address).Scan(&id, &fp)
			if e != nil {
				return e
			}
			if (CloudflareRuleFact{ID: id, Fingerprint: fp}) != *r.Rule {
				return ErrIngressSwitchConflict
			}
		} else if provider == "cloud-relay" && forward {
			var id, fp, state, cutover string
			e = tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),COALESCE(fingerprint,''),state,COALESCE(cutover_step_id::text,'') FROM mail.forward_rule WHERE binding_id=$1 AND source_id=$2`, binding, c.SourceID).Scan(&id, &fp, &state, &cutover)
			if e != nil {
				return e
			}
			if cutover != c.StepID || step.operation != c.StepID {
				return ErrIngressSwitchConflict
			}
			if c.Action == "target-public" {
				if state != "created" || (CloudflareRuleFact{ID: id, Fingerprint: fp}) != *r.Rule {
					return ErrIngressSwitchConflict
				}
			} else if state != "removed" {
				return ErrIngressSwitchConflict
			}
		} else {
			return ErrIngressSwitchConflict
		}
	case "verify-public":
		if step.operation != c.StepID {
			return ErrIngressSwitchConflict
		}
		child, e := scanIngressSwitchChild(tx.QueryRowContext(ctx, ingressSwitchChildSelect+` WHERE id=$1`, c.ChildID))
		if e != nil {
			return e
		}
		scope, e := ingressSwitchPublicScope(ctx, tx, request, child, r.Public)
		if e != nil {
			return e
		}
		if !ValidatePublicIngressObservation(scope, *r.Public, now) {
			return ErrIngressSwitchConflict
		}
	default:
		return ErrIngressSwitchConflict
	}
	return nil
}

func ingressSwitchAdvance(action, from string) (string, string) {
	switch action {
	case "target-local":
		return "target-local-confirmed", "destination-pending"
	case "destination":
		return "destination-confirmed", "target-public-pending"
	case "target-public":
		if from == "old-public-closed" { // older order
			return "target-public-confirmed", "public-path-pending"
		}
		return "target-public-confirmed", "old-public-close-pending"
	case "close-old-public":
		if from == "target-public-confirmed" {
			return "old-public-closed", "public-path-pending"
		}
		return "old-public-closed", "target-public-pending"
	case "verify-public":
		return "public-path-confirmed", "old-local-close-pending"
	case "close-old-local":
		return "complete", "switch-complete"
	}
	return "", ""
}

// Recording a finish is not another network operation or a permission renewal.
// Every external fact must already be confirmed in its original exact ledger.
func (s Store) FinishIngressSwitchStep(ctx context.Context, c IngressSwitchClaim, result IngressSwitchExternalResult, d IngressSwitchDeployment) (IngressSwitchView, error) {
	var out IngressSwitchView
	if !ingressSwitchClaimValid(c) || !ingressSwitchResultValid(c, result, time.Now()) {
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
	request, e := scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, c.RequestID))
	if e != nil {
		return out, e
	}
	if step.state == "observed" {
		out, e = ingressSwitchView(ctx, tx, request)
		if e != nil {
			return out, e
		}
		return out, tx.Commit()
	}
	gates, e := readLockedIngressSwitchGates(ctx, tx, c)
	if e != nil {
		return out, e
	}
	now := gates[c.TargetSource].now
	sid, e := verificationSession(ctx, tx, c.authority, false)
	if e != nil || sid != c.sessionID {
		return out, ErrSessionDenied
	}
	if step.state != "issued" || step.issued == nil || nextIngressSwitchAction(child.state, child.reason) != c.Action || !step.postgres.Equal(gates[c.TargetSource].postgres) || now.Before(step.started) || !now.Before(step.until) || !ingressSwitchResultValid(c, result, now) || d.CheckedAt.Before(result.CheckedAt) {
		return out, ErrIngressSwitchConflict
	}
	if e = ingressSwitchDeploymentMatches(ctx, tx, request, d, gates, []string{child.address}); e != nil {
		return out, e
	}
	if e = ingressSwitchChildCurrent(ctx, tx, child); e != nil {
		return out, e
	}
	if e = ingressSwitchResultRecorded(ctx, tx, c, request, step, result, now); e != nil {
		return out, e
	}
	// Explicit wire for private history. Public DTOs do not expose this payload.
	type wire struct {
		ReadbackKind                                       string
		SourceID, Generation, Action, Address, OperationID string
		StartedAt, CheckedAt                               time.Time
		Source                                             *IngressRouteResult
		Rule                                               *CloudflareRuleFact
		DestinationID                                      string
		DestinationVerified, NotApplicable, Removed        bool
		Public                                             json.RawMessage
	}
	stored := wire{ReadbackKind: step.readbackKind, SourceID: result.SourceID, Generation: result.Generation, Action: result.Action, Address: result.Address, OperationID: result.OperationID, StartedAt: result.StartedAt, CheckedAt: result.CheckedAt, Source: result.Source, Rule: result.Rule, DestinationID: result.DestinationID, DestinationVerified: result.DestinationVerified, NotApplicable: result.NotApplicable, Removed: result.Removed}
	if result.Public != nil {
		stored.Public, e = encodePublicObservation(*result.Public)
		if e != nil {
			return out, e
		}
	}
	raw, e := json.Marshal(stored)
	if e != nil || len(raw) > 2*1024*1024 {
		return out, ErrIngressSwitchConflict
	}
	state, reason := ingressSwitchAdvance(c.Action, child.state)
	if state == "" {
		return out, ErrIngressSwitchConflict
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET state='observed',reason='step-observed',observed=$2,finished_at=$3 WHERE id=$1`, step.id, raw, now); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_child SET state=$2,reason=$3,updated_at=$4::timestamptz,completed_at=CASE WHEN $2='complete' THEN $4::timestamptz ELSE NULL END WHERE id=$1`, child.id, state, reason, now); e != nil {
		return out, e
	}
	var complete bool
	if e = tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM mail.ingress_switch_child WHERE request_id=$1 AND state<>'complete')`, request.id).Scan(&complete); e != nil {
		return out, e
	}
	requestState, requestReason := "pending", "explicit-switch-pending"
	if complete {
		requestState, requestReason = "complete", "switch-complete"
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_request SET state=$2,reason=$3,version=version+1,updated_at=$4 WHERE id=$1`, request.id, requestState, requestReason, now); e != nil {
		return out, e
	}
	request, e = scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, request.id))
	if e != nil {
		return out, e
	}
	out, e = ingressSwitchView(ctx, tx, request)
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// No-op provider steps and public DNS/provider GET observations still have one
// issued identity. This method does not permit a provider mutation; real writes
// must issue through the existing source/CF/forward ledger methods.
func (s Store) IssueIngressSwitchObservation(ctx context.Context, c IngressSwitchClaim) error {
	if !ingressSwitchClaimValid(c) || c.Action == "target-local" || c.Action == "close-old-local" {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = lockIngressMutationGate(ctxWithSwitch(ctx, c), tx, c.SourceID, c.Generation); e != nil {
		return e
	}
	if e = lockIngressTargets(ctx, tx, []string{c.Target.MailboxID}); e != nil {
		return e
	}
	child, step, e := lockIngressSwitchChild(ctx, tx, c)
	if e != nil {
		return e
	}
	if e = ingressSwitchStepCurrent(ctx, tx, c, child, step, true); e != nil {
		return e
	}
	request, e := scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, c.RequestID))
	if e != nil {
		return e
	}
	if c.Action != "verify-public" {
		provider, forward, e := ingressSwitchProvider(ctx, tx, request, c.SourceID, c.Generation)
		if e != nil {
			return e
		}
		if forward || c.Action != "destination" && provider != "cloud-relay" {
			return ErrIngressSwitchConflict
		}
	}
	issued := ingressSwitchIssuedReadback{}
	if c.Action == "verify-public" {
		scope, e := ingressSwitchPublicScope(ctx, tx, request, child, nil)
		if e != nil {
			return e
		}
		wire := ingressSwitchScopeToWire(scope)
		issued.Public = &wire
	}
	raw, e := json.Marshal(issued)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET issued_readback=$2::jsonb WHERE id=$1 AND state='prepared' AND issued_at IS NULL`, c.StepID, raw); e != nil {
		return e
	}
	p := IngressRoutePermission{CutoverStepID: c.StepID, LeaseToken: c.LeaseToken, ExpiresAt: c.LeaseUntil}
	if e = issueIngressSwitchPermission(ctxWithSwitch(ctx, c), tx, p, c.StepID); e != nil {
		return e
	}
	return tx.Commit()
}
