// TEST_CASES: GPD-T-019, GPD-T-010
// TEST_CASES: GPD-T-013, GPD-T-014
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
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	"github.com/go-jose/go-jose/v4"
)

const sessionCookie = "__Host-gopeed-session"
const flowCookie = "__Host-gopeed-flow"

func random() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:]), err
}
func digest(raw string) string {
	b := sha256.Sum256([]byte(raw))
	return base64.RawURLEncoding.EncodeToString(b[:])
}

const anchorA = "00000000-0000-4000-8000-000000000001"
const anchorB = "00000000-0000-4000-8000-000000000002"

type tokenCode struct{ token, challenge string }
type fixture struct {
	t        *testing.T
	mu       sync.Mutex
	codes    map[string]tokenCode
	provider *httptest.Server
	key      *rsa.PrivateKey
	server   *auth.Server
	options  auth.Options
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
func newFixture(t *testing.T, next http.Handler) *fixture {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, key: key, codes: map[string]tokenCode{}}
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
			if !exists || digest(r.PostForm.Get("code_verifier")) != code.challenge || r.PostForm.Get("redirect_uri") != "https://downloads.example/oidc/callback" || r.PostForm.Get("client_id") != "anas-gopeed" {
				w.WriteHeader(400)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"id_token": code.token, "access_token": "fixture-iam-access-token", "token_type": "Bearer"})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.provider.Close)
	f.options = auth.Options{Origin: "https://downloads.example", StateDirectory: filepath.Join(t.TempDir(), "auth"), OIDC: iamoidc.OIDCConfig{Issuer: f.provider.URL, ClientID: "anas-gopeed", Callback: "https://downloads.example/oidc/callback"}, HTTPClient: f.provider.Client(), Enabled: func(anchor string) bool { return anchor == anchorA || anchor == anchorB }, Next: next, Resume: func(_ context.Context, _ string) error { return nil }}
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.server.Close() })
	return f
}
func (f *fixture) request(method, path string, cookie *http.Cookie, body string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, f.options.Origin+path, strings.NewReader(body))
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
func (f *fixture) login(anchor string, authTime time.Time) *http.Cookie {
	f.t.Helper()
	w := f.callback(anchor, authTime, nil)
	if w.Code != 303 {
		f.t.Fatalf("callback failed %d", w.Code)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			if !c.HttpOnly || !c.Secure || c.Path != "/" {
				f.t.Fatal("unsafe session cookie")
			}
			return c
		}
	}
	f.t.Fatal("session absent")
	return nil
}

