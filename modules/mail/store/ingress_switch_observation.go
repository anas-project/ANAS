package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// These are actual private adapter readbacks, not browser assertions. There is
// no overall ready/pass field. Public API views project only durable safe facts.
type IngressSwitchExternalResult struct {
	SourceID, Generation, Action, Address, OperationID string                         `json:"-"`
	StartedAt, CheckedAt                               time.Time                      `json:"-"`
	Source                                             *IngressRouteResult            `json:"-"`
	Rule                                               *CloudflareRuleFact            `json:"-"`
	DestinationID                                      string                         `json:"-"`
	DestinationVerified, NotApplicable, Removed        bool                           `json:"-"`
	Public                                             *sourceproof.PublicObservation `json:"-"`
}

func (IngressSwitchExternalResult) String() string {
	return "[private selected source switch readback]"
}
func (v IngressSwitchExternalResult) GoString() string { return v.String() }

func ingressSwitchResultValid(c IngressSwitchClaim, r IngressSwitchExternalResult, now time.Time) bool {
	if r.SourceID != c.SourceID || r.Generation != c.Generation || r.Action != c.Action || r.Address != c.Target.Address || !verificationUUID(r.OperationID) || r.StartedAt.Before(c.StartedAt) || r.CheckedAt.Before(r.StartedAt) || r.CheckedAt.After(now) || now.Sub(r.CheckedAt) > 90*time.Second {
		return false
	}
	switch c.Action {
	case "target-local", "close-old-local":
		return r.Source != nil && r.Source.SourceID == c.SourceID && r.Source.Generation == c.Generation && r.Source.OperationID == r.OperationID && r.Source.Revision >= 1 && r.Source.Sequence >= 0 && ingressDigest.MatchString(r.Source.Fingerprint) && r.Rule == nil && r.DestinationID == "" && !r.DestinationVerified && !r.NotApplicable && r.Public == nil && r.Removed == (c.Action == "close-old-local")
	case "destination":
		return r.Source == nil && r.Rule == nil && r.Public == nil && !r.Removed && (r.NotApplicable && r.DestinationID == "" && !r.DestinationVerified || !r.NotApplicable && providerRuleID.MatchString(r.DestinationID) && r.DestinationVerified)
	case "target-public":
		return r.Source == nil && r.DestinationID == "" && !r.DestinationVerified && !r.Removed && r.Public == nil && (r.NotApplicable && r.Rule == nil || !r.NotApplicable && r.Rule != nil && r.Rule.ID != "" && r.Rule.valid())
	case "close-old-public":
		return r.Source == nil && r.DestinationID == "" && !r.DestinationVerified && r.Removed && r.Public == nil && (r.NotApplicable && r.Rule == nil || !r.NotApplicable && r.Rule != nil && *r.Rule == (CloudflareRuleFact{}))
	case "verify-public":
		if r.Source != nil || r.Rule != nil || r.DestinationID != "" || r.DestinationVerified || r.NotApplicable || r.Removed || r.Public == nil || !r.CheckedAt.Equal(r.Public.CheckedAt) {
			return false
		}
		expected := r.Public.Scope
		if expected.SourceID != c.TargetSource || expected.Generation != c.TargetGeneration || expected.Address != c.Target.Address || expected.MailboxID != c.Target.MailboxID || expected.OwnerAnchor != c.Target.OwnerAnchor || expected.ClaimVersion != c.Target.ClaimVersion || expected.BindingID != forwardBinding(c.TargetSource, c.TargetGeneration, c.Target).Key() {
			return false
		}
		return ValidatePublicIngressObservation(expected, *r.Public, now)
	}
	return false
}

// The current provider identity comes from the original private runtime
// binding and real ledgers for this fixed child. It never reuses an E canary
// child or accepts a rule/path supplied by a public request.
func ingressSwitchPublicScope(ctx context.Context, tx *sql.Tx, r ingressSwitchRecord, c ingressSwitchChild, observation *sourceproof.PublicObservation) (sourceproof.Scope, error) {
	out := sourceproof.Scope{SourceID: r.target, Generation: r.targetGeneration, Address: c.address, MailboxID: c.mailbox, OwnerAnchor: c.owner, ClaimVersion: c.claim, BindingID: forwardBinding(r.target, r.targetGeneration, c.route()).Key()}
	found := 0
	for _, s := range r.binding.Sources {
		if s.ID == r.target && s.Generation == r.targetGeneration {
			out.Provider = s.Provider
			found++
		}
	}
	if found != 1 {
		return out, ErrIngressSwitchConflict
	}
	var open bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_binding WHERE id=$1 AND source_id=$2 AND generation=$3 AND closed_sequence IS NULL)`, out.BindingID, out.SourceID, out.Generation).Scan(&open); e != nil {
		return out, e
	}
	if !open {
		return out, ErrIngressSwitchConflict
	}
	switch out.Provider {
	case "worker-r2":
		out.Path = sourceproof.PathWorker
		var worker string
		e := tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),worker FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3`, out.SourceID, out.Generation, out.Address).Scan(&out.RuleID, &worker)
		if e != nil {
			return out, e
		}
		if out.RuleID == "" {
			return out, ErrIngressSwitchConflict
		}
		if observation != nil && (observation.Rule.Target != worker || observation.Artifact.WorkerName != worker) {
			return out, ErrIngressSwitchConflict
		}
	case "cloud-relay":
		var generation string
		e := tx.QueryRowContext(ctx, `SELECT generation::text FROM mail.forward_source WHERE source_id=$1`, out.SourceID).Scan(&generation)
		if errors.Is(e, sql.ErrNoRows) {
			out.Path = sourceproof.PathSelfManagedRelay
			break
		}
		if e != nil {
			return out, e
		}
		if generation != out.Generation {
			return out, ErrIngressSwitchConflict
		}
		out.Path = sourceproof.PathCloudflareForward
		var target string
		e = tx.QueryRowContext(ctx, `SELECT d.destination_id,d.target,r.rule_id FROM mail.forward_destination d JOIN mail.forward_rule r USING(binding_id,source_id) WHERE d.binding_id=$1 AND d.source_id=$2 AND d.state='created' AND r.state='created'`, out.BindingID, out.SourceID).Scan(&out.DestinationID, &target, &out.RuleID)
		if e != nil {
			return out, e
		}
		if observation != nil && (observation.Destination.Address != target || observation.Rule.Target != target) {
			return out, ErrIngressSwitchConflict
		}
	default:
		return out, ErrIngressSwitchConflict
	}
	if out.Validate() != nil {
		return out, ErrIngressSwitchConflict
	}
	return out, nil
}
