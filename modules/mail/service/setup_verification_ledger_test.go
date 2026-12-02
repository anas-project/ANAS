// TEST_CASES: MAILMOD-T-112
// Reserved candidate contracts; these tests do not perform a real canary.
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

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type ledgerHTTPStore struct {
	*setupHTTPStore
	view                                              store.SetupVerificationView
	created                                           bool
	starts, claims, records, failures, reads, cancels int
	claimError, recordError                           error
	afterRecord                                       func()
	request                                           store.SetupVerificationRequest
}

func (f *ledgerHTTPStore) StartSetupVerification(_ context.Context, _ store.SetupVerificationAuthority, r store.SetupVerificationRequest) (store.SetupVerificationView, bool, error) {
	f.starts++
	f.request = r
	return f.view, f.created, nil
}
func (f *ledgerHTTPStore) ClaimSetupVerification(_ context.Context, _ store.SetupVerificationAuthority, op string, _ int64) (store.SetupVerificationClaim, error) {
	f.claims++
	return store.SetupVerificationClaim{RunID: "00000001-0000-4000-8000-000000000001", OperationID: op, Version: 2, Lease: "00000002-0000-4000-8000-000000000002", LeaseUntil: time.Now().Add(time.Minute), Action: "capture", Receipt: ""}, f.claimError
}
func (f *ledgerHTTPStore) RecordSetupVerificationBinding(_ context.Context, _ store.SetupVerificationAuthority, _ store.SetupVerificationClaim, r application.MailVerificationBindingResult) (store.SetupVerificationView, error) {
	f.records++
	if f.afterRecord != nil {
		f.afterRecord()
	}
	f.view.State = "waiting-producers"
	f.view.Binding = r.Binding
	return f.view, f.recordError
}
func (f *ledgerHTTPStore) FailSetupVerification(context.Context, store.SetupVerificationClaim, string) error {
	f.failures++
	f.view.State = "unknown"
	return nil
}
func (f *ledgerHTTPStore) SetupVerification(context.Context, store.SetupVerificationAuthority, string) (store.SetupVerificationView, error) {
	f.reads++
	return f.view, nil
}
func (f *ledgerHTTPStore) InvalidateSetupVerification(context.Context, store.SetupVerificationAuthority, string, int64) error {
	f.cancels++
	f.view.State = "cancelled"
	return nil
}

type ledgerHTTPHost struct {
	fakeWorkerInstaller
	calls  int
	input  application.MailVerificationBindingRequest
	result application.MailVerificationBindingResult
	err    error
	after  func()
}

