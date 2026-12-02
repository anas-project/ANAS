package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// Only this explicit wire crosses the private persistence boundary. Neither
// public JSON nor a mutation context can construct a readback capability.
type ingressSwitchScopeWire struct {
	SourceID, Generation, Provider, Path, Address, MailboxID, OwnerAnchor, ClaimVersion, BindingID, RuleID, DestinationID string
}

func ingressSwitchScopeToWire(s sourceproof.Scope) ingressSwitchScopeWire {
	return ingressSwitchScopeWire{s.SourceID, s.Generation, s.Provider, s.Path, s.Address, s.MailboxID, s.OwnerAnchor, s.ClaimVersion, s.BindingID, s.RuleID, s.DestinationID}
}
func (w ingressSwitchScopeWire) scope() sourceproof.Scope {
	return sourceproof.Scope{SourceID: w.SourceID, Generation: w.Generation, Provider: w.Provider, Path: w.Path, Address: w.Address, MailboxID: w.MailboxID, OwnerAnchor: w.OwnerAnchor, ClaimVersion: w.ClaimVersion, BindingID: w.BindingID, RuleID: w.RuleID, DestinationID: w.DestinationID}
}

type ingressSwitchIssuedReadback struct {
	Public *ingressSwitchScopeWire
	Rule   *CloudflareRuleFact
}
type ingressSwitchReadbackWire struct {
	ID, RequestID, OperationID, StepID, StepOperationID, ChildID                   string
	Version                                                                        int64
	FromSource, FromGeneration, TargetSource, TargetGeneration                     string
	SourceID, Generation, Action                                                   string
	Target                                                                         IngressRoute
	StartedAt, Deadline                                                            time.Time
	OriginalOperationID, Kind                                                      string
	SourceRevision                                                                 int64
	SourceFingerprint                                                              string
	Rule                                                                           CloudflareRuleFact
	DestinationID                                                                  string
	Public                                                                         ingressSwitchScopeWire
	Actor, Group, SessionID                                                        string
	OriginalVersion, OriginalEpoch, FromGate, TargetGate, TargetProbe              int64
	OriginalStart, OriginalUntil                                                   time.Time
	OriginalToken, OriginalRevision, OriginalActor, OriginalGroup, OriginalSession string
}

func ingressSwitchReadbackPayload(c IngressSwitchReadbackClaim) ([]byte, error) {
	o := c.original
	w := ingressSwitchReadbackWire{ID: c.ID, RequestID: c.RequestID, OperationID: c.OperationID, StepID: c.StepID, StepOperationID: c.StepOperationID, ChildID: c.ChildID, Version: c.Version, FromSource: c.FromSource, FromGeneration: c.FromGeneration, TargetSource: c.TargetSource, TargetGeneration: c.TargetGeneration, SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Target: c.Target, StartedAt: c.StartedAt, Deadline: c.Deadline, OriginalOperationID: c.OriginalOperationID, Kind: c.Kind, SourceRevision: c.SourceRevision, SourceFingerprint: c.SourceFingerprint, Rule: c.Rule, DestinationID: c.DestinationID, Public: ingressSwitchScopeToWire(c.PublicScope), Actor: c.authority.Owner, Group: c.authority.Group, SessionID: c.sessionID, OriginalVersion: o.Version, OriginalEpoch: o.AuthorizationEpoch, FromGate: o.FromGateVersion, TargetGate: o.TargetGateVersion, TargetProbe: o.TargetProbeVersion, OriginalStart: o.StartedAt, OriginalUntil: o.LeaseUntil, OriginalToken: o.LeaseToken, OriginalRevision: o.ProjectionRevision, OriginalActor: o.authority.Owner, OriginalGroup: o.authority.Group, OriginalSession: o.sessionID}
	return json.Marshal(w)
}

