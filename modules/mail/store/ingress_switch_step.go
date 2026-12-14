package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Each POST names one immutable child and one once-only client operation. A
// duplicate ID returns history; it never returns another execution capability.
type IngressSwitchStepRequest struct {
	OperationID     string `json:"operation_id"`
	Version         int64  `json:"version"`
	Address         string `json:"address"`
	Action          string `json:"action"`
	StepOperationID string `json:"step_operation_id"`
}

type IngressSwitchClaim struct {
	RequestID, OperationID, StepID, StepOperationID, ChildID   string       `json:"-"`
	Version                                                    int64        `json:"-"`
	FromSource, FromGeneration, TargetSource, TargetGeneration string       `json:"-"`
	SourceID, Generation, Action                               string       `json:"-"`
	Target                                                     IngressRoute `json:"-"`
	ProjectionRevision                                         string       `json:"-"`
	AuthorizationEpoch                                         int64        `json:"-"`
	StartedAt, LeaseUntil                                      time.Time    `json:"-"`
	LeaseToken                                                 string       `json:"-"`
	FromGateVersion, TargetGateVersion, TargetProbeVersion     int64        `json:"-"`
	sessionID                                                  string
	authority                                                  SetupVerificationAuthority
}

func (IngressSwitchClaim) String() string     { return "[private one-step source switch authority]" }
func (v IngressSwitchClaim) GoString() string { return v.String() }

type ingressSwitchChild struct {
	id, request, address, mailbox, owner, claim, revision, state, reason string
	epoch                                                                int64
}

const ingressSwitchChildSelect = `SELECT id::text,request_id::text,address,mailbox_id::text,owner_anchor,claim_version::text,projection_revision::text,authorization_epoch,state,reason FROM mail.ingress_switch_child`

func scanIngressSwitchChild(row projectionScanner) (ingressSwitchChild, error) {
	var c ingressSwitchChild
	e := row.Scan(&c.id, &c.request, &c.address, &c.mailbox, &c.owner, &c.claim, &c.revision, &c.epoch, &c.state, &c.reason)
	return c, ingressSwitchError(e)
}
func (c ingressSwitchChild) route() IngressRoute {
	return IngressRoute{Address: c.address, MailboxID: c.mailbox, OwnerAnchor: c.owner, ClaimVersion: c.claim}
}
func (c ingressSwitchChild) matches(v IngressSwitchClaim) bool {
	return c.id == v.ChildID && c.request == v.RequestID && c.route() == v.Target && c.revision == v.ProjectionRevision && c.epoch == v.AuthorizationEpoch
}

