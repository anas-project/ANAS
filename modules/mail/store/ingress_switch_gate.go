package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type ingressSwitchContextKey struct{}

// The durable request alone is not authority. Only the original bounded claim
// returned to the current administrator's one POST can enter this context.
func IngressSwitchContext(ctx context.Context, c IngressSwitchClaim) context.Context {
	return context.WithValue(ctx, ingressSwitchContextKey{}, c)
}

func ingressSwitchClaimValid(c IngressSwitchClaim) bool {
	return verificationUUID(c.RequestID) && VerificationOperationValid(c.OperationID) && verificationUUID(c.StepID) && VerificationOperationValid(c.StepOperationID) && verificationUUID(c.ChildID) && c.Version > 1 && verificationUUID(c.LeaseToken) && c.Target.validForSwitch() && verificationUUID(c.ProjectionRevision) && verificationUUID(c.sessionID) && c.AuthorizationEpoch > 0 && IngressSwitchActionWindow(c.Action) > 0 && c.LeaseUntil.Equal(c.StartedAt.Add(IngressSwitchActionWindow(c.Action))) && c.FromSource != c.TargetSource && verificationUUID(c.FromSource) && verificationUUID(c.TargetSource) && verificationUUID(c.FromGeneration) && verificationUUID(c.TargetGeneration) && c.FromGateVersion > 0 && c.TargetGateVersion > 0
}
func (r IngressRoute) validForSwitch() bool {
	a, e := primaryAddress(r.Address)
	return e == nil && a == r.Address && verificationUUID(r.MailboxID) && verificationUUID(r.OwnerAnchor) && verificationUUID(r.ClaimVersion)
}

// An ordinary caller keeps E's original single-source lock order. A cutover
// obtains the current administrator/request first and every source advisory
// before any source row, mailbox, binding, child or external operation lock.
func lockIngressMutationGate(ctx context.Context, tx *sql.Tx, source, generation string) (ingressGate, error) {
	c, ok := ctx.Value(ingressSwitchContextKey{}).(IngressSwitchClaim)
	if !ok {
		return lockIngressGate(ctx, tx, source, generation)
	}
	if !ingressSwitchClaimValid(c) || c.SourceID != source || c.Generation != generation {
		return ingressGate{}, ErrIngressSwitchConflict
	}
	r, sid, e := ingressSwitchRequestLocked(ctx, tx, c.authority, c.OperationID)
	if e != nil {
		return ingressGate{}, e
	}
	if r.id != c.RequestID || r.from != c.FromSource || r.fromGeneration != c.FromGeneration || r.target != c.TargetSource || r.targetGeneration != c.TargetGeneration || r.version < c.Version || r.state != "pending" || sid != c.sessionID {
		return ingressGate{}, ErrIngressSwitchConflict
	}
	gates, e := lockIngressGates(ctx, tx, []ingressGateKey{{r.from, r.fromGeneration}, {r.target, r.targetGeneration}})
	if e != nil {
		return ingressGate{}, e
	}
	if gates[r.from].version != c.FromGateVersion || gates[r.target].version != c.TargetGateVersion || !r.postgres.Equal(gates[r.target].postgres) {
		return ingressGate{}, ErrIngressSwitchConflict
	}
	return gates[source], nil
}

// Include every original binding before locking a new selected tuple; removals
// are also checked against their real current mailbox/claim. Never acquire an
// additional, lower-ordered mailbox after a binding or child lock.
func lockIngressMutationTargets(ctx context.Context, tx *sql.Tx, g ingressGate, routes []IngressRoute) error {
	known, e := knownIngressRoutes(ctx, tx, g.source, g.generation)
	if e != nil {
		return e
	}
	ids := []string{}
	for _, v := range append(append([]IngressRoute{}, known...), routes...) {
		ids = append(ids, v.MailboxID)
	}
	if c, ok := ctx.Value(ingressSwitchContextKey{}).(IngressSwitchClaim); ok {
		ids = append(ids, c.Target.MailboxID)
	}
	return lockIngressTargets(ctx, tx, ids)
}

