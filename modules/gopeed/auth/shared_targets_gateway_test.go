// TEST_CASES: GPD-T-034
package auth_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/gopeed/config"
)

// Use the real signed-session middleware, target policy, lifecycle and Unix
// proxy together. The runtime/backend remain explicit test doubles; this is
// not the native Provider/engine test or a production browser acceptance.
func TestGatewaySharedTargetsRejectBeforeWake(t *testing.T) {
	for _, mode := range []string{"none", "read_only", "read_write"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t, nil)
			policy := gatewayPolicy(t)
			user := policy.Users["record_a"]
			user.SharedDownloads = mode
			policy.Users["record_a"] = user
			lifecycle, runtime, hits, _, _ := gatewayWorkflow(t, f, policy, nil)
			a := f.login(anchorA, time.Now().Add(-time.Minute))
			b := f.login(anchorB, time.Now().Add(-time.Minute))
			if r := f.request("GET", "/_anas/targets", nil, "", nil); r.Code != 401 {
				t.Fatal("anonymous target enumeration accepted", r.Code)
			}
			for _, person := range []string{"record_a", "record_b"} {
				cookie := a
				if person == "record_b" {
					cookie = b
				}
				r := f.request("GET", "/_anas/targets?anchor="+anchorB, cookie, "", map[string]string{"X-ANAS-Anchor": anchorB})
				var result struct {
					Targets []config.DownloadTarget `json:"targets"`
				}
				if r.Code != 200 || r.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(r.Body.Bytes(), &result) != nil {
					t.Fatal("authenticated target discovery failed", r.Code)
				}
				got, _ := json.Marshal(result.Targets)
				want, _ := json.Marshal(policy.Users[person].DownloadTargets())
				if string(got) != string(want) || strings.Contains(r.Body.String(), "/userdata/") || strings.Contains(r.Body.String(), "token") {
					t.Fatal("target discovery disclosed paths or used request-selected identity")
				}
			}
			headers := map[string]string{"Origin": f.options.Origin, "Content-Type": "application/json"}
			for _, row := range []struct{ method, path, body string }{
				{"POST", "/_anas/targets", `{"shared_downloads":"read_write"}`},
				{"POST", "/api/v1/resolve", `{"opts":{"path":"/state"}}`},
				{"POST", "/api/v1/tasks", `{"opts":{"path":"/downloads/../state"}}`},
				{"POST", "/api/v1/tasks/batch", `{"reqs":[{"opts":{"path":"/state"}}]}`},
				{"PATCH", "/api/v1/tasks/owned-task", `{"opts":{"path":"/state"}}`},
			} {
				if r := f.request(row.method, row.path, a, row.body, headers); r.Code != 403 {
					t.Fatal("invalid write reached lifecycle", row.method, row.path, r.Code)
				}
			}
			if r := f.request("POST", "/api/v1/tasks", b, `{"opts":{"path":"/shared-downloads"}}`, headers); r.Code != 403 {
				t.Fatal("ungranted second user inherited the first user's target", r.Code)
			}
			if mode != "read_write" {
				if r := f.request("POST", "/api/v1/tasks", a, `{"opts":{"path":"/shared-downloads"}}`, headers); r.Code != 403 {
					t.Fatal("read-only or absent target allowed creation", r.Code)
				}
			}
			runtime.mu.Lock()
			starts := len(runtime.starts)
			runtime.mu.Unlock()
			if starts != 0 || hits[0].Load() != 0 || hits[1].Load() != 0 || lifecycle.Snapshot().RunningUsers != 0 {
				t.Fatal("read-only discovery or invalid target woke an engine")
			}
			selected := "/downloads"
			if mode == "read_write" {
				selected = "/shared-downloads"
			}
			r := f.request("POST", "/api/v1/tasks", a, `{"opts":{"path":"`+selected+`"}}`, headers)
			if r.Code != 200 || r.Body.String() != anchorA || hits[0].Load() != 1 || hits[1].Load() != 0 {
				t.Fatal("allowed target did not reach only its authenticated Unix backend", r.Code)
			}
		})
	}
}
