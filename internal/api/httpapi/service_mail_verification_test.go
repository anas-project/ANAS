// TEST_CASES: MAILMOD-T-111
package httpapi

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

const bindingTestPath = "/api/v1/service/workspaces/main/applications/mail/mail-verification-binding"
const bindingTestCapture = `{"action":"capture","actor":"anchor","operation_id":"verify-0123456789abcdef0123456789abcdef"}`

func bindingTestResult() application.MailVerificationBindingResult {
	now := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	expires := now.Add(15 * time.Minute)
	return application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "complete", Reason: "bound", CheckedAt: now, ExpiresAt: &expires,
		Receipt: "mvr-" + strings.Repeat("1", 64), Binding: &application.MailVerificationPublicBinding{DesiredConfigVersion: "cfgv-current", DeploymentID: "deployment", MailArtifactID: "artifact"}}
}

func bindingTestRequest(h http.Handler, method, path, token, body, contentType string, secure bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if secure {
		r.TLS = &tls.ConnectionState{}
	}
	r.Header.Set("Content-Type", contentType)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestServiceMailVerificationRestrictedScopeAndShape(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	calls := 0
	api := &ServiceAPIOptions{
		Authenticate: func(_ context.Context, token, permission, workspace, resource string) (string, error) {
			if token == "bad" {
				return "", serviceauth.ErrUnauthenticated
			}
			if token != "binding-token" || permission != string(PermissionMailVerificationRead) || workspace != "main" || resource != "mail" {
				return "", serviceauth.ErrForbidden
			}
			return "mail-service", nil
		},
		Factory: func(string) application.ApplicationCredentialService {
			t.Fatal("credential factory invoked by read-only binding")
			return nil
		},
		Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil },
		MailVerification: func(ctx context.Context, call ServiceMailVerificationCall) (ServiceMailVerificationResult, error) {
			calls++
			if call.ClientID != "mail-service" || call.WorkspaceID != "main" || call.WorkspacePath == "" || call.Request.Actor != "anchor" || call.Reauthorize(ctx) != nil {
				t.Fatal("incorrect authenticated scope")
			}
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("missing observation deadline")
			}
			return ServiceMailVerificationResult{Binding: bindingTestResult()}, nil
		},
	}
	h, err := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if err != nil {
		t.Fatal(err)
	}
	h = MailInstallOnly(h)
	for _, tc := range []struct {
		name, path, token, body, method, content string
		secure                                   bool
		want                                     int
	}{
		{"authorized capture", bindingTestPath, "binding-token", bindingTestCapture, "POST", "application/json", true, 200},
		{"authorized revalidate", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, `"capture"`, `"revalidate","receipt":"mvr-`+strings.Repeat("2", 64)+`"`, 1), "POST", "application/json", true, 200},
		{"separate permission", bindingTestPath, "outbound-token", bindingTestCapture, "POST", "application/json", true, 403},
		{"unauthenticated", bindingTestPath, "bad", bindingTestCapture, "POST", "application/json", true, 401},
		{"workspace scope", strings.Replace(bindingTestPath, "/main/", "/other/", 1), "binding-token", bindingTestCapture, "POST", "application/json", true, 403},
		{"application scope", strings.Replace(bindingTestPath, "/mail/", "/other/", 1), "binding-token", bindingTestCapture, "POST", "application/json", true, 404},
		{"TLS required", bindingTestPath, "binding-token", bindingTestCapture, "POST", "application/json", false, 404},
		{"no query", bindingTestPath + "?receipt=ignored", "binding-token", bindingTestCapture, "POST", "application/json", true, 400},
		{"wrong method", bindingTestPath, "binding-token", bindingTestCapture, "GET", "application/json", true, 404},
		{"duplicate action", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, `"action":"capture"`, `"action":"capture","action":"revalidate"`, 1), "POST", "application/json", true, 400},
		{"case alias", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, `"action"`, `"Action"`, 1), "POST", "application/json", true, 400},
		{"unknown field", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, `"actor"`, `"password":"forbidden","actor"`, 1), "POST", "application/json", true, 400},
		{"capture cannot include empty receipt", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, `"actor"`, `"receipt":"","actor"`, 1), "POST", "application/json", true, 400},
		{"capture cannot include receipt", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, `"actor"`, `"receipt":"mvr-`+strings.Repeat("2", 64)+`","actor"`, 1), "POST", "application/json", true, 400},
		{"revalidate needs receipt", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, `"capture"`, `"revalidate"`, 1), "POST", "application/json", true, 400},
		{"invalid action", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, `"capture"`, `"activate"`, 1), "POST", "application/json", true, 400},
		{"invalid operation", bindingTestPath, "binding-token", strings.Replace(bindingTestCapture, "verify-0123456789abcdef0123456789abcdef", "invalid", 1), "POST", "application/json", true, 400},
		{"unbounded body", bindingTestPath, "binding-token", strings.Repeat(" ", 2049), "POST", "application/json", true, 413},
		{"wrong media", bindingTestPath, "binding-token", bindingTestCapture, "POST", "text/plain", true, 415},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls
			w := bindingTestRequest(h, tc.method, tc.path, tc.token, tc.body, tc.content, tc.secure)
			if w.Code != tc.want {
				t.Fatalf("status %d want %d", w.Code, tc.want)
			}
			if tc.want == 200 {
				before++
				if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Pragma") != "no-cache" {
					t.Fatal("receipt response cacheable")
				}
			}
			if calls != before {
				t.Fatal("unexpected observer invocation")
			}
		})
	}
	bootstrap, err := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateBootstrap, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if err != nil {
		t.Fatal(err)
	}
	before := calls
	w := bindingTestRequest(MailInstallOnly(bootstrap), "POST", bindingTestPath, "binding-token", bindingTestCapture, "application/json", true)
	if w.Code == 200 || calls != before {
		t.Fatal("bootstrap exposed full binding route")
	}
}

