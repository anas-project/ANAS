package auth_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/gopeed/auth"
)

// TEST_CASES: GPD-T-014
func TestRecoveryPageRequiresFreshIdentityAndNeverWakesEngine(t *testing.T) {
	var calls atomic.Int64
	f := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(204)
	}))
	for _, path := range []string{"/", "/_anas/recovery"} {
		response := f.request("GET", path, nil, "", nil)
		if response.Code != 303 || response.Header().Get("Location") != "/oidc/login" {
			t.Fatal("recovery bypassed authentication")
		}
	}
	for _, path := range []string{"/_anas/recovery.js", "/_anas/recovery.css"} {
		if f.request("GET", path, nil, "", nil).Code != 401 {
			t.Fatal("recovery asset bypassed authentication")
		}
	}
	old := f.login(anchorA, time.Now().Add(-time.Minute))
	cutoff := time.Now().Add(-20 * time.Second).Truncate(time.Second)
	if f.notify(f.logoutToken(anchorA, cutoff, "recovery-page-cutoff")).Code != 200 {
		t.Fatal("policy notification")
	}
	if f.request("GET", "/_anas/recovery", old, "", nil).Code != 303 {
		t.Fatal("old session reached page instead of fresh login")
	}
	fresh := f.login(anchorA, cutoff.Add(time.Second))
	for _, path := range []string{"/", "/_anas/recovery", "/_anas/recovery.js", "/_anas/recovery.css", "/_anas/session"} {
		response := f.request("GET", path, fresh, "", nil)
		if response.Code != 200 || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("recovery path unavailable or cached: %s %d", path, response.Code)
		}
		if path == "/" || path == "/_anas/recovery" {
			for _, header := range []string{"default-src 'none'", "frame-ancestors 'none'", "form-action 'none'", "base-uri 'none'"} {
				if !strings.Contains(response.Header().Get("Content-Security-Policy"), header) {
					t.Fatal("missing page restriction", header)
				}
			}
			if !strings.Contains(response.Body.String(), "Confirm recovery") || !strings.Contains(response.Body.String(), "paused stay paused") ||
				strings.Contains(response.Body.String(), fresh.Value) || strings.Contains(response.Body.String(), anchorA) {
				t.Fatal("unclear recovery consent or identity leaked into page")
			}
		}
	}
	if calls.Load() != 0 {
		t.Fatal("recovery or assets acquired backend")
	}
	if f.request("GET", "/api/v1/tasks", fresh, "", nil).Code != 403 {
		t.Fatal("blocked tasks reached engine")
	}
	var session struct {
		CSRF     string `json:"csrf_token"`
		Pending  bool   `json:"stop_pending"`
		Required bool   `json:"resume_required"`
	}
	response := f.request("GET", "/_anas/session", fresh, "", nil)
	if json.Unmarshal(response.Body.Bytes(), &session) != nil || !session.Pending || !session.Required {
		t.Fatal("pending state hidden")
	}
	headers := map[string]string{"Origin": f.options.Origin, "X-CSRF-Token": session.CSRF}
	if f.request("POST", "/_anas/resume", fresh, "", headers).Code != 409 {
		t.Fatal("resumed before stop proof")
	}
	if err := f.server.ConfirmStopped(anchorA, cutoff); err != nil {
		t.Fatal(err)
	}
	for _, headers := range []map[string]string{{"Origin": f.options.Origin, "X-CSRF-Token": "wrong"}, {"Origin": "https://other.example", "X-CSRF-Token": session.CSRF}} {
		if f.request("POST", "/_anas/resume", fresh, "", headers).Code != 403 {
			t.Fatal("recovery bypassed CSRF/origin")
		}
	}
	if f.request("POST", "/_anas/resume", fresh, "", headers).Code != 204 || calls.Load() != 0 {
		t.Fatal("resume failed or woke a backend")
	}
	if f.request("GET", "/_anas/recovery", fresh, "", nil).Code != 200 || calls.Load() != 0 {
		t.Fatal("ready page started backend")
	}
	if f.request("GET", "/", fresh, "", nil).Code != 204 || calls.Load() != 1 {
		t.Fatal("explicit Open Gopeed did not reach original route")
	}
}

// TEST_CASES: GPD-T-014
func TestRecoveryPageTranslationsAndFixedRoutes(t *testing.T) {
	f := newFixture(t, nil)
	cookie := f.login(anchorA, time.Now().Add(-time.Minute))
	for _, test := range []struct{ path, accept, language, title string }{
		{"/_anas/recovery", "zh-CN, en;q=0.5", "zh-CN", "确认恢复"},
		{"/_anas/recovery?lang=zh-TW", "en", "zh-TW", "確認恢復"},
		{"/_anas/recovery?lang=unknown", "zh-CN", "en", "Confirm recovery"},
		{"/_anas/recovery?lang=%3Cscript%3E&next=https://foreign.invalid/", "en", "en", "Confirm recovery"},
	} {
		r := f.request("GET", test.path, cookie, "", map[string]string{"Accept-Language": test.accept})
		if r.Code != 200 || r.Header().Get("Content-Language") != test.language || !strings.Contains(r.Body.String(), test.title) ||
			strings.Contains(r.Body.String(), "foreign.invalid") || strings.Contains(r.Body.String(), "<script>") {
			t.Fatal("untrusted language/return target", test.path)
		}
	}
	for _, path := range []string{"/_anas/recovery", "/_anas/recovery.js", "/_anas/recovery.css"} {
		if f.request("POST", path, cookie, "", map[string]string{"Origin": f.options.Origin}).Code != 405 {
			t.Fatal("asset mutation accepted")
		}
	}
}

// TEST_CASES: GPD-T-014
func TestNewRevocationDuringRecoveryIsNotShownAsSuccess(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.server.Close(); err != nil {
		t.Fatal(err)
	}
	initial := time.Now().Add(-30 * time.Second).Truncate(time.Second)
	f.options.Resume = func(_ context.Context, anchor string) error {
		if anchor != anchorA {
			t.Fatal("caller selected another user")
		}
		if f.notify(f.logoutToken(anchorA, time.Now().Add(-time.Second), "during-confirmation")).Code != 200 {
			t.Fatal("new event")
		}
		return nil
	}
	var err error
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	if f.notify(f.logoutToken(anchorA, initial, "initial-confirmation")).Code != 200 {
		t.Fatal("initial event")
	}
	if err := f.server.ConfirmStopped(anchorA, initial); err != nil {
		t.Fatal(err)
	}
	cookie := f.login(anchorA, initial.Add(time.Second))
	var session struct {
		CSRF string `json:"csrf_token"`
	}
	r := f.request("GET", "/_anas/session", cookie, "", nil)
	if json.Unmarshal(r.Body.Bytes(), &session) != nil {
		t.Fatal("state")
	}
	r = f.request("POST", "/_anas/resume", cookie, "", map[string]string{"Origin": f.options.Origin, "X-CSRF-Token": session.CSRF})
	if r.Code != 409 || len(f.server.PendingStops()) != 1 {
		t.Fatal("new revocation lost during confirmation")
	}
	if f.request("GET", "/api/v1/tasks", cookie, "", nil).Code != 401 {
		t.Fatal("old session survived new event")
	}
}
