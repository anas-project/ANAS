package store

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

var ingressPublicationHandle = regexp.MustCompile(`^mpb-[a-f0-9]{64}$`)

// A machine observation identifies the exact already-activated runtime; it
// contains no expired human receipt and can never activate a source itself.
type IngressPublicationClaim struct {
	SourceID, Generation, OperationID, Handle string                                     `json:"-"`
	GateVersion, ProbeVersion                 int64                                      `json:"-"`
	Binding                                   *application.MailVerificationPublicBinding `json:"-"`
}

func (IngressPublicationClaim) String() string     { return "[private source publication runtime claim]" }
func (x IngressPublicationClaim) GoString() string { return x.String() }

func ValidateIngressPublicationResult(c IngressPublicationClaim, r application.MailPublicationBindingResult, now time.Time) bool {
	if r.Schema != "anas.mail-publication-binding/v1" || r.State != "complete" || r.Reason != "bound" || r.Verification != nil || r.Handle != c.Handle || !ingressPublicationHandle.MatchString(c.Handle) || !ValidateSetupVerificationBinding(r.Binding) || !verificationBindingEqual(r.Binding, c.Binding) || r.CheckedAt.IsZero() || r.CheckedAt.After(now) || now.Sub(r.CheckedAt) > 5*time.Second || r.ExpiresAt == nil || !r.ExpiresAt.Equal(r.CheckedAt.Add(time.Minute)) {
		return false
	}
	count := 0
	for _, source := range r.Binding.Sources {
		if source.ID == c.SourceID && source.Generation == c.Generation && source.Mode == "active" {
			count++
		}
	}
	return count == 1
}

