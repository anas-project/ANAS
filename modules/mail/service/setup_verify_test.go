// TEST_CASES: MAILMOD-T-005
package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type verificationSource struct {
	reports []ingressReport
	calls   int
	after   func()
}

func (s *verificationSource) Inspect(context.Context) []ingressReport {
	s.calls++
	if s.after != nil {
		s.after()
	}
	return s.reports
}

func verificationFixture(t *testing.T) (*loginHandler, *setupHTTPStore, *setupHTTPDirectory, *verificationSource) {
	t.Helper()
	h, login, _, dir := loginFixture(t)
	draft := store.SetupDraft{Inbound: "worker-r2", Domain: "example.test", SourceURL: "https://source.example.test", IngressSecretRef: "secrets.MAIL_SOURCE", Outbound: store.SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: store.SetupLimits{MailboxBytes: 1024, MessagesPerMinute: 10, CloudBytes: 4096, DeliveredDays: 7}}
	data := &setupHTTPStore{httpStore: login, state: store.SetupState{Revision: 3, Draft: draft}}
	d := &setupHTTPDirectory{httpDirectory: dir, admin: true}
	source := &verificationSource{reports: []ingressReport{{ID: "source-id", Provider: "worker-r2", Mode: "active", Domains: []string{"example.test"}, CloudCheck: "observed", LocalCheck: "observed", RuleRead: "observed", binding: &ingress.SourceSpec{Origin: draft.SourceURL, CapacityBytes: 4096, DeliveredDays: 7}, Local: &store.IngressStatus{Complete: 99, RouteRevision: 42}}}}
	h.store, h.directory, h.sources = data, d, source
	h.lookupMX = func(context.Context, string) ([]*net.MX, error) {
		return []*net.MX{{Host: "mx.example.test.", Pref: 10}}, nil
	}
	h.lookupIP = func(_ context.Context, family, _ string) ([]net.IP, error) {
		if family == "ip4" {
			return []net.IP{net.ParseIP("192.0.2.1")}, nil
		}
		return []net.IP{net.ParseIP("2001:db8::1")}, nil
	}
	h.coordinator = &mailCoordinator{lastSuccess: time.Now().UTC()}
	return h, data, d, source
}

func verificationRequest(h http.Handler, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "https://mail.example.test/api/setup/verify", strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
	r.Header.Set("Origin", "https://mail.example.test")
	r.Header.Set("Content-Type", "application/json")
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func verificationCheck(t *testing.T, result setupVerification, id string) setupVerificationCheck {
	t.Helper()
	for _, check := range result.Checks {
		if check.ID == id {
			return check
		}
	}
	t.Fatal("missing check", id)
	return setupVerificationCheck{}
}

func TestSetupVerificationAccountQuotaRequiresExplicitDirectPaths(t *testing.T) {
	for _, tc := range []struct {
		name, inbound, outbound, quota, cloud, reason, action string
	}{
		{"direct both ways", "direct", "direct", "not-applicable", "not-applicable", "direct-no-cloud-source", "none"},
		{"direct receiving and Resend", "direct", "resend", "unknown", "not-applicable", "account-quota-unknown", "review-provider-quota"},
		{"direct receiving and SMTP relay", "direct", "smtp", "unknown", "not-applicable", "account-quota-unknown", "review-provider-quota"},
		{"outbound not selected", "direct", "", "unknown", "not-applicable", "account-quota-unknown", "review-provider-quota"},
		{"cloud receiving and direct sending", "worker-r2", "direct", "unknown", "unknown", "account-quota-unknown", "review-provider-quota"},
		{"inbound not selected", "", "direct", "unknown", "unknown", "account-quota-unknown", "review-provider-quota"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, data, _, _ := verificationFixture(t)
			data.state.Draft.Inbound = tc.inbound
			data.state.Draft.Outbound.Provider = tc.outbound
			w := verificationRequest(h, `{"revision":3}`, nil)
			var result setupVerification
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal("verification response", w.Code, w.Body.String())
			}
			quota := verificationCheck(t, result, "account_quota")
			if quota.State != tc.quota || quota.Reason != tc.reason || quota.Action != tc.action || quota.Layer != "account" || quota.CheckedAt.IsZero() {
				t.Fatal("verification must not dismiss an outbound account quota", quota)
			}
			if cloud := verificationCheck(t, result, "cloud_storage"); cloud.State != tc.cloud {
				t.Fatal("cloud storage must remain specific to receiving", cloud)
			}
			if result.Enabled || result.CanEnable || data.saves != 0 {
				t.Fatal("quota observation changed or enabled the draft")
			}
		})
	}
}

