// TEST_CASES: LLNG-READY-T-011
package main

import (
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

func gatewayJWT(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	head := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"test"}`))
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	unsigned := head + "." + base64.RawURLEncoding.EncodeToString(body)
	digest := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)
}
func gatewayProtocolFixture(t *testing.T) (*gatewayLogout, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{"kty": "RSA", "kid": "test", "use": "sig", "alg": "RS256", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": "AQAB"}}})
	}))
	t.Cleanup(server.Close)
	client := server.Client()
	ctx := oidc.ClientContext(t.Context(), client)
	return &gatewayLogout{store: testRevocations(t), cookieSecret: "test-cookie-secret", client: client, issuer: server.URL, clientID: "gateway", domain: "https://gate.example.test", endSession: "https://iam.example.test/logout", verifier: oidc.NewVerifier(server.URL, oidc.NewRemoteKeySet(ctx, server.URL+"/keys"), &oidc.Config{ClientID: "gateway", SupportedSigningAlgs: []string{"RS256"}})}, key
}
func gatewayLogoutClaims(g *gatewayLogout) map[string]any {
	now := time.Now().Unix()
	return map[string]any{"iss": g.issuer, "aud": "gateway", "sub": "person", "sid": "sid-a", "jti": "event-1", "iat": now, "exp": now + 120, "events": map[string]any{logoutEvent: map[string]any{}}}
}
func gatewayNotification(g *gatewayLogout, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "https://gate.example.test/oauth2/backchannel-logout", strings.NewReader(url.Values{"logout_token": {token}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	g.backchannel(w, r)
	return w
}
func TestGatewayVerifiesSignedBackchannelAndRejectsInvalidTokens(t *testing.T) {
	g, key := gatewayProtocolFixture(t)
	claims := gatewayLogoutClaims(g)
	token := gatewayJWT(t, key, claims)
	for i := 0; i < 2; i++ {
		if w := gatewayNotification(g, token); w.Code != 204 {
			t.Fatalf("valid/idempotent logout=%d", w.Code)
		}
	}
	allowed(t, g.store, reference("cookie", "old"), "sid-a", "person", float64(time.Now().Unix()-10), false)
	allowed(t, g.store, reference("cookie", "peer"), "sid-peer", "person", float64(time.Now().Unix()-10), true)
	for _, scenario := range []string{"issuer", "audience", "expired", "future", "nonce", "missing-sid", "wrong-event", "event-not-object", "azp", "signature"} {
		t.Run(scenario, func(t *testing.T) {
			c := gatewayLogoutClaims(g)
			c["jti"] = scenario
			switch scenario {
			case "issuer":
				c["iss"] = "https://other.invalid"
			case "audience":
				c["aud"] = "other-client"
			case "expired":
				c["exp"] = time.Now().Unix() - 1
			case "future":
				c["iat"] = time.Now().Unix() + 90
				c["exp"] = time.Now().Unix() + 120
			case "nonce":
				c["nonce"] = nil
			case "missing-sid":
				delete(c, "sid")
			case "wrong-event":
				c["events"] = map[string]any{"other": map[string]any{}}
			case "event-not-object":
				c["events"] = map[string]any{logoutEvent: []any{}}
			case "azp":
				c["azp"] = "other-client"
			}
			signed := gatewayJWT(t, key, c)
			if scenario == "signature" {
				parts := strings.Split(signed, ".")
				sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
				sig[0] ^= 1
				parts[2] = base64.RawURLEncoding.EncodeToString(sig)
				signed = strings.Join(parts, ".")
			}
			if w := gatewayNotification(g, signed); w.Code != 401 {
				t.Fatalf("invalid notification=%d", w.Code)
			}
		})
	}
}
func TestGatewayPolicyRequiresBoundSubjectAndPreservesNewGrant(t *testing.T) {
	g, key := gatewayProtocolFixture(t)
	cutoff := float64(time.Now().Unix()-10) + 0.5
	base := func() map[string]any {
		c := gatewayLogoutClaims(g)
		delete(c, "sid")
		c["sub_id"] = map[string]any{"format": "iss_sub", "iss": g.issuer, "sub": "person"}
		c["events"] = map[string]any{logoutEvent: map[string]any{}, policyEvent: map[string]any{"initiating_entity": "policy", "event_timestamp": cutoff}}
		return c
	}
	if w := gatewayNotification(g, gatewayJWT(t, key, base())); w.Code != 204 {
		t.Fatalf("policy notification=%d", w.Code)
	}
	allowed(t, g.store, reference("cookie", "old"), "old-sid", "person", cutoff-1, false)
	allowed(t, g.store, reference("cookie", "new"), "new-sid", "person", cutoff+1, true)
	for _, scenario := range []string{"sid", "subject", "issuer", "entity", "future-cutoff"} {
		c := base()
		c["jti"] = scenario
		switch scenario {
		case "sid":
			c["sid"] = "unexpected-sid"
		case "subject":
			c["sub_id"].(map[string]any)["sub"] = "other-person"
		case "issuer":
			c["sub_id"].(map[string]any)["iss"] = "https://other.invalid"
		case "entity":
			c["events"].(map[string]any)[policyEvent].(map[string]any)["initiating_entity"] = "user"
		case "future-cutoff":
			c["events"].(map[string]any)[policyEvent].(map[string]any)["event_timestamp"] = time.Now().Unix() + 100
		}
		if w := gatewayNotification(g, gatewayJWT(t, key, c)); w.Code != 401 {
			t.Fatalf("%s policy notification=%d", scenario, w.Code)
		}
	}
}
func TestGatewayCookieCanonicalizationCannotEvadeLocalRevocation(t *testing.T) {
	var referenceValue string
	for _, header := range []string{"_oauth2_proxy=abcdef", "_oauth2_proxy=abcdef; _oauth2_proxy_99=junk", "_oauth2_proxy=abcdef; _oauth2_proxy=other", "_oauth2_proxy_0=abc; _oauth2_proxy_1=def", "_oauth2_proxy_1=def; _oauth2_proxy_0=abc; _oauth2_proxy_3=ignored"} {
		r := httptest.NewRequest("GET", "https://gate.invalid/", nil)
		r.Header.Set("Cookie", header)
		value := gatewayCookie(r)
		if value == "" {
			t.Fatal("missing cookie reference")
		}
		if referenceValue == "" {
			referenceValue = value
		} else if value != referenceValue {
			t.Fatal("alternate cookie representation bypasses revocation")
		}
	}
}
func TestGatewayLocalFirstLogoutAndCallbackAreBoundAndOneTime(t *testing.T) {
	g, _ := gatewayProtocolFixture(t)
	value := testSignedGatewayCookie(g.cookieSecret, "original", time.Now())
	cookie := reference("cookie", value)
	issued := float64(time.Now().Unix() - 10)
	allowed(t, g.store, cookie, "sid-a", "person", issued, true)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.store.denied(cookie, "sid-a", "person", issued) {
			t.Error("upstream called before durable local revocation")
		}
		http.SetCookie(w, &http.Cookie{Name: "_oauth2_proxy", Value: "", MaxAge: -1, Path: "/"})
		http.Redirect(w, r, "/", 302)
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	proxy := newOAuth2ReverseProxy(target, "", "")
	g.decorate(proxy)
	handler := g.handler(proxy)
	r := httptest.NewRequest("GET", g.domain+"/oauth2/sign_out", nil)
	r.AddCookie(&http.Cookie{Name: "_oauth2_proxy", Value: value})
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != 303 {
		t.Fatalf("logout status=%d", w.Code)
	}
	to, _ := url.Parse(w.Header().Get("Location"))
	if to.Host != "iam.example.test" || to.Query().Get("client_id") != "gateway" || to.Query().Get("post_logout_redirect_uri") != g.domain+"/oauth2/logout-callback" {
		t.Fatal("unbound IAM logout target")
	}
	state := to.Query().Get("state")
	var flow *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == gatewayFlowCookie {
			flow = c
		}
	}
	if flow == nil || flow.Value != state || !flow.Secure || !flow.HttpOnly || flow.Domain != "" || flow.Path != "/" || flow.MaxAge != 300 || flow.SameSite != http.SameSiteLaxMode {
		t.Fatal("browser flow cookie is not bound")
	}
	callback := func(value string, cookie *http.Cookie) int {
		r := httptest.NewRequest("GET", g.domain+"/oauth2/logout-callback?state="+value, nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if callback(state, nil) != 403 || callback("foreign-state", flow) != 403 {
		t.Fatal("foreign callback accepted")
	}
	allowed(t, g.store, reference("cookie", "new-login"), "new-sid", "person", issued+5, true)
	if callback(state, flow) != 303 || callback(state, flow) != 403 {
		t.Fatal("callback not exactly once")
	}
	allowed(t, g.store, reference("cookie", "new-login"), "new-sid", "person", issued+5, true)
}
func TestGatewayRejectsPreviouslyValidCookieAtProtectedBridge(t *testing.T) {
	g, _ := gatewayProtocolFixture(t)
	now := time.Now().Unix()
	token := testIdentityToken(t, map[string]any{"iss": g.issuer, "sub": "person", "sid": "old-sid", "iat": now - 10, "auth_time": now - 10, "exp": now + 300, "groups": []string{"Admins"}})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Authorization", "Bearer "+token)
		w.WriteHeader(202)
	}))
	defer upstream.Close()
	target, _ := url.Parse(upstream.URL)
	proxy := newOAuth2ReverseProxy(target, g.issuer, "Admins")
	g.decorate(proxy)
	request := func() int {
		r := httptest.NewRequest("GET", "https://bridge.invalid/", nil)
		r.AddCookie(&http.Cookie{Name: "_oauth2_proxy", Value: "old"})
		w := httptest.NewRecorder()
		proxy.ServeHTTP(w, r)
		_, _ = io.Copy(io.Discard, w.Result().Body)
		return w.Code
	}
	if request() != 202 {
		t.Fatal("valid verified session denied")
	}
	if err := g.store.revoke("revoke", "old-sid", "person", 0); err != nil {
		t.Fatal(err)
	}
	if request() != 401 {
		t.Fatal("revoked cookie reached protected application")
	}
}

func testSignedGatewayCookie(secret, payload string, at time.Time) string {
	body := base64.URLEncoding.EncodeToString([]byte(payload))
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("_oauth2_proxy" + body + stamp))
	return body + "|" + stamp + "|" + base64.URLEncoding.EncodeToString(mac.Sum(nil))
}
func TestGatewayUnauthenticatedLogoutCannotFillPersistentState(t *testing.T) {
	g, _ := gatewayProtocolFixture(t)
	handler := g.handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("invalid request reached upstream") }))
	for _, value := range []string{"", "unsigned-cookie"} {
		r := httptest.NewRequest("GET", g.domain+"/oauth2/sign_out", nil)
		if value != "" {
			r.AddCookie(&http.Cookie{Name: "_oauth2_proxy", Value: value})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if value == "" && w.Code != 200 || value != "" && w.Code != 401 {
			t.Fatalf("anonymous logout=%d", w.Code)
		}
	}
	if g.store.doc.count() != 0 {
		t.Fatal("unverified cookies created persistent state")
	}
}

func TestGatewayPinnedNativeCookieEnvelope(t *testing.T) {
	// Independent Python HMAC vector for the pinned upstream cookie format.
	cookie := &http.Cookie{Name: "_oauth2_proxy", Value: "b3BhcXVlLXVwc3RyZWFtLWNvb2tpZQ==|1700000000|Yin7FmPYyRZco3iFDR6FBQij5k25KV2NsrmSit6RRYE="}
	at := time.Unix(1700000010, 0)
	if !validGatewayCookie(cookie, "native-cookie-seed", at) {
		t.Fatal("native envelope rejected")
	}
	if validGatewayCookie(cookie, "other-secret", at) || validGatewayCookie(cookie, "native-cookie-seed", at.Add(8*24*time.Hour)) || validGatewayCookie(cookie, "native-cookie-seed", at.Add(-10*time.Minute)) {
		t.Fatal("invalid envelope accepted")
	}
	changed := *cookie
	changed.Name = "_oauth2_proxy_0"
	if validGatewayCookie(&changed, "native-cookie-seed", at) {
		t.Fatal("cookie name is not bound to signature")
	}
}
