package auth_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

func sessionCoreClient(t *testing.T, core *httptest.Server) *instanceclient.Client {
	t.Helper()
	dir := t.TempDir()
	for name, value := range map[string]string{"token": "service-fixture", "deployment": "dep-live"} {
		if e := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	api, e := instanceclient.NewClient(instanceclient.Options{Module: "gopeed", Workspace: "main", DeploymentID: "dep-old", DeploymentFile: filepath.Join(dir, "deployment"), Origin: core.URL, TokenFile: filepath.Join(dir, "token"), HTTPClient: core.Client()})
	if e != nil {
		t.Fatal(e)
	}
	return api
}

// A valid session must not cache the previous request's administrator result.
func TestAdministratorSessionRecheckedAfterRoleRemoval(t *testing.T) {
	var calls atomic.Int32
	core := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q map[string]string
		if r.URL.Path != "/api/v1/service/workspaces/main/applications/gopeed/instances/administrator" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer service-fixture" || r.Header.Get("Cookie") != "" || json.NewDecoder(r.Body).Decode(&q) != nil || len(q) != 2 || q["anchor"] != anchorA || q["deployment"] != "dep-live" {
			t.Error("invalid administrator request")
			w.WriteHeader(400)
			return
		}
		if calls.Add(1) > 1 {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"allowed":true}`))
	}))
	defer core.Close()
	api := sessionCoreClient(t, core)
	f := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if api.VerifyAdministrator(r.Context()) != nil {
			w.WriteHeader(403)
			return
		}
		w.WriteHeader(204)
	}))
	if w := f.request("GET", "/_anas/admin", nil, "", nil); w.Code != 303 || calls.Load() != 0 {
		t.Fatal("anonymous admin", w.Code)
	}
	cookie := f.login(anchorA, time.Now().UTC().Add(-time.Minute))
	for i, status := range []int{204, 403} {
		w := f.request("GET", "/_anas/admin/state?anchor="+anchorB, cookie, "", map[string]string{"X-Admin": "true"})
		if w.Code != status || int(calls.Load()) != i+1 {
			t.Fatal("unexpected decision", w.Code, calls.Load())
		}
	}
}

func TestHomeUsageUsesSessionAndCurrentDeployment(t *testing.T) {
	const id = "u-0123456789abcdef0123456789abcdef"
	var calls atomic.Int32
	core := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q map[string]string
		if r.Method != "POST" || r.URL.Path != "/api/v1/service/workspaces/main/applications/gopeed/instances/usage" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer service-fixture" || r.Header.Get("Cookie") != "" || json.NewDecoder(r.Body).Decode(&q) != nil || len(q) != 3 || q["anchor"] != anchorA || q["instance"] != id || q["deployment"] != "dep-live" {
			t.Error("untrusted Home query")
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			w.Write([]byte(`{"known":true,"used_bytes":321,"has_limit":true,"limit_bytes":4096}`))
			return
		}
		w.WriteHeader(403)
	}))
	defer core.Close()
	api := sessionCoreClient(t, core)
	if _, err := api.HomeUsage(t.Context(), id); err == nil || calls.Load() != 0 {
		t.Fatal("anonymous Home access")
	}
	f := newFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := api.HomeUsage(r.Context(), "../Home"); err == nil {
			t.Error("path accepted")
		}
		u, err := api.HomeUsage(r.Context(), id)
		if err != nil {
			if u.Known || u.UsedBytes != 0 || u.LimitBytes != 0 {
				t.Error("stale usage disclosed")
			}
			w.WriteHeader(403)
			return
		}
		if !u.Known || u.UsedBytes != 321 || !u.HasLimit || u.LimitBytes != 4096 {
			t.Error("incorrect usage")
		}
		w.WriteHeader(204)
	}))
	cookie := f.login(anchorA, time.Now().UTC().Add(-time.Minute))
	for i, status := range []int{204, 403} {
		w := f.request("GET", "/_anas/account/state?anchor="+anchorB, cookie, "", map[string]string{"X-Admin": "true"})
		if w.Code != status || int(calls.Load()) != i+1 {
			t.Fatal("Home authorization", w.Code, calls.Load())
		}
	}
}
