package auth_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

type seedBackend struct {
	mu                  sync.Mutex
	config              map[string]any
	task                map[string]any
	calls, puts, pauses int
	onPut               func()
}

func seedWorkflow(t *testing.T) (*fixture, *gatewayRuntime, [2]*seedBackend) {
	t.Helper()
	f := newFixture(t, nil)
	policy := gatewayPolicy(t)
	api := &gatewayRuntime{states: map[string]engineRuntime.Result{}, starts: map[string]int{}, stops: map[string]int{}}
	cfg := gateway.Config{Origin: f.options.Origin, Policy: policy}
	engines := map[string]*native.Client{}
	var backends [2]*seedBackend
	var bindings []control.Binding
	dir, err := os.MkdirTemp("/tmp", "gpd-seed-auth-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for i, anchor := range []string{anchorA, anchorB} {
		id := "u-" + strings.Repeat(string(rune('a'+i)), 32)
		token := strings.Repeat(string(rune('c'+i)), 64)
		api.states[id] = engineRuntime.Result{DeploymentID: "dep-seed", Instance: id, State: "created", Health: "none", Generation: strings.Repeat("1", 64)}
		bindings = append(bindings, control.Binding{Anchor: anchor, Instance: id})
		socket := filepath.Join(dir, fmt.Sprintf("s%d", i))
		listener, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		b := &seedBackend{config: map[string]any{"maxRunning": 2, "downloadDir": "/downloads", "protocolConfig": map[string]any{"bt": map[string]any{"seedKeep": true, "seedRatio": 1, "seedTime": 7200, "trackers": []any{}}, "http": map[string]any{"connections": 16}}, "script": map[string]any{"enable": false}, "private": "not-exposed"}, task: map[string]any{"id": fmt.Sprintf("seed-%d", i), "status": "done", "protocol": "bt", "uploading": true, "meta": map[string]any{"opts": map[string]any{"name": "user-file.bin"}}}}
		backends[i] = b
		server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			b.mu.Lock()
			defer b.mu.Unlock()
			b.calls++
			if r.Header.Get("X-Api-Token") != token || r.Header.Get("Cookie") != "" || r.Header.Get("X-ANAS-Anchor") != "" {
				t.Error("caller selected backend authority")
				w.WriteHeader(403)
				return
			}
			var data any
			code := 0
			switch {
			case r.URL.Path == "/api/v1/info":
				data = map[string]any{"version": "2.0.0-beta.4"}
			case r.URL.Path == "/api/v1/config":
				if r.Method == "PUT" {
					b.puts++
					var next map[string]any
					if json.NewDecoder(r.Body).Decode(&next) != nil {
						t.Error("config input")
					}
					b.config = next
					if b.onPut != nil {
						b.onPut()
					}
				}
				data = b.config
			case r.URL.Path == "/api/v1/tasks":
				data = []any{b.task}
			case r.URL.Path == "/api/v1/tasks/"+b.task["id"].(string) && r.Method == "GET":
				data = b.task
			case r.URL.Path == "/api/v1/tasks/"+b.task["id"].(string)+"/pause" && r.Method == "PUT":
				b.pauses++
				b.task["uploading"] = false
			default:
				code = 1001
			}
			json.NewEncoder(w).Encode(map[string]any{"code": code, "msg": "sensitive-native-details", "data": data})
		})}
		go server.Serve(listener)
		t.Cleanup(func() { server.Close() })
		client, err := native.New(socket, token)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		engines[anchor] = client
		cfg.Instances = append(cfg.Instances, gateway.Instance{Anchor: anchor, ID: id, Socket: socket, Token: token})
	}
	lifecycle, err := control.NewLifecycleWithEngine(t.Context(), policy, bindings, api, func(ctx context.Context, anchor string) error { return f.server.Check(ctx, anchor) }, func(ctx context.Context, anchor string) error {
		p, _, _ := policy.EffectivePolicy(anchor)
		return engines[anchor].Prepare(ctx, p.MaxRunningTasks)
	})
	if err != nil {
		t.Fatal(err)
	}
	g := gateway.New(cfg, lifecycle, func(context.Context, string) error { return nil }, engines)
	if f.server.Close() != nil {
		t.Fatal("close old auth")
	}
	f.options.Next = g
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	return f, api, backends
}
func seedHeaders(t *testing.T, f *fixture, cookie *http.Cookie) map[string]string {
	t.Helper()
	response := f.request("GET", "/_anas/session", cookie, "", nil)
	var state struct {
		CSRF string `json:"csrf_token"`
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &state) != nil || state.CSRF == "" {
		t.Fatal("session")
	}
	return map[string]string{"Origin": f.options.Origin, "X-CSRF-Token": state.CSRF, "Content-Type": "application/json"}
}

