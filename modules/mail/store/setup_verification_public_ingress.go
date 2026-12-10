package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"time"
)

const InboundPublicSMTPTimeout = 30 * time.Second

// InboundPublicRecipientWait bounds how long public-send keeps retrying a
// recipient refusal while a new provider rule propagates to the MX.
const InboundPublicRecipientWait = 120 * time.Second

type SetupVerificationPublicDispatch struct {
	Claim             SetupVerificationInboundClaim `json:"-"`
	Scope             sourceproof.Scope             `json:"-"`
	Peer              sourceproof.PublicPeer        `json:"-"`
	StartedAt         time.Time                     `json:"-"`
	Sender, Recipient string                        `json:"-"`
	Raw               []byte                        `json:"-"`
}

func (SetupVerificationPublicDispatch) String() string     { return "[private single public MX dispatch]" }
func (d SetupVerificationPublicDispatch) GoString() string { return d.String() }

type SetupVerificationPublicSMTPResult struct {
	State, Reason, Stage  string
	SMTPCode              int
	Bytes                 int64
	StartedAt, FinishedAt time.Time
}

func (SetupVerificationPublicSMTPResult) String() string     { return "[private public MX result]" }
func (r SetupVerificationPublicSMTPResult) GoString() string { return r.String() }
func ValidSetupVerificationPublicDispatch(d SetupVerificationPublicDispatch, now time.Time) bool {
	return d.Claim.Action == "public-send" && d.Claim.Mode == InboundAutomaticPublic && d.Scope.Validate() == nil && d.Peer.Validate() == nil && d.Scope.SourceID == d.Claim.SourceID && d.Scope.Generation == d.Claim.Generation && d.Scope.Address == d.Claim.Target.Address && d.Sender == d.Recipient && d.Recipient == d.Scope.Address && verificationAddress(d.Sender) && len(d.Raw) > 0 && len(d.Raw) <= 4096 && !d.StartedAt.IsZero() && !d.StartedAt.After(now) && now.Sub(d.StartedAt) <= 5*time.Second && now.Before(d.Claim.Host.LeaseUntil)
}
func validPublicSMTP(d SetupVerificationPublicDispatch, r SetupVerificationPublicSMTPResult) bool {
	if r.StartedAt.Before(d.StartedAt) || r.FinishedAt.Before(r.StartedAt) || r.FinishedAt.After(time.Now().UTC().Add(time.Second)) || r.StartedAt.After(d.Claim.Host.LeaseUntil) || r.FinishedAt.Sub(r.StartedAt) > InboundPublicRecipientWait+InboundPublicSMTPTimeout+time.Second || r.Bytes < 0 || r.Bytes > int64(len(d.Raw)) {
		return false
	}
	switch r.Stage {
	case "validation", "connect", "greeting", "hello", "starttls", "sender", "recipient", "data", "body", "ack":
	default:
		return false
	}
	switch r.State {
	case "accepted":
		return r.Stage == "ack" && r.SMTPCode == 250 && r.Bytes == int64(len(d.Raw)) && r.Reason == "public-mx-accepted"
	case "rejected":
		return r.SMTPCode >= 400 && r.SMTPCode <= 599 && r.Reason == "public-smtp-rejected"
	case "not-submitted":
		return r.Stage != "body" && r.Stage != "ack" && r.Bytes == 0 && r.SMTPCode == 0 && (r.Reason == "public-smtp-unavailable" || r.Reason == "public-tls-unverified" || r.Reason == "public-peer-changed" || r.Reason == "canary-input-invalid" || r.Reason == "canary-dispatch-consumed")
	case "unknown":
		return (r.Stage == "body" || r.Stage == "ack") && r.Reason == "public-smtp-outcome-unknown" && r.SMTPCode == 0
	}
	return false
}

