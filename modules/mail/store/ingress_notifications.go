package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

type IngressNotice struct {
	SourceID, Generation, ID, MessageID, MailboxID, BodySHA256 string
	Receipt                                                    *sourceproof.NotificationReceipt `json:"-"`
}
type IngressNoticeTask struct {
	IngressNotice
	Lease    string
	Attempts int
	Failure  IngressFailureDetails `json:"-"`
}

func (n IngressNotice) valid() bool {
	return anchorPattern.MatchString(n.SourceID) && anchorPattern.MatchString(n.Generation) && anchorPattern.MatchString(n.ID) && anchorPattern.MatchString(n.MailboxID) && ingressMessageID.MatchString(n.MessageID) && ingressDigest.MatchString(n.BodySHA256)
}
func (s Store) RecordIngressNotice(ctx context.Context, n IngressNotice) error {
	if !n.valid() {
		return ErrIngressChanged
	}
	var endpoint any
	var signedAt any
	var receipt sourceproof.NotificationReceiptFields
	if n.Receipt != nil {
		f, valid := notificationReceiptForNotice(n, time.Now().UTC())
		if !valid {
			return ErrIngressChanged
		}
		endpoint, signedAt, receipt = f.Endpoint, f.SignedAt, f
	}
	r, e := s.DB.ExecContext(ctx, `INSERT INTO mail.ingress_notice(source_id,generation,notification_id,message_id,mailbox_id,body_sha256,endpoint,endpoint_signed_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT(source_id,generation,notification_id) DO NOTHING`,
		n.SourceID, n.Generation, n.ID, n.MessageID, n.MailboxID, n.BodySHA256, endpoint, signedAt)
	if e != nil {
		return e
	}
	count, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if count == 1 {
		return nil
	}
	if count != 0 {
		return ErrIngressChanged
	}
	// A retry reads only immutable identity facts. No UPDATE can promote an
	// old v1 row, replace a body hash, or renew its original timestamps.
	var old notificationStoredHint
	e = s.DB.QueryRowContext(ctx, `SELECT message_id,mailbox_id::text,body_sha256,COALESCE(endpoint,'')
 FROM mail.ingress_notice WHERE source_id=$1 AND generation=$2 AND notification_id=$3`,
		n.SourceID, n.Generation, n.ID).Scan(&old.message, &old.mailbox, &old.digest, &old.endpoint)
	if e != nil {
		return e
	}
	if !notificationReplayCompatible(old, n, receipt) {
		return ErrIngressChanged
	}
	return nil
}

type notificationStoredHint struct{ message, mailbox, digest, endpoint string }

func notificationReplayCompatible(old notificationStoredHint, n IngressNotice, proof sourceproof.NotificationReceiptFields) bool {
	if old.message != n.MessageID || old.mailbox != n.MailboxID {
		return false
	}
	if old.digest == n.BodySHA256 && old.endpoint == proof.Endpoint {
		return true
	}
	// Only an actual verified v2 request can explain the original canonical v1
	// body. This permits an ACK retry, never an upgrade of the existing row.
	return n.Receipt != nil && proof.Endpoint != "" && old.endpoint == "" && old.digest == proof.LegacyBodySHA256
}

// The receipt is issued only by the real HMAC verifier. Its private fields
// cannot be imported from JSON or assembled from an acceptance report.
func notificationReceiptForNotice(n IngressNotice, now time.Time) (sourceproof.NotificationReceiptFields, bool) {
	if n.Receipt == nil {
		return sourceproof.NotificationReceiptFields{}, false
	}
	f, ok := n.Receipt.Fields()
	return f, ok && n.valid() && f.SourceID == n.SourceID && f.Generation == n.Generation &&
		f.ID == n.ID && f.MessageID == n.MessageID && f.MailboxID == n.MailboxID &&
		f.BodySHA256 == n.BodySHA256 && !f.CheckedAt.IsZero() &&
		!f.CheckedAt.After(now) && now.Sub(f.CheckedAt) <= 5*time.Second
}
func (s Store) ClaimIngressNotice(ctx context.Context, source string) (IngressNoticeTask, error) {
	if !anchorPattern.MatchString(source) {
		return IngressNoticeTask{}, ErrIngressChanged
	}
	lease, e := mailboxID()
	if e != nil {
		return IngressNoticeTask{}, e
	}
	var t IngressNoticeTask
	e = s.DB.QueryRowContext(ctx, `WITH candidate AS (
 SELECT source_id,generation,notification_id FROM mail.ingress_notice WHERE source_id=$1 AND state='pending'
 AND next_attempt<=clock_timestamp() AND (lease_until IS NULL OR lease_until<=clock_timestamp())
 ORDER BY next_attempt,received_at,notification_id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE mail.ingress_notice n SET lease_token=$2,lease_until=clock_timestamp()+interval '1 minute',attempts=attempts+1
 FROM candidate c WHERE n.source_id=c.source_id AND n.generation=c.generation AND n.notification_id=c.notification_id
 RETURNING n.source_id,n.generation,n.notification_id,n.message_id,n.mailbox_id,n.body_sha256,n.lease_token,n.attempts`, source, lease).Scan(&t.SourceID, &t.Generation, &t.ID, &t.MessageID, &t.MailboxID, &t.BodySHA256, &t.Lease, &t.Attempts)
	if errors.Is(e, sql.ErrNoRows) {
		return IngressNoticeTask{}, ErrIngressIdle
	}
	return t, e
}
func (s Store) FinishIngressNotice(ctx context.Context, t IngressNoticeTask, state, code string) error {
	if !t.IngressNotice.valid() || !anchorPattern.MatchString(t.Lease) || state != "pending" && state != "accepted" && state != "expired" || len(code) > 64 || strings.Trim(code, "abcdefghijklmnopqrstuvwxyz0123456789-_") != "" || state == "pending" && code == "" {
		return ErrIngressChanged
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	r, e := tx.ExecContext(ctx, `UPDATE mail.ingress_notice SET state=$5,last_error=$6,lease_token=NULL,lease_until=NULL,
 completed_at=CASE WHEN $5='pending' THEN NULL ELSE clock_timestamp() END,
 next_attempt=CASE WHEN $5='pending' THEN clock_timestamp()+make_interval(secs=>LEAST(300,5*attempts)) ELSE next_attempt END
 WHERE source_id=$1 AND generation=$2 AND notification_id=$3 AND lease_token=$4 AND lease_until>clock_timestamp() AND state='pending'`, t.SourceID, t.Generation, t.ID, t.Lease, state, code)
	if e != nil {
		return e
	}
	if count, _ := r.RowsAffected(); count != 1 {
		return ErrIngressChanged
	}
	subject := ingressObservationSubject{t.SourceID, t.Generation, "notice", t.ID, "message"}
	if code != "" {
		e = recordIngressObservationTx(ctx, tx, subject, code, t.Failure)
	} else if state == "accepted" {
		// This resolves a notification hint, never claims native delivery.
		e = recoverIngressObservationsTx(ctx, tx, subject, t.Failure.StartedAt)
	}
	if e != nil {
		return e
	}
	return tx.Commit()
}
