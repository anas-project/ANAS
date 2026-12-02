package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Effect claims are bookkeeping for an already authorized producer, not SMTP,
// source or DNS capabilities. No handler exposes them. A future canary producer
// must use the original fresh mailbox grant and normal source/native paths.
// There is deliberately no generic success/complete/activate method: only that
// producer's exact persisted receipt can later supply a positive stage writer.
type SetupVerificationEffectClaim struct {
	RunID       string    `json:"-"`
	EffectID    string    `json:"-"`
	OperationID string    `json:"-"`
	Kind        string    `json:"-"`
	Version     int64     `json:"-"`
	Lease       string    `json:"-"`
	LeaseUntil  time.Time `json:"-"`
}

func (SetupVerificationEffectClaim) String() string     { return "[private verification effect claim]" }
func (c SetupVerificationEffectClaim) GoString() string { return c.String() }

func verificationEffectTransaction(ctx context.Context, tx *sql.Tx, a SetupVerificationAuthority, operation string, version int64) (verificationRun, error) {
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return verificationRun{}, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return verificationRun{}, e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1 FOR UPDATE`, operation))
	if e != nil {
		return v, e
	}
	if v.owner != a.Owner {
		return v, ErrSetupVerificationNotFound
	}
	if v.version != version {
		return v, ErrSetupVerificationConflict
	}
	if verificationTerminal(v.state) {
		return v, ErrSetupVerificationTerminal
	}
	draft, e := readSetup(ctx, tx)
	if e != nil {
		return v, e
	}
	target, e := verificationTarget(ctx, tx, a, v.request, true)
	if e != nil && !errors.Is(e, ErrSetupVerificationConflict) && !errors.Is(e, ErrProjectionConflict) && !errors.Is(e, sql.ErrNoRows) {
		return v, e
	}
	stale := verificationStale(v, draft, a, sid, target)
	var expired, active bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_effect WHERE run_id=$1 AND state='started' AND lease_until<=clock_timestamp()),EXISTS(SELECT 1 FROM mail.setup_verification_effect WHERE run_id=$1 AND state='started')`, v.id).Scan(&expired, &active); e != nil {
		return v, e
	}
	if expired {
		stale = "effect-outcome-unknown"
	}
	if stale != "" {
		if e = verificationInvalidate(ctx, tx, v, verificationTerminalState(stale), stale); e != nil {
			return v, e
		}
		if e = tx.Commit(); e != nil {
			return v, e
		}
		return v, ErrSetupVerificationTerminal
	}
	if active {
		return v, ErrSetupVerificationBusy
	}
	if v.state != "waiting-producers" || v.lease != "" || v.receipt == "" || v.bindingChecked == nil || v.bindingExpires == nil || !v.bindingExpires.After(v.now) || v.bindingChecked.After(v.now.Add(5*time.Second)) || v.now.Sub(*v.bindingChecked) > 5*time.Second {
		return v, ErrSetupVerificationConflict
	}
	return v, nil
}
func verificationEffectConsent(r SetupVerificationRequest, kind string) (SetupVerificationConsent, bool) {
	for _, e := range r.Effects {
		if e.Kind == kind {
			return e, true
		}
	}
	return SetupVerificationConsent{}, false
}