// This validation cannot grant writes: the private snapshot is available only
// on the once-returned GET intent, never on its public history DTO.
func ValidateIngressSwitchReadbackClaim(c IngressSwitchReadbackClaim) bool {
	if !verificationUUID(c.ID) || !verificationUUID(c.RequestID) || !VerificationOperationValid(c.OperationID) || !verificationUUID(c.StepID) || !VerificationOperationValid(c.StepOperationID) || !verificationUUID(c.ChildID) || c.Version < 1 || !c.Target.validForSwitch() || !verificationUUID(c.OriginalOperationID) || !c.Deadline.Equal(c.StartedAt.Add(IngressSwitchReadbackWindow)) || c.StartedAt.IsZero() || !verificationUUID(c.sessionID) || len(c.snapshot) == 0 {
		return false
	}
	if c.original.RequestID != c.RequestID || c.original.StepID != c.StepID || c.original.Target != c.Target || c.original.SourceID != c.SourceID || c.original.Generation != c.Generation || c.original.Action != c.Action {
		return false
	}
	switch c.Kind {
	case "source", "worker", "forward", "destination", "public", "not-applicable", "unavailable":
	default:
		return false
	}
	raw, e := ingressSwitchReadbackPayload(c)
	return e == nil && bytes.Equal(raw, c.snapshot)
}
func ingressSwitchOriginalClaim(r ingressSwitchRecord, c ingressSwitchChild, step ingressSwitchStepRecord) IngressSwitchClaim {
	out := IngressSwitchClaim{RequestID: r.id, OperationID: r.operation, StepID: step.id, StepOperationID: step.client, ChildID: c.id, Version: step.version, FromSource: r.from, FromGeneration: r.fromGeneration, TargetSource: r.target, TargetGeneration: r.targetGeneration, Action: step.action, Target: c.route(), ProjectionRevision: c.revision, AuthorizationEpoch: c.epoch, StartedAt: step.started, LeaseUntil: step.until, LeaseToken: step.token, FromGateVersion: step.fromGate, TargetGateVersion: step.targetGate, TargetProbeVersion: step.targetProbe, sessionID: step.session, authority: SetupVerificationAuthority{Owner: step.actor, Group: step.group}}
	out.SourceID, out.Generation = r.target, r.targetGeneration
	if out.Action == "close-old-local" || out.Action == "close-old-public" {
		out.SourceID, out.Generation = r.from, r.fromGeneration
	}
	return out
}