type ingressSwitchStepRecord struct {
	id, client, request, child, action, actor, group, session, token, state, reason, operation, readbackKind string
	version, fromGate, targetGate, targetProbe                                                               int64
	started, until, postgres                                                                                 time.Time
	authorized, issued, finished                                                                             *time.Time
	observed, expectedReadback                                                                               []byte
}

const ingressSwitchStepSelect = `SELECT id::text,client_operation_id,request_id::text,child_id::text,action,actor,administrator_group,session_id::text,request_version,lease_token::text,started_at,lease_until,postgres_started_at,from_gate_version,target_gate_version,target_probe_version,state,reason,authorized_at,issued_at,finished_at,COALESCE(operation_id,''),COALESCE(observed,'{}'::jsonb),readback_kind,expected_readback FROM mail.ingress_switch_step`

func scanIngressSwitchStep(row projectionScanner) (ingressSwitchStepRecord, error) {
	var s ingressSwitchStepRecord
	e := row.Scan(&s.id, &s.client, &s.request, &s.child, &s.action, &s.actor, &s.group, &s.session, &s.version, &s.token, &s.started, &s.until, &s.postgres, &s.fromGate, &s.targetGate, &s.targetProbe, &s.state, &s.reason, &s.authorized, &s.issued, &s.finished, &s.operation, &s.observed, &s.readbackKind, &s.expectedReadback)
	return s, ingressSwitchError(e)
}
func (s ingressSwitchStepRecord) matches(c IngressSwitchClaim) bool {
	return s.id == c.StepID && s.client == c.StepOperationID && s.request == c.RequestID && s.child == c.ChildID && s.action == c.Action && s.actor == c.authority.Owner && s.group == c.authority.Group && s.session == c.sessionID && s.version == c.Version && s.token == c.LeaseToken && s.started.Equal(c.StartedAt) && s.until.Equal(c.LeaseUntil) && s.fromGate == c.FromGateVersion && s.targetGate == c.TargetGateVersion
}
func lockIngressSwitchChild(ctx context.Context, tx *sql.Tx, c IngressSwitchClaim) (ingressSwitchChild, ingressSwitchStepRecord, error) {
	var zero ingressSwitchStepRecord
	// These are already locked by the source stage/issue caller in UUID order.
	for _, source := range []string{c.FromSource, c.TargetSource} {
		rows, e := tx.QueryContext(ctx, `SELECT id FROM mail.ingress_binding WHERE source_id=$1 AND address=$2 ORDER BY id FOR SHARE`, source, c.Target.Address)
		if e != nil {
			return ingressSwitchChild{}, zero, e
		}
		for rows.Next() {
			var id string
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return ingressSwitchChild{}, zero, e
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return ingressSwitchChild{}, zero, e
		}
	}
	child, e := scanIngressSwitchChild(tx.QueryRowContext(ctx, ingressSwitchChildSelect+` WHERE id=$1 FOR UPDATE`, c.ChildID))
	if e != nil {
		return child, zero, e
	}
	step, e := scanIngressSwitchStep(tx.QueryRowContext(ctx, ingressSwitchStepSelect+` WHERE id=$1 FOR UPDATE`, c.StepID))
	if e != nil {
		return child, step, e
	}
	if !child.matches(c) || !step.matches(c) {
		return child, step, ErrIngressSwitchConflict
	}
	return child, step, nil
}

