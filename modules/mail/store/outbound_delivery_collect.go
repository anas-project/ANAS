package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
)

const outboundDeliveryLease = time.Minute

func deliveryEventValid(e OutboundDeliveryEvent, started, checked time.Time) bool {
	if e.Sequence < 1 || e.Sequence >= 9007199254740991 || !outboundObservationUUID(e.OccurrenceID) || e.NativeAt.IsZero() || e.NativeAt.Year() < 1970 || e.NativeAt.After(checked.Add(5*time.Second)) {
		return false
	}
	if e.Kind != "uncertain" && e.NativeAt.Before(started) {
		return false
	}
	switch e.Kind {
	case "native-born", "queued", "removed", "bounce-created", "uncertain":
		if e.Recipient != "" || e.OriginalRecipient != "" || e.SMTPCode != nil || e.EnhancedStatus != nil || e.Classification != "native-lifecycle" {
			return false
		}
		switch e.Kind {
		case "native-born":
			return e.Category == "native-birth-observed" && e.RecipientCount == 0
		case "queued":
			return e.Category == "native-queue-accepted" && e.RecipientCount >= 1 && e.RecipientCount <= OutboundDeliveryMaximumRecipients
		case "removed":
			return e.Category == "native-queue-removed" && e.RecipientCount == 0
		case "bounce-created":
			return e.Category == "native-bounce-created" && e.RecipientCount == 0
		case "uncertain":
			return e.RecipientCount == 0 && (e.Category == "native-queue-reused" || e.Category == "native-lifecycle-conflict" || e.Category == "native-recipient-count-mismatch" || e.Category == "native-binding-conflict")
		}
	}
	if e.RecipientCount != 0 || !deliveryRecipientValid(e.Recipient) || e.OriginalRecipient != "" && !deliveryRecipientValid(e.OriginalRecipient) {
		return false
	}
	if e.Kind == "local-server-accepted" {
		return e.Category == "local-server-accepted" && e.Classification == "native-result" && e.SMTPCode == nil && e.EnhancedStatus != nil && outboundEnhancedStatus.MatchString(*e.EnhancedStatus) && (*e.EnhancedStatus)[0] == '2'
	}
	// Use the same bounded native result interpretation as the aggregate view,
	// without importing any recipient or identity inference from that view.
	at := e.NativeAt
	return (OutboundObservationEvent{Offset: e.Sequence, NativeAt: &at, Kind: e.Kind, Category: e.Category, SMTPCode: e.SMTPCode, EnhancedStatus: e.EnhancedStatus, ClassificationSource: e.Classification}).valid(checked, checked)
}

func validDeliveryBatch(c OutboundDeliveryClaim, b OutboundDeliveryBatch, now time.Time) bool {
	before, previous, ok := parseDeliveryStoreCursor(c.Cursor)
	source, after, good := parseDeliveryStoreCursor(b.CursorAfter)
	if !ok || !good || b.CursorAfter == "" || source != b.SourceID || !outboundObservationUUID(b.SourceID) || b.Schema != "anas.mail-native-delivery/v1" || b.CursorBefore != c.Cursor || before != c.SourceID || b.Events == nil || len(b.Events) > OutboundDeliveryMaximumEvents || b.SourceStarted.IsZero() || b.SourceStarted.Year() < 1970 || b.SourceStarted.After(b.CheckedAt) || b.CheckedAt.Before(c.StartedAt.Add(-5*time.Second)) || b.CheckedAt.After(now.Add(5*time.Second)) {
		return false
	}
	if source == before && b.SourceStarted.UTC().Format(time.RFC3339Nano) != c.SourceStartedKey {
		return false
	}
	switch b.Coverage {
	case "continuous":
		if b.Reason != "" || source != before {
			return false
		}
	case "gap":
		if b.Reason != "native-source-changed" && b.Reason != "native-event-gap" && b.Reason != "native-tracking-limit" {
			return false
		}
		if b.Reason == "native-source-changed" && source == before {
			return false
		}
	default:
		return false
	}
	if source != before {
		previous = 0
	}
	if after < previous {
		return false
	}
	last := previous
	for n, e := range b.Events {
		if !deliveryEventValid(e, b.SourceStarted, b.CheckedAt) || e.Sequence <= last {
			return false
		}
		if e.Sequence != last+1 && (n != 0 || b.Coverage != "gap") {
			return false
		}
		last = e.Sequence
	}
	if len(b.Events) == 0 {
		return after == previous
	}
	return after == last
}

func (s Store) ClaimOutboundDelivery(ctx context.Context) (OutboundDeliveryClaim, error) {
	var out OutboundDeliveryClaim
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var until *time.Time
	err = tx.QueryRowContext(ctx, `SELECT cursor,version,COALESCE(source_id::text,''),source_started_key,lease_until,clock_timestamp() FROM mail.outbound_delivery_state WHERE singleton FOR UPDATE`).Scan(&out.Cursor, &out.Version, &out.SourceID, &out.SourceStartedKey, &until, &out.StartedAt)
	if err != nil {
		return out, err
	}
	if until != nil && until.After(out.StartedAt) {
		return out, ErrOutboundDeliveryBusy
	}
	out.Token, err = mailboxID()
	if err != nil {
		return out, err
	}
	out.Version++
	_, err = tx.ExecContext(ctx, `UPDATE mail.outbound_delivery_state SET lease_token=$1,lease_until=clock_timestamp()+interval '60 seconds',last_attempt=clock_timestamp(),version=$2 WHERE singleton`, out.Token, out.Version)
	if err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return OutboundDeliveryClaim{}, err
	}
	return out, nil
}

