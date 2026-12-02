package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"sort"
)

// An already confirmed route/rule is not a newly issued provider mutation.
// This private receipt fixes the exact state that a fresh administrator asked
// to read again. It carries no replacement route set or reusable write permit.
type ingressSwitchExistingReadback struct {
	SourceID, Generation, Action, Address, OperationID string
	Source                                             *IngressRouteResult
	Rule                                               *CloudflareRuleFact
	DestinationID                                      string
	DestinationVerified, Removed                       bool
}

func ingressSwitchExistingPayload(r IngressSwitchExternalResult) ([]byte, error) {
	if r.NotApplicable || r.Public != nil || r.Action == "verify-public" {
		return nil, ErrIngressSwitchConflict
	}
	v := ingressSwitchExistingReadback{SourceID: r.SourceID, Generation: r.Generation, Action: r.Action, Address: r.Address, OperationID: r.OperationID, Source: r.Source, Rule: r.Rule, DestinationID: r.DestinationID, DestinationVerified: r.DestinationVerified, Removed: r.Removed}
	if r.Source != nil {
		copy := *r.Source
		copy.Bindings = append([]IngressRouteBinding{}, r.Source.Bindings...)
		sort.Slice(copy.Bindings, func(i, j int) bool { return copy.Bindings[i].Key() < copy.Bindings[j].Key() })
		v.Source = &copy
	}
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > 2*1024*1024 {
		return nil, ErrIngressSwitchConflict
	}
	return raw, nil
}

func ingressSwitchSameExistingReadback(raw []byte, r IngressSwitchExternalResult) bool {
	if len(raw) == 0 || len(raw) > 2*1024*1024 {
		return false
	}
	var before, after ingressSwitchExistingReadback
	if json.Unmarshal(raw, &before) != nil {
		return false
	}
	got, e := ingressSwitchExistingPayload(r)
	if e != nil || json.Unmarshal(got, &after) != nil {
		return false
	}
	// Mail arrival may advance the source sequence without another route CAS.
	// Every route identity, first/closed boundary and revision stays exact.
	if before.Source != nil && after.Source != nil {
		if after.Source.Sequence < before.Source.Sequence {
			return false
		}
		before.Source.Sequence = after.Source.Sequence
	}
	return reflect.DeepEqual(before, after)
}

func ingressSwitchExistingSourceRecorded(ctx context.Context, tx *sql.Tx, c IngressSwitchClaim, r IngressSwitchExternalResult) error {
	if r.Source == nil {
		return ErrIngressSwitchConflict
	}
	op, e := scanIngressOperation(tx.QueryRowContext(ctx, ingressOperationSelect+` WHERE id=$1 AND source_id=$2 AND generation=$3`, r.OperationID, c.SourceID, c.Generation))
	if e != nil {
		return e
	}
	if op.State != "confirmed" || op.ExpectedRevision+1 != r.Source.Revision || op.Fingerprint != r.Source.Fingerprint {
		return ErrIngressSwitchConflict
	}
	var revision, sequence int64
	var fp string
	e = tx.QueryRowContext(ctx, `SELECT revision,sequence,fingerprint FROM mail.ingress_route_state WHERE source_id=$1 AND generation=$2`, c.SourceID, c.Generation).Scan(&revision, &sequence, &fp)
	if e != nil {
		return e
	}
	if revision != r.Source.Revision || sequence != r.Source.Sequence || fp != r.Source.Fingerprint {
		return ErrIngressSwitchConflict
	}
	rows, e := tx.QueryContext(ctx, `SELECT id,first_sequence,closed_sequence FROM mail.ingress_binding WHERE source_id=$1 AND generation=$2 ORDER BY id`, c.SourceID, c.Generation)
	if e != nil {
		return e
	}
	type saved struct {
		first  int64
		closed sql.NullInt64
	}
	actual := map[string]saved{}
	for rows.Next() {
		var id string
		var v saved
		if e = rows.Scan(&id, &v.first, &v.closed); e != nil {
			rows.Close()
			return e
		}
		actual[id] = v
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if len(actual) != len(r.Source.Bindings) {
		return ErrIngressSwitchConflict
	}
	seen := map[string]bool{}
	for _, v := range r.Source.Bindings {
		a, ok := actual[v.Key()]
		if !ok || seen[v.Key()] || !v.IngressBinding.valid() || v.SourceID != c.SourceID || v.Generation != c.Generation || a.first != v.FirstSequence || a.closed.Valid != (v.ClosedSequence != nil) || a.closed.Valid && a.closed.Int64 != *v.ClosedSequence {
			return ErrIngressSwitchConflict
		}
		seen[v.Key()] = true
	}
	selected, ok := actual[forwardBinding(c.SourceID, c.Generation, c.Target).Key()]
	if !ok || selected.closed.Valid != (c.Action == "close-old-local") {
		return ErrIngressSwitchConflict
	}
	return nil
}

func ingressSwitchExistingRecorded(ctx context.Context, tx *sql.Tx, c IngressSwitchClaim, request ingressSwitchRecord, r IngressSwitchExternalResult) error {
	if r.NotApplicable || r.Public != nil {
		return ErrIngressSwitchConflict
	}
	if c.Action == "target-local" || c.Action == "close-old-local" {
		return ingressSwitchExistingSourceRecorded(ctx, tx, c, r)
	}
	// For providers without an original external operation ID in their read
	// response, this is explicitly a read-only receipt ID, never a create ID.
	if r.OperationID != c.StepID {
		return ErrIngressSwitchConflict
	}
	provider, forward, e := ingressSwitchProvider(ctx, tx, request, c.SourceID, c.Generation)
	if e != nil {
		return e
	}
	binding := forwardBinding(c.SourceID, c.Generation, c.Target).Key()
	switch c.Action {
	case "destination":
		if !forward || !r.DestinationVerified || r.DestinationID == "" {
			return ErrIngressSwitchConflict
		}
		var id, state string
		e = tx.QueryRowContext(ctx, `SELECT COALESCE(destination_id,''),state FROM mail.forward_destination WHERE binding_id=$1 AND source_id=$2`, binding, c.SourceID).Scan(&id, &state)
		if e != nil {
			return e
		}
		if state != "created" || id != r.DestinationID {
			return ErrIngressSwitchConflict
		}
	case "target-public", "close-old-public":
		if r.Rule == nil {
			return ErrIngressSwitchConflict
		}
		var id, fp string
		if provider == "worker-r2" {
			e = tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),COALESCE(fingerprint,'') FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3`, c.SourceID, c.Generation, c.Target.Address).Scan(&id, &fp)
			if e != nil {
				return e
			}
			if (CloudflareRuleFact{ID: id, Fingerprint: fp}) != *r.Rule {
				return ErrIngressSwitchConflict
			}
		} else if provider == "cloud-relay" && forward {
			var state string
			e = tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),COALESCE(fingerprint,''),state FROM mail.forward_rule WHERE binding_id=$1 AND source_id=$2`, binding, c.SourceID).Scan(&id, &fp, &state)
			if e != nil {
				return e
			}
			if c.Action == "target-public" {
				if state != "created" || (CloudflareRuleFact{ID: id, Fingerprint: fp}) != *r.Rule {
					return ErrIngressSwitchConflict
				}
			} else if state != "removed" || *r.Rule != (CloudflareRuleFact{}) {
				return ErrIngressSwitchConflict
			}
		} else {
			return ErrIngressSwitchConflict
		}
	default:
		return ErrIngressSwitchConflict
	}
	return nil
}