// Rechecked after all source and target lock waits; an earlier sampled DB time
// or an updated lease would hide expiry. The original Core time is retained.
func ingressSwitchStepCurrent(ctx context.Context, tx *sql.Tx, c IngressSwitchClaim, child ingressSwitchChild, step ingressSwitchStepRecord, requireAuthorization bool) error {
	if !ingressSwitchClaimValid(c) || !child.matches(c) || !step.matches(c) || nextIngressSwitchAction(child.state, child.reason) != c.Action || step.state != "prepared" || step.issued != nil || step.operation != "" {
		return ErrIngressSwitchConflict
	}
	currentSession, e := verificationSession(ctx, tx, c.authority, false)
	if e != nil || currentSession != c.sessionID {
		return ErrSessionDenied
	}
	var now, pg time.Time
	if e := tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&now, &pg); e != nil {
		return e
	}
	if !step.postgres.Equal(pg) || now.Before(step.started) || !now.Before(step.until) {
		return ErrIngressSwitchConflict
	}
	if requireAuthorization && (step.authorized == nil || now.Before(*step.authorized) || now.Sub(*step.authorized) > 5*time.Second) {
		return ErrIngressSwitchConflict
	}
	if e := ingressSwitchChildCurrent(ctx, tx, child); e != nil {
		return e
	}
	var policy, state string
	var gate, probe int64
	var activated, expires, checked *time.Time
	e = tx.QueryRowContext(ctx, `SELECT policy,gate_version,publication_probe_version,publication_state,activated_postgres_at,publication_expires_at,publication_checked_at FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`, c.TargetSource, c.TargetGeneration).Scan(&policy, &gate, &probe, &state, &activated, &expires, &checked)
	if e != nil {
		return e
	}
	if policy != "activated" || gate != step.targetGate || probe != step.targetProbe || state != "observed" || activated == nil || !activated.Equal(pg) || expires == nil || !now.Before(*expires) || checked == nil || now.Before(*checked) || requireAuthorization && now.Sub(*checked) > 5*time.Second {
		return ErrIngressSwitchConflict
	}
	return nil
}

