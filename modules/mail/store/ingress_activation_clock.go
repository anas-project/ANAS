package store

import (
	"context"
	"database/sql"
	"time"
)

// Gate reads precede mailbox/child/step locks. Their clock is provisional:
// refresh after the last possible lock wait, retaining every original deadline.
// No application clock or newly issued timestamp can renew an old permission.
func refreshIngressGateClock(ctx context.Context, tx *sql.Tx, g *ingressGate) error {
	var now, pg time.Time
	if e := tx.QueryRowContext(ctx, `SELECT clock_timestamp(),pg_postmaster_start_time()`).Scan(&now, &pg); e != nil {
		return e
	}
	if now.Before(g.now) || !pg.Equal(g.postgres) {
		return ErrIngressChanged
	}
	g.now = now
	return nil
}

func refreshInboundClock(ctx context.Context, tx *sql.Tx, v *verificationRun, g *ingressGate) error {
	if e := refreshIngressGateClock(ctx, tx, g); e != nil {
		return e
	}
	if g.now.Before(v.now) || !v.postgresStarted.Equal(g.postgres) || !v.livePostgres.Equal(g.postgres) {
		return ErrSetupVerificationTerminal
	}
	v.now = g.now
	if !v.now.Before(v.expires) || v.bindingExpires == nil || !v.now.Before(*v.bindingExpires) || v.lease != "" && (v.leaseUntil == nil || !v.now.Before(*v.leaseUntil)) {
		return ErrSetupVerificationTerminal
	}
	return nil
}

// Used again after all mutations/readback and before COMMIT. Any expired
// original authorization rolls the transaction back; it never changes a proof
// CheckedAt or extends the run, receipt, child, or step lease.
func inboundCommitClock(ctx context.Context, tx *sql.Tx, v *verificationRun, g *ingressGate, c SetupVerificationInboundClaim, child inboundCanary, checked ...time.Time) error {
	if e := refreshInboundClock(ctx, tx, v, g); e != nil {
		return e
	}
	if !child.live(*g) || !g.now.Before(c.Host.LeaseUntil) {
		return ErrSetupVerificationTerminal
	}
	for _, at := range checked {
		if at.IsZero() || at.After(g.now) || g.now.Sub(at) > 5*time.Second {
			return ErrSetupVerificationTerminal
		}
	}
	return ingressAuthorityCurrent(ctx, tx, v.owner, v.session, v.group)
}

// Every Stage and Issue checks the actual current gate at its final SQL
// boundary, after later operation/binding row waits. Existing legacy admission
// is preserved. A staged permit checks the original authority and lease; an
// ordinary activated permit checks the real, unexpired publication probe.
func ingressPermissionCurrent(ctx context.Context, tx *sql.Tx, p IngressRoutePermission) error {
	var ok bool
	var e error
	if p.Purpose == "normal" {
		e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_source_activation g WHERE g.source_id=$1 AND g.generation=$2 AND g.gate_version=$3 AND g.publication_probe_version=$4 AND g.active_step_id IS NULL AND (g.policy='legacy-unverified' OR g.policy='activated' AND g.activated_postgres_at=pg_postmaster_start_time() AND g.publication_state='observed' AND g.publication_expires_at>clock_timestamp()))`, p.SourceID, p.Generation, p.GateVersion, p.ProbeVersion).Scan(&ok)
	} else if p.Purpose == "canary" || p.Purpose == "withdraw-canary" {
		e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_source_activation g JOIN mail.ingress_activation_step s ON s.id=g.active_step_id AND s.canary_id=g.canary_id JOIN mail.setup_verification_inbound c ON c.id=s.canary_id JOIN mail.web_session w ON w.id=s.session_id AND w.owner_anchor=s.administrator_anchor JOIN mail.person person ON person.anchor=w.owner_anchor WHERE g.source_id=$1 AND g.generation=$2 AND g.gate_version=$3 AND g.publication_probe_version=$4 AND g.canary_id=$5 AND s.id=$6 AND s.lease_token=$7 AND s.lease_until=$8 AND s.lease_until>clock_timestamp() AND s.gate_version=g.gate_version AND s.postgres_started_at=pg_postmaster_start_time() AND s.state IN ('prepared','issued') AND s.authorized_at<=clock_timestamp() AND s.authorized_at>=clock_timestamp()-interval '5 seconds' AND w.revoked_at IS NULL AND w.expires_at>clock_timestamp() AND person.directory_state='enabled' AND ($9='withdraw-canary' OR c.expires_at>clock_timestamp() AND c.revoked_at IS NULL AND c.closed_at IS NULL AND c.postgres_started_at=pg_postmaster_start_time()))`, p.SourceID, p.Generation, p.GateVersion, p.ProbeVersion, p.CanaryID, p.StepID, p.LeaseToken, p.ExpiresAt, p.Purpose).Scan(&ok)
	} else {
		return ErrIngressActivationRequired
	}
	if e != nil {
		return e
	}
	if !ok {
		return ErrIngressActivationRequired
	}
	return nil
}

