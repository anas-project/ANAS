package dms

import (
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const OutboundDeliverySchema = "anas.mail-native-delivery/v1"
const OutboundDeliveryBindingSchema = "anas.mail-native-delivery-binding/v1"
const OutboundDeliveryMaximumRecipients = 1000
const OutboundDeliveryMaximumEvents = 200

var deliveryRequestID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var deliveryQueueID = regexp.MustCompile(`^[A-Za-z0-9]{5,64}$`)
var deliverySMTPLogin = regexp.MustCompile(`^sub_[a-f0-9]{32}$`)

// These DTOs are private service evidence. They are never browser responses.
// Recipients are the actual SMTP envelope, not MIME To/Cc/Bcc or a Sent copy.
type OutboundDeliveryBindRequest struct {
	RequestID  string   `json:"request_id"`
	QueueID    string   `json:"queue_id"`
	SMTPLogin  string   `json:"smtp_login"`
	Envelope   string   `json:"envelope"`
	Recipients []string `json:"recipients"`
}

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

func ValidOutboundDeliveryRecipient(value string) bool {
	if value == "" || len(value) > 320 || !utf8.ValidString(value) || strings.ContainsAny(value, "\x00\r\n\t") {
		return false
	}
	a, err := mail.ParseAddress(value)
	return err == nil && a.Name == "" && a.Address == value && strings.Contains(value, "@")
}

func ValidOutboundDeliveryBindRequest(in OutboundDeliveryBindRequest) bool {
	if !deliveryRequestID.MatchString(in.RequestID) || !deliveryQueueID.MatchString(in.QueueID) || in.QueueID == "NOQUEUE" || in.QueueID == "unknown" || in.QueueID == "undef" || !deliverySMTPLogin.MatchString(in.SMTPLogin) || !ValidOutboundDeliveryRecipient(in.Envelope) || len(in.Recipients) < 1 || len(in.Recipients) > OutboundDeliveryMaximumRecipients {
		return false
	}
	for _, value := range in.Recipients {
		if !ValidOutboundDeliveryRecipient(value) {
			return false
		}
	}
	return true
}

// Unknown is a durable authorization record, never a fabricated native queue
// occurrence. Failure to reach this service remains an unavailable observation.
func ValidOutboundDeliveryBinding(out OutboundDeliveryBinding, in OutboundDeliveryBindRequest) bool {
	if !ValidOutboundDeliveryBindRequest(in) || out.Schema != OutboundDeliveryBindingSchema || !outboundObservationUUID(out.SourceID) || out.RequestID != in.RequestID || out.QueueID != in.QueueID || out.SMTPLogin != in.SMTPLogin || out.Envelope != in.Envelope || out.CheckedAt.IsZero() || len(out.Recipients) != len(in.Recipients) {
		return false
	}
	for i := range in.Recipients {
		if in.Recipients[i] != out.Recipients[i] {
			return false
		}
	}
	if out.State == "bound" {
		return out.Reason == "native-birth-bound" && outboundObservationUUID(out.OccurrenceID) && out.NativeBornAt != nil && !out.NativeBornAt.IsZero() && !out.NativeBornAt.After(out.CheckedAt)
	}
	if out.State != "unknown" || out.OccurrenceID != "" || out.NativeBornAt != nil {
		return false
	}
	switch out.Reason {
	case "native-birth-unobserved", "native-queue-reused", "native-auth-mismatch", "native-already-queued", "native-log-backlog", "native-log-unavailable", "native-binding-conflict", "native-tracking-limit":
		return true
	}
	return false
}