// callback completes one real authorization-code exchange for anchor and
// returns the application's callback response.
func (f *fixture) callback(anchor string, authTime time.Time, headers map[string]string) *httptest.ResponseRecorder {
	f.t.Helper()
	w := f.request("GET", "/oidc/login", nil, "", nil)
	if w.Code != 303 {
		f.t.Fatal("login unavailable", w.Code)
	}
	u, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		f.t.Fatal(err)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" {
		f.t.Fatal("PKCE absent")
	}
	code, _ := random()
	now := time.Now().Unix()
	raw := f.sign(map[string]any{"iss": f.provider.URL, "sub": anchor, "aud": "anas-gopeed", "iat": now, "exp": now + 3600, "auth_time": authTime.Unix(), "sid": "same-test-sid", "nonce": q.Get("nonce")})
	f.mu.Lock()
	f.codes[code] = tokenCode{raw, q.Get("code_challenge")}
	f.mu.Unlock()
	var binding *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == flowCookie {
			binding = c
		}
	}
	return f.request("GET", "/oidc/callback?"+url.Values{"state": {q.Get("state")}, "code": {code}}.Encode(), binding, "", headers)
}
func (f *fixture) logoutToken(anchor string, cutoff time.Time, id string) string {
	claims := map[string]any{"iss": f.provider.URL, "sub": anchor, "aud": "anas-gopeed", "iat": time.Now().Unix(), "jti": id, "events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}}}
	if cutoff.IsZero() {
		claims["sid"] = "same-test-sid"
	} else {
		claims["sub_id"] = map[string]string{"format": "iss_sub", "iss": f.provider.URL, "sub": anchor}
		claims["events"].(map[string]any)["https://schemas.openid.net/secevent/caep/event-type/session-revoked"] = map[string]any{"initiating_entity": "policy", "event_timestamp": cutoff.Unix()}
	}
	return f.sign(claims)
}
func (f *fixture) notify(raw string) *httptest.ResponseRecorder {
	return f.request("POST", "/oidc/backchannel-logout", nil, url.Values{"logout_token": {raw}}.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
}

func TestBrowserSessionBindsIdentityAndChecksOrigin(t *testing.T) {
	f := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := auth.Current(r.Context())
		if !ok || a.Anchor != anchorA {
			t.Error("browser header selected identity")
		}
		w.WriteHeader(204)
	}))
	for _, path := range []string{"/api/v1/tasks", "/fs/tasks/foreign/file", "/main.dart.js"} {
		if w := f.request("GET", path, nil, "", map[string]string{"X-User": anchorA, "X-Api-Token": "forged"}); w.Code != 401 {
			t.Fatal("anonymous backend path accepted")
		}
	}
	// A reload of any page after the session ended goes to ANAS sign-in; API
	// and asset calls keep a plain 401 for the injected shell.
	for _, path := range []string{"/", "/login", "/_anas/recovery", "/api/v1/tasks"} {
		w := f.request("GET", path, nil, "", map[string]string{"Sec-Fetch-Mode": "navigate"})
		if w.Code != 303 || w.Header().Get("Location") != "/oidc/login" {
			t.Fatalf("expired page load %s not sent to sign-in: %d", path, w.Code)
		}
	}
	if w := f.request("POST", "/api/v1/tasks", nil, "{}", map[string]string{"Sec-Fetch-Mode": "navigate"}); w.Code != 401 {
		t.Fatal("anonymous write redirected")
	}
	if w := f.request("GET", "/_anas/shell.js", nil, "", nil); w.Code != 401 {
		t.Fatal("anonymous shell served")
	}
	cookie := f.login(anchorA, time.Now().Add(-time.Minute))
	if w := f.request("GET", "/_anas/shell.js", cookie, "", nil); w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") || !strings.Contains(w.Body.String(), "/oidc/logout") {
		t.Fatal("account shell unavailable", w.Code)
	}
	if w := f.request("GET", "/api/v1/tasks", cookie, "", nil); w.Code != 204 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("authorized request not forwarded privately")
	}
	if w := f.request("POST", "/api/v1/tasks", cookie, "{}", map[string]string{"Origin": "https://other.example"}); w.Code != 403 {
		t.Fatal("cross-origin write accepted")
	}
	if w := f.request("POST", "/api/v1/tasks", cookie, "{}", map[string]string{"Origin": f.options.Origin}); w.Code != 204 {
		t.Fatal("same-origin write denied")
	}
	if a, ok := auth.Current(context.Background()); ok || a.Anchor != "" {
		t.Fatal("ambient authority accepted")
	}
	data, err := os.ReadFile(filepath.Join(f.options.StateDirectory, "revocations.json"))
	if err != nil || strings.Contains(string(data), cookie.Value) || strings.Contains(string(data), "fixture-iam-access-token") {
		t.Fatal("session or IAM credential persisted")
	}
}

