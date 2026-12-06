package auth_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

type stoppedRuntime struct{ calls atomic.Int64 }

func (f *stoppedRuntime) Control(_ context.Context, instance, action, _ string, _ int64) (engineRuntime.Result, error) {
	f.calls.Add(1)
	if action != "inspect" {
		return engineRuntime.Result{}, engineRuntime.ErrDenied
	}
	return engineRuntime.Result{Instance: instance, State: "created", Health: "none", Generation: strings.Repeat("a", 64)}, nil
}

func TestAuthenticatedGatewayCannotStartWithoutMandatoryEnforcement(t *testing.T) {
	f := newFixture(t, nil)
	raw, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := config.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	api := &stoppedRuntime{}
	bindings := []control.Binding{{Anchor: anchorA, Instance: "u-" + strings.Repeat("a", 32)}, {Anchor: anchorB, Instance: "u-" + strings.Repeat("b", 32)}}
	lifecycle, err := control.NewLifecycle(t.Context(), policy, bindings, api, func(ctx context.Context, anchor string) error { return f.server.Check(ctx, anchor) })
	if err != nil {
		t.Fatal(err)
	}
	g := gateway.New(gateway.Config{Policy: policy, Instances: []gateway.Instance{{Anchor: anchorA, ID: bindings[0].Instance, Socket: "/nonexistent/socket", Token: strings.Repeat("f", 64)}}}, lifecycle, nil, nil)
	// Install the real gateway behind the real OIDC/browser middleware. This
	// still uses a local test Provider, not Casdoor/LLNG/Docker acceptance.
	f.server.Close()
	f.options.Next = g
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	cookie := f.login(anchorA, time.Now().Add(-time.Minute))
	before := api.calls.Load()
	if w := f.request("GET", "/api/v1/tasks", cookie, "", nil); w.Code != 503 {
		t.Fatal("missing enforcement permitted download access")
	}
	if api.calls.Load() != before || lifecycle.Snapshot().RunningUsers != 0 {
		t.Fatal("missing enforcement reached runtime wake")
	}
}

func TestOrdinaryUserCanOnlyReadOwnAdministratorPolicy(t *testing.T) {
	f := newFixture(t, nil)
	raw, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := config.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	g := gateway.New(gateway.Config{Policy: policy}, nil, nil, nil)
	f.server.Close()
	f.options.Next = g
	f.server, err = auth.New(t.Context(), f.options)
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request("GET", "/_anas/policy", nil, "", nil); w.Code != 401 {
		t.Fatal("anonymous read administrator policy")
	}
	for _, anchor := range []string{anchorA, anchorB} {
		cookie := f.login(anchor, time.Now().Add(-time.Minute))
		w := f.request("GET", "/_anas/policy", cookie, "", nil)
		var result struct {
			Policy config.Policy `json:"configured_policy"`
		}
		expected, _, _ := policy.EffectivePolicy(anchor)
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Policy.StorageQuotaBytes != expected.StorageQuotaBytes || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("own policy unavailable", w.Code)
		}
		if strings.Contains(w.Body.String(), anchorA) || strings.Contains(w.Body.String(), anchorB) {
			t.Fatal("policy exposed identity inventory")
		}
		if w := f.request("POST", "/_anas/policy", cookie, `{"storage_quota_bytes":0}`, map[string]string{"Origin": f.options.Origin}); w.Code != 403 {
			t.Fatal("ordinary user changed limits")
		}
	}
}