// The full provider/Core/ledger bounds are retained. These are independent
// action leases, not a renewal of the parent request or the B canary receipt.
func IngressSwitchActionWindow(action string) time.Duration {
	switch action {
	case "target-local", "close-old-local", "destination":
		return 300 * time.Second
	case "verify-public":
		return 240 * time.Second
	case "close-old-public", "target-public":
		return 360 * time.Second
	}
	return 0
}
func ingressSwitchStepValid(v IngressSwitchStepRequest) bool {
	address, e := primaryAddress(v.Address)
	return e == nil && address == v.Address && VerificationOperationValid(v.OperationID) && VerificationOperationValid(v.StepOperationID) && v.Version > 0 && v.Version < 9007199254740991 && IngressSwitchActionWindow(v.Action) > 0
}
func ingressSwitchRequestLocked(ctx context.Context, tx *sql.Tx, a SetupVerificationAuthority, operation string) (ingressSwitchRecord, string, error) {
	var r ingressSwitchRecord
	sid, e := ingressSwitchAdministrator(ctx, tx, a)
	if e != nil {
		return r, "", e
	}
	if e = ingressSwitchOperationLock(ctx, tx, operation); e != nil {
		return r, "", e
	}
	r, e = scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE operation_id=$1 FOR UPDATE`, operation))
	return r, sid, e
}
func ingressSwitchChildCurrent(ctx context.Context, tx *sql.Tx, c ingressSwitchChild) error {
	p, e := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1 AND p.authorization_epoch=m.authorization_epoch`, c.mailbox))
	if e != nil {
		return e
	}
	if p.Mailbox.OwnerAnchor != c.owner || p.Revision != c.revision || p.Epoch != c.epoch || !p.Applied || p.Error == "directory-resource-missing" || p.Resource.State == "pending" {
		return ErrIngressSwitchConflict
	}
	for _, a := range p.Resource.Addresses {
		if a.Address == c.address && a.Version == c.claim && a.State == "active" && a.OperationState == "complete" {
			return nil
		}
	}
	return ErrIngressSwitchConflict
}
func ingressSwitchDeploymentMatches(ctx context.Context, tx *sql.Tx, r ingressSwitchRecord, d IngressSwitchDeployment, gates map[string]ingressGate, addresses []string) error {
	from, target := gates[r.from], gates[r.target]
	in := IngressSwitchRequest{FromSource: r.from, FromGeneration: r.fromGeneration, TargetSource: r.target, TargetGeneration: r.targetGeneration, Addresses: addresses}
	if r.state != "pending" || !r.postgres.Equal(target.postgres) || !r.postgres.Equal(from.postgres) || !ingressSwitchDeploymentValid(in, d, target.now) || d.From.Structure != r.fromStructure || d.Target.Structure != r.targetStructure || !verificationBindingEqual(r.binding, d.Binding) || r.publicationOperation != d.Publication.OperationID || r.publicationHandle != d.Publication.Handle || target.version != r.gateVersion || target.version != d.Publication.GateVersion || target.probeVersion != d.Publication.ProbeVersion || target.policy != "activated" || !ingressGateMayPublish(target) || target.step != "" || from.step != "" {
		return ErrIngressSwitchConflict
	}
	if e := ingressSwitchStructureMatches(ctx, tx, d.From); e != nil {
		return e
	}
	if e := ingressSwitchStructureMatches(ctx, tx, d.Target); e != nil {
		return e
	}
	var checked *time.Time
	var bindingRaw []byte
	var run, handle, operation string
	e := tx.QueryRowContext(ctx, `SELECT publication_checked_at,activation_binding,activated_run_id::text,publication_handle,publication_operation FROM mail.ingress_source_activation WHERE source_id=$1`, r.target).Scan(&checked, &bindingRaw, &run, &handle, &operation)
	if e != nil {
		return e
	}
	if checked == nil || !checked.Equal(d.CheckedAt.Truncate(time.Microsecond)) || run != r.activationRun || handle != r.publicationHandle || operation != r.publicationOperation {
		return ErrIngressSwitchConflict
	}
	raw, e := json.Marshal(d.Binding)
	if e != nil {
		return e
	}
	var equal bool
	if e = tx.QueryRowContext(ctx, `SELECT $1::jsonb=$2::jsonb`, raw, bindingRaw).Scan(&equal); e != nil {
		return e
	}
	if !equal {
		return ErrIngressSwitchConflict
	}
	return nil
}

