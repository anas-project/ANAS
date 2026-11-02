package main

// Supplemental OIDC adapter regression; real-IAM acceptance remains unexecuted.

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

func sign(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"test","typ":"JWT"}`))
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	unsigned := header + "." + base64.RawURLEncoding.EncodeToString(body)
	sum := sha256.Sum256([]byte(unsigned))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature)
}

type providerFixture struct {
	mu       sync.Mutex
	key      *rsa.PrivateKey
	server   *httptest.Server
	flow     ledger.Flow
	claims   map[string]any
	redirect string
	endpoint string
	seen     url.Values
}

func oidcFixture(t *testing.T) (*providerFixture, *OIDC) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &providerFixture{key: key, flow: ledger.Flow{State: ledger.Secret(), Browser: ledger.Secret(), Nonce: ledger.Secret(), Verifier: ledger.Secret(), Expires: time.Now().Add(5 * time.Minute)}}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			endpoint := f.server.URL + "/token"
			if f.endpoint != "" {
				endpoint = f.endpoint
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"issuer": f.server.URL, "authorization_endpoint": f.server.URL + "/authorize", "token_endpoint": endpoint, "jwks_uri": f.server.URL + "/jwks", "end_session_endpoint": f.server.URL + "/logout", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/jwks":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "test", "use": "sig", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
		case "/token":
			if r.ParseForm() != nil {
				w.WriteHeader(400)
				return
			}
			f.seen = r.PostForm
			if f.redirect != "" {
				http.Redirect(w, r, f.redirect, 307)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": sign(t, key, f.claims)})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	now := time.Now().Unix()
	f.claims = map[string]any{"iss": f.server.URL, "aud": "bookkeeping", "sub": "opaque-person-id", "iat": now, "exp": now + 3600, "nonce": f.flow.Nonce, "sid": "session-a", "email": "display-only@example.test"}
	c := Config{URL: "https://bookkeeping.example", Listen: "127.0.0.1:8080", DatabaseURL: "test", Issuer: f.server.URL, ClientID: "bookkeeping", TokenAuthMethod: "none"}
	o, err := newOIDC(t.Context(), c, f.server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return f, o
}
func TestOIDCIdentityAndPKCE(t *testing.T) {
	f, o := oidcFixture(t)
	location, err := url.Parse(o.AuthorizationURL(f.flow))
	if err != nil {
		t.Fatal(err)
	}
	q := location.Query()
	sum := sha256.Sum256([]byte(f.flow.Verifier))
	if q.Get("state") != f.flow.State || q.Get("nonce") != f.flow.Nonce || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Fatal("login flow not bound")
	}
	a, err := o.Exchange(t.Context(), f.flow, "code")
	if err != nil || a.Subject != "opaque-person-id" || a.Issuer != f.server.URL {
		t.Fatal("independent IAM identity rejected", err)
	}
	f.mu.Lock()
	seen := f.seen
	f.mu.Unlock()
	if seen.Get("code_verifier") != f.flow.Verifier || seen.Get("redirect_uri") != o.config.URL+"/oidc/callback" {
		t.Fatal("token exchange mismatch")
	}
	o.config.ANAS = true
	if _, err = o.Exchange(t.Context(), f.flow, "code"); err == nil {
		t.Fatal("ANAS accepted non-anchor identity")
	}
	f.mu.Lock()
	f.claims["sub"] = "11111111-2222-3333-4444-555555555555"
	f.mu.Unlock()
	if _, err = o.Exchange(t.Context(), f.flow, "code"); err != nil {
		t.Fatal("ANAS anchor rejected", err)
	}
}
func TestOIDCRejectsInvalidClaims(t *testing.T) {
	f, o := oidcFixture(t)
	for _, item := range []struct {
		name, key string
		value     any
	}{{"nonce", "nonce", "wrong"}, {"issuer", "iss", "https://other.example"}, {"audience", "aud", "other"}, {"azp", "azp", "other"}, {"expiry", "exp", time.Now().Unix() - 10}, {"future", "iat", time.Now().Unix() + 3600}, {"subject", "sub", ""}, {"hash", "at_hash", "wrong"}} {
		t.Run(item.name, func(t *testing.T) {
			f.mu.Lock()
			old, exists := f.claims[item.key]
			f.claims[item.key] = item.value
			f.mu.Unlock()
			if _, err := o.Exchange(t.Context(), f.flow, "code"); err == nil {
				t.Fatal("invalid token accepted")
			}
			f.mu.Lock()
			if exists {
				f.claims[item.key] = old
			} else {
				delete(f.claims, item.key)
			}
			f.mu.Unlock()
		})
	}
	f.mu.Lock()
	f.redirect = f.server.URL + "/unexpected"
	f.mu.Unlock()
	if _, err := o.Exchange(t.Context(), f.flow, "code"); err == nil {
		t.Fatal("redirect accepted")
	}
	f.mu.Lock()
	f.endpoint = "https://other.example/token"
	f.mu.Unlock()
	if _, err := newOIDC(t.Context(), o.config, f.server.Client()); err == nil {
		t.Fatal("cross-origin token endpoint accepted")
	}
}
func TestLogoutVerification(t *testing.T) {
	f, o := oidcFixture(t)
	claims := map[string]any{"iss": f.server.URL, "aud": "bookkeeping", "sub": "opaque-person-id", "sid": "session-a", "jti": "once", "iat": time.Now().Unix(), "events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}}}
	if l, err := o.VerifyLogout(t.Context(), sign(t, f.key, claims)); err != nil || l.Subject != "opaque-person-id" {
		t.Fatal("valid logout rejected", err)
	}
	for _, item := range []struct {
		key   string
		value any
	}{{"nonce", "not-allowed"}, {"jti", ""}, {"iat", time.Now().Unix() - 600}, {"events", map[string]any{}}, {"aud", "wrong"}} {
		old, exists := claims[item.key]
		claims[item.key] = item.value
		if _, err := o.VerifyLogout(t.Context(), sign(t, f.key, claims)); err == nil {
			t.Fatal("invalid logout accepted", item.key)
		}
		if exists {
			claims[item.key] = old
		} else {
			delete(claims, item.key)
		}
	}
	location, _ := url.Parse(o.LogoutURL("test-state"))
	if location.Query().Get("post_logout_redirect_uri") != o.config.URL+"/oidc/logout-callback" || location.Query().Get("state") != "test-state" {
		t.Fatal("logout callback not bound")
	}
}
