package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

type ingressSwitchResultWire struct {
	ReadbackKind                                       string
	SourceID, Generation, Action, Address, OperationID string
	StartedAt, CheckedAt                               time.Time
	Source                                             *IngressRouteResult
	Rule                                               *CloudflareRuleFact
	DestinationID                                      string
	DestinationVerified, NotApplicable, Removed        bool
	Public                                             json.RawMessage
}

func ingressSwitchResultPayload(kind string, r IngressSwitchExternalResult) ([]byte, error) {
	w := ingressSwitchResultWire{ReadbackKind: kind, SourceID: r.SourceID, Generation: r.Generation, Action: r.Action, Address: r.Address, OperationID: r.OperationID, StartedAt: r.StartedAt, CheckedAt: r.CheckedAt, Source: r.Source, Rule: r.Rule, DestinationID: r.DestinationID, DestinationVerified: r.DestinationVerified, NotApplicable: r.NotApplicable, Removed: r.Removed}
	if r.Public != nil {
		var e error
		w.Public, e = encodePublicObservation(*r.Public)
		if e != nil {
			return nil, e
		}
	}
	raw, e := json.Marshal(w)
	if e != nil || len(raw) > 2*1024*1024 {
		return nil, ErrIngressSwitchConflict
	}
	return raw, nil
}

// This is an envelope for private historical facts, not a success predicate.
// An original-ID GET which reports a different revision/fingerprint is retained
// but cannot pass the independent exact-original settlement predicates.
func ingressSwitchReadbackEnvelope(c IngressSwitchReadbackClaim, r IngressSwitchExternalResult, now time.Time) bool {
	if r.SourceID != c.SourceID || r.Generation != c.Generation || r.Action != c.Action || r.Address != c.Target.Address || !verificationUUID(r.OperationID) || r.StartedAt.Before(c.StartedAt) || r.CheckedAt.Before(r.StartedAt) || r.CheckedAt.After(now) || r.CheckedAt.After(c.Deadline) || now.Sub(r.CheckedAt) > 90*time.Second {
		return false
	}
	switch c.Kind {
	case "source":
		return r.Source != nil && r.Source.SourceID == c.SourceID && r.Source.Generation == c.Generation && len(r.Source.Bindings) <= 5000 && r.Rule == nil && r.Public == nil && r.DestinationID == "" && !r.NotApplicable
	case "worker", "forward":
		return r.Source == nil && r.Rule != nil && r.Rule.valid() && r.Public == nil && r.DestinationID == "" && !r.NotApplicable
	case "destination":
		return r.Source == nil && r.Rule == nil && r.Public == nil && r.DestinationID == c.DestinationID && r.DestinationVerified && !r.NotApplicable
	case "not-applicable":
		return r.Source == nil && r.Rule == nil && r.Public == nil && r.DestinationID == "" && r.NotApplicable
	case "public":
		return r.Source == nil && r.Rule == nil && r.Public != nil && r.Public.Scope == c.PublicScope && r.DestinationID == "" && !r.NotApplicable && r.CheckedAt.Equal(r.Public.CheckedAt)
	}
	return false
}
func ingressSwitchReadbackRow(ctx context.Context, tx *sql.Tx, c IngressSwitchReadbackClaim) (string, error) {
	var state string
	var same bool
	e := tx.QueryRowContext(ctx, `SELECT state,expected=$2::jsonb AND request_id=$3 AND step_id=$4 AND input_version=$5 AND actor=$6 AND administrator_group=$7 AND session_id=$8 AND started_at=$9 AND deadline=$10 FROM mail.ingress_switch_readback WHERE id=$1 FOR UPDATE`, c.ID, c.snapshot, c.RequestID, c.StepID, c.Version, c.authority.Owner, c.authority.Group, c.sessionID, c.StartedAt, c.Deadline).Scan(&state, &same)
	if e != nil {
		return "", e
	}
	if !same {
		return "", ErrIngressSwitchConflict
	}
	return state, nil
}