func TestSetupVerificationNeverPromotesRuntimeObservationsOrHistoricalDelivery(t *testing.T) {
	h, data, _, source := verificationFixture(t)
	w := verificationRequest(h, `{"revision":3}`, nil)
	var result setupVerification
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	if result.Enabled || result.CanEnable || result.Revision != 3 || result.CheckedAt.IsZero() || data.saves != 0 || source.calls != 1 {
		t.Fatal("observation changed configuration or claimed activation", result, data.saves, source.calls)
	}
	if result.DNS == nil || result.DNS.Status != "observed" || len(result.DNS.Records) != 1 {
		t.Fatal("actual DNS observation missing", result.DNS)
	}
	for _, id := range []string{"draft", "inbound_configuration", "source_access", "dependencies"} {
		if got := verificationCheck(t, result, id); got.State != "passed" || got.Layer == "end-to-end" {
			t.Fatal(id, got)
		}
	}
	if got := verificationCheck(t, result, "local_delivery"); got.State != "unknown" || got.Reason != "historical-delivery-not-verification" {
		t.Fatal(got)
	}
	for _, check := range result.Checks {
		if check.CheckedAt.IsZero() || check.Reason == "" || check.Action == "" || check.Layer == "end-to-end" && check.State == "passed" {
			t.Fatal("unsupported evidence", check)
		}
	}
	for _, forbidden := range []string{"session-secret", "private-group", "secrets.MAIL_SOURCE", "source-id", "token", "password"} {
		if strings.Contains(w.Body.String(), forbidden) {
			t.Fatal("private identity or credential reflected", forbidden)
		}
	}
}

func TestSetupVerificationRejectsChangedDraftOrAuthorization(t *testing.T) {
	for _, mode := range []string{"stale", "revision-changed", "fields-changed", "role-removed", "session-revoked", "role-removed-during-final-read"} {
		t.Run(mode, func(t *testing.T) {
			h, data, dir, source := verificationFixture(t)
			want, calls := 409, 1
			switch mode {
			case "stale":
				data.state.Revision++
				calls = 0
			case "revision-changed":
				source.after = func() { data.state.Revision++ }
			case "fields-changed":
				source.after = func() { data.state.Draft.Domain = "other.test" }
			case "role-removed":
				want = 403
				source.after = func() { dir.admin = false }
			case "session-revoked":
				want = 401
				source.after = func() { data.httpStore.sessionErr = store.ErrSessionDenied }
			case "role-removed-during-final-read":
				want = 403
				reads := 0
				data.afterDraft = func() {
					reads++
					if reads == 2 {
						dir.admin = false
					}
				}
			}
			w := verificationRequest(h, `{"revision":3}`, nil)
			if w.Code != want || source.calls != calls || data.saves != 0 || strings.Contains(w.Body.String(), `"checks"`) {
				t.Fatal(w.Code, w.Body.String(), source.calls, data.saves)
			}
		})
	}
}