func (f *ledgerHTTPHost) ObserveMailVerificationBinding(_ context.Context, r application.MailVerificationBindingRequest) (application.MailVerificationBindingResult, error) {
	f.calls++
	f.input = r
	if f.after != nil {
		f.after()
	}
	return f.result, f.err
}
func ledgerHostResult() application.MailVerificationBindingResult {
	now := time.Now().UTC()
	expires := now.Add(15 * time.Minute)
	return application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "complete", Reason: "bound", CheckedAt: now, ExpiresAt: &expires, Receipt: "mvr-" + strings.Repeat("b", 64), Binding: &application.MailVerificationPublicBinding{DesiredConfigVersion: "cfgv-" + strings.Repeat("a", 64), DeploymentID: "deploy-fixture", MailArtifactID: "deploy-fixture", MailVersion: "0.1.0", MailRevision: 1, MailOrigin: "https://mail.example.test", WebmailOrigin: "https://webmail.example.test", Limits: application.MailVerificationLimits{Domains: []string{"example.test"}, CapacityBytes: 1024, SendPerMinute: 10}, Sources: []application.MailVerificationSource{}, Outbound: application.MailVerificationOutbound{Default: "direct", Domains: map[string]string{}, Profiles: []application.MailVerificationOutboundProfile{{ID: "direct", Provider: "direct"}}}}}
}
func ledgerHTTPFixture(t *testing.T) (*loginHandler, *ledgerHTTPStore, *setupHTTPDirectory, *ledgerHTTPHost) {
	t.Helper()
	h, login, _, dir := loginFixture(t)
	data := &ledgerHTTPStore{setupHTTPStore: &setupHTTPStore{httpStore: login}, created: true, view: store.SetupVerificationView{OperationID: "verify-" + strings.Repeat("a", 32), Revision: 1, Version: 1, State: "pending", Steps: []store.SetupVerificationStep{}, Effects: []store.SetupVerificationEffect{}}}
	directory := &setupHTTPDirectory{httpDirectory: dir, admin: true}
	host := &ledgerHTTPHost{result: ledgerHostResult()}
	h.store, h.directory, h.install = data, directory, host
	return h, data, directory, host
}
func ledgerHTTPRequest(h *loginHandler, method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://mail.example.test"+path, strings.NewReader(body))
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
func TestSetupVerificationLedgerHTTPAuthorizationAndNoReplay(t *testing.T) {
	for _, mode := range []string{"created", "repeat", "get", "recheck", "cancel", "not-admin", "cross-origin", "duplicate-key", "case-key", "client-complete", "client-receipt", "client-effect", "missing-field", "host-unknown", "host-wrong-origin", "authority-after-host", "authority-after-record", "claim-race", "record-unavailable"} {
		t.Run(mode, func(t *testing.T) {
			h, data, dir, host := ledgerHTTPFixture(t)
			method, path := "POST", "/api/setup/verification"
			body := `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","revision":1,"source_id":"","mailbox_id":"","address":""}`
			want := 200
			var change func(*http.Request)
			switch mode {
			case "repeat":
				data.created = false
			case "get":
				method = "GET"
				path += "?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
				body = ""
			case "recheck":
				path += "/recheck"
				body = `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":1}`
			case "cancel":
				path += "/cancel"
				body = `{"operation_id":"verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":1}`
			case "not-admin":
				dir.admin = false
				want = 403
			case "cross-origin":
				change = func(r *http.Request) { r.Header.Set("Origin", "https://other.test") }
				want = 403
			case "duplicate-key":
				body = strings.Replace(body, `"revision":1`, `"revision":1,"revision":1`, 1)
				want = 400
			case "case-key":
				body = strings.Replace(body, `"revision"`, `"REVISION"`, 1)
				want = 400
			case "client-complete":
				body = strings.TrimSuffix(body, "}") + `,"state":"passed"}`
				want = 400
			case "client-receipt":
				body = strings.TrimSuffix(body, "}") + `,"receipt":"private-receipt"}`
				want = 400
			case "client-effect":
				body = strings.TrimSuffix(body, "}") + `,"effects":[{"kind":"outbound-canary"}]}`
				want = 400
			case "missing-field":
				body = strings.Replace(body, `,"source_id":""`, "", 1)
				want = 400
			case "host-unknown":
				host.err = errors.New("sensitive provider text")
				want = 503
			case "host-wrong-origin":
				host.result.Binding.MailOrigin = "https://other.test"
				want = 503
			case "authority-after-host":
				host.after = func() { dir.admin = false }
				want = 403
			case "authority-after-record":
				data.afterRecord = func() { dir.admin = false }
				want = 403
			case "claim-race":
				data.claimError = store.ErrSetupVerificationConflict
				want = 409
			case "record-unavailable":
				data.recordError = errors.New("sensitive database text")
				want = 503
			}
			response := ledgerHTTPRequest(h, method, path, body, change)
			if response.Code != want {
				t.Fatal("wrong safe status", response.Code)
			}
			for _, bad := range []string{"session-secret", "sensitive provider", "sensitive database", "mvr-", "private-receipt", `"can_enable":true`, `"enabled":true`} {
				if strings.Contains(response.Body.String(), bad) {
					t.Fatal("private or unsupported result returned")
				}
			}
			observed := mode == "created" || mode == "recheck" || mode == "host-unknown" || mode == "host-wrong-origin" || mode == "authority-after-host" || mode == "authority-after-record" || mode == "record-unavailable"
			if (host.calls == 1) != observed || host.calls > 1 {
				t.Fatal("unexpected/repeated host observation", host.calls)
			}
			if data.starts > 0 && (len(data.request.Effects) != 0 || data.request.Effects == nil) {
				t.Fatal("browser operation granted effects")
			}
			if mode == "get" && (data.reads != 1 || data.starts != 0 || data.claims != 0 || data.records != 0 || data.cancels != 0) {
				t.Fatal("GET mutated ledger or observed runtime")
			}
			if mode == "repeat" && (data.claims != 0 || data.records != 0) {
				t.Fatal("operation replay repeated work")
			}
			failedClaim := mode == "host-unknown" || mode == "host-wrong-origin" || mode == "authority-after-host" || mode == "authority-after-record" || mode == "record-unavailable"
			if (data.failures == 1) != failedClaim {
				t.Fatal("failed claimed observation not terminally recorded", data.failures)
			}
			if mode == "created" {
				var out map[string]json.RawMessage
				if json.Unmarshal(response.Body.Bytes(), &out) != nil || string(out["schema"]) != `"anas.mail-verification-run/v1"` {
					t.Fatal("wrong view schema")
				}
			}
		})
	}
}
func TestSetupVerificationHistoryGETIsExactAndReadOnly(t *testing.T) {
	for _, query := range []string{"", "?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa&unknown=1", "?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa;bad=1", "?operation_id=%76erify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"} {
		h, data, _, host := ledgerHTTPFixture(t)
		r := ledgerHTTPRequest(h, "GET", "/api/setup/verification"+query, "", nil)
		if r.Code != 400 || data.reads != 0 || host.calls != 0 {
			t.Fatal("ambiguous query reached store")
		}
	}
	h, data, _, host := ledgerHTTPFixture(t)
	r := ledgerHTTPRequest(h, "GET", "/api/setup/verification?operation_id=verify-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "x", nil)
	if r.Code != 400 || data.reads != 0 || host.calls != 0 {
		t.Fatal("GET request body accepted")
	}
}