func lockDeliveryClaim(ctx context.Context, tx *sql.Tx, c OutboundDeliveryClaim) (time.Time, error) {
	var now time.Time
	var ok bool
	if !outboundObservationUUID(c.Token) || c.Version < 1 {
		return now, ErrOutboundDeliveryInvalid
	}
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(lease_token=$1 AND version=$2 AND cursor=$3 AND lease_until>clock_timestamp(),false),clock_timestamp() FROM mail.outbound_delivery_state WHERE singleton FOR UPDATE`, c.Token, c.Version, c.Cursor).Scan(&ok, &now)
	if err != nil {
		return now, err
	}
	if !ok {
		return now, ErrOutboundDeliveryChanged
	}
	return now, nil
}

// Gaps are historical facts, not permission to join a later queue ID. Facts
// already proven terminal remain facts; pending recipients become unknown.
func gapDeliveryMessages(ctx context.Context, tx *sql.Tx, source, reason string, otherSources bool) error {
	op := "="
	if otherSources {
		op = "<>"
	}
	query := `UPDATE mail.outbound_delivery_recipient r SET state='unknown',reason=$2 FROM mail.outbound_delivery_message m WHERE r.message_id=m.id AND m.source_id` + op + `$1::uuid AND r.state NOT IN('upstream-accepted','local-server-accepted','permanent-failure')`
	if _, err := tx.ExecContext(ctx, query, source, reason); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE mail.outbound_delivery_message SET coverage='gap',reason=$2 WHERE source_id`+op+`$1::uuid`, source, reason)
	return err
}

// The lease, exact cursor and every native fact commit together. A caller that
// loses the commit reply must claim again; it must never retry SMTP submission.
func (s Store) CommitOutboundDelivery(ctx context.Context, c OutboundDeliveryClaim, b OutboundDeliveryBatch) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now, err := lockDeliveryClaim(ctx, tx, c)
	if err != nil {
		return err
	}
	if !validDeliveryBatch(c, b, now) {
		return ErrOutboundDeliveryInvalid
	}
	if b.SourceID != c.SourceID {
		if err = gapDeliveryMessages(ctx, tx, b.SourceID, "native-source-changed", true); err != nil {
			return err
		}
	}
	if b.Coverage == "gap" && b.Reason != "native-source-changed" {
		if err = gapDeliveryMessages(ctx, tx, b.SourceID, b.Reason, false); err != nil {
			return err
		}
	}
	for _, event := range b.Events {
		raw, e := json.Marshal(event)
		if e != nil {
			return ErrOutboundDeliveryInvalid
		}
		result, e := tx.ExecContext(ctx, `INSERT INTO mail.outbound_delivery_event(source_id,sequence,occurrence_id,native_at,kind,payload) VALUES($1,$2,$3,$4,$5,$6::jsonb) ON CONFLICT(source_id,sequence) DO NOTHING`, b.SourceID, event.Sequence, event.OccurrenceID, event.NativeAt, event.Kind, raw)
		if e != nil {
			return e
		}
		n, e := result.RowsAffected()
		if e != nil {
			return e
		}
		if n == 0 {
			var same bool
			if e = tx.QueryRowContext(ctx, `SELECT payload=$3::jsonb FROM mail.outbound_delivery_event WHERE source_id=$1 AND sequence=$2`, b.SourceID, event.Sequence, raw).Scan(&same); e != nil {
				return e
			}
			if !same {
				return ErrOutboundDeliveryChanged
			}
		}
		if err = applyDeliveryEvent(ctx, tx, b.SourceID, event); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE mail.outbound_delivery_state SET source_id=$1,source_started_at=$2,source_started_key=$3,cursor=$4,version=version+1,lease_token=NULL,lease_until=NULL,last_success=clock_timestamp(),last_error='',coverage=$5,gap_reason=$6,has_more=$7 WHERE singleton`, b.SourceID, b.SourceStarted, b.SourceStarted.UTC().Format(time.RFC3339Nano), b.CursorAfter, b.Coverage, b.Reason, b.HasMore)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s Store) FailOutboundDelivery(ctx context.Context, c OutboundDeliveryClaim, reason string) error {
	if reason != "native-read-unavailable" && reason != "native-response-invalid" && reason != "observation-conflict" && reason != "store-unavailable" {
		return ErrOutboundDeliveryInvalid
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = lockDeliveryClaim(ctx, tx, c); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE mail.outbound_delivery_state SET lease_token=NULL,lease_until=NULL,version=version+1,last_error=$1 WHERE singleton`, reason)
	if err != nil {
		return err
	}
	return tx.Commit()
}
