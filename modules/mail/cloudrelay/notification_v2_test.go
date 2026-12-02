// TEST_CASES: MAILMOD-T-039
package cloudrelay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

type notificationV2Transport func(*http.Request) (*http.Response, error)

func (f notificationV2Transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNotificationV2RelayUsesSameSignedTargetAndDurableHandler(t *testing.T) {
	const src = "11111111-1111-4111-8111-111111111111"
	const gen = "22222222-2222-4222-8222-222222222222"
	cfg := NotificationConfig{Origin: "https://MAIL.example.net:443", SourceID: src, Generation: gen,
		Secret: strings.Repeat("c", 64), Reader: strings.Repeat("a", 64), Control: strings.Repeat("b", 64)}
	notice := Notification{ID: "33333333-3333-4333-8333-333333333333", MessageID: "actual-canary-message", MailboxID: "44444444-4444-4444-8444-444444444444"}
	for _, mode := range []string{"current", "storage-failure", "different-deployment", "redirect", "wrong-generation", "same-request-retry"} {
		t.Run(mode, func(t *testing.T) {
			record := &testRecorder{fail: mode == "storage-failure"}
			wakes, calls := 0, 0
			h := ingress.NotificationHandler{Store: record, Origin: "https://mail.example.net", Sources: map[string]ingress.NotificationSource{src: {Generation: gen, Secret: cfg.Secret}},
				Wake: func(string) {
					if !record.saved {
						t.Error("wake preceded durability")
					}
					wakes++
				}}
			if mode == "different-deployment" {
				h.Origin = "https://other.example.net"
			}
			if mode == "wrong-generation" {
				h.Sources[src] = ingress.NotificationSource{Generation: notice.ID, Secret: cfg.Secret}
			}
			tr := notificationV2Transport(func(r *http.Request) (*http.Response, error) {
				calls++
				raw, err := io.ReadAll(r.Body)
				if err != nil {
					return nil, err
				}
				var payload map[string]string
				if json.Unmarshal(raw, &payload) != nil || payload["schema"] != sourceproof.NotificationSchemaV2 ||
					payload["endpoint"] != r.URL.String() || r.URL.String() != "https://mail.example.net/api/ingress/notify" {
					t.Fatal("signed and actual destination differ")
				}
				if mode == "redirect" {
					return &http.Response{StatusCode: 307, Header: http.Header{"Location": []string{"https://foreign.example.net/api/ingress/notify"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
				}
				r.Body = io.NopCloser(bytes.NewReader(raw))
				// The application sees the proxy's HTTP hop. These attacker values
				// have no authority over the protected deployment destination.
				r.Host = "attacker.example.net"
				r.Header.Set("Forwarded", "proto=http;host=attacker.example.net")
				r.Header.Set("X-Forwarded-Proto", "http")
				r.Header.Set("X-Forwarded-Host", "attacker.example.net")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w.Result(), nil
			})
			n, err := newNotifier(cfg, tr)
			if err != nil {
				t.Fatal(err)
			}
			result := n.Send(context.Background(), notice, time.Now().UTC())
			positive := mode == "current" || mode == "same-request-retry"
			if positive {
				if result.State != "notified" || record.notice.Receipt == nil || wakes != 1 {
					t.Fatal("v2 not durably accepted", result)
				}
				fields, ok := record.notice.Receipt.Fields()
				if !ok || fields.Endpoint != "https://mail.example.net/api/ingress/notify" || fields.MessageID != notice.MessageID || fields.MailboxID != notice.MailboxID {
					t.Fatal("receipt binding lost")
				}
			} else if result.State == "notified" || wakes != 0 {
				t.Fatal("failed notification was acknowledged", mode, result)
			}
			if calls != 1 {
				t.Fatal("redirect or failure replayed a request", calls)
			}
			if mode == "same-request-retry" {
				again := n.Send(context.Background(), notice, time.Now().UTC())
				if again.State != "notified" || calls != 2 || record.notice.MessageID != notice.MessageID {
					t.Fatal("same hint retry changed identity")
				}
			}
		})
	}
}

func TestNotificationV2LegacyHintCannotAcquireEndpointProof(t *testing.T) {
	const src = "11111111-1111-4111-8111-111111111111"
	const gen = "22222222-2222-4222-8222-222222222222"
	now := time.Now().UTC()
	secret := strings.Repeat("c", 64)
	raw := []byte(`{"schema":"anas.mail-notification/v1","source_id":"` + src + `","generation":"` + gen + `","notification_id":"33333333-3333-4333-8333-333333333333","message_id":"legacy-message","mailbox_id":"44444444-4444-4444-8444-444444444444"}`)
	ts := strconv.FormatInt(now.Unix(), 10)
	key, _ := hex.DecodeString(secret)
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(raw)
	record := &testRecorder{}
	h := ingress.NotificationHandler{Store: record, Origin: "https://mail.example.net", Sources: map[string]ingress.NotificationSource{src: {Generation: gen, Secret: secret}}}
	r := httptest.NewRequest(http.MethodPost, "http://internal:8080/api/ingress/notify", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-ANAS-Mail-Time", ts)
	r.Header.Set("X-ANAS-Mail-Signature", hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 202 || record.notice.Receipt != nil {
		t.Fatal("legacy hint lost compatibility or gained proof", w.Code)
	}
	record.fail = true
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "http://internal:8080/api/ingress/notify", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-ANAS-Mail-Time", ts)
	r.Header.Set("X-ANAS-Mail-Signature", hex.EncodeToString(mac.Sum(nil)))
	h.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatal("write failure became accepted", w.Code)
	}
}
