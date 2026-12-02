// TEST_CASES: MAILMOD-T-120
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

type switchHTTPBackend struct {
	view                                 store.IngressSwitchView
	created                              bool
	err                                  error
	starts, steps, reads, histories      int
	authority                            store.SetupVerificationAuthority
	start                                store.IngressSwitchRequest
	step                                 store.IngressSwitchStepRequest
	beforeCheck, afterRead, beforeReturn func()
}

func (b *switchHTTPBackend) Start(ctx context.Context, a store.SetupVerificationAuthority, input store.IngressSwitchRequest, check func(context.Context) error) (store.IngressSwitchView, bool, error) {
	b.starts++
	b.authority = a
	b.start = input
	if b.beforeCheck != nil {
		b.beforeCheck()
	}
	if err := check(ctx); err != nil {
		return store.IngressSwitchView{}, false, err
	}
	if b.beforeReturn != nil {
		b.beforeReturn()
	}
	return b.view, b.created, b.err
}
func (b *switchHTTPBackend) Step(ctx context.Context, a store.SetupVerificationAuthority, input store.IngressSwitchStepRequest, check func(context.Context) error) (store.IngressSwitchView, bool, error) {
	b.steps++
	b.authority = a
	b.step = input
	if b.beforeCheck != nil {
		b.beforeCheck()
	}
	if err := check(ctx); err != nil {
		return store.IngressSwitchView{}, false, err
	}
	if b.beforeReturn != nil {
		b.beforeReturn()
	}
	return b.view, b.created, b.err
}
func (b *switchHTTPBackend) Read(_ context.Context, a store.SetupVerificationAuthority, _ string) (store.IngressSwitchView, error) {
	b.reads++
	b.authority = a
	if b.afterRead != nil {
		b.afterRead()
	}
	return b.view, b.err
}
func (b *switchHTTPBackend) History(_ context.Context, a store.SetupVerificationAuthority) ([]store.IngressSwitchView, error) {
	b.histories++
	b.authority = a
	if b.afterRead != nil {
		b.afterRead()
	}
	return []store.IngressSwitchView{b.view}, b.err
}

const switchHTTPStartBody = `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","from_source_id":"10000000-0000-4000-8000-000000000001","from_generation":"10000000-0000-4000-8000-000000000002","target_source_id":"20000000-0000-4000-8000-000000000001","target_generation":"20000000-0000-4000-8000-000000000002","addresses":["member@example.test"]}`
const switchHTTPStepBody = `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":2,"address":"member@example.test","action":"target-local","step_operation_id":"verify-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}`

func switchHTTPFixture(t *testing.T) (*ingressSwitchHandler, *switchHTTPBackend, *setupHTTPDirectory) {
	t.Helper()
	h, _, directory, _ := ledgerHTTPFixture(t)
	backend := &switchHTTPBackend{created: true, view: store.IngressSwitchView{OperationID: "verify-" + strings.Repeat("a", 32), Version: 2, State: "pending", Reason: "explicit-switch-pending", Children: []store.IngressSwitchChildView{}}}
	return &ingressSwitchHandler{s: h, backend: backend}, backend, directory
}
func switchHTTPRequest(h *ingressSwitchHandler, method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://mail.example.test"+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
	r.Header.Set("Origin", "https://mail.example.test")
	r.Header.Set("Content-Type", "application/json")
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	h.serve(w, r)
	return w
}
func switchNoPrivateHTTP(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	for _, value := range []string{"session-secret", "private-provider", "private-db", "mpb-", "mvr-", "lease_token", "owner_anchor", "authorization_epoch", "projection_revision", "private_publication_handle"} {
		if strings.Contains(w.Body.String(), value) {
			t.Fatalf("private value exposed: %s", value)
		}
	}
}

