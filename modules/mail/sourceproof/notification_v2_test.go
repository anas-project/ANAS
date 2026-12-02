// TEST_CASES: MAILMOD-T-039
package sourceproof

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

func notificationV2UnitSignature(raw []byte, ts, secret string) string {
	key, _ := hex.DecodeString(secret)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestNotificationV2CanonicalEndpointIsExactHTTPSDestination(t *testing.T) {
	for _, c := range []struct{ origin, want string }{
		{"https://MAIL.example.net:443", "https://mail.example.net/api/ingress/notify"},
		{"https://mail.example.net:8443", "https://mail.example.net:8443/api/ingress/notify"},
		{"https://[2001:db8::1]:443/", "https://[2001:db8::1]/api/ingress/notify"},
		{"http://mail.example.net", ""},
		{"https://user:pass@mail.example.net", ""},
		{"https://mail.example.net/other", ""},
		{"https://mail.example.net?next=foreign", ""},
		{"https://mail.example.net?", ""},
		{"https://mail.example.net/#fragment", ""},
		{"https://mail.example.net:65536", ""},
		{"https://mail.example.net:", ""},
	} {
		t.Run(c.origin, func(t *testing.T) {
			got, err := NotificationEndpoint(c.origin)
			if got != c.want || (err == nil) != (c.want != "") {
				t.Fatal("wrong canonical destination", got, err)
			}
		})
	}
}

func TestNotificationV2ProofRejectsUnsignedOrAmbiguousDestination(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	secret := strings.Repeat("c", 64)
	endpoint := "https://mail.example.net/api/ingress/notify"
	base := notificationWire{NotificationSchemaV2,
		"11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222",
		"33333333-3333-4333-8333-333333333333", "original-canary-message",
		"44444444-4444-4444-8444-444444444444", endpoint}
	for _, mode := range []string{"valid", "host", "port", "path", "scheme", "legacy", "duplicate", "case-folded", "forged-signature", "expired", "future", "zero-import"} {
		t.Run(mode, func(t *testing.T) {
			wire := base
			ts := strconv.FormatInt(now.Unix(), 10)
			switch mode {
			case "host":
				wire.Endpoint = "https://other.example.net/api/ingress/notify"
			case "port":
				wire.Endpoint = "https://mail.example.net:8443/api/ingress/notify"
			case "path":
				wire.Endpoint += "/other"
			case "scheme":
				wire.Endpoint = strings.Replace(endpoint, "https:", "http:", 1)
			case "legacy":
				wire.Schema = "anas.mail-notification/v1"
			case "expired":
				ts = strconv.FormatInt(now.Add(-301*time.Second).Unix(), 10)
			case "future":
				ts = strconv.FormatInt(now.Add(301*time.Second).Unix(), 10)
			}
			raw, _ := json.Marshal(wire)
			if mode == "duplicate" {
				raw = []byte(strings.Replace(string(raw), `"endpoint":`, `"endpoint":"https://other.example.net/api/ingress/notify","endpoint":`, 1))
			}
			if mode == "case-folded" {
				raw = []byte(strings.Replace(string(raw), `"endpoint":`, `"Endpoint":`, 1))
			}
			signature := notificationV2UnitSignature(raw, ts, secret)
			if mode == "forged-signature" {
				signature = strings.Repeat("f", 64)
			}
			if mode == "zero-import" {
				var imported NotificationReceipt
				if err := json.Unmarshal([]byte(`{"verified":true,"endpoint":"`+endpoint+`"}`), &imported); err != nil {
					t.Fatal(err)
				}
				if _, ok := imported.Fields(); ok {
					t.Fatal("JSON imported an authenticated receipt")
				}
				return
			}
			proof, err := AuthenticateNotificationV2(raw, ts, signature, secret, endpoint, now)
			fields, valid := proof.Fields()
			if mode == "valid" {
				sum := sha256.Sum256(raw)
				if err != nil || !valid || fields.Endpoint != endpoint || fields.BodySHA256 != hex.EncodeToString(sum[:]) ||
					fields.MessageID != base.MessageID || fields.SignedAt != now || fields.CheckedAt != now {
					t.Fatal("original signed bytes lost", err)
				}
			} else if err == nil || valid {
				t.Fatal("invalid destination proof accepted", mode)
			}
		})
	}
}
