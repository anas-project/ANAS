// TEST_CASES: MAILMOD-T-005 MAILMOD-T-115
package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

func receiverStoreFixture(t *testing.T) (SetupReceiverClaim, SetupReceiverObservation, OutboundDeliveryProof, application.MailVerificationBindingResult, application.MailVerificationBindingResult) {
	t.Helper()
	d := canaryTestDispatch(t)
	now := d.StartedAt
	c := SetupReceiverClaim{Host: d.Host, Target: d.Target, Material: d.Material,
		Lookup: OutboundDeliveryProofLookup{CredentialID: d.CredentialID, RequestID: "receiver-fixture-request", OwnerAnchor: d.Grant.OwnerAnchor, MailboxID: d.Grant.MailboxID, SessionID: d.Grant.SessionID, AuthorizationEpoch: d.Grant.AuthorizationEpoch, Envelope: d.Material.Sender, VisibleFrom: d.Material.Sender, Recipient: d.Material.Recipient}, PreparedAt: now, Deadline: *d.Host.BindingExpiresAt}
	c.Host.Lease = ""
	c.Host.LeaseUntil = time.Time{}
	o := SetupReceiverObservation{Host: "receiver.example.net", Account: "owned@example.net", Mailbox: "INBOX", Peer: netip.MustParseAddr("1.1.1.1"), UIDValidity: 11, UID: 27,
		StartedAt: now.Add(2 * time.Second), CheckedAt: now.Add(3 * time.Second), TLSVerified: true, ReadOnly: true, FullMessage: true, StableMailbox: true,
		Raw: append([]byte("Received: by independent receiver; fixture\r\n"), d.Material.Raw...)}
	accepted, upstream := now, now.Add(time.Second)
	p := OutboundDeliveryProof{Found: true, Association: "bound", SourceID: "90000000-0000-4000-8000-000000000009", OccurrenceID: "a0000000-0000-4000-8000-00000000000a", Coverage: "continuous", NativeAcceptedAt: &accepted,
		Recipient: OutboundDeliveryRecipient{Ordinal: 0, Address: d.Material.Recipient, State: "upstream-accepted", NativeAt: &upstream}}
	before := verificationTestResult(now.Add(time.Second))
	before.Binding = c.Host.Binding
	before.Receipt = c.Host.Receipt
	before.ExpiresAt = c.Host.BindingExpiresAt
	after := before
	after.CheckedAt = o.CheckedAt.Add(time.Second)
	return c, o, p, before, after
}

func TestSetupReceiverRelayEncoding(t *testing.T) {
	c, _, _, _, _ := receiverStoreFixture(t)
	m := c.Material
	original := string(m.Raw)
	stamp := m.CreatedAt.UTC().Format(time.RFC1123Z)
	sent := m.CreatedAt.UTC().Add(30 * time.Second).Format(time.RFC1123Z)
	originalID := strings.Split(strings.Split(original, "Message-ID: ")[1], "\r\n")[0]
	relay := strings.NewReplacer(originalID, "<relay-01@example.net>", stamp, sent,
		"charset=us-ascii", `charset="utf-8"`, "7bit", "quoted-printable",
		m.Nonce, m.Nonce[:50]+"=\r\n"+m.Nonce[50:]).Replace(original)
	if !SetupReceiverMessageMatches(m, []byte(relay)) {
		t.Fatal("relay wrapping with identical decoded bytes rejected")
	}
	for name, changed := range map[string]string{
		"original ID":        strings.Replace(relay, "<relay-01@example.net>", originalID, 1),
		"late date":          strings.Replace(relay, sent, m.CreatedAt.UTC().Add(time.Hour).Format(time.RFC1123Z), 1),
		"early date":         strings.Replace(relay, sent, m.CreatedAt.UTC().Add(-time.Minute).Format(time.RFC1123Z), 1),
		"duplicate date":     "Date: " + stamp + "\r\n" + relay,
		"duplicate encoding": "Content-Transfer-Encoding: quoted-printable\r\n" + relay,
		"wrong nonce":        strings.Replace(relay, "=\r\n", "=41", 1),
		"wrong media":        strings.Replace(relay, "text/plain", "text/html", 1),
		"extra body":         relay + "extra",
	} {
		if SetupReceiverMessageMatches(m, []byte(changed)) {
			t.Error("accepted modified relay", name)
		}
	}
}

