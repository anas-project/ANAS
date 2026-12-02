package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Cleanup is a separate current-administrator shrink authority. It never
// reuses/renews a run receipt and never allows create/send/native admission.
// Expired/revoked original consent therefore cannot strand owned permissions.
func (s Store) ClaimIngressCanaryCleanup(ctx context.Context, a SetupVerificationAuthority, operation string, gateVersion int64, action string) (SetupVerificationInboundClaim, error) {
	var zero SetupVerificationInboundClaim
	if !VerificationOperationValid(operation) || gateVersion < 1 || action != "close-source-route" && action != "close-public-rule" {
		return zero, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	if e = canaryOwnerLock(ctx, tx, a.Owner); e != nil {
		return zero, e
	}
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return zero, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return zero, e
	}
	// This immutable lookup identifies the persisted owned tuple. No browser
	// source/address/session value is used as an authorization assertion.
	var id, source, generation, box string
	var runVersion int64
	e = tx.QueryRowContext(ctx, `SELECT c.id::text,c.source_id::text,c.generation::text,c.mailbox_id::text,r.version FROM mail.setup_verification_inbound c JOIN mail.setup_verification_run r ON r.id=c.run_id WHERE r.operation_id=$1`, operation).Scan(&id, &source, &generation, &box, &runVersion)
	if e != nil {
		return zero, e
	}
	g, e := lockIngressGate(ctx, tx, source, generation)
	if e != nil {
		return zero, e
	}
	if g.version != gateVersion || g.canary != id {
		return zero, ErrSetupVerificationConflict
	}
	if e = lockIngressTargets(ctx, tx, []string{box}); e != nil {
		return zero, e
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, id))
	if e != nil {
		return zero, e
	}
	if child.closed != nil {
		return zero, ErrSetupVerificationTerminal
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_activation_step WHERE canary_id=$1 AND name=$2)`, id, action).Scan(&exists); e != nil {
		return zero, e
	}
	if exists {
		return zero, ErrSetupVerificationConflict
	}
	// Prior CREATE uncertainty is preserved; a shrink may only be prepared after
	// its original read-only operation observation has settled the owned scope.
	var unknown bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_activation_step WHERE canary_id=$1 AND name IN ('source-route','destination','public-rule') AND state IN ('issued','unknown'))`, id).Scan(&unknown); e != nil {
		return zero, e
	}
	if unknown {
		return zero, ErrSetupVerificationBusy
	}
	lease, e := mailboxID()
	if e != nil {
		return zero, e
	}
	step, e := mailboxID()
	if e != nil {
		return zero, e
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return zero, e
	}
	until := g.now.Add(240 * time.Second).Truncate(time.Microsecond)
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET revoked_at=COALESCE(revoked_at,clock_timestamp()),reason='canary-closing' WHERE id=$1`, id)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET gate_version=gate_version+1,active_step_id=$2,reason='canary-closing',updated_at=clock_timestamp() WHERE source_id=$1`, source, step)
	if e != nil {
		return zero, e
	}
	g.version++
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.ingress_activation_step(id,canary_id,source_id,generation,name,gate_version,run_version,administrator_anchor,session_id,lease_token,started_at,lease_until,postgres_started_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, step, id, source, generation, action, g.version, runVersion, a.Owner, sid, lease, g.now, until, g.postgres)
	if e != nil {
		return zero, e
	}
	out := SetupVerificationInboundClaim{Host: SetupVerificationClaim{RunID: child.run, OperationID: operation, Version: runVersion, Lease: lease, LeaseUntil: until, Action: "cleanup"}, Owner: child.owner, CanaryID: id, StepID: step, SourceID: source, Generation: generation, Action: action, Mode: child.mode, GateVersion: g.version, Target: child.target(), SourceIntroduced: child.sourceIntroduced, PublicIntroduced: child.publicIntroduced, StartedAt: g.now}
	if e = ingressAuthorityCurrent(ctx, tx, a.Owner, sid, a.Group); e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}

