package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// This private value is constructed only from the actual typed DMS client
// response after receiptMatches; no public endpoint accepts this representation.
type IngressCanaryNativeObservation struct {
	ID, MailboxID, SHA256, State, Check string    `json:"-"`
	SMTPCode                            int       `json:"-"`
	RawReleased                         bool      `json:"-"`
	StartedAt, ObservedAt               time.Time `json:"-"`
}

func (IngressCanaryNativeObservation) String() string {
	return "[private observed native canary receipt]"
}
func (x IngressCanaryNativeObservation) GoString() string { return x.String() }
func validIngressCanaryNative(t IngressTask, n IngressCanaryNativeObservation, now time.Time) bool {
	return n.ID == t.ID && n.MailboxID == t.Observation.MailboxID && n.SHA256 == t.SHA256 && ingressDigest.MatchString(n.SHA256) && (n.State == "stored" || n.State == "processed") && (n.Check == "" || n.Check == "native-delivery") && (n.SMTPCode == 0 || n.SMTPCode == 250) && !n.StartedAt.IsZero() && !n.ObservedAt.Before(n.StartedAt) && !n.ObservedAt.After(now) && now.Sub(n.ObservedAt) <= 5*time.Second
}

func (s Store) RecordIngressCanaryDelivery(ctx context.Context, t IngressTask, n IngressCanaryNativeObservation) error {
	if !validIngressCanaryNative(t, n, time.Now()) {
		return ErrIngressChanged
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var childID, state string
	e = tx.QueryRowContext(ctx, `SELECT COALESCE(canary_id::text,''),state FROM mail.ingress_admission WHERE task_id=$1`, t.ID).Scan(&childID, &state)
	if errors.Is(e, sql.ErrNoRows) || e == nil && state == "released" {
		return tx.Commit()
	}
	if e != nil {
		return e
	}
	if state != "chosen" || childID == "" {
		return ErrIngressHeld
	}
	g, e := lockIngressGate(ctx, tx, t.Observation.SourceID, t.Observation.Generation)
	if e != nil {
		return e
	}
	if e = lockIngressTargets(ctx, tx, []string{t.Observation.MailboxID}); e != nil {
		return e
	}
	var bid string
	if e = tx.QueryRowContext(ctx, `SELECT id FROM mail.ingress_binding WHERE id=$1 FOR SHARE`, t.Observation.binding().Key()).Scan(&bid); e != nil {
		return e
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, childID))
	if e != nil {
		return e
	}
	actual, e := scanIngress(tx.QueryRowContext(ctx, ingressSelect+` WHERE id=$1 AND lease_token=$2 AND lease_until>clock_timestamp() FOR UPDATE`, t.ID, t.Lease))
	if e != nil {
		return e
	}
	if actual.Phase != "native" && actual.Phase != "ack" || actual.SHA256 != t.SHA256 || child.chosen != t.ID || child.binding != t.Observation.binding().Key() || child.nativeStarted == nil {
		return ErrIngressChanged
	}
	var digest string
	var admitted string
	if e = tx.QueryRowContext(ctx, `SELECT state,COALESCE(raw_sha256,'') FROM mail.ingress_admission WHERE task_id=$1 FOR UPDATE`, t.ID).Scan(&admitted, &digest); e != nil {
		return e
	}
	if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
		return e
	}
	if e = ingressTaskLeaseCurrent(ctx, tx, t); e != nil {
		return e
	}
	if !validIngressCanaryNative(actual, n, g.now) {
		return ErrIngressChanged
	}
	if admitted != "chosen" || digest != t.SHA256 {
		return ErrIngressChanged
	}
	raw, e := json.Marshal(actual.Observation)
	if e != nil {
		return e
	}
	var oldTask, oldHash, oldState, oldMailbox string
	var oldObservation []byte
	e = tx.QueryRowContext(ctx, `SELECT task_id,raw_sha256,native_state,native_mailbox_id::text,observation FROM mail.setup_verification_inbound_proof WHERE canary_id=$1`, child.id).Scan(&oldTask, &oldHash, &oldState, &oldMailbox, &oldObservation)
	if e == nil {
		var same bool
		if e = tx.QueryRowContext(ctx, `SELECT observation=$2::jsonb FROM mail.setup_verification_inbound_proof WHERE canary_id=$1`, child.id, raw).Scan(&same); e != nil {
			return e
		}
		if oldTask != t.ID || oldHash != t.SHA256 || oldState != n.State || oldMailbox != n.MailboxID || !same {
			return ErrIngressChanged
		}
		return tx.Commit()
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_inbound_proof(canary_id,task_id,source_id,generation,observation,raw_sha256,original_lease,native_receipt_id,native_mailbox_id,native_state,native_check,native_recorded_at,observed_at) VALUES($1,$2,$3,$4,$5::jsonb,$6,$7,$8,$9,$10,$11,$12,clock_timestamp())`, child.id, t.ID, t.Observation.SourceID, t.Observation.Generation, raw, t.SHA256, t.Lease, n.ID, n.MailboxID, n.State, n.Check, n.ObservedAt)
	if e != nil {
		return e
	}
	next, reason := "processed", "native-processed-not-stored"
	if n.State == "stored" {
		next, reason = "source-verified", "source-chain-verified-public-pending"
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_inbound SET state=$2,reason=$3,source_proof_at=CASE WHEN $2='source-verified' THEN clock_timestamp() ELSE NULL END WHERE id=$1`, child.id, next, reason)
	if e != nil {
		return e
	}
	// Deliberately no B run/effect update from the Consumer: no reverse run lock,
	// no revived permission, and no assertion that a public provider was proved.
	return tx.Commit()
}

