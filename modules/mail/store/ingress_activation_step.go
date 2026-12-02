package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/anas-project/ANAS/internal/application"
	"time"
)

// These values are returned by the fixed production source/provider adapters,
// never decoded from a request. Actual normal-ledger readback is checked again
// inside the final source-serialized transaction.
type IngressActivationExternalResult struct {
	SourceID, Generation, Action, Address                  string
	StartedAt, CheckedAt                                   time.Time
	Source                                                 *IngressRouteResult
	Rule                                                   *CloudflareRuleFact
	DestinationID                                          string
	DestinationVerified, NotApplicable, Removed, Preserved bool
}

func (IngressActivationExternalResult) String() string {
	return "[private selected external observation]"
}
func (v IngressActivationExternalResult) GoString() string { return v.String() }
func activationResultValid(c SetupVerificationInboundClaim, r IngressActivationExternalResult, now time.Time) bool {
	if r.SourceID != c.SourceID || r.Generation != c.Generation || r.Action != c.Action || r.Address != c.Target.Address || r.StartedAt.Before(c.StartedAt) || r.CheckedAt.Before(r.StartedAt) || r.CheckedAt.After(now) || now.Sub(r.CheckedAt) > 90*time.Second {
		return false
	}
	switch c.Action {
	case "source-route", "close-source-route":
		return r.Source != nil && r.Source.SourceID == c.SourceID && r.Source.Generation == c.Generation && r.Rule == nil && r.DestinationID == "" && !r.NotApplicable && !r.DestinationVerified && (c.Action != "source-route" || !r.Preserved)
	case "destination":
		return r.Source == nil && r.Rule == nil && r.DestinationID != "" && r.DestinationVerified && !r.NotApplicable && !r.Removed
	case "public-rule":
		return r.Source == nil && r.DestinationID == "" && !r.DestinationVerified && !r.Removed && (r.NotApplicable && r.Rule == nil || r.Rule != nil && r.Rule.ID != "" && r.Rule.valid())
	case "close-public-rule":
		return r.Source == nil && r.DestinationID == "" && !r.DestinationVerified && (r.Removed != r.Preserved) && (r.NotApplicable && r.Rule == nil || r.Rule != nil && r.Rule.valid() && (r.Preserved || r.Rule.ID == ""))
	}
	return false
}

