// TEST_CASES: GPD-T-019
package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

// Real OIDC verification, durable auth state, lifecycle and Unix HTTP proxy;
// the runtime below is deliberately a test double, NOT Docker/hostd evidence.
type gatewayRuntime struct {
	mu            sync.Mutex
	states        map[string]engineRuntime.Result
	starts, stops map[string]int
}

func (f *gatewayRuntime) Control(_ context.Context, id, action, generation string, _ int64) (engineRuntime.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.states[id]
	if !ok || action != "inspect" && generation != r.Generation {
		return engineRuntime.Result{}, engineRuntime.ErrDenied
	}
	switch action {
	case "inspect":
	case "start":
		f.starts[id]++
		r.State, r.Health, r.LimitsPrepared, r.LimitsReady = "running", "healthy", true, true
		r.Generation = fmt.Sprintf("%064x", f.starts[id]+1)
	case "stop":
		f.stops[id]++
		r.State, r.Health, r.LimitsReady = "exited", "none", false
	default:
		return engineRuntime.Result{}, engineRuntime.ErrDenied
	}
	f.states[id] = r
	return r, nil
}

func gatewayPolicy(t *testing.T) config.Config {
	t.Helper()
	body, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.Decode(body)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func gatewayWorkflow(t *testing.T, f *fixture, c config.Config, prepare control.EnginePreparation) (*control.Lifecycle, *gatewayRuntime, *[2]atomic.Int64, <-chan struct{}, <-chan struct{}) {
	t.Helper()
	ids := []string{"u-" + strings.Repeat("a", 32), "u-" + strings.Repeat("b", 32)}
	anchors := []string{anchorA, anchorB}
	api := &gatewayRuntime{states: map[string]engineRuntime.Result{}, starts: map[string]int{}, stops: map[string]int{}}
	var bindings []control.Binding
	cfg := gateway.Config{Policy: c}
	hits := &[2]atomic.Int64{}
	streamStarted, streamCanceled := make(chan struct{}), make(chan struct{})
	var startedOnce, canceledOnce sync.Once
	// Keep sockaddr_un within its OS limit, including on macOS test runners.
	dir, err := os.MkdirTemp("/tmp", "anas-gateway-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	for i, id := range ids {
		api.states[id] = engineRuntime.Result{DeploymentID: "dep-gateway", Instance: id, State: "created", Health: "none", Generation: strings.Repeat("1", 64)}
		bindings = append(bindings, control.Binding{Anchor: anchors[i], Instance: id})
		socket := filepath.Join(dir, fmt.Sprintf("engine-%d.sock", i))
		token := strings.Repeat(string(rune('c'+i)), 64)
		cfg.Instances = append(cfg.Instances, gateway.Instance{Anchor: anchors[i], ID: id, Socket: socket, Token: token})
		listener, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Api-Token") != token || r.Header.Get("Cookie") != "" || r.Header.Get("X-ANAS-Anchor") != "" {
				t.Error("proxy did not replace caller identity with its own fixed backend credential")
				w.WriteHeader(401)
				return
			}
			hits[i].Add(1)
			if r.URL.Path == "/fs/stream" {
				io.WriteString(w, "streaming authorized bytes\n")
				w.(http.Flusher).Flush()
				startedOnce.Do(func() { close(streamStarted) })
				<-r.Context().Done()
				canceledOnce.Do(func() { close(streamCanceled) })
				return
			}
			io.WriteString(w, anchors[i])
		})}
		t.Cleanup(func() { _ = server.Close() })
		go func() { _ = server.Serve(listener) }()
	}
	l, err := control.NewLifecycleWithEngine(t.Context(), c, bindings, api, func(ctx context.Context, anchor string) error { return f.server.Check(ctx, anchor) }, prepare)
	if err != nil {
		t.Fatal(err)
	}
	g := gateway.New(cfg, l, func(context.Context, string) error { return nil }, nil)
	if err := f.server.Close(); err != nil {
		t.Fatal(err)
	}
	f.options.Next = g
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	return l, api, hits, streamStarted, streamCanceled
}