func checkIngressAdvanceAdmission(ctx context.Context, tx *sql.Tx, t IngressTask, phase string) error {
	var state, childID string
	e := tx.QueryRowContext(ctx, `SELECT state,COALESCE(canary_id::text,'') FROM mail.ingress_admission WHERE task_id=$1`, t.ID).Scan(&state, &childID)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	g, e := lockIngressGate(ctx, tx, t.Observation.SourceID, t.Observation.Generation)
	if e != nil {
		return e
	}
	if e = lockIngressTargets(ctx, tx, []string{t.Observation.MailboxID}); e != nil {
		return e
	}
	var child inboundCanary
	if childID != "" {
		child, e = scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR SHARE`, childID))
		if e != nil {
			return e
		}
	}
	if state == "released" {
		return nil
	}
	if state != "chosen" || child.chosen != t.ID {
		return ErrIngressHeld
	}
	if phase == "native" && t.Phase == "download" {
		var id string
		if e = tx.QueryRowContext(ctx, `SELECT id FROM mail.ingress_message WHERE id=$1 AND lease_token=$2 AND phase=$3 FOR UPDATE`, t.ID, t.Lease, t.Phase).Scan(&id); e != nil {
			return ingressError(e)
		}
		if e = refreshIngressGateClock(ctx, tx, &g); e != nil {
			return e
		}
		if !child.live(g) {
			return ErrIngressHeld
		}
		if e = ingressCanaryPermissionCurrent(ctx, tx, t, child.id); e != nil {
			return e
		}
	}
	if phase == "ack" || phase == "cleanup" || phase == "complete" {
		var proved bool
		e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_inbound_proof WHERE canary_id=$1 AND task_id=$2 AND raw_sha256=$3 AND native_state IN ('stored','processed'))`, child.id, t.ID, t.SHA256).Scan(&proved)
		if e != nil {
			return e
		}
		if !proved {
			return ErrIngressChanged
		}
	}
	return nil
}
func finishIngressAdmission(ctx context.Context, tx *sql.Tx, t IngressTask) error {
	var charged, raw bool
	var state string
	e := tx.QueryRowContext(ctx, `SELECT state,charged,raw_charged FROM mail.ingress_admission WHERE task_id=$1 FOR UPDATE`, t.ID).Scan(&state, &charged, &raw)
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if state != "chosen" && state != "released" {
		return ErrIngressHeld
	}
	count := 0
	bytes := int64(0)
	if charged {
		count = 1
	}
	if raw {
		bytes = t.Observation.Bytes
	}
	r, e := tx.ExecContext(ctx, `UPDATE mail.ingress_source_staged_budget SET outstanding=outstanding-$2,raw_bytes=raw_bytes-$3 WHERE source_id=$1 AND outstanding>=$2 AND raw_bytes>=$3`, t.Observation.SourceID, count, bytes)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrIngressChanged
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_admission SET state='released',reason='original-task-complete',charged=false,raw_charged=false,released_at=COALESCE(released_at,clock_timestamp()) WHERE task_id=$1`, t.ID)
	return e
}
