package oidclogout

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testClient = "forgejo"
	testSID    = "llng-session-1"
	testSub    = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
)

var (
	testNow   = time.Unix(1_800_000_000, 0)
	rsaKey, _ = rsa.GenerateKey(rand.Reader, 2048)
	ecKey, _  = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
)

func enc(v []byte) string { return base64.RawURLEncoding.EncodeToString(v) }

func sign(t *testing.T, header, claims map[string]any, key crypto.Signer) string {
	t.Helper()
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	input := enc(h) + "." + enc(c)
	digest := sha256.Sum256([]byte(input))
	var sig []byte
	switch k := key.(type) {
	case *rsa.PrivateKey:
		var err error
		if sig, err = rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, digest[:]); err != nil {
			t.Fatal(err)
		}
	case *ecdsa.PrivateKey:
		r, s, err := ecdsa.Sign(rand.Reader, k, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		sig = append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	}
	return input + "." + enc(sig)
}

func baseClaims(issuer string) map[string]any {
	return map[string]any{
		"iss": issuer, "aud": testClient, "iat": testNow.Unix(), "exp": testNow.Add(2 * time.Minute).Unix(),
		"jti": "event-1", "sid": testSID, "sub": testSub,
		"events": map[string]any{logoutEvent: map[string]any{}},
	}
}

func jwks(t *testing.T, kids ...string) []byte {
	t.Helper()
	var keys []map[string]string
	for _, kid := range kids {
		switch kid {
		case "rsa":
			keys = append(keys, map[string]string{"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256",
				"n": enc(rsaKey.N.Bytes()), "e": enc(big.NewInt(int64(rsaKey.E)).Bytes())})
		case "ec":
			keys = append(keys, map[string]string{"kty": "EC", "kid": kid, "crv": "P-256",
				"x": enc(ecKey.X.FillBytes(make([]byte, 32))), "y": enc(ecKey.Y.FillBytes(make([]byte, 32)))})
		}
	}
	body, _ := json.Marshal(map[string]any{"keys": keys})
	return body
}

