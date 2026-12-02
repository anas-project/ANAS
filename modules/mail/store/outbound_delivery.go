package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrOutboundDeliveryInvalid = errors.New("outbound delivery input invalid")
var ErrOutboundDeliveryChanged = errors.New("outbound delivery observation changed")
var ErrOutboundDeliveryBusy = errors.New("outbound delivery observation busy")
var ErrOutboundDeliveryUnavailable = errors.New("outbound delivery observation unavailable")

const OutboundDeliveryMaximumEvents = 200
const OutboundDeliveryMaximumRecipients = 1000

//go:embed outbound_delivery.sql
var outboundDeliverySchema string

// Private native evidence mirrors the dedicated DMS contract. No raw log,
// header, Message-ID, credential value or response text is accepted here.
type OutboundDeliveryBinding struct {
	Schema       string     `json:"schema"`
	SourceID     string     `json:"source_id"`
	OccurrenceID string     `json:"occurrence_id"`
	RequestID    string     `json:"request_id"`
	QueueID      string     `json:"queue_id"`
	SMTPLogin    string     `json:"smtp_login"`
	Envelope     string     `json:"envelope"`
	Recipients   []string   `json:"recipients"`
	NativeBornAt *time.Time `json:"native_born_at"`
	CheckedAt    time.Time  `json:"checked_at"`
	State        string     `json:"state"`
	Reason       string     `json:"reason"`
}

type OutboundDeliveryEvent struct {
	Sequence          int64     `json:"sequence"`
	OccurrenceID      string    `json:"occurrence_id"`
	NativeAt          time.Time `json:"native_at"`
	Kind              string    `json:"kind"`
	Recipient         string    `json:"recipient"`
	OriginalRecipient string    `json:"original_recipient"`
	RecipientCount    int       `json:"recipient_count"`
	Category          string    `json:"category"`
	SMTPCode          *int      `json:"smtp_code"`
	EnhancedStatus    *string   `json:"enhanced_status"`
	Classification    string    `json:"classification"`
}

type OutboundDeliveryBatch struct {
	Schema        string                  `json:"schema"`
	SourceID      string                  `json:"source_id"`
	SourceStarted time.Time               `json:"source_started_at"`
	CursorBefore  string                  `json:"cursor_before"`
	CursorAfter   string                  `json:"cursor_after"`
	CheckedAt     time.Time               `json:"checked_at"`
	Coverage      string                  `json:"coverage"`
	Reason        string                  `json:"reason"`
	HasMore       bool                    `json:"has_more"`
	Events        []OutboundDeliveryEvent `json:"events"`
}

type OutboundDeliveryClaim struct {
	Token, Cursor    string
	Version          int64
	SourceID         string
	SourceStartedKey string
	StartedAt        time.Time
}

type OutboundDeliveryRecipient struct {
	Ordinal        int        `json:"ordinal"`
	Address        string     `json:"address"`
	State          string     `json:"state"`
	Reason         string     `json:"reason"`
	SMTPCode       *int       `json:"smtp_code"`
	EnhancedStatus *string    `json:"enhanced_status"`
	Classification string     `json:"classification"`
	NativeAt       *time.Time `json:"native_at"`
	lastSequence   int64
}

type OutboundDeliveryMessage struct {
	ID               string                      `json:"id"`
	EnvelopeFrom     string                      `json:"envelope_from"`
	AuthorizedAt     time.Time                   `json:"authorized_at"`
	NativeAcceptedAt *time.Time                  `json:"native_accepted_at"`
	NativeRemovedAt  *time.Time                  `json:"native_removed_at"`
	BounceCreatedAt  *time.Time                  `json:"bounce_created_at"`
	Coverage         string                      `json:"coverage"`
	Reason           string                      `json:"reason"`
	Recipients       []OutboundDeliveryRecipient `json:"recipients"`
}

type OutboundDeliveryPage struct {
	Schema      string                    `json:"schema"`
	Records     []OutboundDeliveryMessage `json:"records"`
	Next        string                    `json:"next"`
	LastSuccess *time.Time                `json:"last_success"`
	Observation string                    `json:"observation"`
	Reason      string                    `json:"reason"`
	HasMore     bool                      `json:"has_more"`
}

func deliveryRecipientValid(value string) bool {
	if len(value) < 3 || len(value) > 320 || !utf8.ValidString(value) || strings.ContainsAny(value, "\x00\r\n\t") {
		return false
	}
	a, e := mail.ParseAddress(value)
	return e == nil && a.Name == "" && a.Address == value && strings.Contains(value, "@")
}