func TestNormalLogoutCancelsOnlyMatchingSubjectAndLeavesBackgroundWork(t *testing.T) {
	started := make(chan struct{})
	done := make(chan struct{})
	f := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/stream" {
			close(started)
			<-r.Context().Done()
			close(done)
		} else {
			w.WriteHeader(204)
		}
	}))
	a := f.login(anchorA, time.Now().Add(-time.Minute))
	b := f.login(anchorB, time.Now().Add(-time.Minute))
	go f.request("GET", "/stream", a, "", nil)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("stream not entered")
	}
	if w := f.notify(f.logoutToken(anchorA, time.Time{}, "normal-one")); w.Code != 200 {
		t.Fatal("signed logout rejected")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("revoked stream still active")
	}
	if w := f.request("GET", "/api/v1/tasks", a, "", nil); w.Code != 401 {
		t.Fatal("old cookie survived")
	}
	if w := f.request("GET", "/api/v1/tasks", b, "", nil); w.Code != 204 {
		t.Fatal("same SID on another subject was revoked")
	}
	if len(f.server.PendingStops()) != 0 {
		t.Fatal("ordinary IAM logout stopped background instance")
	}
}

func TestPolicyRevocationIsDurableAndRequiresExplicitResume(t *testing.T) {
	f := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	old := f.login(anchorA, time.Now().Add(-time.Minute))
	cutoff := time.Now().Add(-20 * time.Second).Truncate(time.Second)
	if w := f.notify(f.logoutToken(anchorA, cutoff, "policy-one")); w.Code != 200 {
		t.Fatal("policy rejected", w.Code)
	}
	if w := f.request("GET", "/api/v1/tasks", old, "", nil); w.Code != 401 {
		t.Fatal("old access survived")
	}
	f.server.Close()
	var err error
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	if !f.server.PendingStops()[anchorA].Equal(cutoff) {
		t.Fatal("pending stop lost across restart")
	}
	fresh := f.login(anchorA, time.Now().Add(-10*time.Second))
	var status struct {
		CSRF     string `json:"csrf_token"`
		Required bool   `json:"resume_required"`
	}
	w := f.request("GET", "/_anas/session", fresh, "", nil)
	if json.Unmarshal(w.Body.Bytes(), &status) != nil || !status.Required {
		t.Fatal("revocation lost resume boundary")
	}
	headers := map[string]string{"Origin": f.options.Origin, "X-CSRF-Token": status.CSRF}
	if w := f.request("POST", "/_anas/resume", fresh, "", headers); w.Code != 409 {
		t.Fatal("resume allowed before confirmed stop")
	}
	if err := f.server.ConfirmStopped(anchorA, cutoff); err != nil {
		t.Fatal(err)
	}
	if w := f.request("GET", "/api/v1/tasks", fresh, "", nil); w.Code != 403 || w.Header().Get("X-ANAS-Download-State") != "resume_required" {
		t.Fatal("login implicitly resumed work or hid the recovery state")
	}
	if w := f.request("GET", "/_anas/shell.js", fresh, "", nil); w.Code != 200 {
		t.Fatal("sign-out entry unavailable before resume")
	}
	if w := f.request("POST", "/_anas/resume", fresh, "", headers); w.Code != 204 {
		t.Fatal("explicit resume denied", w.Code)
	}
	if w := f.request("GET", "/api/v1/tasks", fresh, "", nil); w.Code != 204 || w.Header().Get("X-ANAS-Download-State") != "" {
		t.Fatal("fresh access denied")
	}
	// A redelivered old policy uses a new jti, but its original cutoff cannot
	// stop newly authorized work or reinstate the explicit-resume latch.
	if w := f.notify(f.logoutToken(anchorA, cutoff.Add(-time.Second), "policy-late")); w.Code != 200 {
		t.Fatal("late delivery failed")
	}
	if len(f.server.PendingStops()) != 0 {
		t.Fatal("old event queued new stop")
	}
	if w := f.request("GET", "/api/v1/tasks", fresh, "", nil); w.Code != 204 {
		t.Fatal("old event revoked fresh grant")
	}
}

