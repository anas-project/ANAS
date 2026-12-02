package httpapi

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

type managedInstanceFake struct {
	call func(context.Context, application.ManagedInstanceCall) (application.ManagedInstanceResult, error)
}

func (f managedInstanceFake) ControlManagedInstance(ctx context.Context, c application.ManagedInstanceCall) (application.ManagedInstanceResult, error) {
	return f.call(ctx, c)
}

const managedRoute = "/api/v1/service/workspaces/main/applications/demo/instances/opaque_a/actions/start"
const managedBody = `{"deployment_id":"dep-1","request_id":"wake-1","timeout_seconds":30,"expected_generation":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`

func TestManagedDeploymentVersionPublicProjectionOmitsInternalRegistry(t *testing.T) {
	m := &deployment.Manifest{APIVersion: deployment.ManagedInstancesManifestAPIVersion, ID: "dep-1", Modules: map[string]deployment.Module{"demo": {Name: "demo", ManagedInstances: &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: "private-controller", Instances: map[string]string{"opaque_a": "private-worker"}}}}}
	body, err := json.Marshal(newDeploymentDTO(m))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"api_version":"anas.deployment/v2"`) || strings.Contains(string(body), "private-worker") || strings.Contains(string(body), "private-controller") || strings.Contains(string(body), "managed_instances") {
		t.Fatal("invalid public manifest projection", string(body))
	}
}

func TestManagedInstanceRouteBoundsServiceGrantAndRequest(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	allowed := true
	calls := 0
	audits := 0
	api := &ServiceAPIOptions{
		Authenticate: func(_ context.Context, token, permission, workspace, resource string) (string, error) {
			if token != "runtime-token" {
				return "", serviceauth.ErrUnauthenticated
			}
			if !allowed || permission != string(PermissionManagedInstanceControl) || workspace != "main" || resource != "demo" {
				return "", serviceauth.ErrForbidden
			}
			return "demo-controller", nil
		},
		Factory: func(string) application.ApplicationCredentialService { return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil },
		ManagedInstances: func(string) application.ManagedInstanceService {
			return managedInstanceFake{func(ctx context.Context, call application.ManagedInstanceCall) (application.ManagedInstanceResult, error) {
				calls++
				if call.Request.Module != "demo" || call.Request.Instance != "opaque_a" || call.Request.Action != "start" || call.Check(ctx) != nil {
					t.Fatal("wrong request scope")
				}
				if err := call.Record(ctx, "admitted"); err != nil {
					return application.ManagedInstanceResult{}, err
				}
				return application.ManagedInstanceResult{DeploymentID: "dep-1", Instance: "opaque_a", State: "running", Health: "healthy", Generation: strings.Repeat("b", 64)}, nil
			}}
		},
		ManagedInstanceAudit: func(_ context.Context, event ManagedInstanceAuditEvent) error {
			audits++
			if event.ClientID != "demo-controller" || event.Module != "demo" || event.Instance != "opaque_a" || event.RequestID != "wake-1" {
				t.Fatal("audit scope", event)
			}
			return nil
		},
	}
	h, err := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.TLS = &tls.ConnectionState{}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := invoke(managedRoute, managedBody, "runtime-token")
	if w.Code != 200 || audits != 1 || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "container") {
		t.Fatal(w.Code, w.Body.String(), audits)
	}
	for _, tc := range []struct {
		name, path, body, token string
		status                  int
	}{
		{"other workspace", strings.Replace(managedRoute, "/main/", "/other/", 1), managedBody, "runtime-token", 403},
		{"other Module", strings.Replace(managedRoute, "/demo/", "/other/", 1), managedBody, "runtime-token", 403},
		{"wrong token", managedRoute, managedBody, "wrong", 401},
		{"unknown field", managedRoute, strings.Replace(managedBody, `"request_id":`, `"container_id":"host-secret","request_id":`, 1), "runtime-token", 400},
		{"case alias", managedRoute, strings.Replace(managedBody, `"request_id"`, `"Request_id"`, 1), "runtime-token", 400},
		{"duplicate", managedRoute, strings.Replace(managedBody, `"timeout_seconds":30`, `"timeout_seconds":30,"timeout_seconds":1`, 1), "runtime-token", 400},
		{"null", managedRoute, strings.Replace(managedBody, `"timeout_seconds":30`, `"timeout_seconds":null`, 1), "runtime-token", 400},
		{"create refused", strings.Replace(managedRoute, "/start", "/create", 1), managedBody, "runtime-token", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := calls
			w := invoke(tc.path, tc.body, tc.token)
			if w.Code != tc.status || calls != before || strings.Contains(w.Body.String(), "host-secret") {
				t.Fatal(w.Code, w.Body.String(), calls, before)
			}
		})
	}
	allowed = false
	if w := invoke(managedRoute, managedBody, "runtime-token"); w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestManagedInstanceRouteRejectsRevokedGrantAndAuditFailure(t *testing.T) {
	for _, mode := range []string{"revoked", "audit", "wrong-result"} {
		t.Run(mode, func(t *testing.T) {
			registry, _ := testRegistry(t, "main")
			allowed := true
			api := &ServiceAPIOptions{Authenticate: func(context.Context, string, string, string, string) (string, error) {
				if !allowed {
					return "", serviceauth.ErrForbidden
				}
				return "controller", nil
			}, Factory: func(string) application.ApplicationCredentialService { return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil }, ManagedInstanceAudit: func(context.Context, ManagedInstanceAuditEvent) error {
				if mode == "audit" {
					return errors.New("private-marker")
				}
				return nil
			}}
			api.ManagedInstances = func(string) application.ManagedInstanceService {
				return managedInstanceFake{func(ctx context.Context, c application.ManagedInstanceCall) (application.ManagedInstanceResult, error) {
					if err := c.Record(ctx, "admitted"); err != nil {
						return application.ManagedInstanceResult{}, err
					}
					if mode == "revoked" {
						allowed = false
					}
					instance := "opaque_a"
					if mode == "wrong-result" {
						instance = "another"
					}
					return application.ManagedInstanceResult{DeploymentID: "dep-1", Instance: instance, State: "running", Health: "none", Generation: strings.Repeat("b", 64)}, nil
				}}
			}
			h, err := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("POST", managedRoute, strings.NewReader(managedBody))
			r.TLS = &tls.ConnectionState{}
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer runtime-token")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 503 || strings.Contains(w.Body.String(), "private-marker") {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}

func TestManagedInstanceRouteHiddenOutsideFullDirectTLS(t *testing.T) {
	for _, tc := range []struct {
		state    ConsoleState
		listener ListenerIdentity
		tls      bool
	}{{StateFull, ListenerDirect, false}, {StateBootstrap, ListenerDirect, true}, {StateFull, ListenerTrustedProxy, true}} {
		h, err := New(Options{Security: SecurityOptions{InitialState: tc.state, Listener: tc.listener, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: &ServiceAPIOptions{Authenticate: func(context.Context, string, string, string, string) (string, error) {
			t.Fatal("hidden route authenticated")
			return "", nil
		}, Factory: func(string) application.ApplicationCredentialService { return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil }}})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", managedRoute, strings.NewReader(managedBody))
		if tc.tls {
			r.TLS = &tls.ConnectionState{}
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 404 {
			t.Fatal(w.Code)
		}
	}
}
