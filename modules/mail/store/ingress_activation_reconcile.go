package store

import (
	"context"
	"encoding/json"
)

func (s Store) IngressActivationSourceOperation(ctx context.Context, c SetupVerificationInboundClaim) (IngressRouteOperation, error) {
	var out IngressRouteOperation
	if c.Host.Action != "reconcile-read-only" || c.Action != "source-route" && c.Action != "close-source-route" {
		return out, ErrIngressChanged
	}
	var id string
	e := s.DB.QueryRowContext(ctx, `SELECT operation_id::text FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 AND state IN ('issued','unknown') AND lease_token=$3`, c.StepID, c.CanaryID, c.Host.Lease).Scan(&id)
	if e != nil {
		return out, e
	}
	out, e = scanIngressOperation(s.DB.QueryRowContext(ctx, ingressOperationSelect+` WHERE id=$1 AND source_id=$2 AND generation=$3 AND activation_step_id=$4 AND state IN ('issued','superseded','confirmed')`, id, c.SourceID, c.Generation, c.StepID))
	return out, e
}
func (s Store) IngressActivationWorkerOperation(ctx context.Context, c SetupVerificationInboundClaim) (CloudflareRuleOperation, error) {
	var out CloudflareRuleOperation
	if c.Host.Action != "reconcile-read-only" || c.Action != "public-rule" && c.Action != "close-public-rule" {
		return out, ErrIngressChanged
	}
	var id string
	e := s.DB.QueryRowContext(ctx, `SELECT operation_id::text FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 AND state IN ('issued','unknown') AND lease_token=$3`, c.StepID, c.CanaryID, c.Host.Lease).Scan(&id)
	if e != nil {
		return out, e
	}
	out, e = scanCloudflareOperation(s.DB.QueryRowContext(ctx, cloudflareOperationSelect+` WHERE o.id=$1 AND o.source_id=$2 AND b.generation=$3 AND o.activation_step_id=$4 AND o.address=$5 AND o.state IN ('issued','superseded','confirmed')`, id, c.SourceID, c.Generation, c.StepID, c.Target.Address))
	return out, e
}

// This exact original-operation readback cannot mint a new provider permission.
// CREATE requires the actual previously persisted response ID; a matching name
// is insufficient. DELETE requires absence of the original expected ID.
func (s Store) RecordIngressActivationWorkerRead(ctx context.Context, c SetupVerificationInboundClaim, o CloudflareRuleOperation, queriedID string, fact CloudflareRuleFact) error {
	if c.Host.Action != "reconcile-read-only" || !fact.valid() || !providerRuleID.MatchString(queriedID) {
		return ErrIngressChanged
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = lockIngressGate(ctx, tx, c.SourceID, c.Generation); e != nil {
		return e
	}
	if e = lockIngressTargets(ctx, tx, []string{c.Target.MailboxID}); e != nil {
		return e
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR SHARE`, c.CanaryID))
	if e != nil {
		return e
	}
	if child.target() != c.Target || child.owner != c.Owner {
		return ErrIngressChanged
	}
	var id, state, token string
	var raw []byte
	e = tx.QueryRowContext(ctx, `SELECT operation_id::text,state,lease_token::text,scope FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 FOR UPDATE`, c.StepID, c.CanaryID).Scan(&id, &state, &token, &raw)
	if e != nil {
		return e
	}
	if id != o.ID || token != c.Host.Lease || state != "issued" && state != "unknown" {
		return ErrIngressChanged
	}
	actual, e := scanCloudflareOperation(tx.QueryRowContext(ctx, cloudflareOperationSelect+` WHERE o.id=$1 FOR UPDATE OF o`, o.ID))
	if e != nil {
		return e
	}
	if actual.SourceID != c.SourceID || actual.Generation != c.Generation || actual.Address != c.Target.Address || actual.ActivationStepID != c.StepID || actual.Action != o.Action || actual.Expected != o.Expected || actual.Worker != o.Worker || actual.State != "issued" && actual.State != "superseded" && actual.State != "confirmed" {
		return ErrIngressChanged
	}
	if o.Action == "create" {
		var saved struct {
			Rule *CloudflareRuleFact `json:"rule_response,omitempty"`
		}
		if json.Unmarshal(raw, &saved) != nil || saved.Rule == nil || *saved.Rule != fact || fact.ID != queriedID {
			return ErrIngressChanged
		}
	} else if o.Action != "delete" || queriedID != o.Expected.ID || fact.ID != "" {
		return ErrIngressChanged
	}
	binding, e := scanCloudflareBinding(tx.QueryRowContext(ctx, cloudflareBindingSelect+` WHERE source_id=$1 AND address=$2 FOR UPDATE`, c.SourceID, c.Target.Address))
	if e != nil {
		return e
	}
	if binding.Fact != o.Expected && binding.Fact != fact {
		return ErrIngressChanged
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.cloudflare_rule SET rule_id=NULLIF($3,''),fingerprint=NULLIF($4,''),observed_at=clock_timestamp() WHERE source_id=$1 AND address=$2`, c.SourceID, c.Target.Address, fact.ID, fact.Fingerprint); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.cloudflare_rule_operation SET state='confirmed',result_id=NULLIF($2,''),result_fingerprint=NULLIF($3,''),last_error='',confirmed_at=COALESCE(confirmed_at,clock_timestamp()),lease_token=NULL,lease_until=NULL WHERE id=$1`, o.ID, fact.ID, fact.Fingerprint); e != nil {
		return e
	}
	return tx.Commit()
}

// Read and prove that an unknown destination/forward rule is this original
// step. No new random destination or provider request can be issued here.
func (s Store) IngressActivationForwardStep(ctx context.Context, c SetupVerificationInboundClaim) error {
	var valid bool
	e := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_activation_step s WHERE s.id=$1 AND s.canary_id=$2 AND s.lease_token=$3 AND s.state IN ('issued','unknown') AND s.operation_id=s.id)`, c.StepID, c.CanaryID, c.Host.Lease).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid || c.Host.Action != "reconcile-read-only" {
		return ErrIngressChanged
	}
	return nil
}