// TEST_CASES: GPD-T-019
func TestSeedingPageAndInvalidRequestsNeverWakeAService(t *testing.T) {
	f, api, b := seedWorkflow(t)
	if r := f.request("GET", "/_anas/seeding", nil, "", nil); r.Code != 303 || r.Header().Get("Location") != "/oidc/login?view=seeding" {
		t.Fatal("entry has no bounded login")
	}
	for _, path := range []string{"/_anas/seeding.js", "/_anas/seeding.css", "/_anas/seeding/state"} {
		if f.request("GET", path, nil, "", nil).Code != 401 {
			t.Fatal("anonymous page/api")
		}
	}
	c := f.login(anchorA, time.Now().Add(-time.Minute))
	h := seedHeaders(t, f, c)
	for _, entry := range []struct{ path, phrase, lang string }{{"/_anas/seeding", "Seeding controls", "en"}, {"/_anas/seeding?lang=zh-CN", "做种管理", "zh-CN"}, {"/_anas/seeding?lang=zh-TW", "做種管理", "zh-TW"}, {"/_anas/seeding?lang=%3Cscript%3E&next=https://foreign.invalid", "Seeding controls", "en"}} {
		r := f.request("GET", entry.path, c, "", nil)
		if r.Code != 200 || !strings.Contains(r.Body.String(), entry.phrase) || r.Header().Get("Content-Language") != entry.lang || strings.Contains(r.Body.String(), "foreign.invalid") || !strings.Contains(r.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("unsafe page", entry.path, r.Code)
		}
	}
	for _, path := range []string{"/_anas/seeding.js", "/_anas/seeding.css"} {
		if f.request("GET", path, c, "", nil).Code != 200 {
			t.Fatal("asset")
		}
	}
	for _, entry := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/_anas/seeding", "{}", 405}, {"PUT", "/_anas/seeding/settings?anchor=other", `{"keep":true,"ratio":1,"seconds":60}`, 400},
		{"PUT", "/_anas/seeding/settings", `{"keep":true,"ratio":1,"seconds":60,"maxRunning":99}`, 400},
		{"PUT", "/_anas/seeding/settings", `{"keep":true,"ratio":1,"seconds":60,"downloadDir":"/etc"}`, 400},
		{"POST", "/_anas/seeding/stop", `{"task_id":"../seed-1"}`, 400},
		{"POST", "/_anas/seeding/stop", `{"task_id":"seed-0","anchor":"other"}`, 400},
		{"POST", "/_anas/seeding/stop", `{"task_id":"seed-0","task_id":"seed-1"}`, 400},
		{"GET", "/_anas/seeding/other", "", 404},
		{"PUT", "/api/v1/config", `{"maxRunning":99}`, 403},
	} {
		if r := f.request(entry.method, entry.path, c, entry.body, h); r.Code != entry.status {
			t.Fatal("invalid input boundary", entry.path, r.Code)
		}
	}
	for _, headers := range []map[string]string{{"Origin": f.options.Origin, "Content-Type": "application/json"}, {"Origin": "https://foreign.invalid", "Content-Type": "application/json", "X-CSRF-Token": h["X-CSRF-Token"]}, {"Origin": f.options.Origin, "Content-Type": "application/json", "X-CSRF-Token": "wrong"}} {
		if f.request("PUT", "/_anas/seeding/settings", c, `{"keep":true,"ratio":1,"seconds":60}`, headers).Code != 403 {
			t.Fatal("invalid mutation authority")
		}
	}
	api.mu.Lock()
	starts := len(api.starts)
	api.mu.Unlock()
	if starts != 0 || b[0].calls != 0 || b[1].calls != 0 {
		t.Fatal("static or rejected action woke an engine")
	}
}

