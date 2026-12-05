package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"time"
)

// Core binds after its own fresh verification read, so the binding observation
// may be later than, but never earlier than, the verification it carries.
func validInboundPublicationBinding(c SetupVerificationInboundClaim, r application.MailPublicationBindingResult, now time.Time) bool {
	if r.Verification == nil || !inboundHostValid(c, *r.Verification, now) || r.CheckedAt.Before(r.Verification.CheckedAt) || r.ExpiresAt == nil || !r.ExpiresAt.Equal(r.CheckedAt.Add(time.Minute)) || !ingressPublicationHandle.MatchString(r.Handle) {
		return false
	}
	copy := r
	copy.Verification = nil
	return ValidateIngressPublicationResult(IngressPublicationClaim{SourceID: c.SourceID, Generation: c.Generation, OperationID: c.Host.OperationID, Handle: r.Handle, Binding: c.Host.Binding}, copy, now)
}

// Public activation requires both separate chains: an actual one-call public
// MX acceptance with public observations, and this source's authenticated raw
// challenge plus the original leased native stored receipt. Neither DATA250 nor
// the metadata origin alone can satisfy the other chain.
func validateInboundPublicChain(ctx context.Context, tx *sql.Tx, c SetupVerificationInboundClaim, child inboundCanary, now time.Time) error {
	if child.mode != InboundAutomaticPublic || child.sourceProof == nil || child.chosen == "" || child.nativeStarted == nil {
		return ErrIngressActivationRequired
	}
	var state, task, rawHash, nativeID, nativeMailbox, nativeState, lease string
	var raw, preRaw, postRaw, smtpRaw []byte
	var nativeAt, receivedAt time.Time
	var started time.Time
	var finished *time.Time
	e := tx.QueryRowContext(ctx, `SELECT p.task_id,p.observation,p.raw_sha256,p.original_lease::text,p.native_receipt_id,p.native_mailbox_id::text,p.native_state,p.native_recorded_at,p.observed_at,s.state,s.started_at,s.finished_at,s.before_observation,s.after_observation,s.smtp_result FROM mail.setup_verification_inbound_proof p JOIN mail.setup_verification_public_ingress s USING(canary_id) WHERE p.canary_id=$1`, child.id).Scan(&task, &raw, &rawHash, &lease, &nativeID, &nativeMailbox, &nativeState, &nativeAt, &receivedAt, &state, &started, &finished, &preRaw, &postRaw, &smtpRaw)
	if e != nil {
		return e
	}
	var o IngressObservation
	var smtp SetupVerificationPublicSMTPResult
	if task != child.chosen || nativeID != task || nativeMailbox != child.mailbox || nativeState != "stored" || !verificationUUID(lease) || !ingressDigest.MatchString(rawHash) || json.Unmarshal(raw, &o) != nil || !o.valid() || o.Key() != task || o.binding().Key() != child.binding || o.SourceID != child.source || o.Generation != child.generation || o.OwnerAnchor != child.owner || o.MailboxID != child.mailbox || o.ExpectedSHA256 != "" && o.ExpectedSHA256 != rawHash || o.Origin == nil {
		return ErrIngressActivationRequired
	}
	if state != "accepted" || finished == nil || finished.Before(started) || json.Unmarshal(smtpRaw, &smtp) != nil || smtp.State != "accepted" || smtp.Reason != "public-mx-accepted" || smtp.Stage != "ack" || smtp.SMTPCode != 250 || smtp.Bytes != int64(len(child.raw)) || !smtp.FinishedAt.Equal(*finished) || smtp.StartedAt.Before(started) || smtp.FinishedAt.Sub(smtp.StartedAt) > InboundPublicRecipientWait+InboundPublicSMTPTimeout+time.Second {
		return ErrIngressActivationRequired
	}
	before, e := decodePublicObservation(preRaw)
	if e != nil {
		return e
	}
	after, e := decodePublicObservation(postRaw)
	if e != nil {
		return e
	}
	// Historical TTL validity is checked at the actual observation, not renewed
	// now. A separate new public observation is mandatory at final activation.
	if before.Scope != after.Scope || before.Peer != after.Peer || before.Scope.BindingID != child.binding || before.Scope.SourceID != child.source || before.Scope.Generation != child.generation || before.CheckedAt.After(started) || after.StartedAt.Before(*finished) || !ValidatePublicIngressObservation(before.Scope, before, before.CheckedAt) || !ValidatePublicIngressObservation(after.Scope, after, after.CheckedAt) {
		return ErrIngressActivationRequired
	}
	origin := o.Origin
	if origin.ValidateBinding(child.binding, o.ReceivedAt) != nil || origin.ObservedAt.Before(started) || origin.ObservedAt.After(o.ReceivedAt) || o.ReceivedAt.Before(started) || o.ReceivedAt.After(child.expires) || nativeAt.Before(o.ReceivedAt) || receivedAt.Before(nativeAt) || receivedAt.After(now) {
		return ErrIngressActivationRequired
	}
	switch before.Scope.Provider {
	case "worker-r2":
		if origin.Kind != "cloudflare-email-event" || origin.EntryVersion != "worker-email/v1" {
			return ErrIngressActivationRequired
		}
	case "cloud-relay":
		if origin.Kind != "cloud-relay-smtp" || origin.EntryVersion != "relay-smtp/v1" {
			return ErrIngressActivationRequired
		}
	default:
		return ErrIngressActivationRequired
	}
	// EventID is deliberately NOT compared with MessageID. The actual relay
	// reservation UUID and its per-recipient message IDs have distinct formats.
	route := IngressRoute{Address: child.address, MailboxID: child.mailbox, OwnerAnchor: child.owner, ClaimVersion: child.claim}
	selected, e := json.Marshal([]IngressRoute{route})
	if e != nil {
		return e
	}
	var known bool
	e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_route_state s JOIN mail.ingress_binding b ON b.source_id=s.source_id AND b.generation=s.generation WHERE s.source_id=$1 AND s.generation=$2 AND s.revision=$3 AND s.fingerprint=$4 AND b.id=$5 AND b.first_sequence<=$6 AND (b.closed_sequence IS NULL OR b.closed_sequence>=$6)) OR EXISTS(SELECT 1 FROM mail.ingress_route_operation WHERE source_id=$1 AND generation=$2 AND expected_revision+1=$3 AND fingerprint=$4 AND state='confirmed' AND routes @> $7::jsonb)`, child.source, child.generation, origin.RouteRevision, origin.RouteFingerprint, child.binding, o.Sequence, selected).Scan(&known)
	if e != nil {
		return e
	}
	if !known {
		return ErrIngressActivationRequired
	}
	return nil
}

func (s Store) ActivateSetupVerificationInbound(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim, reads IngressActivationRead, public sourceproof.PublicObservation, binding application.MailPublicationBindingResult) (SetupVerificationInboundView, error) {
	var zero SetupVerificationInboundView
	if c.Action != "activate" || c.Mode != InboundAutomaticPublic || !validInboundPublicationBinding(c, binding, time.Now().UTC()) {
		return zero, ErrIngressActivationRequired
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
	if !validInboundPublicationBinding(c, binding, v.now) || !binding.CheckedAt.After(public.CheckedAt) || public.StartedAt.Before(c.StartedAt) {
		return zero, ErrIngressActivationRequired
	}
	if e = validateIngressActivationRead(ctx, tx, c, reads, v.now); e != nil {
		return zero, e
	}
	scope, e := inboundPublicScope(ctx, tx, v, child, &public)
	if e != nil {
		return zero, e
	}
	if !ValidatePublicIngressObservation(scope, public, v.now) {
		return zero, ErrIngressActivationRequired
	}
	if e = validateInboundPublicChain(ctx, tx, c, child, v.now); e != nil {
		return zero, e
	}
	raw, e := activationJSON(binding.Binding)
	if e != nil {
		return zero, e
	}
	publicRaw, e := encodePublicObservation(public)
	if e != nil {
		return zero, e
	}
	private, e := activationJSON(struct {
		Reads  IngressActivationRead
		Public json.RawMessage
	}{reads, publicRaw})
	if e != nil {
		return zero, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET observed=$2 WHERE id=$1`, c.StepID, private); e != nil {
		return zero, e
	}
	if e = finishInboundStep(ctx, tx, v, c, "observed", "source-public-path-activated"); e != nil {
		return zero, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET public_proof_at=clock_timestamp(),state='activated',reason='source-public-path-activated',closed_at=clock_timestamp() WHERE id=$1`, child.id); e != nil {
		return zero, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET policy='activated',gate_version=gate_version+1,canary_id=NULL,active_step_id=NULL,activated_run_id=$2,activated_at=clock_timestamp(),activated_postgres_at=pg_postmaster_start_time(),activation_binding=$3,publication_handle=$4,publication_operation=$5,publication_probe_version=publication_probe_version+1,publication_state='observed',publication_checked_at=$6,publication_expires_at=$7,publication_reason='bound',reason='source-public-path-activated',updated_at=clock_timestamp() WHERE source_id=$1`, c.SourceID, v.id, raw, binding.Handle, v.operation, binding.CheckedAt, *binding.ExpiresAt); e != nil {
		return zero, e
	}
	out, e := inboundView(ctx, tx, v.operation, a)
	if e != nil {
		return zero, e
	}
	if e = inboundCommitClock(ctx, tx, &v, &g, c, child, binding.CheckedAt); e != nil {
		return zero, e
	}
	if !ValidatePublicIngressObservation(scope, public, v.now) {
		return zero, ErrIngressActivationRequired
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}