// Cancellation is local revocation only. It never claims an external rule was
// deleted, releases held-message charges, or starts another arm automatically.
func (s Store) CancelSetupVerificationInbound(ctx context.Context, a SetupVerificationAuthority, operation string, gateVersion int64) (SetupVerificationInboundView, error) {
	var zero SetupVerificationInboundView
	if !VerificationOperationValid(operation) || gateVersion < 1 {
		return zero, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	if e = canaryOwnerLock(ctx, tx, a.Owner); e != nil {
		return zero, e
	}
	if _, e = verificationSession(ctx, tx, a, true); e != nil {
		return zero, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return zero, e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1 FOR UPDATE`, operation))
	if e != nil {
		return zero, e
	}
	if v.owner != a.Owner {
		return zero, ErrSetupVerificationNotFound
	}
	var source, generation string
	e = tx.QueryRowContext(ctx, `SELECT source_id::text,generation::text FROM mail.setup_verification_inbound WHERE run_id=$1`, v.id).Scan(&source, &generation)
	if e != nil {
		return zero, e
	}
	g, e := lockIngressGate(ctx, tx, source, generation)
	if e != nil {
		return zero, e
	}
	if g.version != gateVersion {
		return zero, ErrSetupVerificationConflict
	}
	if e = lockIngressTargets(ctx, tx, []string{v.target.MailboxID}); e != nil {
		return zero, e
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE run_id=$1 FOR UPDATE`, v.id))
	if e != nil {
		return zero, e
	}
	// This endpoint only withdraws a live canary permission, never an already
	// closed activation's ordinary receiving/publication policy.
	if child.closed != nil || child.state == "activated" {
		return zero, ErrSetupVerificationTerminal
	}
	if g.canary != child.id {
		return zero, ErrSetupVerificationConflict
	}
	if child.revoked != nil && verificationTerminal(v.state) {
		out, e := inboundView(ctx, tx, operation, a)
		if e != nil {
			return zero, e
		}
		if e = tx.Commit(); e != nil {
			return zero, e
		}
		return out, nil
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET revoked_at=COALESCE(revoked_at,clock_timestamp()),reason='canary-cancelled' WHERE id=$1`, child.id)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET gate_version=gate_version+1,active_step_id=NULL,reason='canary-cancelled',updated_at=clock_timestamp() WHERE source_id=$1`, source)
	if e != nil {
		return zero, e
	}
	if !verificationTerminal(v.state) {
		if e = verificationInvalidate(ctx, tx, v, "cancelled", "verification-cancelled"); e != nil {
			return zero, e
		}
	}
	out, e := inboundView(ctx, tx, operation, a)
	if e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}

func ingressStepFailureReason(reason string) string {
	switch reason {
	case "inbound-observation-unavailable", "inbound-response-invalid", "source-authentication", "source-rate-limited", "source-missing", "source-route-conflict", "external-outcome-unknown", "public-unconfigured", "public-dns-unconfirmed", "public-address-unavailable", "public-peer-changed", "provider-rate-limited", "provider-missing", "provider-unconfirmed", "provider-conflict", "worker-artifact-unconfirmed", "source-unavailable", "source-state-unrecognized", "source-write-unconfirmed", "source-readback-unconfirmed", "provider-forbidden", "provider-unavailable", "provider-outcome-unknown", "public-proof-unconfigured", "public-dns-unavailable", "public-tls-unverified", "public-smtp-rejected", "public-smtp-outcome-unknown", "public-smtp-not-submitted", "authority-unavailable", "authorization-changed", "host-binding-unavailable", "inbound-proof-incomplete", "inbound-step-expired", "ledger-unavailable":
		return reason
	}
	return "observation-unavailable"
}

// Negative tail may run after request cancellation. It never overrides an
// observed step or concludes that an issued request failed to have an effect.
// Lock run first (if applicable), then source, then child/step.
func (s Store) FailSetupVerificationInbound(ctx context.Context, c SetupVerificationInboundClaim, reason string) error {
	if !verificationUUID(c.StepID) || !verificationUUID(c.CanaryID) || !verificationUUID(c.Host.Lease) {
		return ErrSetupVerificationInvalid
	}
	reason = ingressStepFailureReason(reason)
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var v verificationRun
	cleanup := c.Host.Action == "cleanup"
	if !cleanup {
		v, e = scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1 FOR UPDATE`, c.Host.RunID))
		if e != nil {
			return e
		}
	}
	g, e := lockIngressGate(ctx, tx, c.SourceID, c.Generation)
	if e != nil {
		return e
	}
	if e = lockIngressTargets(ctx, tx, []string{c.Target.MailboxID}); e != nil {
		return e
	}
	_, e = scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, c.CanaryID))
	if e != nil {
		return e
	}
	var state, token string
	e = tx.QueryRowContext(ctx, `SELECT state,lease_token::text FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 FOR UPDATE`, c.StepID, c.CanaryID).Scan(&state, &token)
	if e != nil {
		return e
	}
	if token != c.Host.Lease {
		return ErrSetupVerificationConflict
	}
	// A post-commit current-authorization failure revokes only permission. The
	// actual already-observed external facts remain historical and unchanged.
	if !cleanup && reason == "authorization-changed" {
		if _, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET revoked_at=COALESCE(revoked_at,clock_timestamp()),reason='authorization-changed' WHERE id=$1 AND run_id=$2`, c.CanaryID, v.id); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET gate_version=gate_version+1,publication_state=CASE WHEN activated_run_id=$2 THEN 'terminal' ELSE publication_state END,publication_expires_at=CASE WHEN activated_run_id=$2 THEN NULL ELSE publication_expires_at END,publication_checked_at=CASE WHEN activated_run_id=$2 THEN NULL ELSE publication_checked_at END,publication_reason=CASE WHEN activated_run_id=$2 THEN 'publication_binding_revoked' ELSE publication_reason END,reason='authorization-changed',updated_at=clock_timestamp() WHERE source_id=$1 AND (canary_id=$3 OR activated_run_id=$2)`, c.SourceID, v.id, c.CanaryID); e != nil {
			return e
		}
		if !verificationTerminal(v.state) {
			if e = verificationInvalidate(ctx, tx, v, "invalidated", "authorization-changed"); e != nil {
				return e
			}
		}
		return tx.Commit()
	}
	if state == "observed" || state == "failed" || state == "unknown" || state == "cancelled" {
		return tx.Commit()
	}
	next := "failed"
	if state == "issued" {
		next = "unknown"
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET state=$2,reason=$3,finished_at=clock_timestamp() WHERE id=$1`, c.StepID, next, reason)
	if e != nil {
		return e
	}
	// An unknown step retains its pointer for read-only reconciliation; there is
	// no replacement permit/nonce/operation that could replay the old effect.
	if next != "unknown" {
		_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET active_step_id=NULL,reason=$2 WHERE source_id=$1 AND active_step_id=$3`, g.source, reason, c.StepID)
		if e != nil {
			return e
		}
	}
	if !cleanup && !verificationTerminal(v.state) && v.lease == c.Host.Lease {
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET state='waiting-producers',reason=$2,version=version+1,lease_token=NULL,lease_until=NULL,updated_at=clock_timestamp() WHERE id=$1`, v.id, reason)
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}