// TEST_CASES: GPD-T-019
func TestSeedingActionsUseCurrentPersonAndRetainTask(t *testing.T) {
	f, _, b := seedWorkflow(t)
	a := f.login(anchorA, time.Now().Add(-time.Minute))
	other := f.login(anchorB, time.Now().Add(-time.Minute))
	h := seedHeaders(t, f, a)
	h["X-ANAS-Anchor"], h["X-Api-Token"] = anchorB, "forged"
	r := f.request("GET", "/_anas/seeding/state", a, "", h)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "seed-0") || strings.Contains(r.Body.String(), "seed-1") || strings.Contains(r.Body.String(), "not-exposed") || strings.Contains(r.Body.String(), "sensitive-native-details") {
		t.Fatal("wrong person or private response", r.Code)
	}
	if r = f.request("PUT", "/_anas/seeding/settings", a, `{"keep":false,"ratio":0.5,"seconds":180}`, h); r.Code != 204 {
		t.Fatal("settings", r.Code, r.Body.String())
	}
	if b[1].calls != 0 {
		t.Fatal("another backend accessed")
	}
	if r = f.request("POST", "/_anas/seeding/stop", a, `{"task_id":"seed-1"}`, h); r.Code != 409 || b[1].pauses != 0 {
		t.Fatal("cross-user seed stop")
	}
	if r = f.request("POST", "/_anas/seeding/stop", a, `{"task_id":"seed-0"}`, h); r.Code != 204 {
		t.Fatal("own stop", r.Code)
	}
	if b[0].task["status"] != "done" || b[0].task["uploading"] != false || b[0].pauses != 1 || b[1].task["uploading"] != true {
		t.Fatal("task lost or another seed stopped")
	}
	r = f.request("GET", "/_anas/seeding/state", other, "", seedHeaders(t, f, other))
	var state native.SeedingState
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &state) != nil || !state.Settings.Keep || state.Tasks[0].ID != "seed-1" {
		t.Fatal("other user's settings changed")
	}
}

// TEST_CASES: GPD-T-019
func TestSeedingMutationDoesNotPublishSuccessAfterRevocation(t *testing.T) {
	f, _, b := seedWorkflow(t)
	cookie := f.login(anchorA, time.Now().Add(-time.Minute))
	h := seedHeaders(t, f, cookie)
	b[0].onPut = func() {
		if f.notify(f.logoutToken(anchorA, time.Now(), "seed-midwrite-revoke")).Code != 200 {
			t.Error("revocation")
		}
	}
	r := f.request("PUT", "/_anas/seeding/settings", cookie, `{"keep":false,"ratio":2,"seconds":60}`, h)
	if r.Code == 204 || r.Code == 200 || strings.Contains(r.Body.String(), "sensitive-native-details") {
		t.Fatal("revoked action published success", r.Code)
	}
	if f.request("GET", "/_anas/seeding/state", cookie, "", nil).Code != 401 {
		t.Fatal("revoked session survived")
	}
}

// TEST_CASES: GPD-T-019
func TestSeedingLoginReturnUsesOnlyFixedView(t *testing.T) {
	f := newFixture(t, nil)
	for _, entry := range []struct{ view, want string }{{"seeding", "/_anas/seeding"}, {"https://foreign.invalid/", "/"}, {"//foreign.invalid/", "/"}} {
		start := f.request("GET", "/oidc/login?view="+url.QueryEscape(entry.view), nil, "", nil)
		target, _ := url.Parse(start.Header().Get("Location"))
		q := target.Query()
		code, _ := random()
		now := time.Now().Unix()
		raw := f.sign(map[string]any{"iss": f.provider.URL, "sub": anchorA, "aud": "anas-gopeed", "iat": now, "exp": now + 3600, "auth_time": now - 1, "sid": "view-test", "nonce": q.Get("nonce")})
		f.mu.Lock()
		f.codes[code] = tokenCode{raw, q.Get("code_challenge")}
		f.mu.Unlock()
		var cookie *http.Cookie
		for _, c := range start.Result().Cookies() {
			if c.Name == flowCookie {
				cookie = c
			}
		}
		response := f.request("GET", "/oidc/callback?"+url.Values{"state": {q.Get("state")}, "code": {code}}.Encode(), cookie, "", nil)
		if response.Code != 303 || response.Header().Get("Location") != entry.want {
			t.Fatal("unbounded return view", response.Code, response.Header().Get("Location"))
		}
	}
}
