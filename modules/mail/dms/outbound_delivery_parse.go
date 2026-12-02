package dms

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type nativeDeliveryRecord struct {
	queue, login, envelope string
	kind                   string
	at                     time.Time
	event                  OutboundDeliveryEvent
}

var nativeDeliveryBirth = regexp.MustCompile(`^([A-Za-z0-9]{5,64}): client=[^,\r\n]+, sasl_method=(?:XOAUTH2|OAUTHBEARER), sasl_username=(sub_[a-f0-9]{32})@mailboxes\.anas\.invalid$`)
var nativeDeliveryQueuePrefix = regexp.MustCompile(`^([A-Za-z0-9]{5,64}): `)
var nativeDeliveryActive = regexp.MustCompile(`^([A-Za-z0-9]{5,64}): from=<([^>\r\n]*)>, size=[0-9]+, nrcpt=([0-9]+) \(queue active\)$`)
var nativeDeliveryRemoved = regexp.MustCompile(`^([A-Za-z0-9]{5,64}): removed$`)
var nativeDeliveryResult = regexp.MustCompile(`^([A-Za-z0-9]{5,32}): to=<([^>\r\n]*)>, (?:orig_to=<([^>\r\n]*)>, )?relay=[^,\r\n]+, delay=[0-9]+(?:\.[0-9]+)?, delays=[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?, dsn=([245]\.[0-9]{1,3}\.[0-9]{1,3}), status=(sent|deferred|bounced) \((.*)\)$`)
var nativeDeliveryBounce = regexp.MustCompile(`^([A-Za-z0-9]{5,64}): sender non-delivery notification: [A-Za-z0-9]{5,64}$`)

// Only fixed native lifecycle records participate. An inbound DSN, header,
// Message-ID or arbitrary reply text can never create an ownership binding.
func parseNativeDeliveryLine(raw []byte) (nativeDeliveryRecord, bool) {
	var out nativeDeliveryRecord
	if len(raw) == 0 {
		return out, false
	}
	if len(raw) > outboundObservationLineLimit || bytes.ContainsAny(raw, "\x00\r\n") {
		return out, true
	}
	header := nativeLogHeader.FindSubmatch(raw)
	if header == nil {
		return out, true
	}
	at, err := time.Parse(time.RFC3339Nano, string(header[1]))
	if err != nil {
		return out, true
	}
	out.at = at.UTC()
	program, message := string(header[3]), string(header[4])
	if program == "postfix/submission/smtpd" || program == "postfix/submissions/smtpd" {
		if m := nativeDeliveryBirth.FindStringSubmatch(message); m != nil {
			out.queue, out.login, out.kind = m[1], m[2], "birth"
			return out, false
		}
		if m := nativeDeliveryQueuePrefix.FindStringSubmatch(message); m != nil && strings.Contains(message, "client=") {
			out.queue, out.kind = m[1], "unowned-birth"
			return out, false
		}
	}
	if strings.HasPrefix(program, "postfix/") && strings.HasSuffix(program, "/smtpd") {
		if m := nativeDeliveryQueuePrefix.FindStringSubmatch(message); m != nil && strings.Contains(message, "client=") {
			out.queue, out.kind = m[1], "unowned-birth"
		}
		return out, false
	}
	if program == "postfix/qmgr" {
		if m := nativeDeliveryActive.FindStringSubmatch(message); m != nil {
			count, e := strconv.Atoi(m[3])
			if e != nil || count < 1 || count > OutboundDeliveryMaximumRecipients {
				return out, true
			}
			out.queue, out.envelope, out.kind = m[1], m[2], "queued"
			out.event.RecipientCount = count
			return out, false
		}
		if m := nativeDeliveryRemoved.FindStringSubmatch(message); m != nil {
			out.queue, out.kind = m[1], "removed"
			return out, false
		}
		return out, strings.Contains(message, "queue active") || strings.HasSuffix(message, ": removed")
	}
	if program == "postfix/bounce" {
		if m := nativeDeliveryBounce.FindStringSubmatch(message); m != nil {
			out.queue, out.kind = m[1], "bounce-created"
		}
		return out, false
	}
	if program != "postfix/smtp" && program != "postfix/lmtp" {
		return out, strings.HasPrefix(program, "postfix/") && strings.HasSuffix(program, "/smtp")
	}
	m := nativeDeliveryResult.FindStringSubmatch(message)
	if m == nil {
		return out, strings.Contains(message, ", status=")
	}
	if !ValidOutboundDeliveryRecipient(m[2]) || m[3] != "" && !ValidOutboundDeliveryRecipient(m[3]) || strings.Contains(m[6], ">, relay=") {
		return out, true
	}
	out.queue, out.kind = m[1], "result"
	out.event = OutboundDeliveryEvent{NativeAt: out.at, Recipient: m[2], OriginalRecipient: m[3], Category: "native-result-inconsistent", Kind: "unknown-outcome", Classification: "unknown"}
	if program == "postfix/smtp" {
		parsed, gap := parseNativeOutboundLine(raw, 0)
		if parsed == nil {
			return nativeDeliveryRecord{}, true
		}
		out.event.Kind, out.event.Category = parsed.Kind, parsed.Category
		out.event.SMTPCode, out.event.EnhancedStatus, out.event.Classification = parsed.SMTPCode, parsed.EnhancedStatus, parsed.ClassificationSource
		return out, gap
	}
	// A native local LMTP next-hop acceptance is distinct from external SMTP,
	// and neither is proof that a person read a message or an inbox retained it.
	expected := map[string]byte{"sent": '2', "deferred": '4', "bounced": '5'}[m[5]]
	if m[4][0] != expected {
		return out, true
	}
	dsn := m[4]
	out.event.EnhancedStatus, out.event.Classification = &dsn, "native-result"
	switch m[5] {
	case "sent":
		out.event.Kind, out.event.Category = "local-server-accepted", "local-server-accepted"
	case "deferred":
		out.event.Kind, out.event.Category = "temporary-failure", "temporary-rejection"
	case "bounced":
		out.event.Kind, out.event.Category = "permanent-failure", "permanent-rejection"
	}
	return out, false
}
