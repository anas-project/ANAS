package hostaction

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
	"gopkg.in/yaml.v3"
)

func TestRuntimeRegisteredEngine(t *testing.T) {
	f := currentFileRuntimeFixture(t)
	const id = "u-0123456789abcdef0123456789abcdef"
	const module = "sample_app"
	b := &f.set.Bindings[0]
	anchor := b.Request.Spec.Actor
	u := &deployment.UserInstanceTemplate{Controller: "controller", Service: "engine", Image: "sample:1", StateTarget: "/state", Socket: "/run/app/api.sock", HealthPath: "/health", Auth: "token", DefaultPolicy: "idle", Policies: []string{"idle"}, MemoryBytes: 64 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60,
		Files: []deployment.UserInstanceFile{{Scope: "personal", Purpose: "downloads", Target: "/downloads", Access: "read_write"}},
		Guard: &deployment.UserInstanceGuard{PreparationService: "prepare", FileTarget: "/downloads", MinFreeBytes: 1, PidsLimit: 32}}
	intent, limits, err := userinstance.GuardedInstance(u, anchor, id)
	if err != nil {
		t.Fatal(err)
	}
	f.manifest.APIVersion = deployment.UserInstanceManifestAPIVersion
	f.manifest.Resources = nil
	f.manifest.Modules[module] = deployment.Module{Name: module, RuntimeType: "compose", UserInstance: u}
	ops := map[string]deployment.ProviderOperation{}
	for _, op := range []string{"inspect_identity", "inspect", "ensure"} {
		ops[op] = deployment.ProviderOperation{Runtime: "compose_exec", Service: "samba", Command: []string{"provider", op}}
	}
	f.manifest.Modules["sample_files"].Providers[0].Operations = ops
	manifest, err := yaml.Marshal(f.manifest)
	if err != nil || os.WriteFile(filepath.Join(f.workspace, ".anas/deployments/dep-current/deployment.yml"), manifest, 0400) != nil {
		t.Fatal("manifest")
	}
	f.parameters.Instance = id
	f.parameters.LimitsDigest, _ = limits.Digest()
	b.Request.Spec = intent.Resources[0].Spec
	b.Request.Context.ResourceID = intent.Resources[0].ID
	b.Request.Context.RequireApplicationGroup = true
	b.Request.Context.BindingVersion, _ = b.Request.Spec.Digest()
	b.Result.Context = b.Request.Context
	b.Result.SpecDigest = b.Request.Context.BindingVersion
	f.set.Service = intent.Service
	root := filepath.Join(f.workspace, "data/.user-instances", module)
	f.receipt = filepath.Join(root, "configs", id, "runtime-binding.json")
	if os.MkdirAll(filepath.Dir(f.receipt), 0700) != nil {
		t.Fatal("mkdir")
	}
	f.writeReceipt(t)
	write := func(person, stage string) {
		reg := userinstance.Registry{Module: module, People: map[string]userinstance.Record{person: {ID: id, Stage: stage, TokenDigest: strings.Repeat("1", 64), Engine: &userinstance.EngineOrigin{Artifact: "dep-original", Container: f.container.ID, Hash: strings.Repeat("b", 64)}}}}
		raw, _ := json.Marshal(reg)
		path := filepath.Join(root, "registry.json")
		if os.WriteFile(path, raw, 0600) != nil || os.Chown(path, 1000, 1000) != nil {
			t.Fatal("registry")
		}
	}
	write(anchor, "ready")
	c := &f.container
	c.Config.Labels["com.docker.compose.service"] = intent.Service
	c.Config.Labels["com.docker.compose.project.working_dir"] = filepath.Join(f.workspace, ".anas/deployments/dep-original/modules/sample_app")
	c.Config.Labels["com.docker.compose.config-hash"] = strings.Repeat("b", 64)
	c.Config.Image = u.Image
	c.HostConfig.Memory = u.MemoryBytes
	c.HostConfig.PidsLimit = u.Guard.PidsLimit
	c.HostConfig.NanoCPUs = u.CPUMillis * 1000000
	c.HostConfig.NetworkMode = "fixture_sample_app_network_" + id[2:]
	for i, m := range c.Mounts {
		c.Mounts[i].Source = strings.Replace(strings.Replace(m.Source, "u-person", id, 1), "/data/sample_app/", "/data/.user-instances/sample_app/", 1)
	}
	observeRuntimeContainer = func(_ context.Context, project, service string) (runtimeContainer, error) {
		if project != "fixture_sample_app" || service != intent.Service {
			return runtimeContainer{}, ErrDenied
		}
		return *c, nil
	}
	scope, err := openRuntimeScope(t.Context(), f.parameters)
	if err != nil {
		t.Fatal("valid registration", err)
	}
	defer scope.root.Close()
	if scope.containers(t.Context(), f.parameters, true) != nil {
		t.Fatal("valid guarded container rejected")
	}
	for _, label := range []string{"com.docker.compose.project.working_dir", "com.docker.compose.config-hash"} {
		value := c.Config.Labels[label]
		c.Config.Labels[label] = "other"
		if scope.containers(t.Context(), f.parameters, true) == nil {
			t.Fatal("accepted mismatched", label)
		}
		c.Config.Labels[label] = value
	}
	scope.engineOrigin.Container = strings.Repeat("d", 64)
	if scope.containers(t.Context(), f.parameters, true) == nil {
		t.Fatal("accepted replacement")
	}
	scope.engineOrigin.Container = c.ID
	r, err := executeLocalRuntimeLimits(t.Context(), ActionRuntimeLimitsCheck, f.parameters)
	if err != nil || !r.SpaceVerified || !r.QuotaVerified || r.Ready {
		t.Fatal("stopped container admission", err)
	}
	for name, mutate := range map[string]func(*runtimeContainer){
		"image":   func(v *runtimeContainer) { v.Config.Image = "other:1" },
		"network": func(v *runtimeContainer) { v.HostConfig.NetworkMode = "bridge" },
		"cpu":     func(v *runtimeContainer) { v.HostConfig.NanoCPUs++ },
		"memory":  func(v *runtimeContainer) { v.HostConfig.Memory = 0 },
		"pids":    func(v *runtimeContainer) { v.HostConfig.PidsLimit = 0 },
	} {
		changed := *c
		mutate(&changed)
		if scope.verifyContainerFiles(f.parameters, changed) == nil {
			t.Fatal(name)
		}
	}
	for _, test := range []struct{ person, stage string }{{anchor, "container"}, {"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "ready"}} {
		write(test.person, test.stage)
		if scope.unchanged(f.parameters) == nil {
			t.Fatal("scope survived registration change")
		}
		if other, err := openRuntimeScope(t.Context(), f.parameters); err == nil {
			other.root.Close()
			t.Fatal("unready or reassigned engine admitted")
		}
	}
}