func TestSetupReceiverRequiresWholeOriginalMIMEAndUniqueHeaders(t *testing.T) {
	c, o, _, _, _ := receiverStoreFixture(t)
	if !SetupReceiverMessageMatches(c.Material, o.Raw) {
		t.Fatal("original full MIME with transport headers rejected")
	}
	start := bytes.Index(o.Raw, []byte("Message-ID: "))
	end := start + bytes.Index(o.Raw[start:], []byte("\r\n")) + 2
	withID := func(header string) []byte {
		return bytes.Replace(o.Raw, o.Raw[start:end], []byte(header), 1)
	}
	for _, id := range []string{"<12345678-1234-4234-8234-123456789abc@mail.example.net>", "<010601-test-000000@ap-northeast-1.amazonses.com>"} {
		if !SetupReceiverMessageMatches(c.Material, withID("Message-ID: "+id+"\r\n")) {
			t.Fatal("relay ID rejected", id)
		}
	}
	for _, tc := range []struct {
		name string
		raw  []byte
	}{
		{"nonce-changed", bytes.Replace(o.Raw, []byte("Verification nonce: "+c.Material.Nonce), []byte("Verification nonce: "+strings.Repeat("f", 64)), 1)},
		{"recipient-changed", bytes.Replace(o.Raw, []byte("To: "+c.Material.Recipient), []byte("To: different@example.net"), 1)},
		{"subject-changed", bytes.Replace(o.Raw, []byte("Subject: ANAS mail verification"), []byte("Subject: another message"), 1)},
		{"message-id-missing", withID("")},
		{"message-id-invalid", withID("Message-ID: invalid\r\n")},
		{"message-id-conflict", withID("Message-ID: <anas-verification.other@example.net>\r\n")},
		{"message-id-duplicate", append([]byte("Message-ID: <second@example.net>\r\n"), o.Raw...)},
		{"recipient-duplicate", append([]byte("To: "+c.Material.Recipient+"\r\n"), o.Raw...)},
		{"cc-added", append([]byte("Cc: other@example.net\r\n"), o.Raw...)},
		{"body-short", o.Raw[:len(o.Raw)-2]},
		{"body-appended", append(append([]byte(nil), o.Raw...), []byte("changed\r\n")...)},
		{"hash-only", []byte(c.Material.SHA256)},
		{"too-large", bytes.Repeat([]byte("x"), SetupReceiverMaximumBytes+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if SetupReceiverMessageMatches(c.Material, tc.raw) {
				t.Fatal("changed receiver content accepted")
			}
		})
	}
}

func TestSetupReceiverRejectsLocalOrIncompleteObservation(t *testing.T) {
	for _, mode := range []string{"complete", "local-peer", "mail-origin", "source-origin", "uid-zero", "uidvalidity-zero", "tls", "read-only", "full-message", "stable-mailbox", "before-prepared", "after-deadline", "over-budget", "future"} {
		t.Run(mode, func(t *testing.T) {
			c, o, _, _, _ := receiverStoreFixture(t)
			now := o.CheckedAt
			switch mode {
			case "local-peer":
				o.Peer = netip.MustParseAddr("127.0.0.1")
			case "mail-origin":
				c.Host.Binding.MailOrigin = "https://receiver.example.net"
			case "source-origin":
				_, _, _, binding := readinessGateFixture()
				c.Host.Binding = binding
				c.Host.Binding.Sources[0].Origin = "https://receiver.example.net"
			case "uid-zero":
				o.UID = 0
			case "uidvalidity-zero":
				o.UIDValidity = 0
			case "tls":
				o.TLSVerified = false
			case "read-only":
				o.ReadOnly = false
			case "full-message":
				o.FullMessage = false
			case "stable-mailbox":
				o.StableMailbox = false
			case "before-prepared":
				o.StartedAt = c.PreparedAt.Add(-time.Second)
			case "after-deadline":
				now = c.Deadline
			case "over-budget":
				o.CheckedAt = o.StartedAt.Add(SetupReceiverObservationTimeout + time.Nanosecond)
				now = o.CheckedAt
			case "future":
				now = o.CheckedAt.Add(-time.Nanosecond)
			}
			if ValidSetupReceiverObservation(c, o, now) != (mode == "complete") {
				t.Fatal("receiver observation boundary", mode)
			}
		})
	}
}