// Phase one acknowledges the actual private GET history independently of the
// current deployment. Phase two uses the SAME caller context/deadline, takes
// the full normal source/target/binding/child lock order, and may only settle
// this original issued operation. It never creates or extends an effect lease.
func (s Store) RecordIngressSwitchReadback(ctx context.Context, c IngressSwitchReadbackClaim, result IngressSwitchExternalResult, d IngressSwitchDeployment) (IngressSwitchView, error) {
	var view IngressSwitchView
	if !ValidateIngressSwitchReadbackClaim(c) {
		return view, ErrSetupVerificationInvalid
	}
	raw, e := ingressSwitchResultPayload("original-operation-readback", result)
	if e != nil {
		return view, e
	}
	view, saved, e := s.saveIngressSwitchReadbackHistory(ctx, c, result, raw)
	if e != nil || !saved {
		return view, e
	}
	if d.CheckedAt.IsZero() {
		return view, nil
	}
	advanced, commitAttempted, e := s.advanceIngressSwitchReadback(ctx, c, result, d, raw)
	if e != nil {
		// Only a known rolled-back second phase may return the acknowledged history.
		// A commit error is unknown; it is never converted into an assumed no-op.
		if commitAttempted {
			return IngressSwitchView{}, e
		}
		return view, nil
	}
	if advanced.OperationID != "" {
		return advanced, nil
	}
	return view, nil
}
func (s Store) saveIngressSwitchReadbackHistory(ctx context.Context, c IngressSwitchReadbackClaim, result IngressSwitchExternalResult, raw []byte) (IngressSwitchView, bool, error) {
	var out IngressSwitchView
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return out, false, e
	}
	defer tx.Rollback()
	r, sid, e := ingressSwitchRequestLocked(ctx, tx, c.authority, c.OperationID)
	if e != nil {
		return out, false, e
	}
	if r.id != c.RequestID || sid != c.sessionID {
		return out, false, ErrSessionDenied
	}
	child, e := scanIngressSwitchChild(tx.QueryRowContext(ctx, ingressSwitchChildSelect+` WHERE id=$1 FOR SHARE`, c.ChildID))
	if e != nil {
		return out, false, e
	}
	step, e := scanIngressSwitchStep(tx.QueryRowContext(ctx, ingressSwitchStepSelect+` WHERE id=$1 FOR UPDATE`, c.StepID))
	if e != nil {
		return out, false, e
	}
	if !child.matches(c.original) || !step.matches(c.original) || step.operation != c.OriginalOperationID || step.issued == nil {
		return out, false, ErrIngressSwitchConflict
	}
	state, e := ingressSwitchReadbackRow(ctx, tx, c)
	if e != nil {
		return out, false, e
	}
	if state != "reading" {
		out, e = ingressSwitchView(ctx, tx, r)
		if e != nil {
			return out, false, e
		}
		return out, false, tx.Commit()
	}
	var now time.Time
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return out, false, e
	}
	current, e := verificationSession(ctx, tx, c.authority, false)
	if e != nil || current != sid {
		return out, false, ErrSessionDenied
	}
	if now.Before(c.StartedAt) || !now.Before(c.Deadline) || !ingressSwitchReadbackEnvelope(c, result, now) {
		return out, false, ErrIngressSwitchConflict
	}
	res, e := tx.ExecContext(ctx, `UPDATE mail.ingress_switch_readback SET state='history-only',reason='history-only',observed=$2::jsonb,finished_at=clock_timestamp() WHERE id=$1 AND state='reading' AND deadline>clock_timestamp()`, c.ID, raw)
	if e != nil {
		return out, false, e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return out, false, ErrIngressSwitchConflict
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_request SET version=version+1,updated_at=clock_timestamp() WHERE id=$1`, r.id); e != nil {
		return out, false, e
	}
	r, e = scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, r.id))
	if e != nil {
		return out, false, e
	}
	out, e = ingressSwitchView(ctx, tx, r)
	if e != nil {
		return out, false, e
	}
	if e = tx.Commit(); e != nil {
		return IngressSwitchView{}, false, e
	}
	return out, true, nil
}

func lockIngressSwitchReadbackTargets(ctx context.Context, tx *sql.Tx, c IngressSwitchReadbackClaim, result IngressSwitchExternalResult) error {
	ids := []string{c.Target.MailboxID}
	// Include every current original binding before acquiring any binding/child
	// row, plus the original source operation's targets and this actual read.
	rows, e := tx.QueryContext(ctx, `SELECT DISTINCT mailbox_id::text FROM mail.ingress_binding WHERE source_id IN($1,$2) ORDER BY mailbox_id::text`, c.FromSource, c.TargetSource)
	if e != nil {
		return e
	}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if result.Source != nil {
		for _, b := range result.Source.Bindings {
			if !b.IngressBinding.valid() {
				return ErrIngressSwitchConflict
			}
			ids = append(ids, b.MailboxID)
		}
		op, e := scanIngressOperation(tx.QueryRowContext(ctx, ingressOperationSelect+` WHERE id=$1 AND source_id=$2`, c.OriginalOperationID, c.SourceID))
		if e != nil {
			return e
		}
		for _, v := range op.Routes {
			ids = append(ids, v.MailboxID)
		}
	}
	if e = lockIngressTargets(ctx, tx, ids); e != nil {
		return e
	}
	rows, e = tx.QueryContext(ctx, `SELECT id FROM mail.ingress_binding WHERE source_id IN($1,$2) ORDER BY source_id,id FOR UPDATE`, c.FromSource, c.TargetSource)
	if e != nil {
		return e
	}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return e
		}
	}
	e = rows.Err()
	rows.Close()
	return e
}

func (s Store) advanceIngressSwitchReadback(ctx context.Context, c IngressSwitchReadbackClaim, result IngressSwitchExternalResult, d IngressSwitchDeployment, raw []byte) (out IngressSwitchView, commitAttempted bool, err error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return out, false, e
	}
	defer tx.Rollback()
	request, sid, e := ingressSwitchRequestLocked(ctx, tx, c.authority, c.OperationID)
	if e != nil {
		return out, false, e
	}
	if request.id != c.RequestID || sid != c.sessionID {
		return out, false, ErrSessionDenied
	}
	gates, e := lockIngressGates(ctx, tx, []ingressGateKey{{c.FromSource, c.FromGeneration}, {c.TargetSource, c.TargetGeneration}})
	if e != nil {
		return out, false, e
	}
	if e = lockIngressSwitchReadbackTargets(ctx, tx, c, result); e != nil {
		return out, false, e
	}
	child, step, e := lockIngressSwitchChild(ctx, tx, c.original)
	if e != nil {
		return out, false, e
	}
	state, e := ingressSwitchReadbackRow(ctx, tx, c)
	if e != nil {
		return out, false, e
	}
	if state != "history-only" || step.state != "issued" && step.state != "unknown" || step.issued == nil || step.operation != c.OriginalOperationID || result.OperationID != step.operation || result.StartedAt.Before(c.StartedAt) || result.StartedAt.Before(*step.issued) || nextIngressSwitchAction(child.state, child.reason) != c.Action {
		return out, false, ErrIngressSwitchConflict
	}
	var now, pg time.Time
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&now, &pg); e != nil {
		return out, false, e
	}
	for k, g := range gates {
		g.now, g.postgres = now, pg
		gates[k] = g
	}
	if !now.Before(c.Deadline) || !step.postgres.Equal(pg) || !ingressSwitchResultValid(c.original, result, now) || d.CheckedAt.Before(result.CheckedAt) {
		return out, false, ErrIngressSwitchConflict
	}
	if e = ingressSwitchDeploymentMatches(ctx, tx, request, d, gates, []string{child.address}); e != nil {
		return out, false, e
	}
	if e = ingressSwitchChildCurrent(ctx, tx, child); e != nil {
		return out, false, e
	}
	if e = ingressSwitchReadbackCurrent(ctx, tx, c, d, raw); e != nil {
		return out, false, e
	}
	if e = settleIngressSwitchOriginal(ctx, tx, c, request, step, result); e != nil {
		return out, false, e
	}
	if e = ingressSwitchResultRecorded(ctx, tx, c.original, request, step, result, now); e != nil {
		return out, false, e
	}
	// Provider-ledger locks may have waited. Recheck the original timestamps at
	// the final SQL boundary; no observed_at/lease field is refreshed to pass it.
	if e = ingressSwitchReadbackCurrent(ctx, tx, c, d, raw); e != nil {
		return out, false, e
	}
	next, reason := ingressSwitchAdvance(c.Action, child.state)
	if next == "" {
		return out, false, ErrIngressSwitchConflict
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET state='observed',reason='step-observed',observed=$2::jsonb,finished_at=clock_timestamp() WHERE id=$1 AND state IN('issued','unknown')`, step.id, raw); e != nil {
		return out, false, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_child SET state=$2,reason=$3,updated_at=clock_timestamp(),completed_at=CASE WHEN $2='complete' THEN clock_timestamp() ELSE NULL END WHERE id=$1`, child.id, next, reason); e != nil {
		return out, false, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_readback SET state='observed',reason='original-outcome-observed',advanced_child=true,finished_at=clock_timestamp() WHERE id=$1 AND state='history-only'`, c.ID); e != nil {
		return out, false, e
	}
	var complete bool
	if e = tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM mail.ingress_switch_child WHERE request_id=$1 AND state<>'complete')`, request.id).Scan(&complete); e != nil {
		return out, false, e
	}
	requestState, requestReason := "pending", "explicit-switch-pending"
	if complete {
		requestState, requestReason = "complete", "switch-complete"
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_request SET state=$2,reason=$3,version=version+1,updated_at=clock_timestamp() WHERE id=$1`, request.id, requestState, requestReason); e != nil {
		return out, false, e
	}
	request, e = scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, request.id))
	if e != nil {
		return out, false, e
	}
	out, e = ingressSwitchView(ctx, tx, request)
	if e != nil {
		return out, false, e
	}
	// These are the original new read intent's deadline and current proof; the
	// mutation lease is never read as current authority and never written.
	var stillFresh bool
	e = tx.QueryRowContext(ctx, `SELECT clock_timestamp()<$1 AND $2::timestamptz<=clock_timestamp() AND $2::timestamptz>clock_timestamp()-interval '5 seconds'`, c.Deadline, d.CheckedAt).Scan(&stillFresh)
	if e != nil {
		return out, false, e
	}
	if !stillFresh {
		return out, false, ErrIngressSwitchConflict
	}
	e = tx.Commit()
	return out, true, e
}