func (s Store) PrepareIngressSwitchStep(ctx context.Context, a SetupVerificationAuthority, input IngressSwitchStepRequest, d IngressSwitchDeployment) (IngressSwitchClaim, IngressSwitchView, bool, error) {
	var claim IngressSwitchClaim
	var view IngressSwitchView
	if !ingressSwitchStepValid(input) {
		return claim, view, false, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return claim, view, false, e
	}
	defer tx.Rollback()
	r, sid, e := ingressSwitchRequestLocked(ctx, tx, a, input.OperationID)
	if e != nil {
		return claim, view, false, e
	}
	var priorRequest, priorAddress, priorAction string
	e = tx.QueryRowContext(ctx, `SELECT s.request_id::text,c.address,s.action FROM mail.ingress_switch_step s JOIN mail.ingress_switch_child c ON c.id=s.child_id WHERE s.client_operation_id=$1`, input.StepOperationID).Scan(&priorRequest, &priorAddress, &priorAction)
	if e == nil {
		if priorRequest != r.id || priorAddress != input.Address || priorAction != input.Action {
			return claim, view, false, ErrIngressSwitchConflict
		}
		view, e = ingressSwitchView(ctx, tx, r)
		if e != nil {
			return claim, view, false, e
		}
		return claim, view, false, tx.Commit()
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return claim, view, false, e
	}
	if r.version != input.Version || r.state != "pending" {
		return claim, view, false, ErrIngressSwitchConflict
	}
	gates, e := lockIngressGates(ctx, tx, []ingressGateKey{{r.from, r.fromGeneration}, {r.target, r.targetGeneration}})
	if e != nil {
		return claim, view, false, e
	}
	c, e := scanIngressSwitchChild(tx.QueryRowContext(ctx, ingressSwitchChildSelect+` WHERE request_id=$1 AND address=$2`, r.id, input.Address))
	if e != nil {
		return claim, view, false, e
	}
	if e = lockIngressTargets(ctx, tx, []string{c.mailbox}); e != nil {
		return claim, view, false, e
	}
	// Bindings precede the child/step. An ordinary consumer never requests the
	// administrator/request locks after entering this source-locked region.
	for _, source := range []string{r.from, r.target} {
		rows, e := tx.QueryContext(ctx, `SELECT id FROM mail.ingress_binding WHERE source_id=$1 AND address=$2 ORDER BY id FOR SHARE`, source, c.address)
		if e != nil {
			return claim, view, false, e
		}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return claim, view, false, e
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return claim, view, false, e
		}
	}
	c, e = scanIngressSwitchChild(tx.QueryRowContext(ctx, ingressSwitchChildSelect+` WHERE id=$1 FOR UPDATE`, c.id))
	if e != nil {
		return claim, view, false, e
	}
	if nextIngressSwitchAction(c.state, c.reason) != input.Action {
		return claim, view, false, ErrIngressSwitchConflict
	}
	if e = ingressSwitchChildCurrent(ctx, tx, c); e != nil {
		return claim, view, false, e
	}
	var now, pg time.Time
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&now, &pg); e != nil {
		return claim, view, false, e
	}
	for k, g := range gates {
		g.now = now
		g.postgres = pg
		gates[k] = g
	}
	if r, e = rebindIngressSwitchPublication(ctx, tx, r, d, gates); e != nil {
		return claim, view, false, e
	}
	if e = ingressSwitchDeploymentMatches(ctx, tx, r, d, gates, []string{c.address}); e != nil {
		return claim, view, false, e
	}
	var activeID, activeState string
	var activeUntil time.Time
	e = tx.QueryRowContext(ctx, `SELECT id::text,state,lease_until FROM mail.ingress_switch_step WHERE child_id=$1 AND state IN('prepared','issued','unknown') FOR UPDATE`, c.id).Scan(&activeID, &activeState, &activeUntil)
	activeErr := e
	// The step row may itself have waited. Recheck actual DB time and the same
	// live session after this last lock; never renew the Core observation.
	if e = tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&now, &pg); e != nil {
		return claim, view, false, e
	}
	for k, g := range gates {
		g.now, g.postgres = now, pg
		gates[k] = g
	}
	currentSession, e := verificationSession(ctx, tx, a, false)
	if e != nil || currentSession != sid {
		return claim, view, false, ErrSessionDenied
	}
	if e = ingressSwitchDeploymentMatches(ctx, tx, r, d, gates, []string{c.address}); e != nil {
		return claim, view, false, e
	}
	e = activeErr
	if e == nil {
		if activeState != "prepared" {
			return claim, view, false, ErrIngressSwitchUnknown
		}
		if now.Before(activeUntil) {
			return claim, view, false, ErrIngressSwitchConflict
		}
		if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET state='failed',reason='step-expired',finished_at=$2 WHERE id=$1 AND state='prepared' AND issued_at IS NULL AND operation_id IS NULL`, activeID, now); e != nil {
			return claim, view, false, e
		}
	} else if !errors.Is(e, sql.ErrNoRows) {
		return claim, view, false, e
	}
	id, e := mailboxID()
	if e != nil {
		return claim, view, false, e
	}
	token, e := mailboxID()
	if e != nil {
		return claim, view, false, e
	}
	until := now.Add(IngressSwitchActionWindow(input.Action))
	version := r.version + 1
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.ingress_switch_step(id,client_operation_id,request_id,child_id,action,actor,administrator_group,session_id,request_version,lease_token,started_at,lease_until,postgres_started_at,from_gate_version,target_gate_version,target_probe_version)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, input.StepOperationID, r.id, c.id, input.Action, a.Owner, a.Group, sid, version, token, now, until, pg, gates[r.from].version, gates[r.target].version, gates[r.target].probeVersion)
	if e != nil {
		return claim, view, false, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_request SET version=$2,updated_at=$3 WHERE id=$1`, r.id, version, now); e != nil {
		return claim, view, false, e
	}
	claim = IngressSwitchClaim{RequestID: r.id, OperationID: r.operation, StepID: id, StepOperationID: input.StepOperationID, ChildID: c.id, Version: version, FromSource: r.from, FromGeneration: r.fromGeneration, TargetSource: r.target, TargetGeneration: r.targetGeneration, Action: input.Action, Target: c.route(), ProjectionRevision: c.revision, AuthorizationEpoch: c.epoch, StartedAt: now, LeaseUntil: until, LeaseToken: token, FromGateVersion: gates[r.from].version, TargetGateVersion: gates[r.target].version, TargetProbeVersion: gates[r.target].probeVersion, sessionID: sid, authority: a}
	claim.SourceID, claim.Generation = r.target, r.targetGeneration
	if input.Action == "close-old-public" || input.Action == "close-old-local" {
		claim.SourceID, claim.Generation = r.from, r.fromGeneration
	}
	r.version = version
	r.updated = now
	view, e = ingressSwitchView(ctx, tx, r)
	if e != nil {
		return IngressSwitchClaim{}, view, false, e
	}
	if e = tx.Commit(); e != nil {
		return IngressSwitchClaim{}, view, false, e
	}
	return claim, view, true, nil
}