func TestServiceMailVerificationUnknownAndPostAuthorizationInvalidate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		change   func(*application.MailVerificationBindingResult)
		identity string
		callErr  bool
		want     int
	}{
		{"complete", func(*application.MailVerificationBindingResult) {}, "mail-service", false, 200},
		{"unknown", func(r *application.MailVerificationBindingResult) {
			r.State = "unknown"
			r.Reason = "runtime_not_observed"
			r.Receipt = ""
			r.Binding = nil
			r.ExpiresAt = nil
		}, "mail-service", false, 200},
		{"mismatch", func(r *application.MailVerificationBindingResult) {
			r.State = "mismatch"
			r.Reason = "desired_not_applied"
			r.Receipt = ""
			r.Binding = nil
			r.ExpiresAt = nil
		}, "mail-service", false, 200},
		{"raw error", func(*application.MailVerificationBindingResult) {}, "mail-service", true, 503},
		{"raw reason", func(r *application.MailVerificationBindingResult) { r.Reason = "private-marker" }, "mail-service", false, 503},
		{"unknown cannot carry receipt", func(r *application.MailVerificationBindingResult) {
			r.State = "unknown"
			r.Reason = "runtime_not_observed"
		}, "mail-service", false, 503},
		{"revoked", func(*application.MailVerificationBindingResult) {}, "", false, 503},
		{"principal changed", func(*application.MailVerificationBindingResult) {}, "replacement-service", false, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry, _ := testRegistry(t, "main")
			identity := "mail-service"
			calls, invalidations := 0, 0
			api := &ServiceAPIOptions{Authenticate: func(context.Context, string, string, string, string) (string, error) {
				if identity == "" {
					return "", serviceauth.ErrForbidden
				}
				return identity, nil
			}, Factory: func(string) application.ApplicationCredentialService { return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil },
				MailVerification: func(context.Context, ServiceMailVerificationCall) (ServiceMailVerificationResult, error) {
					calls++
					result := bindingTestResult()
					tc.change(&result)
					identity = tc.identity
					wrapped := ServiceMailVerificationResult{Binding: result, Invalidate: func() { invalidations++ }}
					if tc.callErr {
						return wrapped, errors.New("private-marker")
					}
					return wrapped, nil
				}}
			h, err := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
			if err != nil {
				t.Fatal(err)
			}
			w := bindingTestRequest(h, "POST", bindingTestPath, "token", bindingTestCapture, "application/json", true)
			if w.Code != tc.want || calls != 1 || strings.Contains(w.Body.String(), "private-marker") {
				t.Fatalf("unexpected status or private error returned: %d", w.Code)
			}
			if (tc.want == 503 && (invalidations != 1 || strings.Contains(w.Body.String(), "mvr-"))) || (tc.want == 200 && invalidations != 0) {
				t.Fatal("terminal invalidation or response boundary failed")
			}
		})
	}
}
