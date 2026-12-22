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
	"github.com/anas-project/ANAS/internal/userinstance"
)

type provisionRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (w *provisionRecorder) SetWriteDeadline(d time.Time) error { w.deadline = d; return nil }

func TestProvisionServiceInstance(t *testing.T) {
	const path = "/api/v1/service/workspaces/main/applications/demo/instances/provision"
	const anchor = "11111111-1111-1111-1111-111111111111"
	const valid = `{"anchor":"` + anchor + `"}`
	const id = "u-11111111111111111111111111111111"
	registry, paths := testRegistry(t, "main")
	calls := 0
	allowed := true
	var mode string
	api := &ServiceAPIOptions{
		Authenticate: func(_ context.Context, token, permission, workspace, module string) (string, error) {
			if !allowed || token != "secret" || permission != string(PermissionManagedInstanceControl) || workspace != "main" || module != "demo" {
				return "", serviceauth.ErrForbidden
			}
			return "gateway", nil
		},
		Factory: func(string) application.ApplicationCredentialService { return nil },
		Audit:   func(context.Context, ServiceCredentialAuditEvent) error { return nil },
		ManagedInstanceAudit: func(_ context.Context, event ManagedInstanceAuditEvent) error {
			if event.RequestID == "" || event.ClientID != "gateway" || event.Module != "demo" || event.WorkspaceID != "main" || event.Action != "usage" && event.Action != "administrator" && event.Action != "provision" && event.Action != "preferences.always" {
				t.Fatal(event)
			}
			if mode == event.Outcome {
				return errors.New("audit unavailable")
			}
			return nil
		},
		InstanceUsage: func(ctx context.Context, ws, mod string, q userinstance.UsageRequest, check func(context.Context) error) (userinstance.HomeUsage, error) {
			if ws != paths[0] || mod != "demo" || q.Anchor != anchor || q.Deployment != "dep-current" || q.Instance != id || check(ctx) != nil {
				t.Fatal("usage scope")
			}
			if mode == "revoked" {
				allowed = false
			}
			return userinstance.HomeUsage{Known: true, UsedBytes: 42}, nil
		},
		VerifyAdministrator: func(ctx context.Context, ws, mod, subject, dep string, check func(context.Context) error) error {
			if ws != paths[0] || mod != "demo" || subject != anchor || dep != "dep-current" || check(ctx) != nil {
				t.Fatal("admin scope")
			}
			if mode == "removed" {
				return ErrForbidden
			}
			return nil
		},
		InstancePreferences: func(ctx context.Context, workspace, module string, q userinstance.PreferenceRequest, check func(context.Context) error) (userinstance.Preferences, error) {
			if workspace != paths[0] || module != "demo" || q.Anchor != anchor || q.Action != "always" || check(ctx) != nil {
				t.Fatal("wrong preference scope")
			}
			return userinstance.Preferences{Instance: id, Policy: "always", Allowed: []string{"always"}}, nil
		},
		ProvisionInstance: func(ctx context.Context, call InstanceProvisionCall) (string, error) {
			calls++
			if d, ok := ctx.Deadline(); !ok || time.Until(d) > 120*time.Second || time.Until(d) < 115*time.Second {
				t.Fatal("provision deadline")
			}
			if call.Anchor != anchor || call.Module != "demo" || call.Workspace != paths[0] || call.Check(ctx) != nil {
				t.Fatal("wrong scope")
			}
			if mode == "revoked" {
				allowed = false
			}
			if mode == "full" {
				return "", userinstance.ErrEnrollmentLimit
			}
			if mode == "invalid" {
				return "../other", nil
			}
			return id, nil
		},
	}
	h, err := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(target, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", target, strings.NewReader(body))
		r.TLS = &tls.ConnectionState{}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer secret")
		w := &provisionRecorder{ResponseRecorder: httptest.NewRecorder()}
		before := calls
		h.ServeHTTP(w, r)
		if before != calls {
			if left := time.Until(w.deadline); left < 125*time.Second || left > 130*time.Second {
				t.Fatal("provision response deadline", left)
			}
		} else if !w.deadline.IsZero() {
			t.Fatal("unrelated request deadline changed")
		}
		return w.ResponseRecorder
	}
	for _, bad := range []string{`{}`, `{"anchor":"invalid"}`, `{"anchor":"00000000-0000-0000-0000-000000000000"}`, valid[:len(valid)-1] + `,"anchor":"` + anchor + `"}`} {
		if w := invoke(path, bad); w.Code != 400 {
			t.Fatal(bad, w.Code, w.Body.String())
		}
	}
	for _, field := range []string{"module", "workspace", "instance", "image", "mounts", "command", "network", "resources", "privileged"} {
		if w := invoke(path, valid[:len(valid)-1]+`,"`+field+`":"forged"}`); w.Code != 400 {
			t.Fatal(field, w.Code)
		}
	}
	if w := invoke(path+"?instance=other", valid); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := invoke(strings.Replace(path, "demo", "other", 1), valid); w.Code != 403 {
		t.Fatal(w.Code)
	}
	admin := strings.Replace(path, "provision", "administrator", 1)
	query := valid[:len(valid)-1] + `,"deployment":"dep-current"}`
	if w := invoke(admin, query); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"allowed":true}` {
		t.Fatal(w.Code, w.Body.String())
	}
	mode = "removed"
	if w := invoke(admin, query); w.Code != 403 || strings.Contains(w.Body.String(), anchor) {
		t.Fatal(w.Code)
	}
	if w := invoke(admin, valid); w.Code != 400 {
		t.Fatal(w.Code)
	}
	mode = "requested"
	if w := invoke(path, valid); w.Code != 503 || calls != 0 {
		t.Fatalf("unauthorized mutation: %d calls %d", w.Code, calls)
	}
	for _, m := range []string{"revoked", "completed", "invalid"} {
		allowed = true
		mode = m
		if w := invoke(path, valid); w.Code != 503 || strings.Contains(w.Body.String(), id) {
			t.Fatal(m, w.Code, w.Body.String())
		}
	}
	mode = "full"
	if w := invoke(path, valid); w.Code != 409 || !strings.Contains(w.Body.String(), "instance_enrollment_limit") || strings.Contains(w.Body.String(), anchor) {
		t.Fatal("unexpected capacity response", w.Code)
	}
	mode = ""
	if w := invoke(path, valid); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"instance":"`+id+`"}` || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Body.String())
	}

	prefs := strings.Replace(path, "provision", "preferences", 1)
	body := valid[:len(valid)-1] + `,"deployment":"dep-current","action":"always"}`
	if w := invoke(prefs, body); w.Code != 200 || !strings.Contains(w.Body.String(), `"policy":"always"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, bad := range []string{valid, strings.Replace(body, "always", "enable", 1), body[:len(body)-1] + `,"disabled":false}`} {
		if w := invoke(prefs, bad); w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
	if w := invoke(path, body); w.Code != 400 {
		t.Fatal("preference fields accepted by provisioning")
	}
	usage := strings.Replace(path, "provision", "usage", 1)
	query = valid[:len(valid)-1] + `,"deployment":"dep-current","instance":"` + id + `"}`
	for _, bad := range []string{valid, query[:len(query)-1] + `,"admin":true}`, query[:len(query)-1] + `,"owner":"other"}`, strings.Replace(query, id, "../other", 1)} {
		if w := invoke(usage, bad); w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
	mode = ""
	if w := invoke(usage, query); w.Code != 200 || !strings.Contains(w.Body.String(), `"used_bytes":42`) || strings.Contains(w.Body.String(), anchor) {
		t.Fatal(w.Code, w.Body.String())
	}
	mode = "revoked"
	if w := invoke(usage, query); w.Code != 503 || strings.Contains(w.Body.String(), "used_bytes") {
		t.Fatal(w.Code, w.Body.String())
	}
}
