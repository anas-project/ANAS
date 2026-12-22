package auth_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/iamoidc"
	"github.com/anas-project/ANAS/internal/userinstance/auth"
	"github.com/go-jose/go-jose/v4"
)

// The session, revocation and recovery rules are exercised in depth through
// the first consumer (modules/gopeed/auth). These tests cover what a Module
// chooses: its name, its pages and its views.

const anchor = "00000000-0000-4000-8000-000000000001"
const origin = "https://app.example"

type fixture struct {
	t        *testing.T
	mu       sync.Mutex
	codes    map[string][2]string
	provider *httptest.Server
	key      *rsa.PrivateKey
	server   *auth.Server
	options  auth.Options
}

func digest(raw string) string {
	b := sha256.Sum256([]byte(raw))
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func (f *fixture) sign(claims map[string]any) string {
	f.t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: f.key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", "one"))
	if err != nil {
		f.t.Fatal(err)
	}
	b, _ := json.Marshal(claims)
	signed, err := signer.Sign(b)
	if err != nil {
		f.t.Fatal(err)
	}
	raw, err := signed.CompactSerialize()
	if err != nil {
		f.t.Fatal(err)
	}
	return raw
}

func newFixture(t *testing.T, module string, pages auth.Pages) *fixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, key: key, codes: map[string][2]string{}}
	f.provider = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			json.NewEncoder(w).Encode(map[string]any{"issuer": f.provider.URL, "authorization_endpoint": f.provider.URL + "/authorize", "token_endpoint": f.provider.URL + "/token", "jwks_uri": f.provider.URL + "/jwks", "end_session_endpoint": f.provider.URL + "/logout", "id_token_signing_alg_values_supported": []string{"RS256"}})
		case "/jwks":
			json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &f.key.PublicKey, KeyID: "one", Algorithm: "RS256", Use: "sig"}}})
		case "/token":
			r.ParseForm()
			f.mu.Lock()
			code, exists := f.codes[r.PostForm.Get("code")]
			delete(f.codes, r.PostForm.Get("code"))
			f.mu.Unlock()
			if !exists || digest(r.PostForm.Get("code_verifier")) != code[1] {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"id_token": code[0], "access_token": "fixture", "token_type": "Bearer"})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.provider.Close)
	f.options = auth.Options{Module: module, Origin: origin, StateDirectory: filepath.Join(t.TempDir(), "auth"), Pages: pages,
		OIDC: iamoidc.OIDCConfig{Issuer: f.provider.URL, ClientID: "anas-app", Callback: origin + "/oidc/callback"}, HTTPClient: f.provider.Client(),
		Enabled: func(a string) bool { return a == anchor },
		Next:    http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }),
		Resume:  func(context.Context, string) error { return nil }}
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.server.Close() })
	return f
}

func (f *fixture) request(method, path string, cookie *http.Cookie, body string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	f.server.ServeHTTP(w, r)
	return w
}

// callback completes one authorization-code exchange started at loginPath.
func (f *fixture) callback(loginPath string, authTime time.Time) *httptest.ResponseRecorder {
	f.t.Helper()
	w := f.request("GET", loginPath, nil, "", nil)
	if w.Code != 303 {
		f.t.Fatal("login unavailable", w.Code)
	}
	u, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		f.t.Fatal(err)
	}
	q := u.Query()
	code := digest(q.Get("state"))
	now := time.Now().Unix()
	raw := f.sign(map[string]any{"iss": f.provider.URL, "sub": anchor, "aud": "anas-app", "iat": now, "exp": now + 3600, "auth_time": authTime.Unix(), "sid": "sid", "nonce": q.Get("nonce")})
	f.mu.Lock()
	f.codes[code] = [2]string{raw, q.Get("code_challenge")}
	f.mu.Unlock()
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		f.t.Fatal("flow cookie absent")
	}
	return f.request("GET", "/oidc/callback?"+url.Values{"state": {q.Get("state")}, "code": {code}}.Encode(), cookies[0], "", nil)
}

func (f *fixture) session(w *httptest.ResponseRecorder) *http.Cookie {
	f.t.Helper()
	for _, c := range w.Result().Cookies() {
		if strings.HasSuffix(c.Name, "-session") {
			return c
		}
	}
	f.t.Fatal("session absent")
	return nil
}