// At most eight configured sources are returned; private handles are never a
// public API response. A terminal/old-PG gate has no automatic recapture path.
func (s Store) IngressPublicationClaims(ctx context.Context) ([]IngressPublicationClaim, error) {
	rows, e := s.DB.QueryContext(ctx, `SELECT source_id::text,generation::text,publication_operation,publication_handle,gate_version,publication_probe_version,activation_binding FROM mail.ingress_source_activation WHERE policy='activated' AND activated_postgres_at=pg_postmaster_start_time() AND publication_state<>'terminal' AND publication_handle IS NOT NULL ORDER BY source_id LIMIT 9`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []IngressPublicationClaim{}
	for rows.Next() {
		var c IngressPublicationClaim
		var raw []byte
		if e = rows.Scan(&c.SourceID, &c.Generation, &c.OperationID, &c.Handle, &c.GateVersion, &c.ProbeVersion, &raw); e != nil {
			return nil, e
		}
		if !VerificationOperationValid(c.OperationID) || !verificationUUID(c.SourceID) || !verificationUUID(c.Generation) || !ingressPublicationHandle.MatchString(c.Handle) || len(raw) > 32768 || json.Unmarshal(raw, &c.Binding) != nil || !ValidateSetupVerificationBinding(c.Binding) {
			return nil, ErrIngressChanged
		}
		out = append(out, c)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	if len(out) > 8 {
		return nil, ErrIngressChanged
	}
	return out, nil
}

func (s Store) RecordIngressPublicationObservation(ctx context.Context, c IngressPublicationClaim, r application.MailPublicationBindingResult) error {
	if !ValidateIngressPublicationResult(c, r, time.Now()) {
		return ErrIngressActivationRequired
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	g, e := lockIngressGate(ctx, tx, c.SourceID, c.Generation)
	if e != nil {
		return e
	}
	var current IngressPublicationClaim
	var raw []byte
	var state string
	e = tx.QueryRowContext(ctx, `SELECT publication_operation,publication_handle,publication_probe_version,activation_binding,publication_state FROM mail.ingress_source_activation WHERE source_id=$1`, c.SourceID).Scan(&current.OperationID, &current.Handle, &current.ProbeVersion, &raw, &state)
	if e != nil {
		return e
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return e
	}
	if json.Unmarshal(raw, &current.Binding) != nil || g.policy != "activated" || g.activatedPG == nil || !g.activatedPG.Equal(g.postgres) || g.version != c.GateVersion || current.OperationID != c.OperationID || current.Handle != c.Handle || current.ProbeVersion != c.ProbeVersion || state == "terminal" || !verificationBindingEqual(current.Binding, c.Binding) || !ValidateIngressPublicationResult(c, r, g.now) {
		return ErrIngressActivationRequired
	}
	result, e := tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET publication_probe_version=publication_probe_version+1,publication_state='observed',publication_checked_at=$2,publication_expires_at=$3,publication_reason='bound' WHERE source_id=$1 AND generation=$4 AND gate_version=$5 AND publication_probe_version=$6 AND activated_postgres_at=pg_postmaster_start_time() AND $2<=clock_timestamp() AND $2>=clock_timestamp()-interval '5 seconds' AND $3>clock_timestamp()`, c.SourceID, r.CheckedAt.Truncate(time.Microsecond), r.ExpiresAt.Truncate(time.Microsecond), c.Generation, c.GateVersion, c.ProbeVersion)
	if e != nil {
		return e
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return ErrIngressActivationRequired
	}
	return tx.Commit()
}

// transientPublicationReasons are Core answers (or a missing answer) that say
// nothing about the binding itself: Core is busy, mid-transaction, or the Mail
// runtime is restarting. They leave the last confirmation in place, so publish
// stays allowed only until its one-minute expiry, and the next observation may
// confirm the same handle again. Every other reason ends the handle.
var transientPublicationReasons = map[string]bool{
	"observation_unavailable": true, "workspace_unavailable": true, "workspace_busy": true,
	"configuration_transaction": true, "runtime_transition": true, "runtime_not_observed": true,
	"runtime_not_healthy": true, "managed_configuration_unavailable": true, "runtime_binding_unavailable": true,
}

// TransientPublicationReason reports whether a failed observation keeps the handle.
func TransientPublicationReason(reason string) bool { return transientPublicationReasons[reason] }

// A concurrent real failure wins against a later successful observation. No
// handle is renewed or re-captured when Core has restarted/lost its registry.
// A transient reason only records why the last observation failed.
func (s Store) FailIngressPublicationObservation(ctx context.Context, c IngressPublicationClaim, reason string) error {
	if !verificationUUID(c.SourceID) || !verificationUUID(c.Generation) || !ingressPublicationHandle.MatchString(c.Handle) {
		return ErrIngressChanged
	}
	if !application.MailPublicationBindingReason(reason) {
		reason = "publication_binding_unknown"
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = lockIngressGate(ctx, tx, c.SourceID, c.Generation); e != nil {
		return e
	}
	if TransientPublicationReason(reason) {
		if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET publication_reason=$5 WHERE source_id=$1 AND generation=$2 AND publication_operation=$3 AND publication_handle=$4 AND publication_state<>'terminal'`, c.SourceID, c.Generation, c.OperationID, c.Handle, reason); e != nil {
			return e
		}
		return tx.Commit()
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET publication_state='terminal',publication_probe_version=publication_probe_version+1,publication_checked_at=NULL,publication_expires_at=NULL,publication_reason=$5 WHERE source_id=$1 AND generation=$2 AND publication_operation=$3 AND publication_handle=$4`, c.SourceID, c.Generation, c.OperationID, c.Handle, reason)
	if e != nil {
		return e
	}
	return tx.Commit()
}

// Cache readers need the actual unexpired probe, not just a matching route
// fingerprint. Legacy sources return zero probe and retain existing behavior.
type IngressPublicationStamp struct {
	GateVersion, ProbeVersion int64
	ExpiresAt                 time.Time
}

func (s Store) IngressPublicationStamp(ctx context.Context, source, generation string) (IngressPublicationStamp, error) {
	var out IngressPublicationStamp
	var policy, state string
	var pg, expires *time.Time
	var live, now time.Time
	e := s.DB.QueryRowContext(ctx, `SELECT gate_version,publication_probe_version,policy,publication_state,activated_postgres_at,publication_expires_at,pg_postmaster_start_time(),clock_timestamp() FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`, source, generation).Scan(&out.GateVersion, &out.ProbeVersion, &policy, &state, &pg, &expires, &live, &now)
	if e != nil {
		return out, ingressError(e)
	}
	if policy == "legacy-unverified" {
		return out, nil
	}
	if policy != "activated" || state != "observed" || pg == nil || !pg.Equal(live) || expires == nil || !now.Before(*expires) {
		return out, ErrIngressActivationRequired
	}
	out.ExpiresAt = *expires
	return out, nil
}

// Policy is an observed DB fact, used only to distinguish a newly staged source
// from a runtime identity failure. Neither permits ordinary publication.
func (s Store) IngressPublicationPolicy(ctx context.Context, source, generation string) (string, error) {
	var policy string
	e := s.DB.QueryRowContext(ctx, `SELECT policy FROM mail.ingress_source_activation WHERE source_id=$1 AND generation=$2`, source, generation).Scan(&policy)
	return policy, ingressError(e)
}