func TestSetupVerificationRejectsAmbiguousInputsBeforeObservation(t *testing.T) {
	for _, body := range []string{`{}`, `{"revision":null}`, `{"revision":0}`, `{"revision":-1}`, `{"revision":3,"revision":3}`, `{"Revision":3}`, `{"revision":"3"}`, `{"revision":3,"enabled":true}`, `{"revision":3,"password":"never-echo-this"}`, `{"revision":3} {}`, `{"revision":9007199254740991}`} {
		t.Run(body, func(t *testing.T) {
			h, _, _, source := verificationFixture(t)
			w := verificationRequest(h, body, nil)
			if w.Code != 400 || source.calls != 0 || strings.Contains(w.Body.String(), "never-echo-this") {
				t.Fatal(w.Code, w.Body.String(), source.calls)
			}
		})
	}
	for _, mode := range []string{"origin", "duplicate-origin", "query", "empty-query", "content-type", "duplicate-content-type", "no-session", "non-admin"} {
		t.Run(mode, func(t *testing.T) {
			h, _, dir, source := verificationFixture(t)
			want := 400
			w := verificationRequest(h, `{"revision":3}`, func(r *http.Request) {
				switch mode {
				case "origin":
					r.Header.Set("Origin", "https://foreign.test")
					want = 403
				case "duplicate-origin":
					r.Header.Add("Origin", "https://mail.example.test")
					want = 403
				case "query":
					r.URL.RawQuery = "revision=3"
				case "empty-query":
					r.URL.ForceQuery = true
				case "content-type":
					r.Header.Set("Content-Type", "text/plain")
				case "duplicate-content-type":
					r.Header.Add("Content-Type", "application/json")
				case "no-session":
					r.Header.Del("Cookie")
					want = 401
				case "non-admin":
					dir.admin = false
					want = 403
				}
			})
			if w.Code != want || source.calls != 0 {
				t.Fatal(w.Code, w.Body.String(), source.calls)
			}
		})
	}
}

func TestSetupVerificationRejectsSourceDriftAndUnavailableObservations(t *testing.T) {
	for _, mode := range []string{"missing", "origin", "draining", "mode", "capacity", "retention", "notification", "duplicate", "authentication", "identity", "local", "direct"} {
		t.Run(mode, func(t *testing.T) {
			h, data, _, sources := verificationFixture(t)
			id, expected := "inbound_configuration", "failed"
			switch mode {
			case "missing":
				sources.reports = nil
				expected = "missing"
			case "origin":
				sources.reports[0].binding.Origin = "https://other.test"
			case "draining":
				sources.reports[0].Mode = "draining"
				expected = "missing"
			case "mode":
				sources.reports[0].Provider = "cloud-relay"
			case "capacity":
				sources.reports[0].binding.CapacityBytes++
			case "retention":
				sources.reports[0].binding.DeliveredDays++
			case "notification":
				sources.reports[0].binding.Notifications = true
			case "duplicate":
				sources.reports = append(sources.reports, sources.reports[0])
			case "authentication":
				id = "source_access"
				sources.reports[0].CloudCheck = "authentication-failed"
			case "identity":
				id = "source_access"
				sources.reports[0].CloudCheck = "identity-changed"
			case "local":
				id, expected = "source_access", "unknown"
				sources.reports[0].LocalCheck = "unavailable"
			case "direct":
				data.state.Draft.Inbound = "direct"
				data.state.Draft.SourceURL = ""
				data.state.Draft.IngressSecretRef = ""
				expected = "missing"
			}
			result := h.verifySetup(t.Context(), data.state)
			if result.CanEnable || result.Enabled || verificationCheck(t, result, id).State != expected {
				t.Fatal(mode, result)
			}
			if mode == "direct" && verificationCheck(t, result, "cloud_storage").State != "not-applicable" {
				t.Fatal("direct required cloud evidence")
			}
		})
	}
}