func TestSetupReceiverNeedsExactNativeAssociationInAdditionToReceiverBytes(t *testing.T) {
	for _, mode := range []string{"exact", "not-found", "unbound", "gap", "native-only", "different-recipient", "different-ordinal", "bounce", "future-native", "before-original"} {
		t.Run(mode, func(t *testing.T) {
			c, o, p, _, _ := receiverStoreFixture(t)
			switch mode {
			case "not-found":
				p.Found = false
			case "unbound":
				p.Association = "unmatched"
			case "gap":
				p.Coverage = "gap"
			case "native-only":
				p.Recipient.State = "native-accepted"
			case "different-recipient":
				p.Recipient.Address = "other@example.net"
			case "different-ordinal":
				p.Recipient.Ordinal = 1
			case "bounce":
				at := o.CheckedAt
				p.BounceCreatedAt = &at
			case "future-native":
				at := o.CheckedAt.Add(time.Second)
				p.Recipient.NativeAt = &at
			case "before-original":
				at := c.Material.CreatedAt.Add(-time.Second)
				p.NativeAcceptedAt = &at
			}
			if SetupReceiverNativeProofCurrent(c, p, o.CheckedAt) != (mode == "exact") {
				t.Fatal("native-only or wrong association accepted", mode)
			}
		})
	}
}

func TestSetupReceiverHistoricalRecordKeepsOriginalBindingAndDeadline(t *testing.T) {
	for _, mode := range []string{"exact", "renewed-deadline", "changed-config", "changed-native-occurrence", "changed-before", "changed-after", "reordered-observation", "changed-bytes", "private-receipt", "extended-host-expiry"} {
		t.Run(mode, func(t *testing.T) {
			c, o, p, before, after := receiverStoreFixture(t)
			r := receiverRecord(c, o, p, before, after)
			switch mode {
			case "renewed-deadline":
				r.Deadline = r.Deadline.Add(time.Second)
			case "changed-config":
				changed := *c.Host.Binding
				changed.DesiredConfigVersion = "cfgv-" + strings.Repeat("e", 64)
				c.Host.Binding = &changed
			case "changed-native-occurrence":
				p.OccurrenceID = "b0000000-0000-4000-8000-00000000000b"
			case "changed-before":
				r.Before.State = "unknown"
			case "changed-after":
				r.After.Reason = "binding_unavailable"
			case "reordered-observation":
				r.After.CheckedAt = r.StartedAt.Add(-time.Second)
			case "changed-bytes":
				r.Raw = append(r.Raw, 'x')
			case "private-receipt":
				r.Before.Receipt = c.Host.Receipt
			case "extended-host-expiry":
				at := r.Deadline.Add(time.Second)
				r.After.ExpiresAt = &at
			}
			// A later read reuses the original receiver time, not an expired human
			// receipt as new authority. Publication freshness is checked separately.
			c.PreparedAt = c.Deadline.Add(time.Hour)
			if receiverRecordValid(c, r, p) != (mode == "exact") {
				t.Fatal("historical receiver binding invalid", mode)
			}
		})
	}
}

func TestSetupReceiverPrivateProjectionAndPersistedRecordOmitAuthorizationSecrets(t *testing.T) {
	c, o, p, before, after := receiverStoreFixture(t)
	for _, v := range []any{c, o} {
		raw, err := json.Marshal(v)
		if err != nil || string(raw) != "{}" {
			t.Fatal("private receiver projection serialized")
		}
		printed := fmt.Sprintf("%#v %v", v, v)
		for _, secret := range []string{c.Host.Receipt, c.Material.Nonce, c.Material.SHA256, c.Lookup.CredentialID, o.Account} {
			if strings.Contains(printed, secret) {
				t.Fatal("private receiver formatter exposed material")
			}
		}
	}
	raw, err := json.Marshal(receiverRecord(c, o, p, before, after))
	if err != nil || bytes.Contains(raw, []byte(c.Host.Receipt)) {
		t.Fatal("human authorization receipt persisted in receiver record")
	}
}