// rebindIngressSwitchPublication moves an unfinished switch to the target's
// current publication binding after the administrator re-verified the target.
// Any Mail restart ends the old binding (Core binds the exact container start),
// so without this the switch could never continue. Only the target's proof
// changes: same sources, generations and structures, the target activated by a
// new verification on the same PostgreSQL, no step of this switch issued or
// unknown (those are settled by reconcile first). The caller still runs
// ingressSwitchDeploymentMatches against the rebound record in this transaction.
func rebindIngressSwitchPublication(ctx context.Context, tx *sql.Tx, r ingressSwitchRecord, d IngressSwitchDeployment, gates map[string]ingressGate) (ingressSwitchRecord, error) {
	if d.Publication.Handle == r.publicationHandle && d.Publication.OperationID == r.publicationOperation {
		return r, nil
	}
	target, from := gates[r.target], gates[r.from]
	in := IngressSwitchRequest{FromSource: r.from, FromGeneration: r.fromGeneration, TargetSource: r.target, TargetGeneration: r.targetGeneration, Addresses: []string{}}
	if r.state != "pending" || !ingressSwitchDeploymentValid(in, d, target.now) || d.From.Structure != r.fromStructure || d.Target.Structure != r.targetStructure || target.policy != "activated" || !ingressGateMayPublish(target) || target.step != "" || from.step != "" || !r.postgres.Equal(target.postgres) || target.version != d.Publication.GateVersion || target.probeVersion != d.Publication.ProbeVersion {
		return r, ErrIngressSwitchConflict
	}
	var unresolved int
	if e := tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_switch_step s JOIN mail.ingress_switch_child c ON c.id=s.child_id WHERE c.request_id=$1 AND s.state IN('issued','unknown')`, r.id).Scan(&unresolved); e != nil {
		return r, e
	}
	if unresolved != 0 {
		return r, ErrIngressSwitchUnknown
	}
	var run, handle, operation string
	if e := tx.QueryRowContext(ctx, `SELECT activated_run_id::text,publication_handle,publication_operation FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`, r.target, r.targetGeneration).Scan(&run, &handle, &operation); e != nil {
		return r, ingressSwitchError(e)
	}
	if handle != d.Publication.Handle || operation != d.Publication.OperationID || run == r.activationRun {
		return r, ErrIngressSwitchConflict
	}
	raw, e := json.Marshal(d.Binding)
	if e != nil {
		return r, e
	}
	res, e := tx.ExecContext(ctx, `UPDATE mail.ingress_switch_request SET target_gate_version=$2,target_activation_run=$3,target_publication_operation=$4,target_publication_handle=$5,observed_binding=$6,updated_at=clock_timestamp() WHERE id=$1 AND state='pending' AND target_publication_handle=$7`, r.id, target.version, run, operation, handle, raw, r.publicationHandle)
	if e != nil {
		return r, e
	}
	if n, e := res.RowsAffected(); e != nil || n != 1 {
		return r, ErrIngressSwitchConflict
	}
	r.gateVersion, r.activationRun, r.publicationOperation, r.publicationHandle, r.binding = target.version, run, operation, handle, d.Binding
	return r, nil
}

// IngressSwitchOldPublicRule returns the old source's still-recorded public
// rule for a target-public claim's address, or an empty fact. Cloudflare keeps
// one rule per address, so target-public rewrites exactly this rule into the
// target's rule in place (same ID) instead of creating a second one.
func (s Store) IngressSwitchOldPublicRule(ctx context.Context, c IngressSwitchClaim) (CloudflareRuleFact, error) {
	var out CloudflareRuleFact
	if c.Action != "target-public" || c.SourceID != c.TargetSource || c.FromSource == "" || c.FromSource == c.TargetSource {
		return out, ErrIngressSwitchConflict
	}
	e := s.DB.QueryRowContext(ctx, `SELECT rule_id,fingerprint FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3 AND rule_id IS NOT NULL`, c.FromSource, c.FromGeneration, c.Target.Address).Scan(&out.ID, &out.Fingerprint)
	if errors.Is(e, sql.ErrNoRows) {
		e = s.DB.QueryRowContext(ctx, `SELECT rule_id,fingerprint FROM mail.forward_rule WHERE source_id=$1 AND address=$2 AND state='created'`, c.FromSource, c.Target.Address).Scan(&out.ID, &out.Fingerprint)
	}
	if errors.Is(e, sql.ErrNoRows) {
		return CloudflareRuleFact{}, nil
	}
	if e != nil {
		return CloudflareRuleFact{}, e
	}
	if out == (CloudflareRuleFact{}) || !out.valid() {
		return CloudflareRuleFact{}, ErrIngressSwitchConflict
	}
	return out, nil
}

// IngressSwitchHandedRule returns the target source's confirmed public rule for
// an address, or an empty fact. After target-public handed the old source's
// rule over in place, the old rule's ID holds exactly this fact: closing the
// old public path then only clears the old source's ledger, never the rule.
func (s Store) IngressSwitchHandedRule(ctx context.Context, target, generation, address string) (CloudflareRuleFact, error) {
	var out CloudflareRuleFact
	if target == "" || generation == "" || address == "" {
		return out, ErrIngressSwitchConflict
	}
	e := s.DB.QueryRowContext(ctx, `SELECT rule_id,fingerprint FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3 AND rule_id IS NOT NULL AND observed_at IS NOT NULL`, target, generation, address).Scan(&out.ID, &out.Fingerprint)
	if errors.Is(e, sql.ErrNoRows) {
		e = s.DB.QueryRowContext(ctx, `SELECT r.rule_id,r.fingerprint FROM mail.forward_rule r JOIN mail.forward_source f ON f.source_id=r.source_id WHERE r.source_id=$1 AND f.generation=$2 AND r.address=$3 AND r.state='created'`, target, generation, address).Scan(&out.ID, &out.Fingerprint)
	}
	if errors.Is(e, sql.ErrNoRows) {
		return CloudflareRuleFact{}, nil
	}
	if e != nil {
		return CloudflareRuleFact{}, e
	}
	if out == (CloudflareRuleFact{}) || !out.valid() {
		return CloudflareRuleFact{}, ErrIngressSwitchConflict
	}
	return out, nil
}
