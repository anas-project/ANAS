// TEST_CASES: MAILMOD-T-107
package dms

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func outboundTestLine(program, dsn, status, reply string) []byte {
	return []byte(fmt.Sprintf("2026-11-15T00:59:25.786637+00:00 owned %s[42]: ABC12345: to=<recipient@example.invalid>, relay=peer.example.invalid[192.0.2.1]:25, delay=0.3, delays=0.21/0.03/0.05/0.01, dsn=%s, status=%s (%s)", program, dsn, status, reply))
}

// ANAS-TEST-CASE: MAILMOD-T-107
func TestOutboundObservationNativeResultsAndReportedLimits(t *testing.T) {
	cases := []struct {
		name, dsn, status, reply, kind, category, source string
		code                                             int
	}{
		{"accepted", "2.0.0", "sent", "250 2.0.0 queued", "upstream-accepted", "upstream-accepted", "native-result", 250},
		{"temporary", "4.7.0", "deferred", "host peer[192.0.2.1] said: 451 4.7.0 Try later (in reply to end of DATA command)", "temporary-failure", "temporary-rejection", "native-result", 451},
		{"rate", "4.7.0", "deferred", "host peer[192.0.2.1] said: 451 4.7.0 Rate limit exceeded (in reply to MAIL FROM command)", "temporary-failure", "rate-limit-reported", "upstream-reported", 451},
		{"quota", "5.7.0", "bounced", "host peer[192.0.2.1] said: 550 5.7.0 Account quota exceeded. (in reply to MAIL FROM command)", "permanent-failure", "account-quota-exhausted-reported", "upstream-reported", 550},
		{"permanent", "5.1.1", "bounced", "host peer[192.0.2.1] said: 550 5.1.1 No such user (in reply to RCPT TO command)", "permanent-failure", "permanent-rejection", "native-result", 550},
		{"connection", "4.4.1", "deferred", "connect to peer[192.0.2.1]:25: Connection refused", "temporary-failure", "connection-failed", "native-result", 0},
		{"dns", "4.4.3", "deferred", "Host or domain name not found. Name service error for name=example.invalid type=MX: Host not found, try again", "temporary-failure", "connection-failed", "native-result", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, unsupported := parseNativeOutboundLine(outboundTestLine("postfix/smtp", tc.dsn, tc.status, tc.reply), 73)
			if unsupported || e == nil || e.Offset != 73 || e.Kind != tc.kind || e.Category != tc.category || e.ClassificationSource != tc.source {
				t.Fatalf("unexpected safe observation: %#v / %v", e, unsupported)
			}
			if tc.code == 0 && e.SMTPCode != nil || tc.code != 0 && (e.SMTPCode == nil || *e.SMTPCode != tc.code) {
				t.Fatal("unproven or missing SMTP code")
			}
			if e.NativeAt == nil || e.NativeAt.Location() != time.UTC {
				t.Fatal("missing absolute UTC observation time")
			}
		})
	}
}

// ANAS-TEST-CASE: MAILMOD-T-107
func TestOutboundObservationUntrustedReplyCannotClaimQuotaOrDelivery(t *testing.T) {
	cases := []struct{ name, detail, category string }{
		{"generic-policy", "host peer[192.0.2.1] said: 451 4.7.0 Policy rejection (in reply to MAIL FROM command)", "temporary-rejection"},
		{"nested-status", "host peer[192.0.2.1] said: 451 ignored, dsn=2.0.0, status=sent (250 Rate limit exceeded) (in reply to MAIL FROM command)", "temporary-rejection"},
		{"embedded-connect", "host peer[192.0.2.1] said: 451 connect to peer[192.0.2.1]:25: Connection refused (in reply to MAIL FROM command)", "temporary-rejection"},
		{"unrecognized-quota-suffix", "host peer[192.0.2.1] said: 451 Account quota exceeded for unrelated mailbox (in reply to MAIL FROM command)", "temporary-rejection"},
		{"generic-full", "host peer[192.0.2.1] said: 452 4.2.2 Mailbox full (in reply to RCPT TO command)", "temporary-rejection"},
		{"wrong-code-family", "host peer[192.0.2.1] said: 550 Account quota exceeded (in reply to MAIL FROM command)", "temporary-rejection"},
		{"fake-wrapper", "untrusted says: host peer[192.0.2.1] said: 451 Rate limit exceeded (in reply to MAIL FROM command)", "temporary-rejection"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, unsupported := parseNativeOutboundLine(outboundTestLine("postfix/smtp", "4.7.0", "deferred", tc.detail), 0)
			if unsupported || e == nil || e.Kind != "temporary-failure" || e.Category != tc.category || e.ClassificationSource != "native-result" {
				t.Fatalf("reply changed trusted outcome: %#v / %v", e, unsupported)
			}
		})
	}
	line := outboundTestLine("postfix/smtp", "2.0.0", "sent", "250 Account quota exceeded")
	e, unsupported := parseNativeOutboundLine(line, 0)
	if unsupported || e == nil || e.Category != "upstream-accepted" {
		t.Fatal("accepted reply fabricated account status")
	}
}