func testKeys(t *testing.T) KeySet {
	t.Helper()
	keys, err := ParseKeySet(jwks(t, "rsa", "ec"))
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func TestVerifyAcceptsSignedLogoutTokens(t *testing.T) {
	const issuer = "https://auth.example.test/"
	keys := testKeys(t)
	for _, tc := range []struct {
		name string
		kid  string
		alg  string
		key  crypto.Signer
	}{{"RS256", "rsa", "RS256", rsaKey}, {"ES256", "ec", "ES256", ecKey}} {
		t.Run(tc.name, func(t *testing.T) {
			raw := sign(t, map[string]any{"alg": tc.alg, "kid": tc.kid, "typ": "logout+jwt"}, baseClaims(issuer), tc.key)
			got, err := Verify(raw, keys, issuer, testClient, testNow)
			if err != nil {
				t.Fatal(err)
			}
			if got.ID != "event-1" || got.SID != testSID || got.Subject != testSub || !got.IssuedAt.Equal(testNow) {
				t.Fatalf("logout = %+v", got)
			}
		})
	}
}

func TestVerifyRejectsForgedMisaddressedAndMalformedTokens(t *testing.T) {
	const issuer = "https://auth.example.test/"
	keys := testKeys(t)
	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)
	header := map[string]any{"alg": "RS256", "kid": "rsa"}
	mutate := func(change func(map[string]any)) string {
		claims := baseClaims(issuer)
		change(claims)
		return sign(t, header, claims, rsaKey)
	}
	valid := sign(t, header, baseClaims(issuer), rsaKey)
	parts := strings.Split(valid, ".")
	cases := map[string]string{
		"wrong signing key":          sign(t, header, baseClaims(issuer), otherKey),
		"tampered payload":           parts[0] + "." + enc([]byte(`{"iss":"`+issuer+`"}`)) + "." + parts[2],
		"alg none":                   enc([]byte(`{"alg":"none"}`)) + "." + parts[1] + ".",
		"HS256 confusion":            sign(t, map[string]any{"alg": "HS256", "kid": "rsa"}, baseClaims(issuer), rsaKey),
		"alg/key mismatch":           sign(t, map[string]any{"alg": "ES256", "kid": "rsa"}, baseClaims(issuer), ecKey),
		"critical header":            sign(t, map[string]any{"alg": "RS256", "kid": "rsa", "crit": []string{"x"}}, baseClaims(issuer), rsaKey),
		"ID token typ":               sign(t, map[string]any{"alg": "RS256", "kid": "rsa", "typ": "at+jwt"}, baseClaims(issuer), rsaKey),
		"wrong issuer":               mutate(func(c map[string]any) { c["iss"] = "https://evil.example.test/" }),
		"wrong audience":             mutate(func(c map[string]any) { c["aud"] = "nextcloud" }),
		"missing audience":           mutate(func(c map[string]any) { delete(c, "aud") }),
		"multi audience without azp": mutate(func(c map[string]any) { c["aud"] = []string{testClient, "nextcloud"} }),
		"foreign azp":                mutate(func(c map[string]any) { c["azp"] = "nextcloud" }),
		"nonce (ID token)":           mutate(func(c map[string]any) { c["nonce"] = "n" }),
		"missing events":             mutate(func(c map[string]any) { delete(c, "events") }),
		"wrong event":                mutate(func(c map[string]any) { c["events"] = map[string]any{"urn:other": map[string]any{}} }),
		"extra event":                mutate(func(c map[string]any) { c["events"].(map[string]any)["urn:other"] = map[string]any{} }),
		"non-object event":           mutate(func(c map[string]any) { c["events"] = map[string]any{logoutEvent: true} }),
		"no sid or sub":              mutate(func(c map[string]any) { delete(c, "sid"); delete(c, "sub") }),
		"non-string sid":             mutate(func(c map[string]any) { c["sid"] = 7 }),
		"missing jti":                mutate(func(c map[string]any) { delete(c, "jti") }),
		"stale iat":                  mutate(func(c map[string]any) { c["iat"] = testNow.Add(-MaxAge - time.Second).Unix() }),
		"future iat":                 mutate(func(c map[string]any) { c["iat"] = testNow.Add(time.Minute).Unix() }),
		"missing iat":                mutate(func(c map[string]any) { delete(c, "iat") }),
		"expired":                    mutate(func(c map[string]any) { c["exp"] = testNow.Add(-time.Second).Unix() }),
		"not a JWS":                  "abc.def",
		"padded base64":              parts[0] + "=." + parts[1] + "." + parts[2],
		"oversized":                  strings.Repeat("a", MaxTokenBytes+1),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Verify(raw, keys, issuer, testClient, testNow); err == nil {
				t.Fatal("token was accepted")
			}
		})
	}
	t.Run("unknown kid", func(t *testing.T) {
		raw := sign(t, map[string]any{"alg": "RS256", "kid": "rotated"}, baseClaims(issuer), rsaKey)
		if _, err := Verify(raw, keys, issuer, testClient, testNow); !errors.Is(err, errUnknownKey) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("sub-only and multi-audience with azp are valid", func(t *testing.T) {
		raw := mutate(func(c map[string]any) {
			delete(c, "sid")
			c["aud"] = []string{testClient, "nextcloud"}
			c["azp"] = testClient
		})
		got, err := Verify(raw, keys, issuer, testClient, testNow)
		if err != nil || got.SID != "" || got.Subject != testSub {
			t.Fatalf("logout = %+v, err = %v", got, err)
		}
	})
}

func TestParseKeySetSkipsUnusableKeysAndRejectsAmbiguity(t *testing.T) {
	weak, _ := rsa.GenerateKey(rand.Reader, 1024)
	body, _ := json.Marshal(map[string]any{"keys": []map[string]string{
		{"kty": "RSA", "kid": "enc", "use": "enc", "n": enc(rsaKey.N.Bytes()), "e": "AQAB"},
		{"kty": "RSA", "kid": "weak", "n": enc(weak.N.Bytes()), "e": "AQAB"},
		{"kty": "oct", "kid": "hmac", "k": "c2VjcmV0"},
		{"kty": "EC", "kid": "p384", "crv": "P-384", "x": "AA", "y": "AA"},
		{"kty": "EC", "kid": "off-curve", "crv": "P-256", "x": enc(make([]byte, 32)), "y": enc(make([]byte, 32))},
	}})
	if _, err := ParseKeySet(body); err == nil {
		t.Fatal("a key set without usable signing keys was accepted")
	}
	duplicate := []byte(strings.Replace(string(jwks(t, "rsa", "ec")), `"kid":"ec"`, `"kid":"rsa"`, 1))
	if _, err := ParseKeySet(duplicate); err == nil {
		t.Fatal("duplicate kid was accepted")
	}
}

func TestProviderLoadsKeysRotatesAndRejectsReplay(t *testing.T) {
	var issuer string
	var keyFetches atomic.Int32
	published := []string{"ec"}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{"issuer": issuer, "jwks_uri": issuer + "jwks"})
		case "/jwks":
			keyFetches.Add(1)
			_, _ = w.Write(jwks(t, published...))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	issuer = server.URL + "/"
	now := testNow
	p := NewProvider(server.URL+"/.well-known/openid-configuration", testClient)
	p.Client, p.Now = server.Client(), func() time.Time { return now }

	first := sign(t, map[string]any{"alg": "ES256", "kid": "ec"}, baseClaims(issuer), ecKey)
	got, err := p.Accept(context.Background(), first)
	if err != nil || got.SID != testSID {
		t.Fatalf("logout = %+v, err = %v", got, err)
	}
	if _, err := p.Accept(context.Background(), first); !errors.Is(err, ErrReplay) {
		t.Fatalf("replay err = %v", err)
	}
	p.Release(got)
	if _, err := p.Accept(context.Background(), first); err != nil {
		t.Fatalf("released jti must be retryable: %v", err)
	}

	// Rotation: a new kid is fetched once, but not more often than refetchInterval.
	published = []string{"ec", "rsa"}
	claims := baseClaims(issuer)
	claims["jti"] = "event-2"
	rotated := sign(t, map[string]any{"alg": "RS256", "kid": "rsa"}, claims, rsaKey)
	if _, err := p.Accept(context.Background(), rotated); err == nil {
		t.Fatal("refetch must be rate limited right after the initial fetch")
	}
	now = now.Add(refetchInterval)
	claims["iat"] = now.Unix()
	rotated = sign(t, map[string]any{"alg": "RS256", "kid": "rsa"}, claims, rsaKey)
	if _, err := p.Accept(context.Background(), rotated); err != nil {
		t.Fatalf("rotated key: %v", err)
	}
	if keyFetches.Load() != 2 {
		t.Fatalf("key fetches = %d", keyFetches.Load())
	}

	claims["jti"], claims["aud"] = "event-3", "nextcloud"
	if _, err := p.Accept(context.Background(), sign(t, map[string]any{"alg": "RS256", "kid": "rsa"}, claims, rsaKey)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("audience err = %v", err)
	}
}

