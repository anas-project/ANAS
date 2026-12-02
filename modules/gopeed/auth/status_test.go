// TEST_CASES: GPD-T-010
package auth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/gopeed/auth"
)

const anchorOther = "00000000-0000-4000-8000-000000000009"

func TestTopLevelNavigationDetection(t *testing.T) {
	for _, row := range []struct {
		method, mode, accept string
		want                 bool
	}{
		{"GET", "navigate", "", true},
		{"GET", "cors", "text/html", false},
		{"GET", "", "text/html,application/xhtml+xml", true},
		{"GET", "", "application/json", false},
		{"POST", "navigate", "text/html", false},
	} {
		r := httptest.NewRequest(row.method, "https://downloads.example/", nil)
		if row.mode != "" {
			r.Header.Set("Sec-Fetch-Mode", row.mode)
		}
		r.Header.Set("Accept", row.accept)
		if auth.Navigation(r) != row.want {
			t.Fatalf("%+v", row)
		}
	}
}

func TestSignInOutcomesUseLocalizedPagesWithoutIdentityDetails(t *testing.T) {
	f := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	w := f.callback(anchorOther, time.Now().Add(-time.Minute), map[string]string{"Accept-Language": "zh-CN"})
	body := w.Body.String()
	if w.Code != 403 || !strings.Contains(body, "此账号未开通下载服务") || !strings.Contains(body, `href="/oidc/login?reauth=1"`) || strings.Contains(body, anchorOther) {
		t.Fatalf("not-enabled page: %d %q", w.Code, body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie && c.MaxAge >= 0 {
			t.Fatal("not-enabled identity received a session")
		}
	}
	if w := f.request("GET", "/oidc/callback?state=x&code=y", nil, "", nil); w.Code != 401 || !strings.Contains(w.Body.String(), "Sign-in was not completed") {
		t.Fatalf("login failure page: %d", w.Code)
	}
	if w := f.request("GET", "/_anas/status.css", nil, "", nil); w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/css") {
		t.Fatal("public status stylesheet unavailable", w.Code)
	}
	if w := f.request("GET", "/_anas/status.js", nil, "", nil); w.Code != 401 {
		t.Fatal("anonymous wake script served")
	}
	cookie := f.login(anchorA, time.Now().Add(-time.Minute))
	if w := f.request("GET", "/_anas/status.js", cookie, "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "/_anas/wake") {
		t.Fatal("wake script unavailable", w.Code)
	}
}

func TestStatusPageKindsAreLocalizedAndCarryWakeMessagesOnlyWhenStarting(t *testing.T) {
	for _, kind := range []string{auth.StatusCapacityFull, auth.StatusSpaceLow, auth.StatusUnavailable, auth.StatusSignedOut, auth.StatusStarting} {
		for language, marker := range map[string]string{"en": `lang="en"`, "zh-TW": `lang="zh-TW"`} {
			r := httptest.NewRequest("GET", "https://downloads.example/", nil)
			r.Header.Set("Accept-Language", language)
			w := httptest.NewRecorder()
			auth.WriteStatus(w, r, 503, kind)
			body := w.Body.String()
			starting := strings.Contains(body, "/_anas/status.js")
			if w.Code != 503 || !strings.Contains(body, marker) || w.Header().Get("Cache-Control") != "no-store" || starting != (kind == auth.StatusStarting) {
				t.Fatalf("%s/%s: %q", kind, language, body)
			}
			if starting && strings.Count(body, "data-state=") != 3 {
				t.Fatal("wake failure messages missing")
			}
		}
	}
}

func TestColdPageLoadShowsStartingPageAndExplicitWakeStartsOnlyOwnEngine(t *testing.T) {
	f := newFixture(t, nil)
	_, api, hits, _, _ := gatewayWorkflow(t, f, gatewayPolicy(t), nil)
	cookie := f.login(anchorA, time.Now().Add(-time.Minute))
	navigate := map[string]string{"Sec-Fetch-Mode": "navigate", "Accept-Language": "zh-CN"}
	w := f.request("GET", "/", cookie, "", navigate)
	if w.Code != 202 || !strings.Contains(w.Body.String(), "正在启动下载服务") || len(api.starts) != 0 || hits[0].Load() != 0 {
		t.Fatalf("cold page load waited on or started the engine: %d starts=%v", w.Code, api.starts)
	}
	if w := f.request("GET", "/_anas/wake", cookie, "", nil); w.Code != 405 {
		t.Fatal("wake accepted GET", w.Code)
	}
	if w := f.request("POST", "/_anas/wake", cookie, "", map[string]string{"Origin": "https://other.example"}); w.Code != 403 || len(api.starts) != 0 {
		t.Fatal("cross-origin wake accepted")
	}
	if w := f.request("POST", "/_anas/wake", cookie, "", map[string]string{"Origin": f.options.Origin}); w.Code != 204 {
		t.Fatal("explicit wake failed", w.Code)
	}
	if api.starts["u-"+strings.Repeat("a", 32)] != 1 || api.starts["u-"+strings.Repeat("b", 32)] != 0 || hits[0].Load() != 0 {
		t.Fatalf("wake touched the wrong engine or proxied a request: %v", api.starts)
	}
	// Once verified, API calls reach the engine directly.
	if w := f.request("GET", "/api/v1/tasks", cookie, "", nil); w.Code != 200 || w.Body.String() != anchorA {
		t.Fatal("ready engine not proxied", w.Code)
	}
}

func TestGatewayRefusalsCarryStateForShellAndPagesForNavigation(t *testing.T) {
	f := newFixture(t, nil)
	gatewayWorkflow(t, f, gatewayPolicy(t), nil)
	cookie := f.login(anchorA, time.Now().Add(-time.Minute))
	origin := map[string]string{"Origin": f.options.Origin}
	if w := f.request("PUT", "/api/v1/config", cookie, "{}", origin); w.Code != 403 || w.Header().Get("X-ANAS-Download-State") != "managed_setting" {
		t.Fatal("managed setting refusal unmarked", w.Code)
	}
	if w := f.request("POST", "/api/v1/tasks", cookie, `{"opts":{"path":"/state"}}`, origin); w.Code != 403 || w.Header().Get("X-ANAS-Download-State") != "target_denied" {
		t.Fatal("target refusal unmarked", w.Code)
	}
}