func (f *fixture) revoke(cutoff time.Time) {
	f.t.Helper()
	raw := f.sign(map[string]any{"iss": f.provider.URL, "sub": anchor, "aud": "anas-app", "iat": time.Now().Unix(), "jti": "policy",
		"sub_id": map[string]string{"format": "iss_sub", "iss": f.provider.URL, "sub": anchor},
		"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{},
			"https://schemas.openid.net/secevent/caep/event-type/session-revoked": map[string]any{"initiating_entity": "policy", "event_timestamp": cutoff.Unix()}}})
	if w := f.request("POST", "/oidc/backchannel-logout", nil, url.Values{"logout_token": {raw}}.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); w.Code != 200 {
		f.t.Fatal("policy event rejected", w.Code)
	}
}

func TestModuleNameFixesCookiesAndStateSchema(t *testing.T) {
	f := newFixture(t, "alpha", auth.Pages{})
	w := f.request("GET", "/oidc/login", nil, "", nil)
	if c := w.Result().Cookies(); len(c) != 1 || c[0].Name != "__Host-alpha-flow" {
		t.Fatal("flow cookie not named after the module")
	}
	cookie := f.session(f.callback("/oidc/login", time.Now().Add(-time.Minute)))
	if cookie.Name != "__Host-alpha-session" || !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" {
		t.Fatal("session cookie not named after the module or unsafe")
	}
	if w := f.request("GET", "/data", cookie, "", nil); w.Code != 204 {
		t.Fatal("own session denied", w.Code)
	}
	// The same value under another module's cookie name is not a session.
	if w := f.request("GET", "/data", &http.Cookie{Name: "__Host-beta-session", Value: cookie.Value}, "", nil); w.Code != 401 {
		t.Fatal("another module's cookie accepted")
	}
	data, err := os.ReadFile(filepath.Join(f.options.StateDirectory, "revocations.json"))
	if err != nil || !strings.Contains(string(data), `"schema":"anas.alpha-auth/v1"`) {
		t.Fatal("state schema not named after the module")
	}
	// Another module must not adopt this state directory, even with the same
	// issuer and client.
	f.server.Close()
	other := f.options
	other.Module = "beta"
	if _, err := auth.New(t.Context(), other); err != auth.ErrState {
		t.Fatal("another module opened this state", err)
	}
	if again, err := auth.New(t.Context(), f.options); err != nil {
		t.Fatal("owner could not reopen its state", err)
	} else {
		again.Close()
	}
}

func TestInvalidModuleOrViewIsRejectedBeforeStateIsCreated(t *testing.T) {
	f := newFixture(t, "alpha", auth.Pages{})
	f.server.Close()
	for name, change := range map[string]func(*auth.Options){
		"empty module":      func(o *auth.Options) { o.Module = "" },
		"uppercase module":  func(o *auth.Options) { o.Module = "Alpha" },
		"separator":         func(o *auth.Options) { o.Module = "a-b" },
		"path module":       func(o *auth.Options) { o.Module = "a/b" },
		"view name":         func(o *auth.Options) { o.Pages.Views = map[string]string{"a b": "/_anas/x"} },
		"view off-prefix":   func(o *auth.Options) { o.Pages.Views = map[string]string{"x": "/elsewhere"} },
		"view other origin": func(o *auth.Options) { o.Pages.Views = map[string]string{"x": "//evil.example/_anas/x"} },
	} {
		o := f.options
		o.StateDirectory = filepath.Join(t.TempDir(), "auth")
		change(&o)
		if _, err := auth.New(t.Context(), o); err != auth.ErrState {
			t.Fatalf("%s accepted: %v", name, err)
		}
		if _, err := os.Stat(o.StateDirectory); !os.IsNotExist(err) {
			t.Fatalf("%s created state", name)
		}
	}
}