func ingressSwitchReadbackCurrent(ctx context.Context, tx *sql.Tx, c IngressSwitchReadbackClaim, d IngressSwitchDeployment, raw []byte) error {
	var current bool
	e := tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM mail.ingress_switch_readback rb
 JOIN mail.ingress_switch_step s ON s.id=rb.step_id
 JOIN mail.ingress_switch_request r ON r.id=s.request_id
 JOIN mail.ingress_switch_child c ON c.id=s.child_id
 JOIN mail.ingress_source_activation f ON f.source_id=r.from_source AND f.generation=r.from_generation
 JOIN mail.ingress_source_activation g ON g.source_id=r.target_source AND g.generation=r.target_generation
 JOIN mail.web_session w ON w.id=rb.session_id AND w.owner_anchor=rb.actor
 JOIN mail.person person ON person.anchor=w.owner_anchor
 JOIN mail.admission_group ag ON ag.role='administrator' AND ag.anchor=rb.administrator_group
 JOIN mail.mailbox m ON m.id=c.mailbox_id JOIN mail.mailbox_projection p ON p.mailbox_id=m.id
 WHERE rb.id=$1 AND rb.state='history-only' AND rb.expected=$2::jsonb AND rb.observed=$3::jsonb
 AND rb.actor=$4 AND rb.administrator_group=$5 AND rb.session_id=$6
 AND rb.started_at<=clock_timestamp() AND rb.deadline>clock_timestamp()
 AND NOT EXISTS(SELECT 1 FROM mail.ingress_switch_readback newer WHERE newer.step_id=rb.step_id AND newer.input_version>rb.input_version)
 AND s.state IN('issued','unknown') AND s.operation_id=$7 AND s.id=$8
 AND r.id=$9 AND r.operation_id=$10 AND r.state='pending'
 AND s.postgres_started_at=pg_postmaster_start_time() AND r.postgres_started_at=pg_postmaster_start_time()
 AND c.id=$11 AND c.address=$12 AND c.mailbox_id=$13 AND c.owner_anchor=$14 AND c.claim_version=$15
 AND c.projection_revision=$16 AND c.authorization_epoch=$17
 AND m.owner_anchor=c.owner_anchor AND m.authorization_epoch=c.authorization_epoch
 AND p.authorization_epoch=m.authorization_epoch AND p.revision=c.projection_revision AND p.applied_revision=p.revision
 AND w.revoked_at IS NULL AND w.expires_at>clock_timestamp() AND person.directory_state='enabled'
 AND f.gate_version=s.from_gate_version AND g.gate_version=s.target_gate_version AND g.gate_version=$18
 AND g.publication_probe_version=$19 AND g.policy='activated' AND g.active_step_id IS NULL AND f.active_step_id IS NULL
 AND g.activated_postgres_at=pg_postmaster_start_time() AND g.publication_state='observed'
 AND g.publication_expires_at>clock_timestamp() AND g.publication_checked_at=$20
 AND $20::timestamptz<=clock_timestamp() AND $20::timestamptz>clock_timestamp()-interval '5 seconds'
 )`, c.ID, c.snapshot, raw, c.authority.Owner, c.authority.Group, c.sessionID, c.OriginalOperationID, c.StepID, c.RequestID, c.OperationID, c.ChildID, c.Target.Address, c.Target.MailboxID, c.Target.OwnerAnchor, c.Target.ClaimVersion, c.original.ProjectionRevision, c.original.AuthorizationEpoch, d.Publication.GateVersion, d.Publication.ProbeVersion, d.CheckedAt).Scan(&current)
	if e != nil {
		return e
	}
	if !current {
		return ErrIngressSwitchConflict
	}
	return nil
}

// A failed read intent records a safe terminal reason only. It never resets the
// issued mutation, deletes a provider object, or permits another write.
func (s Store) FailIngressSwitchReadback(ctx context.Context, c IngressSwitchReadbackClaim, reason string) error {
	if !ValidateIngressSwitchReadbackClaim(c) {
		return ErrSetupVerificationInvalid
	}
	switch reason {
	case "authorization-changed", "external-unavailable", "readback-expired":
	default:
		reason = "original-outcome-unknown"
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// Failure must remain recordable after logout. Lock only immutable request
	// identity and this private intent; this path cannot read/advance its child.
	if e = ingressSwitchOperationLock(ctx, tx, c.OperationID); e != nil {
		return e
	}
	var request string
	if e = tx.QueryRowContext(ctx, `SELECT id::text FROM mail.ingress_switch_request WHERE id=$1 AND operation_id=$2 FOR UPDATE`, c.RequestID, c.OperationID).Scan(&request); e != nil {
		return e
	}
	state, e := ingressSwitchReadbackRow(ctx, tx, c)
	if e != nil {
		return e
	}
	if state != "reading" {
		return tx.Commit()
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_readback SET state='failed',reason=$2,finished_at=clock_timestamp() WHERE id=$1 AND state='reading'`, c.ID, reason); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_request SET version=version+1,updated_at=clock_timestamp() WHERE id=$1`, c.RequestID); e != nil {
		return e
	}
	return tx.Commit()
}