func ingressAuthorityCurrent(ctx context.Context, tx *sql.Tx, owner, session, group string) error {
	var ok bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.web_session s JOIN mail.person p ON p.anchor=s.owner_anchor JOIN mail.admission_group g ON g.role='administrator' AND g.anchor=$3 WHERE s.id=$1 AND s.owner_anchor=$2 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp() AND p.directory_state='enabled')`, session, owner, group).Scan(&ok); e != nil {
		return e
	}
	if !ok {
		return ErrSessionDenied
	}
	return nil
}

func ingressTaskLeaseCurrent(ctx context.Context, tx *sql.Tx, t IngressTask) error {
	var ok bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_message WHERE id=$1 AND lease_token=$2 AND lease_until>clock_timestamp() AND source_id=$3 AND generation=$4)`, t.ID, t.Lease, t.Observation.SourceID, t.Observation.Generation).Scan(&ok); e != nil {
		return e
	}
	if !ok {
		return ErrIngressChanged
	}
	return nil
}

func ingressCanaryPermissionCurrent(ctx context.Context, tx *sql.Tx, t IngressTask, child string) error {
	var ok bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_admission a JOIN mail.setup_verification_inbound c ON c.id=a.canary_id JOIN mail.ingress_source_activation g ON g.source_id=c.source_id AND g.generation=c.generation JOIN mail.ingress_message m ON m.id=a.task_id WHERE a.task_id=$1 AND a.state='chosen' AND c.id=$2 AND c.chosen_task_id=$1 AND c.source_id=$3 AND c.generation=$4 AND c.postgres_started_at=pg_postmaster_start_time() AND c.expires_at>clock_timestamp() AND c.revoked_at IS NULL AND c.closed_at IS NULL AND g.canary_id=c.id AND m.lease_token=$5 AND m.lease_until>clock_timestamp())`, t.ID, child, t.Observation.SourceID, t.Observation.Generation, t.Lease).Scan(&ok); e != nil {
		return e
	}
	if !ok {
		return ErrIngressHeld
	}
	return nil
}

func ingressAdvancePermissionCurrent(ctx context.Context, tx *sql.Tx, t IngressTask, phase string) error {
	var state, child string
	e := tx.QueryRowContext(ctx, `SELECT state,COALESCE(canary_id::text,'') FROM mail.ingress_admission WHERE task_id=$1`, t.ID).Scan(&state, &child)
	if e == sql.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	if state == "released" {
		return ingressTaskLeaseCurrent(ctx, tx, t)
	}
	if state != "chosen" || child == "" {
		return ErrIngressHeld
	}
	// Only a new import requires current canary authority. Historical ACK and
	// completion retain proof while still requiring their original task lease.
	if t.Phase == "download" && phase == "native" {
		return ingressCanaryPermissionCurrent(ctx, tx, t, child)
	}
	return ingressTaskLeaseCurrent(ctx, tx, t)
}