func deliveryReason(value string) string {
	switch value {
	case "", "native-birth-bound", "native-birth-unobserved", "native-queue-reused", "native-auth-mismatch", "native-already-queued", "native-log-backlog", "native-log-unavailable", "native-binding-conflict", "native-tracking-limit", "native-birth-observed", "native-queue-accepted", "native-queue-removed", "native-bounce-created", "native-lifecycle-conflict", "native-recipient-count-mismatch", "native-source-changed", "native-event-gap", "native-read-unavailable", "native-response-invalid", "observation-conflict", "store-unavailable", "native-acceptance-unobserved", "duplicate-envelope-recipient", "recipient-expansion-unconfirmed", "recipient-unmapped", "native-result-conflict", "queue-removed-without-result", "upstream-accepted", "local-server-accepted", "temporary-rejection", "permanent-rejection", "connection-failed", "rate-limit-reported", "account-quota-exhausted-reported", "native-result-inconsistent":
		return value
	}
	return "unknown-error"
}

func validDeliveryBinding(g ProtocolIdentity, b OutboundDeliveryBinding, now time.Time) bool {
	if !validGrant(g.Grant) || !anchorPattern.MatchString(g.CredentialID) || b.Schema != "anas.mail-native-delivery-binding/v1" || !anchorPattern.MatchString(b.SourceID) || !submissionRequestPattern.MatchString(b.RequestID) || !queuePattern.MatchString(b.QueueID) || b.QueueID == "NOQUEUE" || b.SMTPLogin != g.SMTPLogin || !deliveryRecipientValid(b.Envelope) || len(b.Recipients) < 1 || len(b.Recipients) > OutboundDeliveryMaximumRecipients || b.CheckedAt.IsZero() || b.CheckedAt.After(now.Add(5*time.Second)) || b.CheckedAt.Before(now.Add(-30*time.Second)) {
		return false
	}
	for _, recipient := range b.Recipients {
		if !deliveryRecipientValid(recipient) {
			return false
		}
	}
	if b.State == "bound" {
		return b.Reason == "native-birth-bound" && anchorPattern.MatchString(b.OccurrenceID) && b.NativeBornAt != nil && !b.NativeBornAt.IsZero() && !b.NativeBornAt.After(b.CheckedAt)
	}
	if b.State != "unknown" || b.OccurrenceID != "" || b.NativeBornAt != nil {
		return false
	}
	switch b.Reason {
	case "native-birth-unobserved", "native-queue-reused", "native-auth-mismatch", "native-already-queued", "native-log-backlog", "native-log-unavailable", "native-binding-conflict", "native-tracking-limit":
		return true
	}
	return false
}