func cleanupClaimLocked(ctx context.Context, tx *sql.Tx, a SetupVerificationAuthority, c SetupVerificationInboundClaim) (ingressGate, inboundCanary, error) {
	var g ingressGate
	var child inboundCanary
	if c.Host.Action != "cleanup" {
		return g, child, ErrSetupVerificationInvalid
	}
	if e := canaryOwnerLock(ctx, tx, a.Owner); e != nil {
		return g, child, e
	}
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return g, child, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return g, child, e
	}
	g, e = lockIngressGate(ctx, tx, c.SourceID, c.Generation)
	if e != nil {
		return g, child, e
	}
	if g.version != c.GateVersion || g.canary != c.CanaryID || g.step != c.StepID {
		return g, child, ErrSetupVerificationConflict
	}
	if e = lockIngressTargets(ctx, tx, []string{c.Target.MailboxID}); e != nil {
		return g, child, e
	}
	child, e = scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, c.CanaryID))
	if e != nil {
		return g, child, e
	}
	var valid bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 AND name=$3 AND administrator_anchor=$4 AND session_id=$5 AND lease_token=$6 AND lease_until=$7 AND postgres_started_at=pg_postmaster_start_time() AND lease_until>clock_timestamp() AND state IN ('prepared','issued'))`, c.StepID, c.CanaryID, c.Action, a.Owner, sid, c.Host.Lease, c.Host.LeaseUntil).Scan(&valid)
	if e != nil {
		return g, child, e
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return g, child, e
	}
	if !valid || !g.now.Before(c.Host.LeaseUntil) || child.target() != c.Target {
		return g, child, ErrSetupVerificationConflict
	}
	return g, child, nil
}
func (s Store) SetupVerificationInboundRoutes(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim) ([]IngressRoute, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var g ingressGate
	var child inboundCanary
	if c.Host.Action == "cleanup" {
		g, child, e = cleanupClaimLocked(ctx, tx, a, c)
	} else {
		var v verificationRun
		v, g, e = inboundAuthority(ctx, tx, a, c.Host.OperationID, c.Host.Version)
		if e == nil {
			child, e = inboundClaimMatches(ctx, tx, &v, &g, c)
		}
	}
	if e != nil {
		return nil, e
	}
	routes, e := knownIngressRoutes(ctx, tx, g.source, g.generation)
	if e != nil {
		return nil, e
	}
	selected := IngressRoute{Address: child.address, MailboxID: child.mailbox, OwnerAnchor: child.owner, ClaimVersion: child.claim}
	out := []IngressRoute{}
	found := false
	for _, route := range routes {
		if route.Address == selected.Address {
			if route != selected {
				return nil, ErrIngressChanged
			}
			found = true
			if c.Action == "close-source-route" && child.sourceIntroduced || c.Action == "close-public-rule" && child.publicIntroduced {
				continue
			}
		}
		out = append(out, route)
	}
	if !found && c.Action != "close-source-route" && c.Action != "close-public-rule" {
		out = append(out, selected)
	}
	if _, _, e = IngressRoutesFingerprint(out); e != nil {
		return nil, e
	}
	return out, tx.Commit()
}
func (s Store) AuthorizeIngressCanaryCleanup(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim, checked time.Time) error {
	if checked.IsZero() || checked.After(time.Now()) || time.Since(checked) > 5*time.Second {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	g, _, e := cleanupClaimLocked(ctx, tx, a, c)
	if e != nil {
		return e
	}
	if checked.After(g.now) || g.now.Sub(checked) > 5*time.Second {
		return ErrSetupVerificationTerminal
	}
	r, e := tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET authorized_at=$2 WHERE id=$1 AND state='prepared' AND authorized_at IS NULL AND lease_token=$3 AND lease_until=$4 AND lease_until>clock_timestamp() AND postgres_started_at=pg_postmaster_start_time() AND $2<=clock_timestamp() AND $2>=clock_timestamp()-interval '5 seconds' AND EXISTS(SELECT 1 FROM mail.web_session w JOIN mail.person p ON p.anchor=w.owner_anchor WHERE w.id=mail.ingress_activation_step.session_id AND w.owner_anchor=mail.ingress_activation_step.administrator_anchor AND w.revoked_at IS NULL AND w.expires_at>clock_timestamp() AND p.directory_state='enabled')`, c.StepID, checked, c.Host.Lease, c.Host.LeaseUntil)
	if e != nil {
		return e
	}
	if n, e := r.RowsAffected(); e != nil || n != 1 {
		return ErrSetupVerificationConflict
	}
	return tx.Commit()
}
func activationResultRecorded(ctx context.Context, tx *sql.Tx, child inboundCanary, r IngressActivationExternalResult) error {
	switch r.Action {
	case "source-route", "close-source-route":
		var revision, sequence int64
		var fp string
		e := tx.QueryRowContext(ctx, `SELECT revision,sequence,fingerprint FROM mail.ingress_route_state WHERE source_id=$1 AND generation=$2`, child.source, child.generation).Scan(&revision, &sequence, &fp)
		if e != nil {
			return e
		}
		if revision != r.Source.Revision || sequence != r.Source.Sequence || fp != r.Source.Fingerprint {
			return ErrIngressChanged
		}
		var open bool
		e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_binding WHERE id=$1 AND closed_sequence IS NULL)`, child.binding).Scan(&open)
		if e != nil {
			return e
		}
		if r.Preserved && child.sourceIntroduced {
			return ErrIngressChanged
		}
		if open != (r.Action == "source-route" || r.Preserved) {
			return ErrIngressChanged
		}
	case "destination":
		var id string
		e := tx.QueryRowContext(ctx, `SELECT destination_id FROM mail.forward_destination WHERE binding_id=$1 AND state='created'`, child.binding).Scan(&id)
		if e != nil {
			return e
		}
		if id != r.DestinationID {
			return ErrIngressChanged
		}
	case "public-rule", "close-public-rule":
		if r.Preserved && child.publicIntroduced {
			return ErrIngressChanged
		}
		if r.NotApplicable {
			var providerOwned bool
			e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.cloudflare_rule WHERE source_id=$1) OR EXISTS(SELECT 1 FROM mail.forward_source WHERE source_id=$1)`, child.source).Scan(&providerOwned)
			if e != nil {
				return e
			}
			if providerOwned {
				return ErrIngressChanged
			}
			return nil
		}
		var cfID, cfFP, forwardID, forwardFP string
		e := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT rule_id FROM mail.cloudflare_rule WHERE source_id=$1 AND address=$2),''),COALESCE((SELECT fingerprint FROM mail.cloudflare_rule WHERE source_id=$1 AND address=$2),''),COALESCE((SELECT rule_id FROM mail.forward_rule WHERE binding_id=$3 AND state='created'),''),COALESCE((SELECT fingerprint FROM mail.forward_rule WHERE binding_id=$3 AND state='created'),'')`, child.source, child.address, child.binding).Scan(&cfID, &cfFP, &forwardID, &forwardFP)
		if e != nil {
			return e
		}
		if r.Removed {
			if cfID != "" || forwardID != "" {
				return ErrIngressChanged
			}
		} else if (CloudflareRuleFact{ID: cfID, Fingerprint: cfFP}) != *r.Rule && (CloudflareRuleFact{ID: forwardID, Fingerprint: forwardFP}) != *r.Rule {
			return ErrIngressChanged
		}
	}
	return nil
}
func (s Store) FinishIngressActivationStep(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim, r IngressActivationExternalResult, host application.MailVerificationBindingResult) (SetupVerificationInboundView, error) {
	var zero SetupVerificationInboundView
	if !activationResultValid(c, r, time.Now()) || !inboundHostValid(c, host, time.Now()) || host.CheckedAt.Before(r.CheckedAt) {
		return zero, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	v, g, e := inboundAuthority(ctx, tx, a, c.Host.OperationID, c.Host.Version)
	if e != nil {
		return zero, e
	}
	child, e := inboundClaimMatches(ctx, tx, &v, &g, c)
	if e != nil {
		return zero, e
	}
	if !inboundHostValid(c, host, v.now) {
		return zero, ErrSetupVerificationTerminal
	}
	if e = activationResultRecorded(ctx, tx, child, r); e != nil {
		return zero, e
	}
	raw, e := activationJSON(r)
	if e != nil {
		return zero, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET observed=$2 WHERE id=$1`, c.StepID, raw); e != nil {
		return zero, e
	}
	if e = finishInboundStep(ctx, tx, v, c, "observed", "selected-external-readback-observed"); e != nil {
		return zero, e
	}
	out, e := inboundView(ctx, tx, v.operation, a)
	if e != nil {
		return zero, e
	}
	if e = inboundCommitClock(ctx, tx, &v, &g, c, child, host.CheckedAt); e != nil {
		return zero, e
	}
	return out, tx.Commit()
}