// The scope is derived from the same immutable child and locally owned actual
// source/provider operation. A browser cannot supply a provider ID or address.
func inboundPublicScope(ctx context.Context, tx *sql.Tx, v verificationRun, child inboundCanary, observation *sourceproof.PublicObservation) (sourceproof.Scope, error) {
	out := sourceproof.Scope{SourceID: child.source, Generation: child.generation, Address: child.address, MailboxID: child.mailbox, OwnerAnchor: child.owner, ClaimVersion: child.claim, BindingID: child.binding}
	for _, source := range v.binding.Sources {
		if source.ID == child.source && source.Generation == child.generation {
			out.Provider = source.Provider
		}
	}
	var sourceOpen bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_binding WHERE id=$1 AND source_id=$2 AND generation=$3 AND closed_sequence IS NULL)`, child.binding, child.source, child.generation).Scan(&sourceOpen); e != nil {
		return out, e
	}
	if !sourceOpen {
		return out, ErrIngressActivationRequired
	}
	switch out.Provider {
	case "worker-r2":
		out.Path = sourceproof.PathWorker
		var worker string
		e := tx.QueryRowContext(ctx, `SELECT COALESCE(rule_id,''),worker FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3`, child.source, child.generation, child.address).Scan(&out.RuleID, &worker)
		if e != nil || out.RuleID == "" {
			return out, ErrIngressActivationRequired
		}
		if observation != nil && (observation.Rule.Target != worker || observation.Artifact.WorkerName != worker) {
			return out, ErrIngressChanged
		}
	case "cloud-relay":
		var generation string
		e := tx.QueryRowContext(ctx, `SELECT generation::text FROM mail.forward_source WHERE source_id=$1`, child.source).Scan(&generation)
		if errors.Is(e, sql.ErrNoRows) {
			out.Path = sourceproof.PathSelfManagedRelay
			break
		}
		if e != nil {
			return out, e
		}
		if generation != child.generation {
			return out, ErrIngressChanged
		}
		out.Path = sourceproof.PathCloudflareForward
		var target string
		e = tx.QueryRowContext(ctx, `SELECT d.destination_id,d.target,r.rule_id FROM mail.forward_destination d JOIN mail.forward_rule r USING(binding_id,source_id) WHERE d.binding_id=$1 AND d.source_id=$2 AND d.state='created' AND r.state='created'`, child.binding, child.source).Scan(&out.DestinationID, &target, &out.RuleID)
		if e != nil {
			return out, ErrIngressActivationRequired
		}
		if observation != nil && (observation.Destination.Address != target || observation.Rule.Target != target) {
			return out, ErrIngressChanged
		}
	default:
		return out, ErrIngressActivationRequired
	}
	if out.Validate() != nil {
		return out, ErrIngressActivationRequired
	}
	return out, nil
}
func (s Store) SetupVerificationInboundPublicScope(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim) (sourceproof.Scope, error) {
	var zero sourceproof.Scope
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
	out, e := inboundPublicScope(ctx, tx, v, child, nil)
	if e != nil {
		return zero, e
	}
	return out, tx.Commit()
}

func (s Store) BeginSetupVerificationPublicSend(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim, before sourceproof.PublicObservation, host application.MailVerificationBindingResult) (SetupVerificationPublicDispatch, error) {
	var zero SetupVerificationPublicDispatch
	if c.Action != "public-send" || c.Mode != InboundAutomaticPublic || !inboundHostValid(c, host, time.Now().UTC()) {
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
	scope, e := inboundPublicScope(ctx, tx, v, child, &before)
	if e != nil {
		return zero, e
	}
	if e = inboundCommitClock(ctx, tx, &v, &g, c, child, host.CheckedAt); e != nil {
		return zero, e
	}
	if !inboundHostValid(c, host, v.now) {
		return zero, fmt.Errorf("%w: public-send host binding invalid", ErrIngressActivationRequired)
	}
	if before.StartedAt.Before(c.StartedAt) {
		return zero, fmt.Errorf("%w: public-send observation started before claim", ErrIngressActivationRequired)
	}
	if e = publicObservationRejected("public-send before", scope, before, v.now); e != nil {
		return zero, e
	}
	raw, e := encodePublicObservation(before)
	if e != nil {
		return zero, e
	}
	r, e := tx.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET state='started',reason='effect-started',started_at=$3,lease_token=$4,lease_until=$5 WHERE run_id=$1 AND id=$2 AND state='planned' AND started_at IS NULL`, v.id, child.id, v.now, c.Host.Lease, c.Host.LeaseUntil)
	if e != nil {
		return zero, e
	}
	if n, e := r.RowsAffected(); e != nil || n != 1 {
		return zero, ErrSetupVerificationConflict
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_public_ingress(canary_id,step_id,state,started_at,before_observation,reason) VALUES($1,$2,'started',$3,$4,'public-smtp-outcome-pending')`, child.id, c.StepID, v.now, raw)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET state='issued',issued_at=$2,authorized_at=$3,operation_id=id,reason='public-smtp-outcome-pending' WHERE id=$1 AND state='prepared'`, c.StepID, v.now, host.CheckedAt)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET state='waiting',reason='awaiting-source-copy' WHERE id=$1`, child.id)
	if e != nil {
		return zero, e
	}
	out := SetupVerificationPublicDispatch{Claim: c, Scope: scope, Peer: before.Peer, StartedAt: v.now, Sender: child.sender, Recipient: child.address, Raw: append([]byte{}, child.raw...)}
	if e = inboundCommitClock(ctx, tx, &v, &g, c, child, host.CheckedAt); e != nil {
		return zero, e
	}
	if e = publicObservationRejected("public-send before (commit)", scope, before, v.now); e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}

// Preserve the actual one-call SMTP result before another network observation.
// This path does not reactivate a run or grant permission; even a late result
// remains history. A failed/unknown COMMIT never permits a second submission.
func (s Store) RecordSetupVerificationPublicSMTP(ctx context.Context, d SetupVerificationPublicDispatch, result SetupVerificationPublicSMTPResult) error {
	// PostgreSQL keeps microseconds. The JSON copy must hold the same instants
	// as finished_at, or activation can never match the two.
	result.StartedAt, result.FinishedAt = result.StartedAt.Truncate(time.Microsecond), result.FinishedAt.Truncate(time.Microsecond)
	if !validPublicSMTP(d, result) {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1 FOR UPDATE`, d.Claim.Host.RunID))
	if e != nil {
		return e
	}
	g, e := lockIngressGate(ctx, tx, d.Claim.SourceID, d.Claim.Generation)
	if e != nil {
		return e
	}
	if e = lockIngressTargets(ctx, tx, []string{d.Claim.Target.MailboxID}); e != nil {
		return e
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, d.Claim.CanaryID))
	if e != nil {
		return e
	}
	if v.operation != d.Claim.Host.OperationID || child.run != v.id || child.target() != d.Claim.Target || !bytesEqual(child.raw, d.Raw) || child.sender != d.Sender || child.address != d.Recipient {
		return ErrIngressChanged
	}
	var state, step string
	var started time.Time
	var old []byte
	e = tx.QueryRowContext(ctx, `SELECT state,step_id::text,started_at,smtp_result FROM mail.setup_verification_public_ingress WHERE canary_id=$1 FOR UPDATE`, child.id).Scan(&state, &step, &started, &old)
	if e != nil {
		return e
	}
	raw, e := activationJSON(result)
	if e != nil {
		return e
	}
	if step != d.Claim.StepID || !started.Equal(d.StartedAt) {
		return ErrIngressChanged
	}
	if state != "started" {
		var prior SetupVerificationPublicSMTPResult
		if json.Unmarshal(old, &prior) != nil || prior != result {
			return ErrIngressChanged
		}
		return tx.Commit()
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_public_ingress SET state=$2,finished_at=$3,smtp_result=$4,reason=$5 WHERE canary_id=$1`, child.id, result.State, result.FinishedAt, raw, result.Reason)
	if e != nil {
		return e
	}
	// An old terminal/PG-restored run cannot be made positive by a late response.
	effectState, reason := "unknown", "effect-outcome-unknown"
	if !verificationTerminal(v.state) && v.postgresStarted.Equal(g.postgres) {
		switch result.State {
		case "accepted":
			effectState, reason = "observed", "public-mx-accepted"
		case "rejected", "not-submitted":
			effectState, reason = "rejected", "effect-rejected"
		}
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET state=$3,reason=$4,finished_at=$5,lease_token=NULL,lease_until=NULL WHERE run_id=$1 AND id=$2 AND state='started' AND lease_token=$6`, v.id, child.id, effectState, reason, result.FinishedAt, d.Claim.Host.Lease)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (s Store) CompleteSetupVerificationPublicSend(ctx context.Context, a SetupVerificationAuthority, d SetupVerificationPublicDispatch, after sourceproof.PublicObservation, host application.MailVerificationBindingResult) (SetupVerificationInboundView, error) {
	var zero SetupVerificationInboundView
	c := d.Claim
	if !inboundHostValid(c, host, time.Now().UTC()) {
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
	scope, e := inboundPublicScope(ctx, tx, v, child, &after)
	if e != nil {
		return zero, e
	}
	var state string
	var finished *time.Time
	var pre, rawResult []byte
	e = tx.QueryRowContext(ctx, `SELECT state,finished_at,before_observation,smtp_result FROM mail.setup_verification_public_ingress WHERE canary_id=$1 AND step_id=$2 FOR UPDATE`, child.id, c.StepID).Scan(&state, &finished, &pre, &rawResult)
	if e != nil {
		return zero, e
	}
	if e = inboundCommitClock(ctx, tx, &v, &g, c, child, host.CheckedAt); e != nil {
		return zero, e
	}
	before, e := decodePublicObservation(pre)
	if e != nil {
		return zero, e
	}
	var result SetupVerificationPublicSMTPResult
	switch {
	case state != "accepted" || finished == nil || json.Unmarshal(rawResult, &result) != nil || !validPublicSMTP(d, result):
		return zero, fmt.Errorf("%w: public-send SMTP result not accepted (%s)", ErrIngressActivationRequired, state)
	case !inboundHostValid(c, host, v.now):
		return zero, fmt.Errorf("%w: public-send host binding invalid", ErrIngressActivationRequired)
	case after.Peer != before.Peer || after.Scope != before.Scope:
		return zero, fmt.Errorf("%w: public-send peer or scope changed", ErrIngressActivationRequired)
	case after.StartedAt.Before(*finished):
		return zero, fmt.Errorf("%w: public-send after-observation started before SMTP finished", ErrIngressActivationRequired)
	}
	if e = publicObservationRejected("public-send after", scope, after, v.now); e != nil {
		return zero, e
	}
	raw, e := encodePublicObservation(after)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_public_ingress SET after_observation=$2 WHERE canary_id=$1`, child.id, raw)
	if e != nil {
		return zero, e
	}
	if e = finishInboundStep(ctx, tx, v, c, "observed", "public-mx-accepted-awaiting-source"); e != nil {
		return zero, e
	}
	out, e := inboundView(ctx, tx, v.operation, a)
	if e != nil {
		return zero, e
	}
	if e = inboundCommitClock(ctx, tx, &v, &g, c, child, host.CheckedAt); e != nil {
		return zero, e
	}
	if e = publicObservationRejected("public-send after (commit)", scope, after, v.now); e != nil {
		return zero, e
	}
	return out, tx.Commit()
}