// Cleanup completion consumes exact prior normal route/provider ledger facts.
// It does not accept an external-state JSON body or infer deletion from absence
// in a partial provider list.
func (s Store) FinishIngressCanaryCleanup(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim, observed IngressActivationExternalResult) error {
	if !activationResultValid(c, observed, time.Now()) {
		return ErrSetupVerificationInvalid
	}
	if c.Host.Action != "cleanup" || c.Action != "close-source-route" && c.Action != "close-public-rule" {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = canaryOwnerLock(ctx, tx, a.Owner); e != nil {
		return e
	}
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return e
	}
	g, e := lockIngressGate(ctx, tx, c.SourceID, c.Generation)
	if e != nil {
		return e
	}
	if g.version != c.GateVersion {
		return ErrSetupVerificationConflict
	}
	if e = lockIngressTargets(ctx, tx, []string{c.Target.MailboxID}); e != nil {
		return e
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, c.CanaryID))
	if e != nil {
		return e
	}
	var owner, session, state, token string
	var pg time.Time
	e = tx.QueryRowContext(ctx, `SELECT administrator_anchor,session_id::text,state,lease_token::text,postgres_started_at FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 FOR UPDATE`, c.StepID, c.CanaryID).Scan(&owner, &session, &state, &token, &pg)
	if e != nil {
		return e
	}
	if owner != a.Owner || session != sid || token != c.Host.Lease || !pg.Equal(g.postgres) || state != "issued" && state != "prepared" && state != "unknown" {
		return ErrSetupVerificationConflict
	}
	if e = activationResultRecorded(ctx, tx, child, observed); e != nil {
		return e
	}
	raw, e := activationJSON(observed)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET observed=$2 WHERE id=$1`, c.StepID, raw); e != nil {
		return e
	}
	sourceRemaining, publicRemaining, e := ingressCanaryRemaining(ctx, tx, child)
	if e != nil {
		return e
	}
	if c.Action == "close-source-route" && sourceRemaining || c.Action == "close-public-rule" && publicRemaining {
		return ErrIngressActivationRequired
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET state='observed',reason=$2,finished_at=clock_timestamp() WHERE id=$1`, c.StepID, cleanupObservationReason(observed))
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET active_step_id=NULL,gate_version=gate_version+1,reason='canary-closing',updated_at=clock_timestamp() WHERE source_id=$1`, g.source)
	if e != nil {
		return e
	}
	if !sourceRemaining && !publicRemaining {
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET state='closed',reason='owned-canary-withdrawal-observed',closed_at=clock_timestamp() WHERE id=$1`, child.id)
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET canary_id=NULL,reason='source-staged' WHERE source_id=$1 AND canary_id=$2 AND policy='staged'`, g.source, child.id)
		if e != nil {
			return e
		}
	}
	return tx.Commit()
}
func ingressCanaryRemaining(ctx context.Context, tx *sql.Tx, c inboundCanary) (bool, bool, error) {
	var source, public bool
	e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_binding WHERE id=$1 AND closed_sequence IS NULL),EXISTS(SELECT 1 FROM mail.cloudflare_rule WHERE source_id=$2 AND address=$3 AND rule_id IS NOT NULL) OR EXISTS(SELECT 1 FROM mail.forward_rule WHERE binding_id=$1 AND state NOT IN ('removed','cancelled'))`, c.binding, c.source, c.address).Scan(&source, &public)
	if errors.Is(e, sql.ErrNoRows) {
		return false, false, ErrIngressChanged
	}
	return source && c.sourceIntroduced, public && c.publicIntroduced, e
}

func cleanupObservationReason(r IngressActivationExternalResult) string {
	if r.Preserved {
		return "canary-permission-closed-original-rule-retained"
	}
	return "owned-canary-withdrawal-observed"
}
