// TEST_CASES: MAILMOD-T-113
package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Controlled directory/store fixtures exercise the real router, fresh setup
// access gate and embedded assets. This is not a live LDAP or browser receipt.
func TestSetupVerificationChecksEmbeddedPageAndAssets(t *testing.T) {
	for _, authority := range []string{"administrator", "anonymous", "member"} {
		t.Run(authority, func(t *testing.T) {
			h, login, _, directory := loginFixture(t)
			data := &setupHTTPStore{httpStore: login}
			h.store = data
			h.directory = &setupHTTPDirectory{httpDirectory: directory, admin: authority != "member"}
			r := httptest.NewRequest(http.MethodGet, "https://mail.example.test/setup/checks", nil)
			if authority != "anonymous" {
				r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			want := map[string]int{"administrator": 200, "anonymous": 401, "member": 403}[authority]
			if w.Code != want || data.saves != 0 {
				t.Fatalf("page status=%d want=%d saves=%d", w.Code, want, data.saves)
			}
			if authority != "administrator" {
				if strings.Contains(w.Body.String(), "<html") {
					t.Fatal("protected checks page exposed")
				}
				return
			}
			embedded, err := mailUI.ReadFile("ui/setup-checks.html")
			if err != nil || len(embedded) == 0 || !bytes.Equal(embedded, w.Body.Bytes()) ||
				!strings.Contains(w.Body.String(), "/assets/setup-checks.js") ||
				!strings.Contains(w.Body.String(), "/assets/setup-checks-words.js") {
				t.Fatal("checks page or its two scripts were not served from the embedded inputs")
			}
			if w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" ||
				!strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") ||
				!strings.Contains(w.Header().Get("Content-Security-Policy"), "form-action 'none'") {
				t.Fatal("protected page response policy changed")
			}
		})
	}
	for _, file := range []string{"setup-checks.js", "setup-checks-words.js"} {
		t.Run(file, func(t *testing.T) {
			h, _, _, _ := loginFixture(t)
			h.protocol = &protocolBinding{}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://mail.example.test/assets/"+file, nil))
			embedded, err := mailUI.ReadFile("ui/" + file)
			if err != nil || len(embedded) == 0 || w.Code != 200 || !bytes.Equal(embedded, w.Body.Bytes()) ||
				w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" ||
				w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("checks asset is not the exact embedded script: status=%d error=%v", w.Code, err)
			}
		})
	}
	for _, path := range []string{"/assets/setup-checks.html", "/assets/setup-checks-private.json"} {
		t.Run(path, func(t *testing.T) {
			h, _, _, _ := loginFixture(t)
			h.protocol = &protocolBinding{}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://mail.example.test"+path, nil))
			if w.Code != http.StatusNotFound {
				t.Fatal("checks asset allowlist widened", w.Code)
			}
		})
	}
}