// PrepareSetupVerificationEffect durably reserves the single consented effect
// before any external action. Repeating an existing intent never creates a new
// identity. It may be inspected, but only planned can move to started once.
func (s Store) PrepareSetupVerificationEffect(ctx context.Context, a SetupVerificationAuthority, operation string, version int64, kind string) (SetupVerificationEffect, error) {
	if !verificationOperation.MatchString(operation) || version < 1 {
		return SetupVerificationEffect{}, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return SetupVerificationEffect{}, e
	}
	defer tx.Rollback()
	v, e := verificationEffectTransaction(ctx, tx, a, operation, version)
	if e != nil {
		return SetupVerificationEffect{}, e
	}
	consent, ok := verificationEffectConsent(v.request, kind)
	if !ok || v.target.MailboxID == "" {
		return SetupVerificationEffect{}, ErrSetupVerificationInvalid
	}
	var out SetupVerificationEffect
	e = tx.QueryRowContext(ctx, `SELECT id::text,kind,state,reason,planned_at,started_at,finished_at FROM mail.setup_verification_effect WHERE run_id=$1 AND kind=$2`, v.id, kind).Scan(&out.ID, &out.Kind, &out.State, &out.Reason, &out.PlannedAt, &out.StartedAt, &out.FinishedAt)
	if e == nil {
		return out, tx.Commit()
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return out, e
	}
	id, e := mailboxID()
	if e != nil {
		return out, e
	}
	e = tx.QueryRowContext(ctx, `INSERT INTO mail.setup_verification_effect(run_id,id,kind,sender,recipient,state,reason) VALUES($1,$2,$3,$4,$5,'planned','effect-planned') RETURNING id::text,kind,state,reason,planned_at`, v.id, id, kind, consent.Sender, consent.Recipient).Scan(&out.ID, &out.Kind, &out.State, &out.Reason, &out.PlannedAt)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET version=version+1,updated_at=clock_timestamp() WHERE id=$1`, v.id); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// BeginSetupVerificationEffect returns a private dispatch marker only after its
// started state commits. A commit error is an unknown outcome: callers must not
// dispatch or retry using the zero result. Unknown/expired intents are never
// returned as permits, and no timer or background worker retries a message.
func (s Store) BeginSetupVerificationEffect(ctx context.Context, a SetupVerificationAuthority, operation string, version int64, kind string) (SetupVerificationEffectClaim, error) {
	if !verificationOperation.MatchString(operation) || version < 1 {
		return SetupVerificationEffectClaim{}, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return SetupVerificationEffectClaim{}, e
	}
	defer tx.Rollback()
	v, e := verificationEffectTransaction(ctx, tx, a, operation, version)
	if e != nil {
		return SetupVerificationEffectClaim{}, e
	}
	if _, ok := verificationEffectConsent(v.request, kind); !ok {
		return SetupVerificationEffectClaim{}, ErrSetupVerificationInvalid
	}
	var id, state string
	e = tx.QueryRowContext(ctx, `SELECT id::text,state FROM mail.setup_verification_effect WHERE run_id=$1 AND kind=$2 FOR UPDATE`, v.id, kind).Scan(&id, &state)
	if errors.Is(e, sql.ErrNoRows) {
		return SetupVerificationEffectClaim{}, ErrSetupVerificationConflict
	}
	if e != nil {
		return SetupVerificationEffectClaim{}, e
	}
	if state != "planned" {
		return SetupVerificationEffectClaim{}, ErrSetupVerificationTerminal
	}
	var active bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_effect WHERE run_id=$1 AND state='started')`, v.id).Scan(&active); e != nil {
		return SetupVerificationEffectClaim{}, e
	}
	if active {
		return SetupVerificationEffectClaim{}, ErrSetupVerificationBusy
	}
	lease, e := mailboxID()
	if e != nil {
		return SetupVerificationEffectClaim{}, e
	}
	until := v.now.Add(SetupVerificationLeaseDuration)
	if until.After(v.expires) {
		until = v.expires
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET state='started',reason='effect-started',started_at=clock_timestamp(),lease_token=$3,lease_until=$4 WHERE run_id=$1 AND kind=$2`, v.id, kind, lease, until)
	if e != nil {
		return SetupVerificationEffectClaim{}, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET version=version+1,updated_at=clock_timestamp() WHERE id=$1`, v.id); e != nil {
		return SetupVerificationEffectClaim{}, e
	}
	claim := SetupVerificationEffectClaim{RunID: v.id, EffectID: id, OperationID: v.operation, Kind: kind, Version: v.version + 1, Lease: lease, LeaseUntil: until}
	if e = tx.Commit(); e != nil {
		return SetupVerificationEffectClaim{}, e
	}
	return claim, nil
}

// RejectSetupVerificationEffect records a known producer refusal or an unknown
// result. Even a known refusal does not make the same effect replayable. A
// positive native/upstream/destination receipt needs its own trusted producer;
// it cannot be supplied here as a boolean, arbitrary JSON, queue ID or counter.
func (s Store) RejectSetupVerificationEffect(ctx context.Context, c SetupVerificationEffectClaim, knownRejection bool) error {
	if !verificationUUID(c.RunID) || !verificationUUID(c.EffectID) || !verificationUUID(c.Lease) {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1 FOR UPDATE`, c.RunID))
	if e != nil {
		return e
	}
	if v.operation != c.OperationID || v.version != c.Version || verificationTerminal(v.state) {
		return ErrSetupVerificationConflict
	}
	var state, lease string
	var until time.Time
	e = tx.QueryRowContext(ctx, `SELECT state,COALESCE(lease_token::text,''),lease_until FROM mail.setup_verification_effect WHERE run_id=$1 AND id=$2 AND kind=$3 FOR UPDATE`, v.id, c.EffectID, c.Kind).Scan(&state, &lease, &until)
	if e != nil {
		return e
	}
	if state != "started" || lease != c.Lease || !until.Equal(c.LeaseUntil) {
		return ErrSetupVerificationConflict
	}
	outcome, reason, runState := "unknown", "effect-outcome-unknown", "unknown"
	if knownRejection && v.now.Before(until) {
		outcome, reason, runState = "rejected", "effect-rejected", "failed"
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET state=$3,reason=$4,finished_at=clock_timestamp(),lease_token=NULL,lease_until=NULL WHERE run_id=$1 AND id=$2`, v.id, c.EffectID, outcome, reason); e != nil {
		return e
	}
	if e = verificationInvalidate(ctx, tx, v, runState, reason); e != nil {
		return e
	}
	return tx.Commit()
}

// InvalidateSetupVerification is a fresh administrator cancellation, never an
// activation or a retry. In-flight effects become unknown and are retained.
func (s Store) InvalidateSetupVerification(ctx context.Context, a SetupVerificationAuthority, operation string, version int64) error {
	if !verificationOperation.MatchString(operation) || version < 1 {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1 FOR UPDATE`, operation))
	if e != nil {
		return e
	}
	if v.owner != a.Owner {
		return ErrSetupVerificationNotFound
	}
	if v.version != version || v.session != sid || v.group != a.Group {
		return ErrSetupVerificationConflict
	}
	if !verificationTerminal(v.state) {
		if e = verificationInvalidate(ctx, tx, v, "cancelled", "cancelled"); e != nil {
			return e
		}
	}
	return tx.Commit()
}