func TestProviderFailsClosedWithoutHTTPSOrKeys(t *testing.T) {
	p := NewProvider("http://auth.example.test/.well-known/openid-configuration", testClient)
	if _, err := p.Accept(context.Background(), "a.b.c"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": "http://plain.example.test/", "jwks_uri": "https://x.example.test/jwks"})
	}))
	defer server.Close()
	p = NewProvider(server.URL, testClient)
	p.Client = server.Client()
	if _, err := p.Accept(context.Background(), "a.b.c"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestReplayCacheExpiresAndBoundsEntries(t *testing.T) {
	c := NewReplayCache(1)
	if !c.Reserve("a", testNow.Add(time.Minute), testNow) || c.Reserve("a", testNow.Add(time.Minute), testNow) {
		t.Fatal("first reserve must pass and the second must be a replay")
	}
	if c.Reserve("b", testNow.Add(time.Minute), testNow) {
		t.Fatal("a full cache of live entries must fail closed")
	}
	later := testNow.Add(2 * time.Minute)
	if !c.Reserve("b", later.Add(time.Minute), later) || !c.Reserve("a", later.Add(time.Minute), later.Add(2*time.Minute)) {
		t.Fatal("expired entries must be reclaimed")
	}
}

func TestLoginSessionRecordsOnlyProtocolIdentifiers(t *testing.T) {
	idToken := func(claims map[string]any) string {
		body, _ := json.Marshal(claims)
		return enc([]byte(`{"alg":"RS256"}`)) + "." + enc(body) + ".sig"
	}
	raw := idToken(map[string]any{"sid": testSID, "sub": testSub, "email": "u@example.test"})
	got := LoginSession("anas", raw)
	want := map[string]any{SessionProvider: "anas", SessionSID: testSID, SessionSubject: testSub, SessionIDToken: raw}
	if len(got) != len(want) || got[SessionSID] != testSID || got[SessionSubject] != testSub || got[SessionProvider] != "anas" || got[SessionIDToken] != raw {
		t.Fatalf("values = %#v", got)
	}
	// An oversized token is no logout hint, but the session is still bound.
	big := idToken(map[string]any{"sid": testSID, "pad": strings.Repeat("x", MaxIDTokenBytes)})
	if got := LoginSession("anas", big); got[SessionSID] != testSID || got[SessionIDToken] != nil {
		t.Fatalf("oversized values = %#v", got)
	}
	if got := LoginSession("anas", idToken(map[string]any{"email": "u@example.test"})); got != nil {
		t.Fatalf("values without sid/sub = %#v", got)
	}
	if got := LoginSession("anas", "not-a-jwt"); got != nil {
		t.Fatalf("values = %#v", got)
	}
	if got := LoginSession("anas", idToken(map[string]any{"sid": "bad\nsid", "sub": testSub})); got[SessionSID] != nil {
		t.Fatalf("control characters must not be stored: %#v", got)
	}
}

func TestMatchesEndsOnlyTheNotifiedSessions(t *testing.T) {
	session := func(uid int64, provider, sid, sub string) map[any]any {
		data := map[any]any{"uid": uid}
		if provider != "" {
			data[SessionProvider], data[SessionSID], data[SessionSubject] = provider, sid, sub
		}
		return data
	}
	target := session(5, "anas", testSID, testSub)
	sameUserOtherBrowser := session(5, "anas", "llng-session-2", testSub)
	otherUser := session(6, "anas", "llng-session-3", "other-sub")
	breakGlass := session(1, "", "", "")
	legacy := session(5, "", "", "")
	otherProvider := session(5, "other", testSID, testSub)

	bySID := Logout{SID: testSID, Subject: testSub}
	for name, tc := range map[string]struct {
		data map[any]any
		want bool
	}{
		"target": {target, true}, "same user other browser": {sameUserOtherBrowser, false},
		"other user": {otherUser, false}, "break-glass": {breakGlass, false},
		"pre-receiver session": {legacy, false}, "other provider": {otherProvider, false},
	} {
		if got := Matches(tc.data, "anas", bySID, 5); got != tc.want {
			t.Errorf("sid logout, %s = %v", name, got)
		}
	}
	if Matches(target, "anas", Logout{SID: testSID, Subject: "other-sub"}, 5) {
		t.Error("a sid with a different sub must not match")
	}

	bySub := Logout{Subject: testSub}
	for name, tc := range map[string]struct {
		data map[any]any
		want bool
	}{
		"target": {target, true}, "same user other browser": {sameUserOtherBrowser, true},
		"pre-receiver session of the linked user": {legacy, true},
		"other user": {otherUser, false}, "break-glass": {breakGlass, false},
	} {
		if got := Matches(tc.data, "anas", bySub, 5); got != tc.want {
			t.Errorf("sub logout, %s = %v", name, got)
		}
	}
	if Matches(legacy, "anas", bySub, 0) {
		t.Error("an unlinked subject must not match by uid")
	}
	if Matches(target, "anas", Logout{}, 5) {
		t.Error("an empty logout must never match")
	}
}

func TestProviderPublishesEndSessionOnlyOverHTTPS(t *testing.T) {
	var issuer, endSession string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/jwks" {
			_, _ = w.Write(jwks(t, "ec"))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": issuer, "jwks_uri": issuer + "jwks", "end_session_endpoint": endSession})
	}))
	defer server.Close()
	issuer = server.URL + "/"
	now := testNow
	for _, tc := range []struct{ published, want string }{
		{issuer + "oauth2/logout", issuer + "oauth2/logout"},
		{"http://auth.example.test/logout", ""},
		{"", ""},
	} {
		endSession = tc.published
		p := NewProvider(server.URL+"/.well-known/openid-configuration", testClient)
		p.Client, p.Now = server.Client(), func() time.Time { return now }
		got, err := p.EndSession(context.Background())
		if err != nil || got != tc.want {
			t.Fatalf("end_session %q: got %q, err %v", tc.published, got, err)
		}
	}
	// Unreachable metadata is an error, so the caller logs out locally only.
	p := NewProvider("https://127.0.0.1:1/.well-known/openid-configuration", testClient)
	p.Client = &http.Client{Timeout: time.Second}
	if _, err := p.EndSession(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unreachable err = %v", err)
	}
}