func (s Store) AuthorizeIngressSwitchStep(ctx context.Context, c IngressSwitchClaim, d IngressSwitchDeployment) error {
	if !ingressSwitchClaimValid(c) {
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
	r, e := scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, c.RequestID))
	if e != nil {
		return e
	}
	// Refresh a machine observation, never the administrator lease or request.
	gates, e := readLockedIngressSwitchGates(ctx, tx, c)
	if e != nil {
		return e
	}
	if e = ingressSwitchDeploymentMatches(ctx, tx, r, d, gates, []string{c.Target.Address}); e != nil {
		return e
	}
	currentSession, e := verificationSession(ctx, tx, c.authority, false)
	if e != nil || currentSession != c.sessionID {
		return ErrSessionDenied
	}
	if step.state != "prepared" || step.issued != nil || step.operation != "" || !step.postgres.Equal(gates[c.TargetSource].postgres) || gates[c.TargetSource].now.Before(step.started) || !gates[c.TargetSource].now.Before(step.until) {
		return ErrIngressSwitchConflict
	}
	step.targetProbe = gates[c.TargetSource].probeVersion
	if e = ingressSwitchChildCurrent(ctx, tx, child); e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET authorized_at=$2,target_probe_version=$3 WHERE id=$1 AND state='prepared' AND issued_at IS NULL AND operation_id IS NULL`, c.StepID, gates[c.TargetSource].now, step.targetProbe)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func ctxWithSwitch(ctx context.Context, c IngressSwitchClaim) context.Context {
	return IngressSwitchContext(ctx, c)
}
func readLockedIngressSwitchGates(ctx context.Context, tx *sql.Tx, c IngressSwitchClaim) (map[string]ingressGate, error) {
	// Every advisory and row lock has already been acquired before target locks.
	// These are readbacks of those same held rows, not a new lock order.
	out := map[string]ingressGate{}
	for _, key := range []ingressGateKey{{c.FromSource, c.FromGeneration}, {c.TargetSource, c.TargetGeneration}} {
		var g ingressGate
		g.source, g.generation = key.source, key.generation
		e := tx.QueryRowContext(ctx, `SELECT policy,gate_version,COALESCE(active_step_id::text,''),publication_probe_version,publication_state,activated_postgres_at,publication_expires_at FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`, key.source, key.generation).Scan(&g.policy, &g.version, &g.step, &g.probeVersion, &g.publicationState, &g.activatedPG, &g.publicationExpires)
		if e != nil {
			return nil, e
		}
		out[key.source] = g
	}
	var now, pg time.Time
	if e := tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&now, &pg); e != nil {
		return nil, e
	}
	for id, g := range out {
		g.now, g.postgres = now, pg
		out[id] = g
	}
	return out, nil
}

func cutoverRoutePermission(ctx context.Context, tx *sql.Tx, g ingressGate, routes []IngressRoute, kind string, c IngressSwitchClaim) (IngressRoutePermission, error) {
	var out IngressRoutePermission
	child, step, e := lockIngressSwitchChild(ctx, tx, c)
	if e != nil {
		return out, e
	}
	if e = ingressSwitchStepCurrent(ctx, tx, c, child, step, true); e != nil {
		return out, e
	}
	if c.SourceID != g.source || c.Generation != g.generation {
		return out, ErrIngressSwitchConflict
	}
	actionKind := map[string]string{"target-local": "source", "close-old-local": "source", "destination": "destination", "close-old-public": "public", "target-public": "public"}[c.Action]
	if actionKind != kind {
		return out, ErrIngressSwitchConflict
	}
	known, e := knownIngressRoutes(ctx, tx, g.source, g.generation)
	if e != nil {
		return out, e
	}
	closing := c.Action == "close-old-local" || c.Action == "close-old-public"
	expected := []IngressRoute{}
	found := false
	for _, r := range known {
		if r.Address == c.Target.Address {
			if r != c.Target {
				return out, ErrIngressSwitchConflict
			}
			found = true
			if closing {
				continue
			}
		}
		expected = append(expected, r)
	}
	if !closing && !found {
		expected = append(expected, c.Target)
	}
	fp, _, e := IngressRoutesFingerprint(routes)
	if e != nil {
		return out, e
	}
	want, _, e := IngressRoutesFingerprint(expected)
	if e != nil || fp != want {
		return out, ErrIngressSwitchConflict
	}
	purpose := "cutover"
	if closing {
		purpose = "withdraw-cutover"
	}
	p := IngressRoutePermission{SourceID: g.source, Generation: g.generation, GateVersion: g.version, ProbeVersion: g.probeVersion, Purpose: purpose, CutoverStepID: c.StepID, LeaseToken: c.LeaseToken, ExpiresAt: c.LeaseUntil, RoutesFingerprint: fp}
	if e = ingressMutationPermissionCurrent(ctx, tx, p); e != nil {
		return IngressRoutePermission{}, e
	}
	return p, nil
}
func issueIngressSwitchPermission(ctx context.Context, tx *sql.Tx, p IngressRoutePermission, operation string) error {
	c, ok := ctx.Value(ingressSwitchContextKey{}).(IngressSwitchClaim)
	if !ok || p.CutoverStepID != c.StepID || p.StepID != "" || p.CanaryID != "" || p.LeaseToken != c.LeaseToken || !p.ExpiresAt.Equal(c.LeaseUntil) || !verificationUUID(operation) {
		return ErrIngressSwitchConflict
	}
	if e := ingressSwitchAuthorityCurrent(ctx, tx, c); e != nil {
		return e
	}
	r, e := tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET state='issued',issued_at=clock_timestamp(),operation_id=$2,reason='external-outcome-pending' WHERE id=$1 AND state='prepared' AND issued_at IS NULL AND operation_id IS NULL AND lease_token=$3 AND lease_until>clock_timestamp() AND postgres_started_at=pg_postmaster_start_time() AND authorized_at<=clock_timestamp() AND authorized_at>clock_timestamp()-interval '5 seconds'`, c.StepID, operation, c.LeaseToken)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrIngressSwitchUnknown
	}
	return nil
}