func TestSetupVerificationKeepsCurrentFailuresOverPriorProof(t *testing.T) {
	for _, tc := range []struct{ id, state, reason string }{
		{"source_access", "failed", "source-unreachable"},
		{"source_access", "unknown", "source-rate-limited"},
		{"source_access", "unknown", "source-observation-unavailable"},
		{"cloud_storage", "failed", "source-storage-pressure"},
		{"routing", "failed", "cloudflare-rule-conflict"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			h, _, _, sources := readinessProofFixture(t)
			v := &sources.reports[0]
			switch tc.reason {
			case "source-unreachable":
				v.CloudCheck = "unreachable"
			case "source-rate-limited":
				v.CloudCheck = "rate-limited"
			case "source-observation-unavailable":
				v.LocalCheck = "unavailable"
			case "source-storage-pressure":
				v.Cloud = &ingress.SourceStatus{CapacityBytes: 4096, UsedBytes: 4095, Alert: &ingress.SourceAlert{Code: "capacity-or-admission-limit"}}
			case "cloudflare-rule-conflict":
				v.Local.RouteError = tc.reason
			}
			verify := func() setupVerification {
				w := verificationRequest(h, `{"revision":3}`, nil)
				var result setupVerification
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
					t.Fatal("verification response", w.Code)
				}
				return result
			}
			result := verify()
			c := verificationCheck(t, result, tc.id)
			if c.State != tc.state || c.Reason != tc.reason || result.InboundEnabled || result.CanEnable || result.Enabled {
				t.Fatal("fresh failure hidden by previous proof", c)
			}
			if tc.id != "source_access" && !setupReadinessCheckPassed(result.Checks, "source_access") {
				t.Fatal("storage or routing failure changed authentication")
			}
			v.CloudCheck, v.LocalCheck, v.Local.RouteError = "observed", "observed", ""
			v.Cloud = &ingress.SourceStatus{CapacityBytes: 4096, UsedBytes: 2048}
			if !verify().InboundEnabled {
				t.Fatal("valid proof still blocked after recovery")
			}
		})
	}
}

func TestSetupVerificationDistinguishesStaleAndFailedDependencies(t *testing.T) {
	for _, mode := range []string{"missing", "stale", "future", "failed", "recent"} {
		t.Run(mode, func(t *testing.T) {
			h := &loginHandler{coordinator: &mailCoordinator{}}
			now := time.Now().UTC()
			want := "unknown"
			switch mode {
			case "stale":
				h.coordinator.lastSuccess = now.Add(-3 * time.Minute)
			case "future":
				h.coordinator.lastSuccess = now.Add(time.Minute)
			case "failed":
				h.coordinator.lastSuccess = now
				h.coordinator.lastError = "private-error"
				want = "failed"
			case "recent":
				h.coordinator.lastSuccess = now.Add(-time.Second)
				want = "passed"
			}
			result := h.dependencyObservation(now)
			if result.State != want || strings.Contains(result.Reason, "private") {
				t.Fatal(result)
			}
		})
	}
}

func TestReadinessExposesSafeGatesAndNeverPublishesAnUnverifiedService(t *testing.T) {
	h, _, _, sources := verificationFixture(t)
	w := httptest.NewRecorder()
	handler(nil, h).ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	var result struct {
		Status    string                   `json:"status"`
		Enabled   bool                     `json:"enabled"`
		CanEnable bool                     `json:"can_enable"`
		Checks    []setupVerificationCheck `json:"checks"`
	}
	if w.Code != 503 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Enabled || result.CanEnable || len(result.Checks) < 3 || sources.calls != 0 {
		t.Fatal(w.Code, w.Body.String(), sources.calls)
	}
	for _, value := range []string{"example.test", "source-id", "session-secret", "private-group"} {
		if strings.Contains(w.Body.String(), value) {
			t.Fatal("public readiness leaked administrator data", value)
		}
	}
	for _, input := range []struct {
		method, path string
		status       int
	}{{"POST", "/readyz", 405}, {"GET", "/readyz?draft=3", 400}, {"GET", "/readyz?", 400}} {
		w := httptest.NewRecorder()
		handler(nil, h).ServeHTTP(w, httptest.NewRequest(input.method, input.path, nil))
		if w.Code != input.status {
			t.Fatal(input, w.Code)
		}
	}
}