func TestLostOrCorruptAuthStateNeverResetsRevocations(t *testing.T) {
	for _, kind := range []string{"missing", "corrupt", "symlink", "permissions"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t, nil)
			f.server.Close()
			path := filepath.Join(f.options.StateDirectory, "revocations.json")
			switch kind {
			case "missing":
				os.Remove(path)
			case "corrupt":
				os.WriteFile(path, []byte(`{"schema":"anas.gopeed-auth/v1"}`), 0600)
			case "symlink":
				os.Remove(path)
				os.Symlink(filepath.Join(t.TempDir(), "unknown"), path)
			case "permissions":
				os.Chmod(path, 0644)
			}
			if s, err := auth.New(t.Context(), f.options); err == nil {
				s.Close()
				t.Fatal("lost state silently reset")
			}
		})
	}
}

func TestPolicyCutoffEqualToAuthenticationStillQueuesStop(t *testing.T) {
	f := newFixture(t, nil)
	authenticated := time.Now().Add(-20 * time.Second).Truncate(time.Second)
	f.login(anchorA, authenticated)
	if w := f.notify(f.logoutToken(anchorA, authenticated, "same-second")); w.Code != 200 {
		t.Fatal("policy rejected")
	}
	if !f.server.PendingStops()[anchorA].Equal(authenticated) {
		t.Fatal("equal timestamp incorrectly treated as newer authorization")
	}
	w := f.request("GET", "/oidc/login?reauth=1", nil, "", nil)
	u, err := url.Parse(w.Header().Get("Location"))
	if err != nil || u.Query().Get("prompt") != "login" || u.Query().Get("max_age") != "0" {
		t.Fatal("new authentication time not requested")
	}
}

func TestAdministratorDisableSurvivesRestartAndExplicitReenable(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.server.ReconcileEnrollment(map[string]bool{anchorA: true}); err != nil {
		t.Fatal(err)
	}
	f.login(anchorA, time.Now().Add(-time.Minute))
	if err := f.server.ReconcileEnrollment(map[string]bool{anchorA: false}); err != nil {
		t.Fatal(err)
	}
	cutoff := f.server.PendingStops()[anchorA]
	if cutoff.IsZero() {
		t.Fatal("local disable did not queue stop")
	}
	f.server.Close()
	var err error
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.server.ReconcileEnrollment(map[string]bool{anchorA: false}); err != nil {
		t.Fatal(err)
	}
	if !f.server.PendingStops()[anchorA].Equal(cutoff) {
		t.Fatal("restart moved the original disable boundary")
	}
	if err := f.server.ConfirmStopped(anchorA, cutoff); err != nil {
		t.Fatal(err)
	}
	if err := f.server.ReconcileEnrollment(map[string]bool{anchorA: true}); err != nil {
		t.Fatal(err)
	}
	// New authentication must be later than the persisted boundary. The
	// provider in this test exposes seconds, so move the fixture beyond it.
	fresh := f.login(anchorA, cutoff.Add(time.Second))
	w := f.request("GET", "/_anas/session", fresh, "", nil)
	if !strings.Contains(w.Body.String(), `"resume_required":true`) {
		t.Fatal("reenable silently resumed background work")
	}
}

func TestPendingStopNotificationEndsAfterDurableConfirmation(t *testing.T) {
	f := newFixture(t, nil)
	users := map[string]bool{anchorA: false, anchorB: true}
	if err := f.server.ReconcileEnrollment(users); err != nil {
		t.Fatal(err)
	}
	select {
	case <-f.server.PendingStopChanges():
	default:
		t.Fatal("committed pending work did not wake worker")
	}
	pending := f.server.PendingStops()
	cutoff, ok := pending[anchorA]
	if !ok {
		t.Fatal("missing durable stop")
	}
	if err := f.server.ConfirmStopped(anchorA, cutoff); err != nil {
		t.Fatal(err)
	}
	if err := f.server.ReconcileEnrollment(users); err != nil {
		t.Fatal(err)
	}
	if len(f.server.PendingStops()) != 0 {
		t.Fatal("confirmed stop recreated")
	}
	select {
	case <-f.server.PendingStopChanges():
		t.Fatal("unchanged disabled account woke worker")
	default:
	}
}
