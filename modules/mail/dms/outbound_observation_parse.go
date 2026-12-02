package dms

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// OutboundObservationEvent describes one native SMTP attempt, not one authored
// message or recipient inbox delivery. It deliberately has no address, queue ID,
// peer name, reply text, message content or credential field.
type OutboundObservationEvent struct {
	Offset               int64      `json:"offset"`
	NativeAt             *time.Time `json:"native_at"`
	Kind                 string     `json:"kind"`
	Category             string     `json:"category"`
	SMTPCode             *int       `json:"smtp_code"`
	EnhancedStatus       *string    `json:"enhanced_status"`
	ClassificationSource string     `json:"classification_source"`
}

const outboundObservationLineLimit = 16 << 10

var nativeLogHeader = regexp.MustCompile(`^(\S+) ([^\s]+) ([a-zA-Z0-9_/-]+)(?:\[[0-9]+\])?: (.*)$`)
var nativeSMTPResult = regexp.MustCompile(`^[A-Za-z0-9]{5,32}: to=<[^>\r\n]*>, (?:orig_to=<[^>\r\n]*>, )?relay=[^,\r\n]+, delay=[0-9]+(?:\.[0-9]+)?, delays=[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?/[0-9]+(?:\.[0-9]+)?, dsn=([245]\.[0-9]{1,3}\.[0-9]{1,3}), status=(sent|deferred|bounced) \((.*)\)$`)
var nativePeerReply = regexp.MustCompile(`^host [^\s\[\]]+\[[^\s\[\]]+\] said: ([245][0-9]{2}) (.*) \(in reply to (?:RCPT TO|MAIL FROM|end of DATA|DATA|EHLO|HELO|STARTTLS|AUTH) command\)$`)
var nativeSentReply = regexp.MustCompile(`^([2][0-9]{2}) (.*)$`)
var nativeConnectFailure = regexp.MustCompile(`^connect to [^\s\[\]]+\[[^\s\[\]]+\]:[0-9]+: (?:Connection refused|Connection timed out|Network is unreachable|No route to host)$`)
var nativeDNSFailure = regexp.MustCompile(`^Host or domain name not found\. Name service error for name=[^\s]+ type=(?:A|AAAA|MX): (?:Host not found|Host not found, try again)$`)
var replyEnhancedPrefix = regexp.MustCompile(`^[245]\.[0-9]{1,3}\.[0-9]{1,3} `)

// parseNativeOutboundLine accepts the fixed product's RFC3339 syslog producer
// shape. The boolean marks an unsupported record/layout, which makes coverage
// partial. Other well-formed programs and SMTP progress lines are not outcomes.
// Parse native fields before looking inside the untrusted parenthesized reply;
// a peer cannot override status/DSN by mentioning them in its response text.
func parseNativeOutboundLine(raw []byte, offset int64) (*OutboundObservationEvent, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	if offset < 0 || len(raw) > outboundObservationLineLimit || bytes.ContainsAny(raw, "\x00\r\n") {
		return nil, true
	}
	header := nativeLogHeader.FindSubmatch(raw)
	if header == nil {
		return nil, true
	}
	at, err := time.Parse(time.RFC3339Nano, string(header[1]))
	if err != nil {
		return nil, true
	}
	program := string(header[3])
	if program != "postfix/smtp" {
		if strings.HasPrefix(program, "postfix/") && strings.HasSuffix(program, "/smtp") {
			return nil, true // Unconfigured producer layout, not an inferred route.
		}
		return nil, false
	}
	message := string(header[4])
	parts := nativeSMTPResult.FindStringSubmatch(message)
	if parts == nil {
		return nil, strings.Contains(message, ", status=")
	}
	at = at.UTC()
	event := &OutboundObservationEvent{Offset: offset, NativeAt: &at, Kind: "unknown-outcome", Category: "native-result-inconsistent", ClassificationSource: "unknown"}
	dsn, status, detail := parts[1], parts[2], parts[3]
	// An address is untrusted too: a quoted local part can contain apparent
	// field delimiters. If matching an earlier fake delimiter swallowed the
	// real recipient/relay boundary into the reply, the outcome is ambiguous.
	// Reject that layout instead of counting an injected accepted result.
	if strings.Contains(detail, ">, relay=") {
		return nil, true
	}
	expected := map[string]byte{"sent": '2', "deferred": '4', "bounced": '5'}[status]
	if dsn[0] != expected {
		return event, true
	}
	event.EnhancedStatus = &dsn
	event.ClassificationSource = "native-result"
	switch status {
	case "sent":
		event.Kind, event.Category = "upstream-accepted", "upstream-accepted"
	case "deferred":
		event.Kind, event.Category = "temporary-failure", "temporary-rejection"
	case "bounced":
		event.Kind, event.Category = "permanent-failure", "permanent-rejection"
	}

	// Only an actual supported native SMTP-reply wrapper supplies an SMTP code.
	// The top-level native outcome remains the authority for queued/terminal
	// behavior; an unsupported reply remains the generic native result.
	var response []string
	if status == "sent" {
		response = nativeSentReply.FindStringSubmatch(detail)
	} else {
		response = nativePeerReply.FindStringSubmatch(detail)
	}
	if response != nil {
		code, parseErr := strconv.Atoi(response[1])
		if parseErr == nil && byte('0'+code/100) == expected {
			event.SMTPCode = &code
			if status != "sent" {
				text := replyEnhancedPrefix.ReplaceAllString(response[2], "")
				switch strings.ToLower(strings.TrimSuffix(text, ".")) {
				case "rate limit exceeded", "sending rate limit exceeded":
					event.Category, event.ClassificationSource = "rate-limit-reported", "upstream-reported"
				case "account quota exceeded", "account sending quota exceeded":
					event.Category, event.ClassificationSource = "account-quota-exhausted-reported", "upstream-reported"
				}
			}
		}
	} else if status == "deferred" && (nativeConnectFailure.MatchString(detail) || nativeDNSFailure.MatchString(detail)) {
		event.Category = "connection-failed"
	}
	return event, false
}
