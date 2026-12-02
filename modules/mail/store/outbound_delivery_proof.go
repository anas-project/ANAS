package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Private server-to-server input. The canary work package derives this tuple
// from its committed dedicated-credential/consent row, never from a header or
// browser body. It is intentionally not a public response DTO.
type OutboundDeliveryProofLookup struct {
	CredentialID, RequestID, OwnerAnchor, MailboxID, SessionID string `json:"-"`
	AuthorizationEpoch                                         int64  `json:"-"`
	Envelope, VisibleFrom, Recipient                           string `json:"-"`
}
type OutboundDeliveryProof struct {
	Found                                                 bool                      `json:"-"`
	Association, SourceID, OccurrenceID, Coverage, Reason string                    `json:"-"`
	NativeAcceptedAt, NativeRemovedAt, BounceCreatedAt    *time.Time                `json:"-"`
	Recipient                                             OutboundDeliveryRecipient `json:"-"`
}

// This reads immutable authorization-time evidence even after that credential
// has been revoked. It grants no access or readiness itself. Its caller must
// authorize the verification run and exact purpose before and after this read.
// A missing or non-unique recipient never falls back to queue/time/header search.
func (s Store) OutboundDeliveryProofForSubmission(ctx context.Context, in OutboundDeliveryProofLookup) (OutboundDeliveryProof, error) {
	var out OutboundDeliveryProof
	if !outboundObservationUUID(in.CredentialID) || !submissionRequestPattern.MatchString(in.RequestID) || !outboundObservationUUID(in.OwnerAnchor) || !outboundObservationUUID(in.MailboxID) || !outboundObservationUUID(in.SessionID) || in.AuthorizationEpoch < 1 || !deliveryRecipientValid(in.Envelope) || !deliveryRecipientValid(in.VisibleFrom) || !deliveryRecipientValid(in.Recipient) {
		return out, ErrOutboundDeliveryInvalid
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	out, err = outboundDeliveryProofForSubmissionTx(ctx, tx, in)
	if err != nil {
		return OutboundDeliveryProof{}, err
	}
	if err = tx.Commit(); err != nil {
		return OutboundDeliveryProof{}, err
	}
	return out, nil
}

// The receiver producer and readiness reader reuse the same exact association
// inside their original transaction. This grants no independent authority.
func outboundDeliveryProofForSubmissionTx(ctx context.Context, tx *sql.Tx, in OutboundDeliveryProofLookup) (OutboundDeliveryProof, error) {
	var out OutboundDeliveryProof
	if !outboundObservationUUID(in.CredentialID) || !submissionRequestPattern.MatchString(in.RequestID) || !outboundObservationUUID(in.OwnerAnchor) || !outboundObservationUUID(in.MailboxID) || !outboundObservationUUID(in.SessionID) || in.AuthorizationEpoch < 1 || !deliveryRecipientValid(in.Envelope) || !deliveryRecipientValid(in.VisibleFrom) || !deliveryRecipientValid(in.Recipient) {
		return out, ErrOutboundDeliveryInvalid
	}
	var id string
	err := tx.QueryRowContext(ctx, `SELECT id,binding_state,source_id,COALESCE(occurrence_id::text,''),coverage,reason,native_accepted_at,native_removed_at,bounce_created_at
 FROM mail.outbound_delivery_message WHERE credential_id=$1 AND request_id=$2 AND owner_anchor=$3 AND mailbox_id=$4 AND session_id=$5 AND authorization_epoch=$6 AND envelope=$7 AND visible_from=$8 AND recipients=jsonb_build_array($9::text)`, in.CredentialID, in.RequestID, in.OwnerAnchor, in.MailboxID, in.SessionID, in.AuthorizationEpoch, in.Envelope, in.VisibleFrom, in.Recipient).Scan(&id, &out.Association, &out.SourceID, &out.OccurrenceID, &out.Coverage, &out.Reason, &out.NativeAcceptedAt, &out.NativeRemovedAt, &out.BounceCreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return OutboundDeliveryProof{}, err
	}
	err = tx.QueryRowContext(ctx, `SELECT ordinal,address,state,reason,smtp_code,enhanced_status,classification,native_at FROM mail.outbound_delivery_recipient WHERE message_id=$1 AND ordinal=0 AND address=$2`, id, in.Recipient).Scan(&out.Recipient.Ordinal, &out.Recipient.Address, &out.Recipient.State, &out.Recipient.Reason, &out.Recipient.SMTPCode, &out.Recipient.EnhancedStatus, &out.Recipient.Classification, &out.Recipient.NativeAt)
	if err != nil {
		return OutboundDeliveryProof{}, err
	}
	out.Reason = deliveryReason(out.Reason)
	out.Recipient.Reason = deliveryReason(out.Recipient.Reason)
	out.Found = true
	return out, nil
}
