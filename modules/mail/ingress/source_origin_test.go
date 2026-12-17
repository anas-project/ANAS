// TEST_CASES: MAILMOD-T-119
package ingress

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

func originMessageFixture(t *testing.T) (*SourceClient, SourceMessage) {
	t.Helper()
	cfg := SourceConfig{ID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222",
		Origin: "https://source.example.test", Domains: []string{"example.test"}, Token: strings.Repeat("a", 64)}
	client, err := NewSourceClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	now := time.Now().UTC().Add(-time.Minute)
	m := SourceMessage{Metadata: dms.IntakeMetadata{SourceID: cfg.ID, MessageID: "33333333-3333-4333-8333-333333333333",
		MailboxID: "44444444-4444-4444-8444-444444444444", OwnerAnchor: "55555555-5555-4555-8555-555555555555",
		AcceptedAddress: "alice@example.test", ClaimVersion: "66666666-6666-4666-8666-666666666666", EnvelopeFrom: "sender@example.net"},
		Sequence: 1, Bytes: 3, ETag: strings.Repeat("a", 64), ReceivedAt: now}
	binding := store.IngressBinding{SourceID: cfg.ID, Generation: cfg.Generation, Address: m.Metadata.AcceptedAddress,
		MailboxID: m.Metadata.MailboxID, OwnerAnchor: m.Metadata.OwnerAnchor, ClaimVersion: m.Metadata.ClaimVersion}.Key()
	m.Origin = &SourceOrigin{Schema: sourceproof.OriginSchema, Kind: sourceproof.WorkerEmailKind, EntryVersion: sourceproof.WorkerEmailVersion,
		EventID: "77777777-7777-4777-8777-777777777777", ObservedAt: now, RouteRevision: 1, RouteFingerprint: strings.Repeat("b", 64), BindingID: binding}
	return client, m
}
func TestSourceOriginMessageStrictLegacyAndIdentity(t *testing.T) {
	client, message := originMessageFixture(t)
	if !client.validMessage(message) || !sourceOriginRevision(message, 1) {
		t.Fatal("actual bound metadata rejected")
	}
	raw, _ := json.Marshal(message)
	var decoded SourceMessage
	if json.Unmarshal(raw, &decoded) != nil || decoded.Origin == nil || !decoded.Origin.Equal(*message.Origin) {
		t.Fatal("wire lost origin")
	}
	for _, mode := range []string{"null", "duplicate", "folded", "duplicate-target", "folded-target", "unknown", "trailing", "oversize"} {
		t.Run(mode, func(t *testing.T) {
			data := append([]byte(nil), raw...)
			switch mode {
			case "null":
				var fields map[string]json.RawMessage
				json.Unmarshal(raw, &fields)
				fields["origin"] = json.RawMessage("null")
				data, _ = json.Marshal(fields)
			case "duplicate":
				data = append([]byte(`{"origin":null,`), raw[1:]...)
			case "folded":
				data = []byte(strings.Replace(string(raw), `"origin":`, `"Origin":`, 1))
			case "duplicate-target":
				data = []byte(strings.Replace(string(raw), `"mailbox_id":`, `"mailbox_id":"","mailbox_id":`, 1))
			case "folded-target":
				data = []byte(strings.Replace(string(raw), `"mailbox_id":`, `"Mailbox_id":`, 1))
			case "unknown":
				data = append([]byte(`{"ready":true,`), raw[1:]...)
			case "trailing":
				data = append(data, []byte("{}")...)
			case "oversize":
				data = append([]byte("{"+strings.Repeat(" ", 4096)), raw[1:]...)
			}
			if json.Unmarshal(data, &decoded) == nil {
				t.Fatal("ambiguous source wire accepted")
			}
		})
	}
	for _, mode := range []string{"source", "target", "owner", "claim", "address", "generation", "revision", "binding", "repair-time"} {
		t.Run(mode, func(t *testing.T) {
			copy := message
			origin := *message.Origin
			copy.Origin = &origin
			switch mode {
			case "source":
				copy.Metadata.SourceID = client.cfg.Generation
			case "target":
				copy.Metadata.MailboxID = client.cfg.Generation
			case "owner":
				copy.Metadata.OwnerAnchor = client.cfg.Generation
			case "claim":
				copy.Metadata.ClaimVersion = client.cfg.Generation
			case "address":
				copy.Metadata.AcceptedAddress = "other@example.test"
			case "generation":
				other := &SourceClient{cfg: client.cfg}
				other.cfg.Generation = client.cfg.ID
				if other.validMessage(copy) {
					t.Fatal("foreign generation binding accepted")
				}
				return
			case "revision":
				origin.RouteRevision = 2
				if sourceOriginRevision(copy, 1) {
					t.Fatal("future acceptance revision accepted")
				}
				return
			case "binding":
				origin.BindingID = strings.Repeat("f", 64)
			case "repair-time":
				origin.ObservedAt = copy.ReceivedAt.Add(time.Second)
			}
			expected := errSourceTarget
			if mode == "source" || mode == "repair-time" {
				expected = ErrIdentity
			}
			if err := client.messageError(copy); err != expected {
				t.Fatal("incorrect origin failure classification", err)
			}
		})
	}
	message.Origin = nil
	raw, _ = json.Marshal(message)
	if strings.Contains(string(raw), `"origin"`) || json.Unmarshal(raw, &decoded) != nil || decoded.Origin != nil || !client.validMessage(decoded) {
		t.Fatal("legacy source absence no longer usable/unknown")
	}
}
func publicRuntimeFixture() RuntimeSource {
	return RuntimeSource{SourceSpec: SourceSpec{ID: "11111111-1111-4111-8111-111111111111", Generation: "22222222-2222-4222-8222-222222222222",
		Provider: "worker-r2", Mode: "active", Origin: "https://source.example.test", Domains: []string{"example.test"}, CapacityBytes: 1 << 30, DeliveredDays: 7,
		Cloudflare:    &CloudflareRuleSpec{ZoneID: strings.Repeat("c", 32), Worker: "anas-source"},
		PublicIngress: &PublicIngressSpec{AccountID: strings.Repeat("d", 32), WorkerID: strings.Repeat("e", 32), Bucket: "anas-source"}},
		Credentials: SourceCredentials{Reader: strings.Repeat("a", 64), Control: strings.Repeat("b", 64), Routing: strings.Repeat("r", 32), Observation: strings.Repeat("o", 32)}}
}
func TestPublicIngressConfigurationRoleSeparation(t *testing.T) {
	base := publicRuntimeFixture()
	if ValidateSources([]RuntimeSource{base}, nil) != nil {
		t.Fatal("configured observation role rejected")
	}
	descriptions, _ := json.Marshal([]SourceSpec{base.SourceSpec})
	credentials, _ := json.Marshal(map[string]SourceCredentials{base.ID: base.Credentials})
	if _, err := ParseSourceDescriptions(string(descriptions), nil); err != nil {
		t.Fatal("public structure wrongly requires secrets")
	}
	if _, err := ParseSources(string(descriptions), string(credentials), nil); err != nil {
		t.Fatal("full runtime configuration rejected")
	}
	for _, mode := range []string{"missing-role", "same-reader", "same-routing", "unknown-worker", "relay-fields", "wrong-bucket", "unknown-key", "duplicate-key", "folded-key", "null-value"} {
		t.Run(mode, func(t *testing.T) {
			s := base
			p := *base.PublicIngress
			s.PublicIngress = &p
			raw := string(descriptions)
			switch mode {
			case "missing-role":
				s.Credentials.Observation = ""
			case "same-reader":
				s.Credentials.Observation = s.Credentials.Reader
			case "same-routing":
				s.Credentials.Observation = s.Credentials.Routing
			case "unknown-worker":
				s.PublicIngress.WorkerID = "caller"
			case "relay-fields":
				s.PublicIngress.SMTPHost = "mx.example.net"
			case "wrong-bucket":
				s.PublicIngress.Bucket = "../bucket"
			case "unknown-key":
				raw = strings.Replace(raw, `"public_ingress":{`, `"public_ingress":{"ready":true,`, 1)
			case "duplicate-key":
				raw = strings.Replace(raw, `"public_ingress":{`, `"public_ingress":{"worker_id":"caller",`, 1)
			case "folded-key":
				raw = strings.Replace(raw, `"worker_id":`, `"Worker_ID":`, 1)
			case "null-value":
				raw = strings.Replace(raw, `"account_id":"`+base.PublicIngress.AccountID+`"`, `"account_id":null`, 1)
			}
			if strings.HasSuffix(mode, "key") || mode == "null-value" {
				if _, err := ParseSourceDescriptions(raw, nil); err == nil {
					t.Fatal("ambiguous public descriptor accepted")
				}
				return
			}
			if ValidateSources([]RuntimeSource{s}, nil) == nil {
				t.Fatal("cross-role or malformed descriptor accepted")
			}
		})
	}
	legacy := base
	legacy.PublicIngress = nil
	legacy.Credentials.Observation = ""
	if ValidateSources([]RuntimeSource{legacy}, nil) != nil {
		t.Fatal("legacy runtime became invalid")
	}
	observer, err := NewPublicIngressObserver(legacy, "")
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	if observer.dns != nil || observer.provider != nil {
		t.Fatal("unconfigured legacy began public observation")
	}
	other := base
	other.ID = "88888888-8888-4888-8888-888888888888"
	other.Origin = "https://other.example.test"
	other.Mode = "draining"
	other.Credentials.Reader = strings.Repeat("f", 64)
	other.Credentials.Control = strings.Repeat("e", 64)
	other.Credentials.Routing = strings.Repeat("s", 32)
	if ValidateSources([]RuntimeSource{base, other}, nil) == nil {
		t.Fatal("observation credential reused across sources")
	}
}
