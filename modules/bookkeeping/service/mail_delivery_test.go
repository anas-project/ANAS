// TEST_CASES: MAILACCESS-T-013
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
	"github.com/anas-project/ANAS/modules/mail/access"
)

type receiverTestStore struct {
	*fakeStore
	deliveryRepository
	received []access.Event
	reject   bool
}

func (s *receiverTestStore) EnqueueMail(_ context.Context, e access.Event) error {
	if s.reject {
		return ledger.ErrUnauthorized
	}
	s.received = append(s.received, e)
	return nil
}
func receiverEvent() access.Event {
	return access.Event{Version: access.Version, ProviderID: "11111111-1111-4111-8111-111111111111", ApplicationID: "22222222-2222-4222-8222-222222222222", SubscriptionID: "33333333-3333-4333-8333-333333333333", AuthorizationVersion: 1, IdentityDomain: "ldap-dn:dc=example,dc=test", OwnerAnchor: "44444444-4444-4444-8444-444444444444", MailboxID: "55555555-5555-4555-8555-555555555555", MessageID: "66666666-6666-4666-8666-666666666666", EventID: "77777777-7777-4777-8777-777777777777", Sequence: 1, Mode: "notification", ContentStatus: "pending_fetch"}
}
func TestReceiverRejectsInvalidSignatureTargetIdentityAndMissingBinding(t *testing.T) {
	pub, private, _ := ed25519.GenerateKey(rand.Reader)
	e := receiverEvent()
	var denied atomic.Bool
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		app, secret, ok := r.BasicAuth()
		if r.URL.Path != "/api/mail/v1/discovery" && (!ok || app != e.ApplicationID || secret != "mwa_"+strings.Repeat("a", 64)) {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/mail/v1/discovery":
			json.NewEncoder(w).Encode(map[string]any{"api_version": "anas.mail/v1", "event_version": access.Version, "contract": "mail_access", "provider_id": e.ProviderID, "identity_domain": e.IdentityDomain, "base_url": "https://" + r.Host + "/api/mail/v1", "configuration_url": "https://" + r.Host + "/mail-access/settings", "capabilities": map[string]bool{"identity_binding": true, "subscription_configuration": true, "content": true, "webhooks": true, "pagination": true}, "configuration_interfaces": []string{"message_content", "attachments", "raw_mime", "pagination"}})
		case "/api/mail/v1/application/signing-keys":
			json.NewEncoder(w).Encode(map[string]any{"provider_id": e.ProviderID, "application_id": e.ApplicationID, "keys": map[string]string{access.KeyID(pub): base64.RawURLEncoding.EncodeToString(pub)}})
		case access.EventPath(e.SubscriptionID, e.EventID) + "/status":
			if denied.Load() {
				w.WriteHeader(403)
				return
			}
			json.NewEncoder(w).Encode(e)
		default:
			w.WriteHeader(404)
		}
	}))
	defer provider.Close()
	s := &receiverTestStore{fakeStore: &fakeStore{}}
	c := Config{URL: "https://bookkeeping.example", ANAS: true, MailAccess: &MailAccessConfig{BaseURL: provider.URL + "/api/mail/v1", ApplicationID: e.ApplicationID, ApplicationSecret: "mwa_" + strings.Repeat("a", 64), IdentityDomain: e.IdentityDomain}}
	h := newHandler(c, s, nil).(*handler)
	h.mailClient = provider.Client()
	call := func(event access.Event, target string, stamp time.Time, change func(*http.Request)) int {
		raw, _ := json.Marshal(event)
		r := httptest.NewRequest("POST", c.URL+"/api/mail/webhook", strings.NewReader(string(raw)))
		r.Header.Set("Content-Type", "application/json")
		if err := access.Sign(r.Header, target, "88888888-8888-4888-8888-888888888888", stamp, private, raw); err != nil {
			t.Fatal(err)
		}
		if change != nil {
			change(r)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	target := c.URL + "/api/mail/webhook"
	now := time.Now()
	if status := call(e, target, now, nil); status != 202 || len(s.received) != 1 {
		t.Fatal("durable receiver did not accept valid delivery", status)
	}
	for _, check := range []struct {
		target string
		stamp  time.Time
		change func(*http.Request)
	}{{target + "/other", now, nil}, {target, now.Add(-6 * time.Minute), nil}, {target, now, func(r *http.Request) { r.Header.Set("X-ANAS-Mail-Signature", "invalid") }}, {target, now, func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "unexpected", Value: "secret"}) }}} {
		if status := call(e, check.target, check.stamp, check.change); status >= 200 && status < 300 {
			t.Fatal("invalid delivery acknowledged")
		}
	}
	bad := e
	bad.OwnerAnchor = "99999999-9999-4999-8999-999999999999"
	if status := call(bad, target, now, nil); status >= 200 && status < 300 {
		t.Fatal("provider/local identity mismatch accepted")
	}
	s.reject = true
	if status := call(e, target, now, nil); status >= 200 && status < 300 {
		t.Fatal("missing local mapping acknowledged")
	}
	s.reject = false
	denied.Store(true)
	if status := call(e, target, now, nil); status >= 200 && status < 300 {
		t.Fatal("current provider authorization denial ignored")
	}
	if len(s.received) != 1 {
		t.Fatal("rejected data reached persistence")
	}
}