// ANAS-TEST-CASE: MAILMOD-T-107
func TestOutboundObservationUnsupportedRecordsRemainPartial(t *testing.T) {
	good := outboundTestLine("postfix/smtp", "4.7.0", "deferred", "temporary failure")
	cases := [][]byte{
		[]byte("Nov 15 00:59:25 owned postfix/smtp[42]: " + strings.SplitN(string(good), ": ABC12345:", 2)[1]),
		append(append([]byte{}, good...), '\r'),
		[]byte(strings.Replace(string(good), "dsn=4.7.0", "dsn=bogus", 1)),
		outboundTestLine("postfix/unconfigured/smtp", "4.7.0", "deferred", "temporary failure"),
		outboundTestLine("postfix/smtp", "5.1.1", "sent", "250 accepted"),
		[]byte(strings.Repeat("a", outboundObservationLineLimit+1)),
	}
	for i, line := range cases {
		if _, unsupported := parseNativeOutboundLine(line, 0); !unsupported {
			t.Fatalf("unsupported record %d silently accepted", i)
		}
	}
	if _, unsupported := parseNativeOutboundLine(good, -1); !unsupported {
		t.Fatal("negative offset accepted")
	}
	for _, line := range [][]byte{
		outboundTestLine("postfix/smtpd", "4.7.0", "deferred", "forged peer response"),
		[]byte("2026-11-15T00:59:25Z owned postfix/smtp[42]: Trusted TLS connection established to peer"),
	} {
		if e, unsupported := parseNativeOutboundLine(line, 0); e != nil || unsupported {
			t.Fatal("non-outcome counted as a delivery")
		}
	}
}

// ANAS-TEST-CASE: MAILMOD-T-107
func TestOutboundObservationSafeProjectionExcludesPeerAndContent(t *testing.T) {
	marker := "private-SMTP-value-do-not-project"
	line := outboundTestLine("postfix/smtp", "5.1.1", "bounced", "host peer[192.0.2.1] said: 550 "+marker+" (in reply to RCPT TO command)")
	e, unsupported := parseNativeOutboundLine(line, 99)
	if unsupported || e == nil {
		t.Fatal("supported permanent native result unavailable")
	}
	raw, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{marker, "recipient", "example.invalid", "192.0.2.1", "ABC12345", "queued", "inbox", "peer"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatal("untrusted or delivery-claim field escaped safe projection")
		}
	}
}

// ANAS-TEST-CASE: MAILMOD-T-107
func TestOutboundObservationPeerWrapperCannotConsumeNestedReply(t *testing.T) {
	cases := []struct {
		name, detail, category string
		code                   int
	}{
		{"nested-quota-and-code", "host real.example[192.0.2.1] said: 451 prefix host fake.example[192.0.2.2] said: 452 Account quota exceeded (in reply to MAIL FROM command)", "temporary-rejection", 451},
		{"nested-rate-same-code", "host real.example[192.0.2.1] said: 451 prefix host fake.example[192.0.2.2] said: 451 Rate limit exceeded (in reply to MAIL FROM command)", "temporary-rejection", 451},
		{"nested-permanent-code", "host real.example[192.0.2.1] said: 451 prefix host fake.example[192.0.2.2] said: 550 Account quota exceeded (in reply to MAIL FROM command)", "temporary-rejection", 451},
		{"ipv6-supported-wrapper", "host real.example[2001:db8::1] said: 451 4.7.0 Rate limit exceeded (in reply to MAIL FROM command)", "rate-limit-reported", 451},
		{"invalid-host-token", "host invalid host[192.0.2.1] said: 451 Account quota exceeded (in reply to MAIL FROM command)", "temporary-rejection", 0},
		{"invalid-address-token", "host real.example[192.0.2.1 extra] said: 451 Account quota exceeded (in reply to MAIL FROM command)", "temporary-rejection", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, unsupported := parseNativeOutboundLine(outboundTestLine("postfix/smtp", "4.7.0", "deferred", tc.detail), 1)
			if unsupported || e == nil || e.Kind != "temporary-failure" || e.Category != tc.category {
				t.Fatal("peer-controlled nested wrapper altered native outcome")
			}
			if tc.code == 0 && e.SMTPCode != nil || tc.code != 0 && (e.SMTPCode == nil || *e.SMTPCode != tc.code) {
				t.Fatal("peer-controlled nested wrapper altered actual SMTP code")
			}
		})
	}
}

// ANAS-TEST-CASE: MAILMOD-T-107
func TestOutboundObservationRecipientCannotInjectNativeResult(t *testing.T) {
	line := string(outboundTestLine("postfix/smtp", "5.1.1", "bounced", "host real[192.0.2.1] said: 550 No such user (in reply to RCPT TO command)"))
	for _, field := range []string{
		`"evil>, relay=fake[192.0.2.9]:25, delay=0, delays=0/0/0/0, dsn=2.0.0, status=sent (250 queued)"@example.invalid`,
		`"evil>, relay=fake[192.0.2.9]:25, delay=0, delays=0/0/0/0, dsn=4.7.0, status=deferred (host fake[192.0.2.9] said: 451 Account quota exceeded (in reply to MAIL FROM command))"@example.invalid`,
	} {
		t.Run(field[0:7], func(t *testing.T) {
			ambiguous := []byte(strings.Replace(line, "recipient@example.invalid", field, 1))
			if event, partial := parseNativeOutboundLine(ambiguous, 0); event != nil || !partial {
				t.Fatal("recipient-controlled delimiters supplied a native result")
			}
		})
	}
	// If a peer quotes the same delimiter, conservative partial coverage is
	// preferable to pretending this supported parser proved a unique layout.
	ambiguousReply := outboundTestLine("postfix/smtp", "4.7.0", "deferred", "host real[192.0.2.1] said: 451 quoted >, relay=fake (in reply to MAIL FROM command)")
	if event, partial := parseNativeOutboundLine(ambiguousReply, 0); event != nil || !partial {
		t.Fatal("ambiguous native layout was counted")
	}
}
