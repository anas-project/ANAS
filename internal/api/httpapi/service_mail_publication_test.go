// TEST_CASES: MAILMOD-T-119 (source activation integration pending)
package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

const publicationTestPath = "/api/v1/service/workspaces/main/applications/mail/mail-publication-binding"

func publicationTestInput(action string) application.MailPublicationBindingRequest {
	r := application.MailPublicationBindingRequest{Action: action, OperationID: "verify-" + strings.Repeat("1", 32), SourceID: "11111111-1111-1111-1111-111111111111", Generation: "22222222-2222-2222-2222-222222222222"}
	if action == "bind" {
		r.Actor = "33333333-3333-3333-3333-333333333333"
		r.Receipt = "mvr-" + strings.Repeat("a", 64)
	} else {
		r.Handle = "mpb-" + strings.Repeat("b", 64)
	}
	return r
}

func publicationTestResult(input application.MailPublicationBindingRequest) application.MailPublicationBindingResult {
	now := time.Now().UTC()
	expires := now.Add(60 * time.Second)
	binding := bindingTestResult().Binding
	binding.Sources = []application.MailVerificationSource{{ID: input.SourceID, Generation: input.Generation}}
	result := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", CheckedAt: now, ExpiresAt: &expires, Handle: "mpb-" + strings.Repeat("b", 64), Binding: binding}
	if input.Action == "bind" {
		e := now.Add(15 * time.Minute)
		result.Verification = &application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "complete", Reason: "bound", CheckedAt: now, ExpiresAt: &e, Receipt: input.Receipt, Binding: binding}
	}
	return result
}

func TestServiceMailPublicationRestrictedRouteAndStrictInput(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	calls := 0
	api := &ServiceAPIOptions{Authenticate: func(_ context.Context, token, permission, workspace, resource string) (string, error) {
		if token == "bad" {
			return "", serviceauth.ErrUnauthenticated
		}
		if token != "publication-token" || permission != string(PermissionMailVerificationRead) || workspace != "main" || resource != "mail" {
			return "", serviceauth.ErrForbidden
		}
		return "mail-service", nil
	}, Factory: func(string) application.ApplicationCredentialService { t.Fatal("credential read invoked"); return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil }, MailPublication: func(ctx context.Context, call ServiceMailPublicationCall) (ServiceMailPublicationResult, error) {
		calls++
		if call.ClientID != "mail-service" || call.WorkspaceID != "main" || call.Reauthorize(ctx) != nil {
			t.Fatal("wrong current service scope")
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 30*time.Second {
			t.Fatal("missing complete request bound")
		}
		return ServiceMailPublicationResult{Binding: publicationTestResult(call.Request)}, nil
	}}
	h, err := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if err != nil {
		t.Fatal(err)
	}
	h = MailInstallOnly(h)
	input := publicationTestInput("observe")
	raw, _ := json.Marshal(input)
	body := string(raw)
	bind, _ := json.Marshal(publicationTestInput("bind"))
	cases := []struct {
		name, path, token, body, method, media string
		secure                                 bool
		want                                   int
	}{
		{"observe", publicationTestPath, "publication-token", body, "POST", "application/json", true, 200},
		{"bind", publicationTestPath, "publication-token", string(bind), "POST", "application/json", true, 200},
		{"separate-grant", publicationTestPath, "outbound-token", body, "POST", "application/json", true, 403},
		{"unauthenticated", publicationTestPath, "bad", body, "POST", "application/json", true, 401},
		{"other-workspace", strings.Replace(publicationTestPath, "/main/", "/other/", 1), "publication-token", body, "POST", "application/json", true, 403},
		{"other-app", strings.Replace(publicationTestPath, "/mail/", "/other/", 1), "publication-token", body, "POST", "application/json", true, 404},
		{"cleartext", publicationTestPath, "publication-token", body, "POST", "application/json", false, 404},
		{"query", publicationTestPath + "?handle=ignored", "publication-token", body, "POST", "application/json", true, 400},
		{"duplicate", publicationTestPath, "publication-token", strings.Replace(body, `"action":"observe"`, `"action":"observe","action":"bind"`, 1), "POST", "application/json", true, 400},
		{"case-alias", publicationTestPath, "publication-token", strings.Replace(body, `"action"`, `"Action"`, 1), "POST", "application/json", true, 400},
		{"human-actor", publicationTestPath, "publication-token", strings.TrimSuffix(body, "}") + `,"actor":""}`, "POST", "application/json", true, 400},
		{"extra-receipt", publicationTestPath, "publication-token", strings.TrimSuffix(body, "}") + `,"receipt":null}`, "POST", "application/json", true, 400},
		{"method", publicationTestPath, "publication-token", body, "GET", "application/json", true, 404},
		{"media", publicationTestPath, "publication-token", body, "POST", "text/plain", true, 415},
		{"oversize", publicationTestPath, "publication-token", strings.Repeat(" ", 2049), "POST", "application/json", true, 413},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := calls
			w := bindingTestRequest(h, tc.method, tc.path, tc.token, tc.body, tc.media, tc.secure)
			if w.Code != tc.want {
				t.Fatalf("status=%d expected=%d", w.Code, tc.want)
			}
			if tc.want != 200 && calls != before {
				t.Fatal("rejected input reached observer")
			}
		})
	}
}

func TestServiceMailPublicationRejectsStaleMalformedOrRevokedResult(t *testing.T) {
	for _, name := range []string{"stale", "future", "extended", "wrong-handle", "receipt-on-observe", "unknown-with-handle", "wrong-source", "post-revocation"} {
		t.Run(name, func(t *testing.T) {
			registry, _ := testRegistry(t, "main")
			revoked, invalidated := false, false
			input := publicationTestInput("observe")
			api := &ServiceAPIOptions{Authenticate: func(context.Context, string, string, string, string) (string, error) {
				if revoked {
					return "", serviceauth.ErrForbidden
				}
				return "mail-service", nil
			}, Factory: func(string) application.ApplicationCredentialService { return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil }, MailPublication: func(context.Context, ServiceMailPublicationCall) (ServiceMailPublicationResult, error) {
				r := publicationTestResult(input)
				switch name {
				case "stale":
					r.CheckedAt = r.CheckedAt.Add(-6 * time.Second)
				case "future":
					r.CheckedAt = r.CheckedAt.Add(3 * time.Second)
				case "extended":
					e := r.ExpiresAt.Add(time.Second)
					r.ExpiresAt = &e
				case "wrong-handle":
					r.Handle = "mpb-" + strings.Repeat("c", 64)
				case "receipt-on-observe":
					v := bindingTestResult()
					r.Verification = &v
				case "unknown-with-handle":
					r.State = "unknown"
					r.Reason = "runtime_not_observed"
				case "wrong-source":
					r.Binding.Sources[0].Generation = "44444444-4444-4444-4444-444444444444"
				case "post-revocation":
					revoked = true
				}
				return ServiceMailPublicationResult{Binding: r, Invalidate: func() { invalidated = true }}, nil
			}}
			h, err := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(input)
			w := bindingTestRequest(MailInstallOnly(h), "POST", publicationTestPath, "publication-token", string(raw), "application/json", true)
			if w.Code != 503 || !invalidated || strings.Contains(w.Body.String(), input.Handle) {
				t.Fatal("stale, malformed or revoked proof escaped")
			}
		})
	}
}
