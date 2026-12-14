package store

import (
	"context"
	"database/sql"
)

// Ordinary and E canary calls retain E's final post-lock predicate verbatim.
// Only a private, exact cutover context can select the separate R062 branch.
func ingressMutationPermissionCurrent(ctx context.Context, tx *sql.Tx, p IngressRoutePermission) error {
	if p.CutoverStepID == "" {
		return ingressPermissionCurrent(ctx, tx, p)
	}
	c, ok := ctx.Value(ingressSwitchContextKey{}).(IngressSwitchClaim)
	if !ok || !ingressSwitchClaimValid(c) || p.CutoverStepID != c.StepID || p.SourceID != c.SourceID || p.Generation != c.Generation || p.StepID != "" || p.CanaryID != "" || p.LeaseToken != c.LeaseToken || !p.ExpiresAt.Equal(c.LeaseUntil) {
		return ErrIngressSwitchConflict
	}
	closing := c.Action == "close-old-local" || c.Action == "close-old-public"
	if p.Purpose != "cutover" && p.Purpose != "withdraw-cutover" || (p.Purpose == "withdraw-cutover") != closing {
		return ErrIngressSwitchConflict
	}
	if e := ingressSwitchAuthorityCurrent(ctx, tx, c); e != nil {
		return e
	}
	var equal bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2 AND gate_version=$3 AND publication_probe_version=$4)`, p.SourceID, p.Generation, p.GateVersion, p.ProbeVersion).Scan(&equal); e != nil {
		return e
	}
	if !equal {
		return ErrIngressSwitchConflict
	}
	return nil
}

// No lock or permission is acquired here: the caller already holds the exact
// request, all sources, targets, bindings, child and original operation rows.
// SQL clock predicates run after every possible earlier lock wait. They cannot
// refresh the original Core timestamp, administrator authorization or lease.
func ingressSwitchAuthorityCurrent(ctx context.Context, tx *sql.Tx, c IngressSwitchClaim) error {
	if !ingressSwitchClaimValid(c) {
		return ErrIngressSwitchConflict
	}
	child, e := scanIngressSwitchChild(tx.QueryRowContext(ctx, ingressSwitchChildSelect+` WHERE id=$1`, c.ChildID))
	if e != nil {
		return e
	}
	if !child.matches(c) || nextIngressSwitchAction(child.state, child.reason) != c.Action {
		return ErrIngressSwitchConflict
	}
	if e = ingressSwitchChildCurrent(ctx, tx, child); e != nil {
		return e
	}
	var current bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(
 SELECT 1 FROM mail.ingress_switch_step s
 JOIN mail.ingress_switch_request r ON r.id=s.request_id
 JOIN mail.ingress_switch_child c ON c.id=s.child_id
 JOIN mail.ingress_source_activation f ON f.source_id=r.from_source AND f.generation=r.from_generation
 JOIN mail.ingress_source_activation g ON g.source_id=r.target_source AND g.generation=r.target_generation
 JOIN mail.web_session w ON w.id=s.session_id AND w.owner_anchor=s.actor
 JOIN mail.person person ON person.anchor=w.owner_anchor
 JOIN mail.admission_group ag ON ag.role='administrator' AND ag.anchor=s.administrator_group
 JOIN mail.mailbox m ON m.id=c.mailbox_id
 JOIN mail.mailbox_projection p ON p.mailbox_id=m.id
 WHERE s.id=$1 AND s.request_id=$2 AND s.child_id=$3 AND s.client_operation_id=$4
 AND s.actor=$5 AND s.administrator_group=$6 AND s.session_id=$7
 AND s.request_version=$8 AND s.lease_token=$9 AND s.started_at=$10 AND s.lease_until=$11
 AND s.action=$12 AND s.state IN('prepared','issued')
 AND r.operation_id=$13 AND r.state='pending' AND r.version>=s.request_version
 AND r.from_source=$14 AND r.from_generation=$15 AND r.target_source=$16 AND r.target_generation=$17
 AND c.address=$18 AND c.mailbox_id=$19 AND c.owner_anchor=$20 AND c.claim_version=$21
 AND c.projection_revision=$22 AND c.authorization_epoch=$23
 AND m.owner_anchor=c.owner_anchor AND m.authorization_epoch=c.authorization_epoch
 AND p.authorization_epoch=m.authorization_epoch AND p.revision=c.projection_revision AND p.applied_revision=p.revision
 AND s.postgres_started_at=pg_postmaster_start_time() AND r.postgres_started_at=pg_postmaster_start_time()
 AND s.started_at<=clock_timestamp() AND s.lease_until>clock_timestamp()
 AND s.authorized_at<=clock_timestamp() AND s.authorized_at>clock_timestamp()-interval '5 seconds'
 AND w.revoked_at IS NULL AND w.expires_at>clock_timestamp() AND person.directory_state='enabled'
 AND f.gate_version=s.from_gate_version AND g.gate_version=s.target_gate_version
 AND g.publication_probe_version=s.target_probe_version AND g.policy='activated'
 AND g.activated_postgres_at=pg_postmaster_start_time() AND g.publication_state='observed'
 AND g.publication_expires_at>clock_timestamp() AND g.publication_checked_at<=clock_timestamp()
 AND g.publication_checked_at>clock_timestamp()-interval '5 seconds'
 )`, c.StepID, c.RequestID, c.ChildID, c.StepOperationID, c.authority.Owner, c.authority.Group, c.sessionID, c.Version, c.LeaseToken, c.StartedAt, c.LeaseUntil, c.Action, c.OperationID, c.FromSource, c.FromGeneration, c.TargetSource, c.TargetGeneration, c.Target.Address, c.Target.MailboxID, c.Target.OwnerAnchor, c.Target.ClaimVersion, c.ProjectionRevision, c.AuthorizationEpoch).Scan(&current)
	if e != nil {
		return e
	}
	if !current {
		return ErrIngressSwitchConflict
	}
	return nil
}
