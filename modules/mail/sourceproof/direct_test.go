// TEST_CASES: MAILMOD-T-020, MAILMOD-T-037
package sourceproof

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Controlled values validate types only; they never attest actual public mail.
func directReceiptFixture() DirectReceipt {
	e := nativeEvidenceFixture()
	now := time.Now().UTC()
	pin := e.OriginalBindings[0].Pin
	q := DirectQuery{Schema: "anas.native-direct-canary-query/v1", CanaryID: pin.MailboxID, Mode: DirectExternalEML, Policy: DirectPolicy{Generation: pin.Generation, ConfigurationSHA256: e.ConfigurationSHA256, SMTPHost: "mx.example.net"}, Pin: pin, CreatedAt: now.Add(-10 * time.Second), ExpiresAt: now.Add(time.Minute)}
	q.Raw = []byte(fmt.Sprintf("From: <%s>\r\nTo: <%s>\r\nDate: %s\r\nMessage-Id: <anas-inbound-%s@verification.invalid>\r\nMime-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 7bit\r\nSubject: bounded direct test\r\n\r\nnonce=%s\r\n", pin.Address, pin.Address, q.CreatedAt.Format(time.RFC1123Z), q.CanaryID, strings.Repeat("b", 64)))
	r := DirectReceipt{Schema: "anas.native-direct-stored-receipt/v1", Query: q, QueueID: "QUEUEFIXTURE1", Sequence: 1, AdmissionNonceSHA256: strings.Repeat("a", 64), WireSHA256: strings.Repeat("b", 64), Peer: e.Contracts[0].Peer, ServerTLS: DirectSMTP{Peer: "8.8.8.8", PeerPort: 32000, TLSVersion: "TLSv1.3", Cipher: "TLS_AES_256_GCM_SHA384", CipherBits: 256, ConnectedAt: now.Add(-9 * time.Second), ReceivedAt: now.Add(-5 * time.Second)}, GUID: "fixture-guid", Raw: append([]byte("Received: by controlled-unit\r\n"), q.Raw...), CheckedAt: now.Add(-time.Second)}
	r.RawSHA256 = DirectDigest(r.Raw)
	return r
}
func TestDirectTypedReceiptRequiresExactNativeMIMEAndExternalTLS(t *testing.T) {
	for _, mode := range []string{"complete", "private-peer", "loopback-peer", "link-local-peer", "missing-tls", "weak-tls", "wrong-service", "wrong-pin", "partial-body", "extra-recipient", "expired", "future"} {
		t.Run(mode, func(t *testing.T) {
			r := directReceiptFixture()
			now := time.Now().UTC()
			switch mode {
			case "private-peer":
				r.ServerTLS.Peer = "192.168.1.9"
			case "loopback-peer":
				r.ServerTLS.Peer = "127.0.0.1"
			case "link-local-peer":
				r.ServerTLS.Peer = "169.254.1.2"
			case "missing-tls":
				r.ServerTLS.TLSVersion = ""
			case "weak-tls":
				r.ServerTLS.TLSVersion = "TLSv1.1"
			case "wrong-service":
				r.Peer.Service = "submission/inet"
			case "wrong-pin":
				r.Query.Pin.Address = "other@example.test"
			case "partial-body":
				r.Raw = r.Raw[:len(r.Raw)-3]
				r.RawSHA256 = DirectDigest(r.Raw)
			case "extra-recipient":
				r.Raw = append([]byte("Bcc: other@example.net\r\n"), r.Raw...)
				r.RawSHA256 = DirectDigest(r.Raw)
			case "expired":
				now = r.Query.ExpiresAt
			case "future":
				r.CheckedAt = now.Add(time.Second)
			}
			if r.ValidAt(now) != (mode == "complete") {
				t.Fatal("direct exact receipt gate", mode)
			}
		})
	}
}
func TestDirectRuntimeContinuityNeverRenewsOriginalReceipt(t *testing.T) {
	r := directReceiptFixture()
	q := r.RuntimeQuery()
	now := time.Now().UTC()
	current := DirectRuntimeObservation{Schema: "anas.native-direct-runtime-observation/v1", Query: q, CheckedAt: now}
	if !current.ValidAt(q, now) || current.ValidAt(q, now.Add(61*time.Second)) {
		t.Fatal("runtime freshness")
	}
	changed := q
	changed.Peer.Master.Birth = "201"
	if current.ValidAt(changed, now) {
		t.Fatal("new master inherited old admission")
	}
	changed = q
	changed.Query.Policy.Generation = "20000000-0000-4000-8000-000000000002"
	if current.ValidAt(changed, now) {
		t.Fatal("configuration drift accepted")
	}
	old := r.CheckedAt
	_ = current.ValidAt(q, now)
	if r.CheckedAt != old {
		t.Fatal("read retimestamped historical receipt")
	}
}
func TestDirectPublicChecksEveryAddressAndOriginalExpiry(t *testing.T) {
	now := time.Now().UTC()
	p := DirectPublic{Domain: "example.net", Host: "mx.example.net", MX: []DirectMX{{Host: "mx.example.net", Preference: 10, TTL: 60}}, Addresses: []DirectAddress{{Address: "1.1.1.1", TTL: 60, SMTP: "smtp-greeting", TLS: "verified", CheckedAt: now}}, StartedAt: now.Add(-time.Second), CheckedAt: now, ExpiresAt: now.Add(30 * time.Second)}
	if !p.ValidAt(p.Domain, p.Host, now) || !p.RejectsKnownLocalPeer("1.1.1.1") || !p.RejectsKnownLocalPeer("::ffff:1.1.1.1") {
		t.Fatal("complete original DNS/certificate tuple rejected")
	}
	p.Addresses = append(p.Addresses, DirectAddress{Address: "2606:4700:4700::1111", TTL: 60, SMTP: "smtp-greeting", TLS: "untrusted", CheckedAt: now})
	if p.ValidAt(p.Domain, p.Host, now) {
		t.Fatal("partial address certificate coverage accepted")
	}
	p.Addresses = p.Addresses[:1]
	if p.ValidAt(p.Domain, p.Host, p.ExpiresAt) {
		t.Fatal("expired DNS renewed")
	}
}