func TestWithoutPagesOutcomesArePlainAndUnknownViewsAreIgnored(t *testing.T) {
	f := newFixture(t, "alpha", auth.Pages{})
	if w := f.request("GET", "/oidc/callback?state=x&code=y", nil, "", nil); w.Code != 401 || strings.Contains(w.Header().Get("Content-Type"), "html") {
		t.Fatal("failed sign-in not a plain 401", w.Code)
	}
	if w := f.request("GET", "/_anas/status.css", nil, "", nil); w.Code != 401 {
		t.Fatal("undeclared public path served", w.Code)
	}
	// A caller-chosen view is never a return address.
	if w := f.callback("/oidc/login?view=https://evil.example", time.Now().Add(-time.Minute)); w.Code != 303 || w.Header().Get("Location") != "/" {
		t.Fatal("unknown view changed the return path", w.Header().Get("Location"))
	}
	cookie := f.session(f.callback("/oidc/login", time.Now().Add(-time.Minute)))
	f.revoke(time.Now().Add(-20 * time.Second))
	cookie = f.session(f.callback("/oidc/login", time.Now().Add(-10*time.Second)))
	// No recovery page and no state header were declared.
	if w := f.request("GET", "/", cookie, "", nil); w.Code != 403 || len(w.Header()["X-Anas-Download-State"]) != 0 {
		t.Fatal("resume boundary not a plain 403", w.Code)
	}
}

func TestDeclaredPagesViewsAndStateHeader(t *testing.T) {
	var outcomes, recovered []string
	page := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, live := auth.Current(r.Context()); name != "public" && !live {
				t.Error("session page served without identity")
			}
			w.Write([]byte(name))
		})
	}
	f := newFixture(t, "alpha", auth.Pages{
		Status: func(w http.ResponseWriter, _ *http.Request, code int, kind string) {
			outcomes = append(outcomes, kind)
			w.WriteHeader(code)
		},
		Public:  map[string]http.Handler{"/_anas/style.css": page("public")},
		Session: map[string]http.Handler{"/_anas/menu.js": page("session")},
		Recovery: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			recovered = append(recovered, r.URL.Path)
			w.Write([]byte("recovery"))
		}),
		Views:       map[string]string{"settings": "/_anas/settings"},
		StateHeader: "X-Example-State",
	})
	if w := f.request("GET", "/oidc/callback?state=x&code=y", nil, "", nil); w.Code != 401 || len(outcomes) != 1 || outcomes[0] != auth.StatusLoginFailed {
		t.Fatal("failed sign-in not reported to the module page", outcomes)
	}
	if w := f.request("GET", "/_anas/style.css", nil, "", nil); w.Body.String() != "public" {
		t.Fatal("public page not served without a session")
	}
	if w := f.request("GET", "/_anas/menu.js", nil, "", nil); w.Code != 401 {
		t.Fatal("session page served anonymously")
	}
	if w := f.request("GET", "/_anas/settings", nil, "", nil); w.Code != 303 || w.Header().Get("Location") != "/oidc/login?view=settings" {
		t.Fatal("anonymous view not sent to sign-in with its name")
	}
	w := f.callback("/oidc/login?view=settings", time.Now().Add(-time.Minute))
	if w.Code != 303 || w.Header().Get("Location") != "/_anas/settings" {
		t.Fatal("sign-in did not return to the declared view", w.Header().Get("Location"))
	}
	cookie := f.session(w)
	if w := f.request("GET", "/_anas/menu.js", cookie, "", nil); w.Body.String() != "session" {
		t.Fatal("session page not served")
	}
	if w := f.request("GET", "/_anas/settings", cookie, "", nil); w.Code != 204 {
		t.Fatal("view not forwarded for an admitted person", w.Code)
	}

	f.revoke(time.Now().Add(-20 * time.Second))
	if w := f.request("GET", "/data", cookie, "", nil); w.Code != 401 {
		t.Fatal("revoked session survived")
	}
	cookie = f.session(f.callback("/oidc/login", time.Now().Add(-10*time.Second)))
	if w := f.request("GET", "/data", cookie, "", nil); w.Code != 403 || w.Header().Get("X-Example-State") != "resume_required" {
		t.Fatal("resume boundary lacks the declared state header", w.Code)
	}
	if w := f.request("GET", "/_anas/menu.js", cookie, "", nil); w.Body.String() != "session" {
		t.Fatal("session page unavailable before resume")
	}
	for _, path := range []string{"/", "/_anas/settings", "/_anas/recovery", "/_anas/recovery.js", "/_anas/recovery.css"} {
		if w := f.request("GET", path, cookie, "", nil); w.Body.String() != "recovery" {
			t.Fatalf("%s not replaced by the recovery page: %d", path, w.Code)
		}
	}
	if w := f.request("POST", "/_anas/recovery", cookie, "", map[string]string{"Origin": origin}); w.Code != 405 || w.Header().Get("Allow") != "GET" || len(recovered) != 5 {
		t.Fatal("recovery page reached by a non-GET request", w.Code)
	}
}