// A second owner-first transaction records only the already committed exact
// authorization and current grant. An uncertain write never authorizes DATA.
// Old smtp_submission rows without this native contract are never backfilled.
func (s Store) RecordOutboundAuthorization(ctx context.Context, g ProtocolIdentity, visibleFrom string, b OutboundDeliveryBinding) error {
	if !validDeliveryBinding(g, b, time.Now().UTC()) {
		return ErrOutboundDeliveryInvalid
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "anas-mail-owner:"+g.Grant.OwnerAnchor); err != nil {
		return err
	}
	current, err := scanProtocol(tx.QueryRowContext(ctx, credentialSelect+` AND c.id=$1 AND c.smtp_login=$2 AND c.expires_at>clock_timestamp() FOR SHARE OF c,s,p,m,a,x`, g.CredentialID, g.SMTPLogin))
	if err != nil || current.Grant != g.Grant {
		return ErrCredentialDenied
	}
	var authorized time.Time
	err = tx.QueryRowContext(ctx, `SELECT accepted_at FROM mail.smtp_submission WHERE request_id=$1 AND queue_id=$2 AND credential_id=$3 AND mailbox_id=$4 AND session_id=$5 AND envelope=$6 AND visible_from=$7`, b.RequestID, b.QueueID, g.CredentialID, g.Grant.MailboxID, g.Grant.SessionID, b.Envelope, visibleFrom).Scan(&authorized)
	if err != nil {
		return ErrCredentialDenied
	}
	// Serialize message registration with the collector's state-first commit.
	// Otherwise an event and its message could both observe the other as not
	// committed yet and permanently miss reduction despite both writes succeeding.
	var statePresent bool
	if err = tx.QueryRowContext(ctx, `SELECT singleton FROM mail.outbound_delivery_state WHERE singleton FOR SHARE`).Scan(&statePresent); err != nil || !statePresent {
		return ErrOutboundDeliveryUnavailable
	}
	raw, _ := json.Marshal(b)
	recipients, _ := json.Marshal(b.Recipients)
	var same bool
	err = tx.QueryRowContext(ctx, `SELECT owner_anchor=$2 AND mailbox_id=$3 AND session_id=$4 AND credential_id=$5 AND authorization_epoch=$6 AND binding=$7::jsonb AND visible_from=$8 FROM mail.outbound_delivery_message WHERE request_id=$1`, b.RequestID, g.Grant.OwnerAnchor, g.Grant.MailboxID, g.Grant.SessionID, g.CredentialID, g.Grant.AuthorizationEpoch, raw, visibleFrom).Scan(&same)
	if err == nil {
		if !same {
			return ErrOutboundDeliveryChanged
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	id, err := mailboxID()
	if err != nil {
		return err
	}
	coverage, reason := "unknown", b.Reason
	if b.State == "bound" {
		coverage, reason = "continuous", "native-acceptance-unobserved"
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO mail.outbound_delivery_message(id,request_id,owner_anchor,mailbox_id,session_id,authorization_epoch,credential_id,smtp_login,queue_id,envelope,visible_from,authorized_at,source_id,occurrence_id,binding_state,binding,recipients,coverage,reason) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NULLIF($14,'')::uuid,$15,$16::jsonb,$17::jsonb,$18,$19)`, id, b.RequestID, g.Grant.OwnerAnchor, g.Grant.MailboxID, g.Grant.SessionID, g.Grant.AuthorizationEpoch, g.CredentialID, g.SMTPLogin, b.QueueID, b.Envelope, visibleFrom, authorized, b.SourceID, b.OccurrenceID, b.State, raw, recipients, coverage, reason)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	for _, address := range b.Recipients {
		counts[address]++
	}
	for n, address := range b.Recipients {
		why := reason
		if counts[address] > 1 {
			why = "duplicate-envelope-recipient"
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO mail.outbound_delivery_recipient(message_id,ordinal,address,state,reason) VALUES($1,$2,$3,'unknown',$4)`, id, n, address, why); err != nil {
			return err
		}
	}
	// Native events may commit between the live binding and this transaction.
	// Replay only already observed facts for this exact opaque occurrence.
	if b.State == "bound" {
		rows, e := tx.QueryContext(ctx, `SELECT payload FROM mail.outbound_delivery_event WHERE source_id=$1 AND occurrence_id=$2 ORDER BY sequence LIMIT 10001`, b.SourceID, b.OccurrenceID)
		if e != nil {
			return e
		}
		events := []OutboundDeliveryEvent{}
		for rows.Next() {
			var value []byte
			var event OutboundDeliveryEvent
			if e = rows.Scan(&value); e != nil || json.Unmarshal(value, &event) != nil {
				rows.Close()
				return ErrOutboundDeliveryInvalid
			}
			events = append(events, event)
		}
		e = rows.Err()
		rows.Close()
		if e != nil || len(events) > 10000 {
			return ErrOutboundDeliveryUnavailable
		}
		for _, event := range events {
			if err = applyDeliveryEvent(ctx, tx, b.SourceID, event); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func deliveryTerminal(state string) bool {
	return state == "upstream-accepted" || state == "local-server-accepted" || state == "permanent-failure"
}

// Reduction never changes native scheduling. Late old retries cannot undo a
// proven terminal result. Conflicting terminal facts remain visible as unknown.
func reduceDeliveryRecipient(old OutboundDeliveryRecipient, event OutboundDeliveryEvent, multiplicity int) OutboundDeliveryRecipient {
	if event.Sequence <= old.lastSequence {
		return old
	}
	out := old
	out.lastSequence = event.Sequence
	if old.Reason == "duplicate-envelope-recipient" || multiplicity != 1 {
		out.State, out.Reason = "unknown", "duplicate-envelope-recipient"
		return out
	}
	if event.Kind == "native-born" || event.Kind == "bounce-created" {
		return out
	}
	if event.Kind == "uncertain" {
		if !deliveryTerminal(old.State) {
			out.State, out.Reason = "unknown", deliveryReason(event.Category)
		}
		return out
	}
	if event.Kind == "removed" {
		if !deliveryTerminal(old.State) {
			out.State, out.Reason = "unknown", "queue-removed-without-result"
		}
		return out
	}
	if event.Kind == "queued" {
		if old.State == "unknown" && old.Reason == "native-acceptance-unobserved" {
			out.State, out.Reason = "queued", "native-queue-accepted"
		}
		return out
	}
	address := event.Recipient
	if event.OriginalRecipient != "" {
		address = event.OriginalRecipient
	}
	if address != old.Address {
		return out
	}
	if event.OriginalRecipient != "" && event.OriginalRecipient != event.Recipient {
		out.State, out.Reason = "unknown", "recipient-expansion-unconfirmed"
		return out
	}
	if old.NativeAt != nil && event.NativeAt.Before(*old.NativeAt) {
		return out
	}
	state := map[string]string{"upstream-accepted": "upstream-accepted", "local-server-accepted": "local-server-accepted", "permanent-failure": "permanent-failure", "temporary-failure": "retrying", "unknown-outcome": "unknown"}[event.Kind]
	if state == "" {
		return out
	}
	if deliveryTerminal(old.State) && old.State != state {
		if state == "retrying" || state == "unknown" {
			return out
		}
		out.State, out.Reason = "unknown", "native-result-conflict"
		return out
	}
	// A prior ambiguity cannot be repaired merely by a later SMTP result.
	if old.State == "unknown" {
		return out
	}
	at := event.NativeAt
	out.State, out.Reason, out.NativeAt = state, deliveryReason(event.Category), &at
	out.SMTPCode, out.EnhancedStatus, out.Classification = event.SMTPCode, event.EnhancedStatus, event.Classification
	return out
}

func applyDeliveryEvent(ctx context.Context, tx *sql.Tx, source string, event OutboundDeliveryEvent) error {
	var id, bindingState string
	var sequence int64
	err := tx.QueryRowContext(ctx, `SELECT id,binding_state,last_sequence FROM mail.outbound_delivery_message WHERE source_id=$1 AND occurrence_id=$2 FOR UPDATE`, source, event.OccurrenceID).Scan(&id, &bindingState, &sequence)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || bindingState != "bound" {
		return err
	}
	if event.Sequence <= sequence {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT ordinal,address,state,reason,smtp_code,enhanced_status,classification,native_at,last_sequence FROM mail.outbound_delivery_recipient WHERE message_id=$1 ORDER BY ordinal FOR UPDATE`, id)
	if err != nil {
		return err
	}
	recipients := []OutboundDeliveryRecipient{}
	counts := map[string]int{}
	for rows.Next() {
		var v OutboundDeliveryRecipient
		if err = rows.Scan(&v.Ordinal, &v.Address, &v.State, &v.Reason, &v.SMTPCode, &v.EnhancedStatus, &v.Classification, &v.NativeAt, &v.lastSequence); err != nil {
			rows.Close()
			return err
		}
		recipients = append(recipients, v)
		counts[v.Address]++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, old := range recipients {
		v := reduceDeliveryRecipient(old, event, counts[old.Address])
		_, err = tx.ExecContext(ctx, `UPDATE mail.outbound_delivery_recipient SET state=$3,reason=$4,smtp_code=$5,enhanced_status=$6,classification=$7,native_at=$8,last_sequence=$9 WHERE message_id=$1 AND ordinal=$2`, id, v.Ordinal, v.State, v.Reason, v.SMTPCode, v.EnhancedStatus, v.Classification, v.NativeAt, v.lastSequence)
		if err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE mail.outbound_delivery_message SET last_sequence=$2,native_accepted_at=CASE WHEN $3='queued' THEN COALESCE(native_accepted_at,$4) ELSE native_accepted_at END,native_removed_at=CASE WHEN $3='removed' THEN COALESCE(native_removed_at,$4) ELSE native_removed_at END,bounce_created_at=CASE WHEN $3='bounce-created' THEN COALESCE(bounce_created_at,$4) ELSE bounce_created_at END,coverage=CASE WHEN $3='uncertain' THEN 'gap' ELSE coverage END,reason=CASE WHEN $3='uncertain' THEN $5 WHEN $3='queued' AND coverage='continuous' THEN 'native-queue-accepted' ELSE reason END WHERE id=$1`, id, event.Sequence, event.Kind, event.NativeAt, deliveryReason(event.Category))
	return err
}

func parseDeliveryStoreCursor(value string) (string, int64, bool) {
	if value == "" {
		return "", 0, true
	}
	parts := strings.Split(value, ":")
	if len(parts) != 3 || parts[0] != "delivery1" || !anchorPattern.MatchString(parts[1]) {
		return "", 0, false
	}
	n, e := strconv.ParseInt(parts[2], 10, 64)
	return parts[1], n, e == nil && n >= 0 && n < 9007199254740991 && strconv.FormatInt(n, 10) == parts[2]
}