func TestIngressSwitchHTTPRejectsClientAuthorityAndAmbiguousInput(t *testing.T) {
	cases := []struct {
		name, body string
		change     func(*http.Request)
		status     int
	}{
		{"wrong-origin", switchHTTPStartBody, func(r *http.Request) { r.Header.Set("Origin", "https://foreign.test") }, 403},
		{"duplicate-origin", switchHTTPStartBody, func(r *http.Request) { r.Header.Add("Origin", "https://mail.example.test") }, 403},
		{"no-origin", switchHTTPStartBody, func(r *http.Request) { r.Header.Del("Origin") }, 403},
		{"query", switchHTTPStartBody, func(r *http.Request) { r.URL.RawQuery = "ready=true" }, 403},
		{"force-query", switchHTTPStartBody, func(r *http.Request) { r.URL.ForceQuery = true }, 403},
		{"duplicate-media", switchHTTPStartBody, func(r *http.Request) { r.Header.Add("Content-Type", "application/json") }, 400},
		{"form-media", switchHTTPStartBody, func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") }, 400},
		{"duplicate-key", strings.Replace(switchHTTPStartBody, `"addresses":`, `"addresses":[],"addresses":`, 1), nil, 400},
		{"case-key", strings.Replace(switchHTTPStartBody, `"operation_id"`, `"OPERATION_ID"`, 1), nil, 400},
		{"missing-generation", strings.Replace(switchHTTPStartBody, `,"target_generation":"20000000-0000-4000-8000-000000000002"`, "", 1), nil, 400},
		{"null-addresses", strings.Replace(switchHTTPStartBody, `["member@example.test"]`, `null`, 1), nil, 400},
		{"repeated-address", strings.Replace(switchHTTPStartBody, `["member@example.test"]`, `["member@example.test","member@example.test"]`, 1), nil, 400},
		{"unnormalized-address", strings.Replace(switchHTTPStartBody, "member@example.test", "Member@example.test", 1), nil, 400},
		{"same-source", strings.Replace(switchHTTPStartBody, "20000000-0000-4000-8000-000000000001", "10000000-0000-4000-8000-000000000001", 1), nil, 400},
		{"raw-proof", strings.TrimSuffix(switchHTTPStartBody, "}") + `,"ready":true,"private_publication_handle":"mpb-private-provider"}`, nil, 400},
		{"raw-claim", strings.TrimSuffix(switchHTTPStartBody, "}") + `,"owner_anchor":"private-provider","lease_token":"private-provider"}`, nil, 400},
		{"extra-json", switchHTTPStartBody + `{}`, nil, 400},
		{"body-bound", strings.Repeat(" ", 2<<20) + switchHTTPStartBody, nil, 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, b, _ := switchHTTPFixture(t)
			w := switchHTTPRequest(h, "POST", "/api/ingress/switch", tc.body, tc.change)
			if w.Code != tc.status || b.starts+b.steps+b.reads+b.histories != 0 {
				t.Fatalf("rejected input entered backend: status=%d calls=%d", w.Code, b.starts+b.steps+b.reads+b.histories)
			}
			switchNoPrivateHTTP(t, w)
		})
	}
}

