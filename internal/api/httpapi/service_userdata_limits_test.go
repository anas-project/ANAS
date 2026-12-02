package httpapi

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

// TEST_CASES: FILEACCESS-T-036
// The usage-limit routes carry no application in the path; the grant they
// need is the fixed userdata resource, at the route check and in the handler.
func TestServiceUserdataLimitRoutesAuthorizeTheUserdataResource(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	var calls []ServiceUserdataLimitCall
	options := Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }, Authorize: func(*http.Request, AuthorizationRequest) (Principal, error) {
		t.Fatal("owner authorizer used for service API")
		return Principal{}, nil
	}}, ServiceAPI: &ServiceAPIOptions{
		Authenticate: func(_ context.Context, token, permission, workspace, resource string) (string, error) {
			if token != "portal-token" {
				return "", serviceauth.ErrUnauthenticated
			}
			if workspace != "main" || resource != "userdata" || permission != string(PermissionUserdataLimitRead) && permission != string(PermissionUserdataLimitWrite) {
				return "", serviceauth.ErrForbidden
			}
			return "user-portal", nil
		},
		UserdataLimit: func(_ context.Context, call ServiceUserdataLimitCall) (ServiceUserdataUsage, error) {
			calls = append(calls, call)
			return ServiceUserdataUsage{Kind: call.Kind, Supported: true}, nil
		},
		Factory: func(string) application.ApplicationCredentialService { return nil },
		Audit:   func(context.Context, ServiceCredentialAuditEvent) error { return nil },
	}}
	handler, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.TLS = &tls.ConnectionState{}
		req.Header.Set("Authorization", "Bearer portal-token")
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		return res
	}
	if res := invoke("/api/v1/service/workspaces/main/userdata-limits/read", `{"actor":"anchor-1","kind":"quota"}`); res.Code != 200 {
		t.Fatalf("read %d %s", res.Code, res.Body.String())
	}
	if res := invoke("/api/v1/service/workspaces/main/userdata-limits/apply", `{"actor":"anchor-1","kind":"quota","enabled":true}`); res.Code != 200 {
		t.Fatalf("apply %d %s", res.Code, res.Body.String())
	}
	if len(calls) != 2 || calls[0].Apply || !calls[1].Apply || !calls[1].Enabled || calls[1].ClientID != "user-portal" {
		t.Fatalf("calls %#v", calls)
	}
	if res := invoke("/api/v1/service/workspaces/other/userdata-limits/read", `{"actor":"anchor-1","kind":"quota"}`); res.Code != 403 && res.Code != 404 || len(calls) != 2 {
		t.Fatalf("other workspace %d %s", res.Code, res.Body.String())
	}
}
