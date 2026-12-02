// TEST_CASES: BOOK-T-008
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

const testMailID = "11111111-1111-4111-8111-111111111111"
const testMailProvider = "22222222-2222-4222-8222-222222222222"
const testMailOwner = "33333333-3333-4333-8333-333333333333"
const testMailSubscription = "44444444-4444-4444-8444-444444444444"
const testMailDomain = "ldap-dn:dc=example,dc=test"

type mailTestStore struct {
	repository
	state   string
	used    bool
	token   string
	binding ledger.MailBinding
	subject string
}

func (s *mailTestStore) CurrentSession(_ context.Context, token string) (ledger.Session, error) {
	if token != s.token {
		return ledger.Session{}, ledger.ErrUnauthorized
	}
	return ledger.Session{LedgerID: ledger.NewID(), Issuer: "https://iam.example", Subject: s.subject}, nil
}
func (s *mailTestStore) BeginMailFlow(_ context.Context, token string, b ledger.MailBinding) (string, error) {
	s.binding = b
	s.state = ledger.Secret()
	s.used = false
	return s.state, nil
}
func (s *mailTestStore) CompleteMailFlow(_ context.Context, token, state string, b ledger.MailBinding) error {
	if token != s.token || state != s.state || s.used || b != s.binding {
		return ledger.ErrUnauthorized
	}
	s.used = true
	return nil
}
func TestMailConfigurationRoundTrip(t *testing.T) {
	store := &mailTestStore{token: ledger.Secret(), subject: testMailOwner}
	var origin string
	var wrongOwner, wrongRedirect, redirect bool
	seenOwner := ""
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if redirect {
			http.Redirect(w, r, "https://other.example/", 302)
			return
		}
		if r.URL.Path == "/api/mail/v1/discovery" {
			json.NewEncoder(w).Encode(mailDiscovery{Version: "anas.mail/v1", Contract: "mail_access", ProviderID: testMailProvider, Domain: testMailDomain, BaseURL: origin + "/api/mail/v1", ConfigurationURL: origin + "/mail-access/settings", Capabilities: map[string]bool{"identity_binding": true, "subscription_configuration": true}})
			return
		}
		id, secret, ok := r.BasicAuth()
		if !ok || id != testMailID || secret != "mwa_"+strings.Repeat("a", 64) {
			t.Error("missing private application authentication")
			w.WriteHeader(403)
			return
		}
		var req map[string]string
		json.NewDecoder(r.Body).Decode(&req)
		seenOwner = req["owner_anchor"]
		if r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" || req["identity_domain"] != testMailDomain {
			t.Error("browser credentials or incorrect identity forwarded")
		}
		if r.URL.Path == "/api/mail/v1/link-requests" {
			target := origin + "/mail-access/settings?link_request=mwl_" + strings.Repeat("b", 64)
			if wrongRedirect {
				target = "https://other.example/settings?link_request=mwl_" + strings.Repeat("b", 64)
			}
			json.NewEncoder(w).Encode(map[string]any{"configuration_url": target, "provider_id": testMailProvider, "application_id": testMailID, "expires_at": time.Now().Add(5 * time.Minute)})
			return
		}
		owner := testMailOwner
		if wrongOwner {
			owner = "55555555-5555-4555-8555-555555555555"
		}
		json.NewEncoder(w).Encode(map[string]any{"subscriptions": []mailSubscription{{ID: testMailSubscription, MailBinding: ledger.MailBinding{ProviderID: testMailProvider, ApplicationID: testMailID, IdentityDomain: testMailDomain, OwnerAnchor: owner}, DeliveryStatus: "pending_implementation"}}})
	}))
	defer provider.Close()
	origin = provider.URL
	c := Config{URL: "https://bookkeeping.example", Issuer: "https://iam.example", ANAS: true, MailAccess: &MailAccessConfig{BaseURL: origin + "/api/mail/v1", IdentityDomain: testMailDomain, ApplicationID: testMailID, ApplicationSecret: "mwa_" + strings.Repeat("a", 64)}}
	h := newHandler(c, store, nil).(*handler)
	h.mailClient = provider.Client()
	h.mailClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	body := "csrf=" + ledger.CSRF(store.token)
	w := request(h, "POST", "/settings/mail/connect", store.token, body, c.URL)
	if w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), origin+"/mail-access/settings?") || seenOwner != testMailOwner {
		t.Fatal("link", w.Code, seenOwner)
	}
	callback := "/settings/mail?state=" + store.state + "&subscription_id=" + testMailSubscription
	if w = request(h, "GET", callback, store.token, "", ""); w.Code != 303 || !store.used || w.Header().Get("Location") != "/settings/mail" {
		t.Fatal("callback", w.Code)
	}
	if w = request(h, "GET", callback, store.token, "", ""); w.Code != 401 {
		t.Fatal("replay", w.Code)
	}
	if w = request(h, "GET", "/settings/mail?lang=zh-CN", store.token, "", ""); w.Code != 200 || strings.Contains(w.Body.String(), c.MailAccess.ApplicationSecret) || !strings.Contains(w.Body.String(), "Provider 内容能力尚未就绪") || !strings.Contains(w.Body.String(), `lang="zh-CN"`) {
		t.Fatal("settings", w.Code)
	}
	for _, input := range []struct{ path, origin, body string }{{"/settings/mail/connect", "https://other.example", body}, {"/settings/mail/connect?owner_anchor=other", c.URL, body}, {"/settings/mail/connect", c.URL, body + "&owner_anchor=other"}} {
		if w = request(h, "POST", input.path, store.token, input.body, input.origin); w.Code != 400 {
			t.Fatal("browser identity/origin accepted", w.Code)
		}
	}
	wrongOwner = true
	if w = request(h, "GET", "/settings/mail", store.token, "", ""); w.Code != 503 {
		t.Fatal("cross-user config", w.Code)
	}
	wrongOwner = false
	wrongRedirect = true
	if w = request(h, "POST", "/settings/mail/connect", store.token, body, c.URL); w.Code != 503 {
		t.Fatal("foreign redirect", w.Code)
	}
	wrongRedirect = false
	redirect = true
	if w = request(h, "GET", "/settings/mail", store.token, "", ""); w.Code != 503 {
		t.Fatal("provider redirect", w.Code)
	}
	redirect = false
	store.subject = "unverified-oidc-sub"
	if w = request(h, "GET", "/settings/mail", store.token, "", ""); w.Code != 503 {
		t.Fatal("non-anchor subject", w.Code)
	}
	if w = request(h, "POST", "/api/mail/webhook", "", "{}", ""); w.Code != 503 {
		t.Fatal("unimplemented receiver acknowledged event", w.Code)
	}
}
func TestMailConfigRejectsStandaloneIdentity(t *testing.T) {
	c := Config{Listen: "127.0.0.1:8080", URL: "https://bookkeeping.example", DatabaseURL: "private", Issuer: "https://iam.example", ClientID: "book", TokenAuthMethod: "none", MailAccess: &MailAccessConfig{BaseURL: "https://mail.example/api/mail/v1", IdentityDomain: testMailDomain, ApplicationID: testMailID, ApplicationSecret: "mwa_" + strings.Repeat("a", 64)}}
	if c.validate() == nil {
		t.Fatal("standalone issuer treated as shared identity")
	}
	c.ANAS = true
	if c.validate() != nil {
		t.Fatal("valid installed binding rejected")
	}
	c.MailAccess.BaseURL = "http://mail.example/api/mail/v1"
	if c.validate() == nil {
		t.Fatal("insecure provider accepted")
	}
}
