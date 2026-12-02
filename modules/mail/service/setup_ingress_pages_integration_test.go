// TEST_CASES: MAILMOD-T-119 MAILMOD-T-120
package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// This exercises the actual ServeHTTP router and embedded filesystem. Browser
// fixtures that serve files directly cannot detect missing ELF embed entries or
// an omitted server asset allowlist entry.
func TestSetupIngressEmbeddedPagesReachable(t *testing.T) {
	for _, page := range []struct{ path, file, asset string }{
		{"/setup/inbound", "setup-inbound.html", "setup-inbound.js"},
		{"/setup/source-switch", "setup-source-switch.html", "setup-source-switch.js"},
	} {
		for _, authority := range []string{"administrator", "anonymous", "member"} {
			t.Run(page.file+"/"+authority, func(t *testing.T) {
				h, login, _, directory := loginFixture(t)
				data := &setupHTTPStore{httpStore: login}
				h.store = data
				h.directory = &setupHTTPDirectory{httpDirectory: directory, admin: authority != "member"}
				r := httptest.NewRequest(http.MethodGet, "https://mail.example.test"+page.path, nil)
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
						t.Fatal("protected page exposed")
					}
					return
				}
				embedded, err := mailUI.ReadFile("ui/" + page.file)
				if err != nil || len(embedded) == 0 || !bytes.Equal(embedded, w.Body.Bytes()) || !strings.Contains(w.Body.String(), "/assets/"+page.asset) {
					t.Fatal("page did not serve its embedded body and script")
				}
				if w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") {
					t.Fatal("page response policy missing")
				}
			})
		}
	}
	for _, file := range []string{"setup-inbound.js", "setup-inbound-words.js", "setup-source-switch.js", "setup-source-switch-words.js"} {
		t.Run(file, func(t *testing.T) {
			h, _, _, _ := loginFixture(t)
			h.protocol = &protocolBinding{}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://mail.example.test/assets/"+file, nil))
			embedded, err := mailUI.ReadFile("ui/" + file)
			if err != nil || len(embedded) == 0 || w.Code != 200 || !bytes.Equal(embedded, w.Body.Bytes()) || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
				t.Fatalf("embedded script unreachable: status=%d error=%v", w.Code, err)
			}
		})
	}
	for _, path := range []string{"/assets/setup-source-switch.html", "/assets/private-provider.json"} {
		t.Run(path, func(t *testing.T) {
			h, _, _, _ := loginFixture(t)
			h.protocol = &protocolBinding{}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://mail.example.test"+path, nil))
			if w.Code != http.StatusNotFound {
				t.Fatal("asset router exposed an unlisted file", w.Code)
			}
		})
	}
}