// Read-only replay settles a previous exact issued operation, never calls a
// provider mutation and never revives the expired original canary authority.
func (s Store) IngressCanaryReconciliation(ctx context.Context, a SetupVerificationAuthority, operation, action string) (SetupVerificationInboundClaim, error) {
	var out SetupVerificationInboundClaim
	if !VerificationOperationValid(operation) {
		return out, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = verificationSession(ctx, tx, a, false); e != nil {
		return out, e
	}
	var childID, runID string
	e = tx.QueryRowContext(ctx, `SELECT c.id::text,c.run_id::text FROM mail.setup_verification_inbound c JOIN mail.setup_verification_run r ON r.id=c.run_id WHERE r.operation_id=$1`, operation).Scan(&childID, &runID)
	if e != nil {
		return out, e
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1`, childID))
	if e != nil {
		return out, e
	}
	e = tx.QueryRowContext(ctx, `SELECT s.id::text,s.lease_token::text,s.lease_until,s.gate_version,s.run_version,s.started_at FROM mail.ingress_activation_step s WHERE s.canary_id=$1 AND s.name=$2 AND s.state IN ('issued','unknown')`, childID, action).Scan(&out.StepID, &out.Host.Lease, &out.Host.LeaseUntil, &out.GateVersion, &out.Host.Version, &out.StartedAt)
	if e != nil {
		return out, e
	}
	out.Host.RunID, out.Host.OperationID, out.Host.Action = runID, operation, "reconcile-read-only"
	out.CanaryID, out.SourceID, out.Generation, out.Action, out.Mode, out.Target = child.id, child.source, child.generation, action, child.mode, child.target()
	out.Owner = child.owner
	out.SourceIntroduced, out.PublicIntroduced = child.sourceIntroduced, child.publicIntroduced
	return out, tx.Commit()
}
func (s Store) RecordIngressCanaryReconciliation(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim, r IngressActivationExternalResult) error {
	if c.Host.Action != "reconcile-read-only" || !activationResultValid(c, r, time.Now()) {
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
	if _, e = verificationSession(ctx, tx, a, true); e != nil {
		return e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return e
	}
	// Never acquire the old run after the source lock. It is intentionally not
	// changed; reconciliation records only historical external facts.
	g, e := lockIngressGate(ctx, tx, c.SourceID, c.Generation)
	if e != nil {
		return e
	}
	if e = lockIngressTargets(ctx, tx, []string{c.Target.MailboxID}); e != nil {
		return e
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, c.CanaryID))
	if e != nil {
		return e
	}
	if child.target() != c.Target || child.run != c.Host.RunID {
		return ErrIngressChanged
	}
	if e = activationResultRecorded(ctx, tx, child, r); e != nil {
		return e
	}
	raw, e := activationJSON(r)
	if e != nil {
		return e
	}
	result, e := tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET state='observed',observed=$3,finished_at=clock_timestamp(),reason='historical-external-readback-observed' WHERE id=$1 AND canary_id=$2 AND state IN ('issued','unknown') AND lease_token=$4`, c.StepID, c.CanaryID, raw, c.Host.Lease)
	if e != nil {
		return e
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return ErrIngressChanged
	}
	if g.step == c.StepID {
		_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET active_step_id=NULL,gate_version=gate_version+1 WHERE source_id=$1 AND active_step_id=$2`, c.SourceID, c.StepID)
		if e != nil {
			return e
		}
	}
	sourceRemaining, publicRemaining, e := ingressCanaryRemaining(ctx, tx, child)
	if e != nil {
		return e
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return e
	}
	if !sourceRemaining && !publicRemaining && (child.revoked != nil || !g.now.Before(child.expires)) {
		if _, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET state='closed',closed_at=COALESCE(closed_at,clock_timestamp()),reason='historical-owned-withdrawal-observed' WHERE id=$1`, child.id); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET canary_id=NULL,active_step_id=NULL WHERE source_id=$1 AND canary_id=$2 AND policy='staged'`, child.source, child.id); e != nil {
			return e
		}
	}
	return tx.Commit()
}

// Strict internal-only decoder used by component tests for evidence roundtrips.
func decodeActivationResult(raw []byte) (IngressActivationExternalResult, error) {
	var r IngressActivationExternalResult
	if len(raw) > 32768 || json.Unmarshal(raw, &r) != nil {
		return r, ErrIngressChanged
	}
	return r, nil
}