// An uncertain issued operation is never converted to a retryable prepared
// state. This failure tail preserves the original provider/route operation.
func (s Store) FailIngressSwitchStep(ctx context.Context, c IngressSwitchClaim, reason string) error {
	if !ingressSwitchClaimValid(c) {
		return ErrSetupVerificationInvalid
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
	if !step.matches(c) {
		return ErrIngressSwitchConflict
	}
	if step.state == "observed" || step.state == "failed" || step.state == "unknown" {
		return tx.Commit()
	}
	state := "failed"
	if step.state == "issued" || step.issued != nil || step.operation != "" {
		state = "unknown"
		reason = "original-outcome-unknown"
	} else if reason == "original-outcome-unknown" {
		// Nothing was sent to the provider, so there is no unknown outcome.
		reason = "external-unavailable"
	}
	reason = safeIngressSwitchReason(reason)
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET state=$2,reason=$3,finished_at=clock_timestamp() WHERE id=$1`, c.StepID, state, reason)
	if e != nil {
		return e
	}
	return tx.Commit()
}

// The original current claim may be retained while a DMS projection is pending.
// Only an actual deletion/reassignment/revocation permits independent cleanup.
func currentIngressRouteClaim(ctx context.Context, tx *sql.Tx, r IngressRoute) (bool, error) {
	p, e := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1`, r.MailboxID))
	if errors.Is(e, sql.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if p.Mailbox.OwnerAnchor != r.OwnerAnchor || p.Error == "directory-resource-missing" {
		return false, nil
	}
	for _, a := range p.Resource.Addresses {
		if a.Address == r.Address && a.Version == r.ClaimVersion && a.State == "active" && a.OperationState == "complete" {
			return true, nil
		}
	}
	return false, nil
}
func normalIngressSourceCutoverGuard(ctx context.Context, tx *sql.Tx, g ingressGate, routes []IngressRoute) error {
	known, e := knownIngressRoutes(ctx, tx, g.source, g.generation)
	if e != nil {
		return e
	}
	old := map[IngressRoute]bool{}
	wanted := map[IngressRoute]bool{}
	for _, r := range known {
		old[r] = true
	}
	for _, r := range routes {
		wanted[r] = true
	}
	for _, r := range known {
		if wanted[r] {
			continue
		}
		valid, e := currentIngressRouteClaim(ctx, tx, r)
		if e != nil {
			return e
		}
		if valid {
			return ErrIngressSwitchRequired
		}
	}
	for _, r := range routes {
		if old[r] {
			continue
		}
		allowed, e := ordinaryNewIngressRoute(ctx, tx, g.source, g.generation, r.Address)
		if e != nil {
			return e
		}
		if !allowed {
			return ErrIngressSwitchRequired
		}
	}
	return nil
}
func ordinaryNewIngressRoute(ctx context.Context, tx *sql.Tx, source, generation, address string) (bool, error) {
	var mode, provenance string
	var raw []byte
	e := tx.QueryRowContext(ctx, `SELECT mode,provenance,domains FROM mail.ingress_cutover_source WHERE source_id=$1 AND generation=$2`, source, generation).Scan(&mode, &provenance, &raw)
	if errors.Is(e, sql.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if mode != "active" || provenance != "deployed-runtime" {
		return false, nil
	}
	var domains []string
	if json.Unmarshal(raw, &domains) != nil {
		return false, ErrIngressSwitchConflict
	}
	domain := ""
	for i := len(address) - 1; i >= 0; i-- {
		if address[i] == '@' {
			domain = address[i+1:]
			break
		}
	}
	configured := false
	for _, d := range domains {
		configured = configured || d == domain
	}
	if !configured {
		return false, nil
	}
	var paired bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_cutover_source WHERE source_id<>$1 AND mode='draining' AND provenance='deployed-runtime' AND domains ? $2)`, source, domain).Scan(&paired)
	return !paired, e
}