// This issues only one readback of a precise, already confirmed state. The
// distinct ledger kind prevents treating an old operation as this step's write.
// The adapter must obtain fresh authorization before calling it, then perform
// a second actual GET; no source/provider mutation is authorized here.
func (s Store) IssueIngressSwitchExistingObservation(ctx context.Context, c IngressSwitchClaim, result IngressSwitchExternalResult) error {
	if !ingressSwitchClaimValid(c) {
		return ErrSetupVerificationInvalid
	}
	raw, e := ingressSwitchExistingPayload(result)
	if e != nil {
		return e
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
	if e = ingressSwitchStepCurrent(ctx, tx, c, child, step, true); e != nil {
		return e
	}
	gates, e := readLockedIngressSwitchGates(ctx, tx, c)
	if e != nil {
		return e
	}
	if !ingressSwitchResultValid(c, result, gates[c.TargetSource].now) {
		return ErrIngressSwitchConflict
	}
	request, e := scanIngressSwitch(tx.QueryRowContext(ctx, ingressSwitchSelect+` WHERE id=$1`, c.RequestID))
	if e != nil {
		return e
	}
	if e = ingressSwitchExistingRecorded(ctx, tx, c, request, result); e != nil {
		return e
	}
	// An already removed forward rule still needs its original exact ID for
	// a later explicit GET. Preserve it now; never discover it from a list.
	issued := ingressSwitchIssuedReadback{}
	if c.Action == "close-old-public" {
		var fact CloudflareRuleFact
		e = tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),COALESCE(fingerprint,'') FROM mail.forward_rule WHERE binding_id=$1 AND source_id=$2 AND state='removed'`, forwardBinding(c.SourceID, c.Generation, c.Target).Key(), c.SourceID).Scan(&fact.ID, &fact.Fingerprint)
		if e != nil {
			return e
		}
		if !fact.valid() || fact.ID == "" {
			return ErrIngressSwitchConflict
		}
		issued.Rule = &fact
	}
	issuedRaw, e := json.Marshal(issued)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET issued_readback=$2::jsonb WHERE id=$1 AND state='prepared' AND issued_at IS NULL`, c.StepID, issuedRaw); e != nil {
		return e
	}
	permission := IngressRoutePermission{CutoverStepID: c.StepID, LeaseToken: c.LeaseToken, ExpiresAt: c.LeaseUntil}
	if e = issueIngressSwitchPermission(ctxWithSwitch(ctx, c), tx, permission, result.OperationID); e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_switch_step SET readback_kind='existing-state',expected_readback=$2,reason='existing-state-readback-pending' WHERE id=$1 AND state='issued'`, c.StepID, raw)
	if e != nil {
		return e
	}
	return tx.Commit()
}
