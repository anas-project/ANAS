package main

import (
	"context"
	"os"
	"sync/atomic"
	"testing"

	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

// The runner's TestUserInstanceRealPreparation launches this test with its
// actual controller mounts. No engine operation is expected during enrollment.
type noEngine struct{}

func (noEngine) Control(context.Context, string, string, string, int64) (instanceclient.Result, error) {
	return instanceclient.Result{}, control.ErrDenied
}

func TestPreparedGatewayMounts(t *testing.T) {
	id := os.Getenv("ANAS_TEST_REGISTERED_ID")
	if id == "" {
		t.Skip("requires prepared controller mounts")
	}
	raw, err := os.ReadFile("/policy")
	if err != nil {
		t.Fatal(err)
	}
	p, err := config.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	p.Users = map[string]config.User{}
	cfg := gateway.Config{Policy: p, Automatic: true, DeploymentID: "20261107T000000Z-fileaccess"}
	restored := cfg
	if err := restoreInstances(&restored, map[string]bool{}); err != nil || len(restored.Instances) != 1 {
		t.Fatal("registry restore", err)
	}
	changed := cfg
	changed.DeploymentID = "new-deployment"
	if err := restoreInstances(&changed, map[string]bool{}); err != nil || len(changed.Instances) != 0 {
		t.Fatal("reused old receipt", err)
	}
	v := restored.Instances[0]
	if v.ID != id || v.Anchor != "11111111-1111-4111-8111-111111111111" || userinstance.TokenDigest(v.Token) != v.TokenDigest {
		t.Fatal("wrong credential")
	}
	for _, path := range []string{instanceTokens + "/" + id + ".json", "/run/anas/instance-registry.json", "/run/anas/file-bindings/" + id + "/runtime-binding.json"} {
		if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
			f.Close()
			t.Fatal("writable controller mount")
		}
	}
	admit := func(context.Context, string) error { return nil }
	lifecycle, err := control.NewLifecycle(t.Context(), p, nil, noEngine{}, admit)
	if err != nil {
		t.Fatal(err)
	}
	bw, err := gateway.NewFileBandwidth(p)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	s := instances{cfg: cfg, lifecycle: lifecycle, bandwidth: bw, check: admit, provision: func(context.Context) (string, error) { calls.Add(1); return id, nil }}
	defer s.close()
	results := make(chan error, 8)
	for range cap(results) {
		go func() { results <- s.enroll(t.Context(), v.Anchor) }()
	}
	for range cap(results) {
		if err := <-results; err != nil {
			t.Error("enroll", err)
		}
	}
	if calls.Load() != 1 || s.get(v.Anchor) == nil {
		t.Fatal("expected one route", calls.Load())
	}
}