func TestConsoleOwnerAndFormBoundary(t *testing.T) {
	var calls []string
	f := newFixture(t, "alpha", auth.Pages{Views: map[string]string{"instance": auth.ConsolePath, "extra": "/_anas/extra"}, SettingsView: "extra", Console: func(ctx context.Context, owner, action string) (string, error) {
		identity, ok := auth.Current(ctx)
		if !ok || identity.Anchor != anchor || owner != anchor {
			t.Fatal("unverified owner")
		}
		calls = append(calls, action)
		return "running", nil
	}})
	if w := f.request("GET", auth.ConsolePath, nil, "", nil); w.Code != 303 || w.Header().Get("Location") != "/oidc/login?view=instance" {
		t.Fatal(w.Code)
	}
	signed := f.callback("/oidc/login?view=instance", time.Now().Add(-time.Minute))
	if signed.Header().Get("Location") != auth.ConsolePath {
		t.Fatal("wrong return path")
	}
	cookie := f.session(signed)
	w := f.request("GET", auth.ConsolePath, cookie, "", nil)
	if w.Code != 200 || w.Header().Get("Referrer-Policy") != "same-origin" || !strings.Contains(w.Body.String(), "/_anas/extra") || strings.Contains(w.Body.String(), anchor) {
		t.Fatal("console status or settings")
	}
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	if json.Unmarshal(f.request("GET", "/_anas/session", cookie, "", nil).Body.Bytes(), &session) != nil || session.CSRF == "" {
		t.Fatal("csrf")
	}
	h := map[string]string{"Origin": origin, "Content-Type": "application/x-www-form-urlencoded"}
	body := "action=stop&csrf=" + url.QueryEscape(session.CSRF)
	for _, invalidOrigin := range []string{"null", "https://other.example"} {
		if f.request("POST", auth.ConsolePath, cookie, body, map[string]string{"Origin": invalidOrigin, "Content-Type": "application/x-www-form-urlencoded"}).Code != 403 {
			t.Fatal("invalid origin allowed")
		}
	}
	for _, bad := range []string{body + "&anchor=other", body + "&action=start", "action=stop&csrf=invalid", strings.Replace(body, "stop", "delete", 1)} {
		if f.request("POST", auth.ConsolePath, cookie, bad, h).Code < 400 {
			t.Fatal("unsafe form")
		}
	}
	if f.request("POST", auth.ConsolePath, cookie, body, nil).Code != 403 || f.request("POST", auth.ConsolePath, cookie, body, h).Code != 303 || strings.Join(calls, ",") != "status,stop" {
		t.Fatal("unexpected console operation", calls)
	}
}

func TestApplicationSessionLifetime(t *testing.T) {
	var life context.Context
	var f *fixture
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ok bool
		life, ok = auth.SessionLifetime(r.Context())
		if !ok {
			t.Fatal("session not available")
		}
		if r.Method == "POST" {
			f.server.EndApplicationSession(w, r)
		}
	})
	f = newFixture(t, "sample", auth.Pages{Session: map[string]http.Handler{"/app/logout": h}})
	a := f.session(f.callback("/oidc/login", time.Now()))
	b := f.session(f.callback("/oidc/login", time.Now()))
	f.request("GET", "/app/logout", a, "", nil)
	first := life
	f.request("GET", "/app/logout", b, "", nil)
	second := life
	if first == second || first.Err() != nil || second.Err() != nil {
		t.Fatal("not isolated")
	}
	if w := f.request("POST", "/app/logout", a, "", map[string]string{"Origin": "https://other.example"}); w.Code != 403 || first.Err() != nil {
		t.Fatal("foreign logout")
	}
	w := f.request("POST", "/app/logout", a, "", map[string]string{"Origin": origin})
	if w.Code != 303 || !strings.HasPrefix(w.Header().Get("Location"), f.provider.URL+"/logout?") || first.Err() == nil || second.Err() != nil {
		t.Fatal("application logout", w.Code)
	}
	f.revoke(time.Now().Add(time.Second))
	if second.Err() == nil {
		t.Fatal("IAM did not discard application session")
	}
}