func ingressSwitchReadbackIdentity(ctx context.Context, tx *sql.Tx, r ingressSwitchRecord, c ingressSwitchChild, step ingressSwitchStepRecord, out *IngressSwitchReadbackClaim) error {
	out.Kind = "unavailable" // Lost CREATE identity is never guessed from a List.
	if step.issued == nil || !verificationUUID(step.operation) {
		return ErrIngressSwitchUnknown
	}
	if step.readbackKind == "existing-state" {
		var expected ingressSwitchExistingReadback
		if len(step.expectedReadback) > 2*1024*1024 || json.Unmarshal(step.expectedReadback, &expected) != nil {
			return ErrIngressSwitchConflict
		}
		if expected.SourceID != out.SourceID || expected.Generation != out.Generation || expected.Address != c.address || expected.Action != out.Action || expected.OperationID != step.operation {
			return ErrIngressSwitchConflict
		}
		if expected.Source != nil {
			out.Kind = "source"
			out.SourceRevision = expected.Source.Revision
			out.SourceFingerprint = expected.Source.Fingerprint
			return nil
		}
		if expected.DestinationID != "" {
			out.Kind = "destination"
			out.DestinationID = expected.DestinationID
			return nil
		}
		if expected.Rule != nil && expected.Rule.ID != "" {
			out.Rule = *expected.Rule
		}
	}
	if out.Action == "target-local" || out.Action == "close-old-local" {
		op, e := scanIngressOperation(tx.QueryRowContext(ctx, ingressOperationSelect+` WHERE id=$1 AND source_id=$2 AND generation=$3`, step.operation, out.SourceID, out.Generation))
		if e != nil {
			return e
		}
		if op.CutoverStepID != step.id || op.ActivationStepID != "" || op.State != "issued" && op.State != "superseded" && op.State != "confirmed" {
			return ErrIngressSwitchConflict
		}
		out.Kind = "source"
		out.SourceRevision = op.ExpectedRevision + 1
		out.SourceFingerprint = op.Fingerprint
		return nil
	}
	var issuedRaw, providerResponse []byte
	if e := tx.QueryRowContext(ctx, `SELECT issued_readback,provider_response FROM mail.ingress_switch_step WHERE id=$1`, step.id).Scan(&issuedRaw, &providerResponse); e != nil {
		return e
	}
	var issued ingressSwitchIssuedReadback
	if len(issuedRaw) > 65536 || json.Unmarshal(issuedRaw, &issued) != nil {
		return ErrIngressSwitchConflict
	}
	if out.Action == "verify-public" {
		if issued.Public == nil || issued.Public.scope().Validate() != nil {
			return nil
		}
		out.Kind = "public"
		out.PublicScope = issued.Public.scope()
		return nil
	}
	provider, forward, e := ingressSwitchProvider(ctx, tx, r, out.SourceID, out.Generation)
	if e != nil {
		return e
	}
	if out.Action == "destination" {
		if !forward {
			out.Kind = "not-applicable"
			return nil
		}
		var id, state, cutover string
		e = tx.QueryRowContext(ctx, `SELECT COALESCE(destination_id,''),state,COALESCE(cutover_step_id::text,'') FROM mail.forward_destination WHERE binding_id=$1 AND source_id=$2`, forwardBinding(out.SourceID, out.Generation, c.route()).Key(), out.SourceID).Scan(&id, &state, &cutover)
		if e != nil {
			return e
		}
		if cutover != step.id || step.operation != step.id {
			return ErrIngressSwitchConflict
		}
		if providerRuleID.MatchString(id) && state == "created" {
			out.Kind = "destination"
			out.DestinationID = id
		}
		return nil
	}
	if provider == "cloud-relay" && !forward {
		out.Kind = "not-applicable"
		return nil
	}
	if provider == "worker-r2" {
		if step.readbackKind == "existing-state" {
			if out.Rule.ID == "" && issued.Rule != nil {
				out.Rule = *issued.Rule
			}
			if out.Rule.ID != "" && out.Rule.valid() {
				out.Kind = "worker"
			}
			return nil
		}
		op, e := scanCloudflareOperation(tx.QueryRowContext(ctx, cloudflareOperationSelect+` WHERE o.id=$1`, step.operation))
		if e != nil {
			return e
		}
		if op.CutoverStepID != step.id || op.ActivationStepID != "" || op.SourceID != out.SourceID || op.Generation != out.Generation || op.Address != c.address {
			return ErrIngressSwitchConflict
		}
		if out.Action == "close-old-public" && op.Action == "delete" && op.Expected.ID != "" {
			out.Rule = op.Expected
			out.Kind = "worker"
			return nil
		}
		if out.Action != "target-public" || op.Action != "create" {
			return ErrIngressSwitchConflict
		}
		var fact CloudflareRuleFact
		if len(providerResponse) == 0 {
			return nil
		}
		if len(providerResponse) > 4096 || json.Unmarshal(providerResponse, &fact) != nil || !fact.valid() || fact.ID == "" {
			return ErrIngressSwitchConflict
		}
		out.Kind = "worker"
		out.Rule = fact
		return nil
	}
	if provider == "cloud-relay" && forward {
		if step.readbackKind == "existing-state" {
			if out.Rule.ID == "" && issued.Rule != nil {
				out.Rule = *issued.Rule
			}
			if out.Rule.ID != "" && out.Rule.valid() {
				out.Kind = "forward"
			}
			return nil
		}
		var id, fp, state, cutover string
		e = tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),COALESCE(fingerprint,''),state,COALESCE(cutover_step_id::text,'') FROM mail.forward_rule WHERE binding_id=$1 AND source_id=$2`, forwardBinding(out.SourceID, out.Generation, c.route()).Key(), out.SourceID).Scan(&id, &fp, &state, &cutover)
		if e != nil {
			return e
		}
		if cutover != step.id || step.operation != step.id {
			return ErrIngressSwitchConflict
		}
		fact := CloudflareRuleFact{ID: id, Fingerprint: fp}
		if fact.ID != "" && fact.valid() && (out.Action == "target-public" && (state == "create_responded" || state == "created") || out.Action == "close-old-public" && (state == "delete_issued" || state == "removed")) {
			out.Kind = "forward"
			out.Rule = fact
		}
		return nil
	}
	return ErrIngressSwitchConflict
}

// Preparing a GET intent never takes or returns a mutation context. Original
// request/step identity is immutable even after its mutation lease has expired.
func (s Store) PrepareIngressSwitchReadback(ctx context.Context, a SetupVerificationAuthority, input IngressSwitchStepRequest) (IngressSwitchReadbackClaim, IngressSwitchView, bool, error) {
	var out IngressSwitchReadbackClaim
	var view IngressSwitchView
	address, e := primaryAddress(input.Address)
	if e != nil || address != input.Address || input.Action != "reconcile" || !VerificationOperationValid(input.OperationID) || !VerificationOperationValid(input.StepOperationID) || input.Version < 1 || input.Version >= 9007199254740991 {
		return out, view, false, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return out, view, false, e
	}
	defer tx.Rollback()
	r, sid, e := ingressSwitchRequestLocked(ctx, tx, a, input.OperationID)
	if e != nil {
		return out, view, false, e
	}
	c, e := scanIngressSwitchChild(tx.QueryRowContext(ctx, ingressSwitchChildSelect+` WHERE request_id=$1 AND address=$2 FOR UPDATE`, r.id, input.Address))
	if e != nil {
		return out, view, false, e
	}
	step, e := scanIngressSwitchStep(tx.QueryRowContext(ctx, ingressSwitchStepSelect+` WHERE request_id=$1 AND child_id=$2 AND client_operation_id=$3 FOR UPDATE`, r.id, c.id, input.StepOperationID))
	if e != nil {
		return out, view, false, e
	}
	var prior string
	e = tx.QueryRowContext(ctx, `SELECT id::text FROM mail.ingress_switch_readback WHERE step_id=$1 AND input_version=$2`, step.id, input.Version).Scan(&prior)
	if e == nil {
		view, e = ingressSwitchView(ctx, tx, r)
		if e != nil {
			return out, view, false, e
		}
		return out, view, false, tx.Commit()
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return out, view, false, e
	}
	if step.state == "observed" {
		view, e = ingressSwitchView(ctx, tx, r)
		if e != nil {
			return out, view, false, e
		}
		return out, view, false, tx.Commit()
	}
	if r.version != input.Version || step.state != "issued" && step.state != "unknown" || step.issued == nil || step.operation == "" {
		return out, view, false, ErrIngressSwitchConflict
	}
	var active string
	var activeDeadline time.Time
	e = tx.QueryRowContext(ctx, `SELECT id::text,deadline FROM mail.ingress_switch_readback WHERE step_id=$1 AND state='reading' FOR UPDATE`, step.id).Scan(&active, &activeDeadline)
	activeErr := e
	var now time.Time
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); e != nil {
		return out, view, false, e
	}
	current, e := verificationSession(ctx, tx, a, false)
	if e != nil || current != sid {
		return out, view, false, ErrSessionDenied
	}
	if activeErr == nil {
		if now.Before(activeDeadline) {
			return out, view, false, ErrIngressSwitchConflict
		}
		if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_readback SET state='failed',reason='readback-expired',finished_at=$2 WHERE id=$1 AND state='reading'`, active, now); e != nil {
			return out, view, false, e
		}
	} else if !errors.Is(activeErr, sql.ErrNoRows) {
		return out, view, false, activeErr
	}
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_switch_readback WHERE step_id=$1`, step.id).Scan(&count); e != nil {
		return out, view, false, e
	}
	if count >= IngressSwitchMaximumRequests {
		return out, view, false, ErrSetupVerificationCapacity
	}
	id, e := mailboxID()
	if e != nil {
		return out, view, false, e
	}
	orig := ingressSwitchOriginalClaim(r, c, step)
	out = IngressSwitchReadbackClaim{ID: id, RequestID: r.id, OperationID: r.operation, StepID: step.id, StepOperationID: step.client, ChildID: c.id, Version: input.Version, FromSource: r.from, FromGeneration: r.fromGeneration, TargetSource: r.target, TargetGeneration: r.targetGeneration, SourceID: orig.SourceID, Generation: orig.Generation, Action: step.action, Target: c.route(), StartedAt: now, Deadline: now.Add(IngressSwitchReadbackWindow), OriginalOperationID: step.operation, original: orig, authority: a, sessionID: sid}
	if e = ingressSwitchReadbackIdentity(ctx, tx, r, c, step, &out); e != nil {
		return IngressSwitchReadbackClaim{}, view, false, e
	}
	out.snapshot, e = ingressSwitchReadbackPayload(out)
	if e != nil || !ValidateIngressSwitchReadbackClaim(out) {
		return IngressSwitchReadbackClaim{}, view, false, ErrIngressSwitchConflict
	}
	// Recheck after every lookup; the finite window begins at the actual DB time
	// above and is never extended for a late transaction or repeated POST.
	var valid bool
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp()<$1`, out.Deadline).Scan(&valid); e != nil {
		return IngressSwitchReadbackClaim{}, view, false, e
	}
	if !valid {
		return IngressSwitchReadbackClaim{}, view, false, ErrIngressSwitchConflict
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.ingress_switch_readback(id,request_id,step_id,input_version,actor,administrator_group,session_id,started_at,deadline,expected)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb)`, out.ID, r.id, step.id, input.Version, a.Owner, a.Group, sid, out.StartedAt, out.Deadline, out.snapshot)
	if e != nil {
		return IngressSwitchReadbackClaim{}, view, false, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_request SET version=version+1,updated_at=$2 WHERE id=$1`, r.id, now); e != nil {
		return IngressSwitchReadbackClaim{}, view, false, e
	}
	r.version++
	r.updated = now
	view, e = ingressSwitchView(ctx, tx, r)
	if e != nil {
		return IngressSwitchReadbackClaim{}, view, false, e
	}
	if e = tx.Commit(); e != nil {
		return IngressSwitchReadbackClaim{}, view, false, e
	}
	return out, view, true, nil
}

func ingressSwitchReadbackHistory(ctx context.Context, tx *sql.Tx, step string) ([]IngressSwitchReadbackView, error) {
	out := []IngressSwitchReadbackView{}
	rows, e := tx.QueryContext(ctx, `SELECT id::text,input_version,actor,state,reason,started_at,finished_at,advanced_child FROM mail.ingress_switch_readback WHERE step_id=$1 ORDER BY started_at,id`, step)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v IngressSwitchReadbackView
		if e = rows.Scan(&v.ID, &v.Version, &v.Actor, &v.State, &v.Reason, &v.StartedAt, &v.FinishedAt, &v.AdvancedChild); e != nil {
			return nil, e
		}
		v.Reason = safeIngressSwitchReason(v.Reason)
		out = append(out, v)
	}
	return out, rows.Err()
}
