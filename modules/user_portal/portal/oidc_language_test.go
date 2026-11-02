// TEST_CASES: AUTHUX-T-004
package main

import (
	"net/url"
	"testing"
)

func TestAuthorizationLanguagePreservesNativeFlows(t *testing.T) {
	for _, schema := range []string{"casdoor-account/v1", "llng-account/v1"} {
		o := &OIDC{config: Config{URL: "https://portal.example", ClientID: "portal", ReauthClientID: "reauth", AccountSchema: schema}, authorize: "https://iam.example/login/oauth/authorize"}
		for language, native := range map[string]string{"zh-CN": "zh", "zh-TW": "zh", "en": "en", "ja": "ja", "ko": "en", "fr": "fr", "de": "de", "es": "es", "": "", "ru": "", "en&redirect_uri=bad": ""} {
			for _, reauth := range []bool{false, true} {
				u, err := url.Parse(o.authorizeURL(Flow{Language: language, Reauth: reauth, State: "state", Nonce: "nonce", Verifier: "verifier"}))
				if err != nil {
					t.Fatal(err)
				}
				q := u.Query()
				want := language
				if native == "" {
					want = ""
				}
				if q.Get("ui_locales") != want {
					t.Fatal(language, q)
				}
				expectedNative := native
				if schema != "casdoor-account/v1" {
					expectedNative = ""
				}
				if q.Get("language") != expectedNative {
					t.Fatal(schema, language, q)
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
}

func TestLoginNormalizesLanguageBeforeNativeAuthorization(t *testing.T) {
	f := newFixture(t)
	f.server.oidc.config.AccountSchema = "casdoor-account/v1"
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