func TestLogoutURLAndState(t *testing.T) {
	state, err := NewState()
	if err != nil || len(state) != 43 {
		t.Fatalf("state = %q, err = %v", state, err)
	}
	if other, _ := NewState(); other == state {
		t.Fatal("states must be random")
	}
	raw, err := LogoutURL("https://auth.example.test/oauth2/logout?confirm=0", testClient, "a.b.c",
		"https://git.example.test/user/oauth2/anas/logout-callback", state)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(raw)
	q := u.Query()
	if u.Host != "auth.example.test" || u.Path != "/oauth2/logout" || q.Get("confirm") != "0" || q.Get("id_token_hint") != "a.b.c" ||
		q.Get("client_id") != testClient || q.Get("state") != state ||
		q.Get("post_logout_redirect_uri") != "https://git.example.test/user/oauth2/anas/logout-callback" {
		t.Fatalf("logout URL = %s", raw)
	}
	// Without a stored ID Token the request still names the client.
	if raw, err := LogoutURL("https://auth.example.test/logout", testClient, "", "https://git.example.test/cb", state); err != nil || strings.Contains(raw, "id_token_hint") {
		t.Fatalf("hintless URL = %s, err = %v", raw, err)
	}
	for _, bad := range [][5]string{
		{"http://auth.example.test/logout", testClient, "", "https://git.example.test/cb", state},
		{"https://auth.example.test/logout", "", "", "https://git.example.test/cb", state},
		{"https://auth.example.test/logout", testClient, "", "http://git.example.test/cb", state},
		{"https://auth.example.test/logout", testClient, "", "https://git.example.test/cb", ""},
	} {
		if _, err := LogoutURL(bad[0], bad[1], bad[2], bad[3], bad[4]); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	if !StateMatches(state, state) {
		t.Fatal("equal states must match")
	}
	for _, pair := range [][2]string{{state, ""}, {"", state}, {"", ""}, {state, state + "x"}, {"a\nb", "a\nb"}} {
		if StateMatches(pair[0], pair[1]) {
			t.Fatalf("matched %q", pair)
		}
	}
}
