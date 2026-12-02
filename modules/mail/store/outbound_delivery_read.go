package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const OutboundDeliveryPageSize = 10

// This is an own-mailbox read. An administrator role is deliberately not an
// input. Both current mailbox ownership and each record's original owner must
// agree, including after a mailbox transfer or an address is reassigned.
func (s Store) OutboundDeliveryForMailbox(ctx context.Context, g MailboxGrant, before string) (OutboundDeliveryPage, error) {
	out := OutboundDeliveryPage{Schema: "anas.mail-outbound-delivery/v1", Records: []OutboundDeliveryMessage{}, Observation: "unknown"}
	if !validGrant(g) || before != "" && !outboundObservationUUID(before) {
		return out, ErrOutboundDeliveryInvalid
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var actual MailboxGrant
	err = tx.QueryRowContext(ctx, `SELECT s.id,m.id,p.anchor,s.iam_issuer,m.protocol_login,m.roundcube_key,a.address,m.authorization_epoch
 FROM mail.web_session s JOIN mail.person p ON p.anchor=s.owner_anchor JOIN mail.mailbox m ON m.owner_anchor=p.anchor
 JOIN mail.address a ON a.mailbox_id=m.id AND a.is_default AND a.state='active'
 JOIN mail.mailbox_projection x ON x.mailbox_id=m.id AND x.applied_revision=x.revision AND x.authorization_epoch=m.authorization_epoch
 WHERE s.id=$1 AND m.id=$2 AND p.anchor=$3 AND s.iam_issuer=$4 AND m.authorization_epoch=$5
 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp() AND p.directory_state='enabled' AND m.state='active'`, g.SessionID, g.MailboxID, g.OwnerAnchor, g.Issuer, g.AuthorizationEpoch).Scan(&actual.SessionID, &actual.MailboxID, &actual.OwnerAnchor, &actual.Issuer, &actual.ProtocolLogin, &actual.RoundcubeKey, &actual.DefaultAddress, &actual.AuthorizationEpoch)
	if err != nil || actual != g {
		if err == nil || errors.Is(err, sql.ErrNoRows) {
			return out, ErrCredentialDenied
		}
		return out, err
	}
	var now, pgStarted time.Time
	var lastError, coverage, gap string
	err = tx.QueryRowContext(ctx, `SELECT last_success,last_error,coverage,gap_reason,has_more,clock_timestamp(),pg_postmaster_start_time() FROM mail.outbound_delivery_state WHERE singleton`).Scan(&out.LastSuccess, &lastError, &coverage, &gap, &out.HasMore, &now, &pgStarted)
	if err != nil {
		return out, err
	}
	if out.LastSuccess != nil {
		out.Observation = "stale"
		if !out.LastSuccess.Before(pgStarted) && !out.LastSuccess.Before(now.Add(-3*time.Minute)) && !out.LastSuccess.After(now.Add(5*time.Second)) && lastError == "" {
			out.Observation = "fresh"
		}
	}
	if lastError != "" {
		out.Reason = deliveryReason(lastError)
	} else if coverage == "gap" {
		out.Reason = deliveryReason(gap)
	}
	var at *time.Time
	if before != "" {
		err = tx.QueryRowContext(ctx, `SELECT authorized_at FROM mail.outbound_delivery_message WHERE id=$1 AND owner_anchor=$2 AND mailbox_id=$3`, before, g.OwnerAnchor, g.MailboxID).Scan(&at)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return out, ErrCredentialDenied
			}
			return out, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,envelope,authorized_at,native_accepted_at,native_removed_at,bounce_created_at,coverage,reason
 FROM mail.outbound_delivery_message WHERE owner_anchor=$1 AND mailbox_id=$2 AND ($3::timestamptz IS NULL OR (authorized_at,id)<($3::timestamptz,NULLIF($4,'')::uuid))
 ORDER BY authorized_at DESC,id DESC LIMIT 11`, g.OwnerAnchor, g.MailboxID, at, before)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var v OutboundDeliveryMessage
		v.Recipients = []OutboundDeliveryRecipient{}
		if err = rows.Scan(&v.ID, &v.EnvelopeFrom, &v.AuthorizedAt, &v.NativeAcceptedAt, &v.NativeRemovedAt, &v.BounceCreatedAt, &v.Coverage, &v.Reason); err != nil {
			rows.Close()
			return out, err
		}
		v.Reason = deliveryReason(v.Reason)
		out.Records = append(out.Records, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(out.Records) > OutboundDeliveryPageSize {
		out.Records = out.Records[:OutboundDeliveryPageSize]
		out.Next = out.Records[len(out.Records)-1].ID
	}
	for n := range out.Records {
		record := &out.Records[n]
		values, e := tx.QueryContext(ctx, `SELECT ordinal,address,state,reason,smtp_code,enhanced_status,classification,native_at FROM mail.outbound_delivery_recipient WHERE message_id=$1 ORDER BY ordinal LIMIT 1001`, record.ID)
		if e != nil {
			return out, e
		}
		for values.Next() {
			var r OutboundDeliveryRecipient
			if e = values.Scan(&r.Ordinal, &r.Address, &r.State, &r.Reason, &r.SMTPCode, &r.EnhancedStatus, &r.Classification, &r.NativeAt); e != nil {
				values.Close()
				return out, e
			}
			r.Reason = deliveryReason(r.Reason)
			record.Recipients = append(record.Recipients, r)
		}
		e = values.Err()
		values.Close()
		if e != nil {
			return out, e
		}
		if len(record.Recipients) < 1 || len(record.Recipients) > OutboundDeliveryMaximumRecipients {
			return out, ErrOutboundDeliveryInvalid
		}
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}
