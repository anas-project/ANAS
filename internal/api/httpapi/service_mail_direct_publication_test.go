// TEST_CASES: MAILMOD-T-020, MAILMOD-T-119
package httpapi

import (
	"context"
	"encoding/json"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/serviceauth"
	"net/http"
	"strings"
	"testing"
)

func TestServiceMailDirectPublicationUsesExistingReadGrantAndStrictScope(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	calls := 0
	api := &ServiceAPIOptions{Authenticate: func(_ context.Context, token, permission, workspace, resource string) (string, error) {
		if token != "direct-read-token" || permission != string(PermissionMailVerificationRead) || workspace != "main" || resource != "mail" {
			return "", serviceauth.ErrForbidden
		}
		return "mail-service", nil
	}, Factory: func(string) application.ApplicationCredentialService { t.Fatal("credential read invoked"); return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil }, MailPublication: func(ctx context.Context, call ServiceMailPublicationCall) (ServiceMailPublicationResult, error) {
		calls++
		if call.Reauthorize(ctx) != nil || call.Request.Mode != "nas-direct" || call.Request.SourceID != "" || call.Request.Generation != "" {
			t.Fatal("direct restricted scope")
		}
		r := publicationTestResult(call.Request)
		r.Binding.Sources = nil
		r.Binding.NativeDirect = &application.MailVerificationNativeDirect{Generation: "11111111-1111-4111-8111-111111111111", SMTPHost: "mx.example.net"}
		return ServiceMailPublicationResult{Binding: r}, nil
	}}
	h, e := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if e != nil {
		t.Fatal(e)
	}
	h = MailInstallOnly(h)
	input := publicationTestInput("observe")
	input.Mode = "nas-direct"
	input.SourceID = ""
	input.Generation = ""
	raw, _ := json.Marshal(input)
	body := string(raw)
	for _, tc := range []struct {
		name, token, body string
		code              int
	}{{"direct", "direct-read-token", body, 200}, {"wrong-grant", "outbound-token", body, 403}, {"invented-source", "direct-read-token", strings.Replace(body, `"source_id":""`, `"source_id":"11111111-1111-4111-8111-111111111111"`, 1), 400}, {"report-import", "direct-read-token", strings.TrimSuffix(body, "}") + `,"native_direct":{"state":"passed"}}`, 400}, {"unknown-mode", "direct-read-token", strings.Replace(body, "nas-direct", "direct", 1), 400}} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls
			w := bindingTestRequest(h, "POST", publicationTestPath, tc.token, tc.body, "application/json", true)
			if w.Code != tc.code {
				t.Fatal("direct status", w.Code, tc.code)
			}
			if tc.code != 200 && calls != before {
				t.Fatal("invalid direct scope reached observer")
			}
		})
	}
}