// TEST_CASES: GPD-T-005
func TestGatewayFreshOIDCAdmissionIsRecheckedAfterNativePreparation(t *testing.T) {
	f := newFixture(t, nil)
	var enabled atomic.Bool
	enabled.Store(true)
	f.options.Enabled = func(anchor string) bool { return enabled.Load() && (anchor == anchorA || anchor == anchorB) }
	l, api, hits, _, _ := gatewayWorkflow(t, f, gatewayPolicy(t), func(context.Context, string) error { enabled.Store(false); return nil })
	cookie := f.login(anchorA, time.Now().Add(-time.Minute))
	response := f.request("GET", "/api/v1/tasks", cookie, "", nil)
	if response.Code != 503 || hits[0].Load() != 0 || hits[1].Load() != 0 {
		t.Fatal("authorization lost during preparation reached an actual Unix backend", response.Code)
	}
	if l.Snapshot().RunningUsers != 1 || len(api.starts) != 1 || len(api.stops) != 0 {
		t.Fatal("denied route released an unconfirmed runtime allocation")
	}
	if err := l.Revoke(t.Context(), anchorA); err != nil || l.Snapshot().RunningUsers != 0 {
		t.Fatal("stop did not release confirmed allocation", err)
	}
}

// TEST_CASES: GPD-T-009
func TestGatewayCapacityFailureIsSpecificWithoutLeakingOtherUsers(t *testing.T) {
	for _, bound := range []string{"running-users", "memory-budget", "runtime-unavailable"} {
		t.Run(bound, func(t *testing.T) {
			f := newFixture(t, nil)
			c := gatewayPolicy(t)
			if bound == "running-users" {
				c.MaxRunningUsers = 1
			}
			if bound == "memory-budget" {
				c.RuntimeMemoryBudgetBytes = c.ControllerMemoryLimitBytes + c.DefaultUserPolicy.MemoryLimitBytes
			}
			_, api, _, _, _ := gatewayWorkflow(t, f, c, nil)
			a, b := f.login(anchorA, time.Now().Add(-time.Minute)), f.login(anchorB, time.Now().Add(-time.Minute))
			if response := f.request("GET", "/api/v1/info", a, "", nil); response.Code != 200 {
				t.Fatal("positive first-user control", response.Code)
			}
			if bound == "runtime-unavailable" {
				api.mu.Lock()
				delete(api.states, "u-"+strings.Repeat("b", 32))
				api.mu.Unlock()
			}
			response := f.request("GET", "/api/v1/info", b, "", nil)
			if response.Code != 503 {
				t.Fatal("failure status", response.Code)
			}
			if bound == "runtime-unavailable" {
				if response.Header().Get("X-ANAS-Download-State") == "capacity_full" {
					t.Fatal("unknown runtime failure mislabeled as capacity")
				}
			} else if response.Header().Get("X-ANAS-Download-State") != "capacity_full" || !strings.Contains(response.Body.String(), "retry after") {
				t.Fatal("capacity failure omitted its bounded reason and retry guidance")
			}
			for _, secret := range []string{anchorA, anchorB, "u-" + strings.Repeat("a", 32), "u-" + strings.Repeat("b", 32)} {
				if strings.Contains(response.Body.String(), secret) {
					t.Fatal("capacity failure disclosed another identity")
				}
			}
		})
	}
}