func TestIngressSwitchHTTPCurrentAdministratorAndSafeErrors(t *testing.T) {
	for _, mode := range []string{"not-admin", "duplicate-session", "admin-lost-before-step", "admin-lost-after-read", "admin-lost-after-success", "unknown-effect", "private-provider-error"} {
		t.Run(mode, func(t *testing.T) {
			h, b, directory := switchHTTPFixture(t)
			method, path, body, want := "POST", "/api/ingress/switch/step", switchHTTPStepBody, 403
			var change func(*http.Request)
			switch mode {
			case "not-admin":
				directory.admin = false
			case "duplicate-session":
				change = func(r *http.Request) { r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"}) }
				want = 401
			case "admin-lost-before-step":
				b.beforeCheck = func() { directory.admin = false }
			case "admin-lost-after-read":
				method = "GET"
				path = "/api/ingress/switch?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
				body = ""
				b.afterRead = func() { directory.admin = false }
			case "admin-lost-after-success":
				b.beforeReturn = func() { directory.admin = false }
			case "unknown-effect":
				b.err = store.ErrIngressSwitchUnknown
				want = 409
			case "private-provider-error":
				b.err = errors.New("private-provider private-db password")
				want = 503
			}
			w := switchHTTPRequest(h, method, path, body, change)
			if w.Code != want {
				t.Fatalf("status=%d want=%d", w.Code, want)
			}
			if (mode == "not-admin" || mode == "duplicate-session") && b.starts+b.steps+b.reads+b.histories != 0 {
				t.Fatal("invalid current authority reached backend")
			}
			if (mode == "admin-lost-after-read" || mode == "admin-lost-after-success") && strings.Contains(w.Body.String(), `"switch"`) {
				t.Fatal("historical details returned after admin membership changed")
			}
			if mode == "admin-lost-after-success" && b.steps != 1 {
				t.Fatal("POST did not reach the success-return boundary before current authority changed")
			}
			switchNoPrivateHTTP(t, w)
		})
	}
}

func TestIngressSwitchHTTPHistoryAndOriginalOperationProjection(t *testing.T) {
	for _, mode := range []string{"start", "step", "duplicate-start", "duplicate-step", "read", "history", "read-with-body", "ambiguous-query", "get-step", "wrong-method", "new-step-with-client-receipt", "step-null-version", "step-unknown-action"} {
		t.Run(mode, func(t *testing.T) {
			h, b, _ := switchHTTPFixture(t)
			method, path, body, want := "POST", "/api/ingress/switch", switchHTTPStartBody, 202
			switch mode {
			case "step":
				path += "/step"
				body = switchHTTPStepBody
			case "duplicate-start":
				b.created = false
				want = 200
			case "duplicate-step":
				b.created = false
				path += "/step"
				body = switchHTTPStepBody
				want = 200
			case "read":
				method = "GET"
				path += "?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
				body = ""
				want = 200
			case "history":
				method = "GET"
				path = "/api/ingress/switches"
				body = ""
				want = 200
			case "read-with-body":
				method = "GET"
				path += "?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
				want = 400
			case "ambiguous-query":
				method = "GET"
				path += "?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
				body = ""
				want = 400
			case "get-step":
				method = "GET"
				path += "/step"
				body = ""
				want = 405
			case "wrong-method":
				method = "PUT"
				want = 405
			case "new-step-with-client-receipt":
				path += "/step"
				body = strings.TrimSuffix(switchHTTPStepBody, "}") + `,"receipt":"private-provider"}`
				want = 400
			case "step-null-version":
				path += "/step"
				body = strings.Replace(switchHTTPStepBody, `"version":2`, `"version":null`, 1)
				want = 400
			case "step-unknown-action":
				path += "/step"
				body = strings.Replace(switchHTTPStepBody, "target-local", "enable-all", 1)
				want = 400
			}
			w := switchHTTPRequest(h, method, path, body, nil)
			if w.Code != want {
				t.Fatalf("status=%d want=%d body=%s", w.Code, want, w.Body.String())
			}
			if method == "GET" && b.starts+b.steps != 0 {
				t.Fatal("GET entered a mutation route")
			}
			if want >= 400 && b.starts+b.steps+b.reads+b.histories != 0 {
				t.Fatal("invalid request entered backend")
			}
			if want == 200 || want == 202 {
				if b.authority.Session != "session-secret" || b.authority.Owner == "" || b.authority.Group == "" {
					t.Fatal("authority was not derived from actual current session/admin fixture")
				}
				var actual map[string]json.RawMessage
				if json.Unmarshal(w.Body.Bytes(), &actual) != nil || len(actual) != 2 || actual["schema"] == nil {
					t.Fatal("response did not use fixed public envelope")
				}
				if mode == "step" || mode == "duplicate-step" {
					if b.step.StepOperationID != "verify-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" || b.step.Action != "target-local" || b.step.Address != "member@example.test" {
						t.Fatal("fixed step identity changed")
					}
				}
			}
			switchNoPrivateHTTP(t, w)
		})
	}
}

func TestIngressSwitchHTTPRealRouterAndDeadlineBoundary(t *testing.T) {
	for _, mode := range []string{"start", "step", "history", "read", "wrong-host", "write-deadline-unavailable", "unwired", "encoded-path"} {
		t.Run(mode, func(t *testing.T) {
			h, backend, _ := switchHTTPFixture(t)
			h.s.switches = h
			method, path, body, want := "POST", "/api/ingress/switch", switchHTTPStartBody, 202
			write := 85 * time.Second
			switch mode {
			case "step":
				path += "/step"
				body = switchHTTPStepBody
			case "history":
				method, path, body, want, write = "GET", "/api/ingress/switches", "", 200, 30*time.Second
			case "read":
				method, path, body, want, write = "GET", "/api/ingress/switch?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "", 200, 30*time.Second
			case "wrong-host", "encoded-path":
				want = 400
			case "write-deadline-unavailable", "unwired":
				want = 503
			}
			r := httptest.NewRequest(method, "https://mail.example.test"+path, strings.NewReader(body))
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
			r.Header.Set("Origin", "https://mail.example.test")
			r.Header.Set("Content-Type", "application/json")
			w := &checksWriter{ResponseRecorder: httptest.NewRecorder(), fail: mode == "write-deadline-unavailable"}
			if mode == "wrong-host" {
				r.Host = "foreign.test"
			}
			if mode == "encoded-path" {
				r.URL.RawPath = "/api/ingress/%73witch"
			}
			if mode == "unwired" {
				h.s.switches = nil
			}
			before := time.Now()
			h.s.ServeHTTP(w, r)
			after := time.Now()
			if w.Code != want {
				t.Fatalf("router status=%d want=%d", w.Code, want)
			}
			calls := backend.starts + backend.steps + backend.reads + backend.histories
			if (want >= 400 && calls != 0) || (want < 400 && calls != 1) {
				t.Fatalf("router backend calls=%d for status=%d", calls, want)
			}
			if mode == "wrong-host" {
				if !w.deadline.IsZero() {
					t.Fatal("invalid host reached the request window")
				}
			} else if w.deadline.Before(before.Add(write)) || w.deadline.After(after.Add(write)) {
				t.Fatal("real router did not install the declared HTTP write window")
			}
			if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("real router omitted its response safety headers")
			}
			switchNoPrivateHTTP(t, w.ResponseRecorder)
		})
	}
}
