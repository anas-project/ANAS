// TEST_CASES: AUTHUX-T-004
package main

import (
	"net/url"
	"testing"
)

func TestAuthorizationLanguagePreservesNativeFlows(t *testing.T) {
	o := &OIDC{config: Config{URL: "https://portal.example", ClientID: "portal", ReauthClientID: "reauth", AccountSchema: "llng-account/v1"}, authorize: "https://iam.example/oauth2/authorize"}
	for language, supported := range map[string]bool{"zh-CN": true, "zh-TW": true, "en": true, "ja": true, "ko": true, "fr": true, "de": true, "es": true, "": false, "ru": false, "en&redirect_uri=bad": false} {
		for _, reauth := range []bool{false, true} {
			u, err := url.Parse(o.authorizeURL(Flow{Language: language, Reauth: reauth, State: "state", Nonce: "nonce", Verifier: "verifier"}))
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			want := language
			if !supported {
				want = ""
			}
			if q.Get("ui_locales") != want {
				t.Fatal(language, q)
			}
			// Only the standard OIDC parameter is sent; no provider-specific one.
			if q.Has("language") {
				t.Fatal(language, q)
			}
			if q.Get("state") != "state" || q.Get("nonce") != "nonce" || q.Get("code_challenge_method") != "S256" {
				t.Fatal("OIDC data changed")
			}
			if reauth && (q.Get("client_id") != "reauth" || q.Get("prompt") != "login" || q.Get("max_age") != "0") {
				t.Fatal("recent authentication changed")
			}
		}
	}
}

func TestLoginNormalizesLanguageBeforeNativeAuthorization(t *testing.T) {
	f := newFixture(t)
	for language, want := range map[string]string{"zh-Hant-HK": "zh-TW", "fr-CA": "fr", "ru": "en", "ko": "ko"} {
		r := silentRequest(f, "/login?lang="+url.QueryEscape(language))
		if r.Code != 303 {
			t.Fatal(r.Code)
		}
		u, _ := url.Parse(r.Header().Get("Location"))
		if u.Query().Get("ui_locales") != want {
			t.Fatal(language, u.Query())
		}
	}
}