// TEST_CASES: GPD-T-005
func TestGatewayLoginCapacityLogoutAndPolicyRevocation(t *testing.T) {
	for _, bound := range []string{"running-users", "memory-budget"} {
		t.Run(bound, func(t *testing.T) {
			f := newFixture(t, nil)
			c := gatewayPolicy(t)
			if bound == "running-users" {
				c.MaxRunningUsers = 1
			} else {
				c.RuntimeMemoryBudgetBytes = c.ControllerMemoryLimitBytes + c.DefaultUserPolicy.MemoryLimitBytes
			}
			l, api, hits, started, canceled := gatewayWorkflow(t, f, c, nil)
			a := f.login(anchorA, time.Now().Add(-time.Minute))
			b := f.login(anchorB, time.Now().Add(-time.Minute))
			if response := f.request("GET", "/api/v1/tasks", a, "", map[string]string{"X-ANAS-Anchor": anchorB, "X-Api-Token": "browser-must-not-select-backend"}); response.Code != 200 || response.Body.String() != anchorA {
				t.Fatal("signed identity did not select only its frozen backend", response.Code)
			}
			if response := f.request("GET", "/api/v1/tasks", b, "", nil); response.Code != 503 || hits[1].Load() != 0 || len(api.starts) != 1 || l.Snapshot().RunningUsers != 1 {
				t.Fatal("second user bypassed capacity", response.Code)
			}
			session := f.request("GET", "/_anas/session", a, "", nil)
			var metadata struct {
				CSRF string `json:"csrf_token"`
			}
			if json.Unmarshal(session.Body.Bytes(), &metadata) != nil || metadata.CSRF == "" {
				t.Fatal("session metadata")
			}
			logout := f.request("POST", "/oidc/logout", a, "", map[string]string{"Origin": f.options.Origin, "X-CSRF-Token": metadata.CSRF})
			if logout.Code != 200 || len(api.stops) != 0 || l.Snapshot().RunningUsers != 1 {
				t.Fatal("ordinary logout stopped background work or freed its slot")
			}
			if response := f.request("GET", "/api/v1/tasks", b, "", nil); response.Code != 503 {
				t.Fatal("logout incorrectly released capacity")
			}
			a = f.login(anchorA, time.Now().Add(-30*time.Second))
			done := make(chan struct{})
			go func() { defer close(done); f.request("GET", "/fs/stream", a, "", nil) }()
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("authenticated stream did not start")
			}
			// Actual signed CAEP verification invalidates the browser session
			// and durable stop intent before the lifecycle stop worker acts.
			if response := f.notify(f.logoutToken(anchorA, time.Now(), "policy-"+bound)); response.Code != 200 {
				t.Fatal("signed policy revocation rejected", response.Code)
			}
			select {
			case <-canceled:
			case <-time.After(5 * time.Second):
				t.Fatal("revocation did not cancel the actual upstream HTTP stream")
			}
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("proxied response retained its lease")
			}
			pending := f.server.PendingStops()
			cutoff, exists := pending[anchorA]
			if !exists || len(pending) != 1 || l.Snapshot().RunningUsers != 1 {
				t.Fatal("revocation lost stop intent or released capacity before exit")
			}
			// The real service invokes these same two operations in its worker.
			// This contract fixture does not pretend to run that service process.
			if err := l.Revoke(t.Context(), anchorA); err != nil {
				t.Fatal(err)
			}
			if err := f.server.ConfirmStopped(anchorA, cutoff); err != nil {
				t.Fatal(err)
			}
			if len(api.stops) != 1 || l.Snapshot().RunningUsers != 0 || len(f.server.PendingStops()) != 0 {
				t.Fatal("only confirmed exit may clear pending work and capacity")
			}
			if response := f.request("GET", "/api/v1/tasks", a, "", nil); response.Code != 401 {
				t.Fatal("revoked cookie woke a backend")
			}
			if response := f.request("GET", "/api/v1/tasks", b, "", nil); response.Code != 200 || response.Body.String() != anchorB || hits[1].Load() != 1 {
				t.Fatal("other user could not use the freed allocation", response.Code)
			}
			if len(api.starts) != 2 || len(api.stops) != 1 {
				t.Fatal("transition changed an unrelated instance")
			}
			if _, err := l.Acquire(t.Context(), anchorA); !errors.Is(err, control.ErrDenied) {
				t.Fatal("policy stop latch cleared without explicit readmission")
			}
		})
	}
}
