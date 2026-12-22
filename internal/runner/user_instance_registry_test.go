package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestUserInstanceProvisionRetry(t *testing.T) {
	const anchor = "11111111-1111-1111-1111-111111111111"
	const other = "22222222-2222-2222-2222-222222222222"
	s := &workspaceManagedInstances{workspace: t.TempDir()}
	ctx := t.Context()
	denied := errors.New("denied")
	failed := errors.New("backend credential must not persist")
	var allowed atomic.Bool
	var attempts atomic.Int32
	ops := instanceProvisioning{
		authorize: func(context.Context, string) error {
			if allowed.Load() {
				return nil
			}
			return denied
		},
		directory: func(context.Context, string, string) error { return nil },
		tokenAuth: true,
		container: func(context.Context, string, string, string) error {
			if attempts.Add(1) == 1 {
				return failed
			}
			return nil
		},
	}
	run := func(a string) (string, error) { return s.provision(ctx, "app", a, 1, ops) }
	if id, err := run(anchor); id != "" || !errors.Is(err, denied) {
		t.Fatal(id, err)
	}
	allowed.Store(true)
	if id, err := run(anchor); id != "" || !errors.Is(err, failed) {
		t.Fatal(id, err)
	}
	dir := filepath.Join(dataDir(s.workspace), ".user-instances", "app")
	reg, err := readInstanceRegistry(dir, "app")
	if err != nil {
		t.Fatal(err)
	}
	r := reg.People[anchor]
	if r.Failure != "container_failed" || r.Stage != "container" {
		t.Fatal(r)
	}
	if _, err := run(other); !errors.Is(err, userinstance.ErrEnrollmentLimit) {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			fresh := &workspaceManagedInstances{workspace: s.workspace}
			if id, err := fresh.provision(ctx, "app", anchor, 1, ops); err != nil || id != r.ID {
				t.Error(id, err)
			}
		})
	}
	wg.Wait()
	if attempts.Load() != 2 {
		t.Fatal(attempts.Load())
	}
	allowed.Store(false)
	if id, err := run(anchor); id != "" || !errors.Is(err, denied) {
		t.Fatal(id, err)
	}
	allowed.Store(true)
	if id, err := run(anchor); err != nil || id != r.ID {
		t.Fatal(id, err)
	}
	ops.current = func(string, string) (bool, error) { return false, denied }
	if _, err := run(anchor); !errors.Is(err, denied) || attempts.Load() != 2 {
		t.Fatal("unverified receipt reused", err)
	}
	before, err := readInstanceRegistry(dir, "app")
	if err != nil {
		t.Fatal(err)
	}
	ops.current = func(string, string) (bool, error) { return false, nil }
	if id, err := run(anchor); err != nil || id != r.ID || attempts.Load() != 3 {
		t.Fatal("refresh", err)
	}
	after, err := readInstanceRegistry(dir, "app")
	if err != nil || after.People[anchor] != before.People[anchor] {
		t.Fatal("lost registration", err)
	}
	ops.current = func(string, string) (bool, error) { return true, nil }
	if id, err := run(anchor); err != nil || id != r.ID || attempts.Load() != 3 {
		t.Fatal("current receipt reissued", err)
	}
	path := filepath.Join(dir, "registry.json")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := run(anchor); !errors.Is(err, errInstanceRegistry) {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := run(anchor); !errors.Is(err, errInstanceRegistry) {
		t.Fatal(err)
	}
}

func TestUserInstanceServiceConfig(t *testing.T) {
	s := workspaceManagedInstances{workspace: t.TempDir()}
	u := &deployment.UserInstanceTemplate{Controller: "gateway", Service: "app", Image: "example:1", StateTarget: "/data", Port: 8000, HealthPath: "/health", Auth: "oidc", DefaultPolicy: "always", Policies: []string{"always"}, MemoryBytes: 128 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60}
	mod := Module{RuntimeType: "compose", ComposeFile: "compose.yml", IdentityAppGroup: true, UserInstance: u}
	for _, spec := range []struct {
		body string
		ok   bool
	}{
		{"services: {gateway: {image: controller}}", true},
		{"services: {unrelated: {image: controller}}", false},
		{"services: {gateway: {}, app: {image: backend}}", false},
		{"include: [other.yml]\nservices: {gateway: {}}", false},
	} {
		if err := os.WriteFile(filepath.Join(s.workspace, mod.ComposeFile), []byte(spec.body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := validateInstanceController(mod, s.workspace); (err == nil) != spec.ok {
			t.Fatal(spec.body, err)
		}
	}
	seen := map[string]bool{}
	for _, id := range []string{"u-11111111111111111111111111111111", "u-22222222222222222222222222222222"} {
		c, err := s.serviceConfig("app", id, u)
		if err != nil {
			t.Fatal(err)
		}
		if c["cpus"] != 0.25 || c["mem_limit"] != u.MemoryBytes || c["privileged"] != nil {
			t.Fatal(c)
		}
		mounts := c["volumes"].([]map[string]any)
		src := mounts[0]["source"].(string)
		if len(mounts) != 1 || mounts[0]["target"] != "/data" || seen[src] || filepath.Base(src) != id {
			t.Fatal(mounts)
		}
		seen[src] = true
	}
	if _, err := s.serviceConfig("app", "../other", u); err == nil {
		t.Fatal("invalid instance ID")
	}
}

func TestUserInstanceGuardTemplate(t *testing.T) {
	u := &deployment.UserInstanceTemplate{
		Controller: "gateway", Service: "engine", Image: "sample:1", StateTarget: "/state",
		Socket: "/run/app/api.sock", HealthPath: "/health", Auth: "token", DefaultPolicy: "idle",
		Policies: []string{"idle"}, MemoryBytes: 64 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60,
		Files: []deployment.UserInstanceFile{{Scope: "personal", Purpose: "downloads", Access: "read_write", Target: "/downloads"}},
		Guard: &deployment.UserInstanceGuard{PreparationService: "prepare", FileTarget: "/downloads", MinFreeBytes: 1, PidsLimit: 32},
	}
	for key, mutate := range map[string]func(*deployment.UserInstanceTemplate){
		"wrong-target": func(v *deployment.UserInstanceTemplate) { v.Guard.FileTarget = "/unbound" },
		"readonly":     func(v *deployment.UserInstanceTemplate) { v.Files[0].Access = "read_only" },
		"shared":       func(v *deployment.UserInstanceTemplate) { v.Files[0].Scope = "shared" },
		"unsafe-ipc":   func(v *deployment.UserInstanceTemplate) { v.Socket = "/run/anas/guard/api.sock" },
		"command":      func(v *deployment.UserInstanceTemplate) { v.Command = []string{"override"} },
		"controller":   func(v *deployment.UserInstanceTemplate) { v.Guard.PreparationService = v.Controller },
		"pids":         func(v *deployment.UserInstanceTemplate) { v.Guard.PidsLimit = 0 },
		"cpu":          func(v *deployment.UserInstanceTemplate) { v.CPUMillis = 1 << 62 },
		"free":         func(v *deployment.UserInstanceTemplate) { v.Guard.MinFreeBytes = 0 },
	} {
		v := u.Clone()
		mutate(v)
		if v.Validate() == nil || u.Validate() != nil {
			t.Fatal(key)
		}
	}
	const compose = `services:
  gateway: {image: "sample:1"}
  prepare:
    image: sample:1
    user: "0:0"
    pull_policy: never
    entrypoint: [/file-access-prepare]
    command: []
    cap_drop: [ALL]
    cap_add: [CHOWN, DAC_OVERRIDE, FOWNER]
    security_opt: ["no-new-privileges:true"]
    network_mode: none
    read_only: true
    restart: "no"
`
	dir := t.TempDir()
	mod := Module{RuntimeType: "compose", ComposeFile: "compose.yml", IdentityAppGroup: true, UserInstance: u}
	for _, policy := range []string{"", "    pull_policy: always\n", "    pull_policy: missing\n"} {
		raw := strings.Replace(compose, "    pull_policy: never\n", policy, 1)
		if err := os.WriteFile(filepath.Join(dir, mod.ComposeFile), []byte(raw), 0600); err != nil || validateInstanceController(mod, dir) == nil {
			t.Fatal("unsafe helper pull policy", policy, err)
		}
	}
	for _, extra := range []string{"", "    environment: {INJECT: yes}\n", "    volumes: [/host:/mount]\n", "    privileged: true\n"} {
		if err := os.WriteFile(filepath.Join(dir, mod.ComposeFile), []byte(compose+extra), 0600); err != nil {
			t.Fatal(err)
		}
		if err := validateInstanceController(mod, dir); (err == nil) != (extra == "") {
			t.Fatal(extra, err)
		}
	}
}

func TestDashboardStateDoesNotCreateFileReceipts(t *testing.T) {
	const anchor = "11111111-1111-4111-8111-111111111111"
	s := &workspaceManagedInstances{workspace: t.TempDir()}
	ops := instanceProvisioning{
		authorize: func(context.Context, string) error { return nil },
		directory: func(context.Context, string, string) error { return nil },
		tokenAuth: true,
		container: func(ctx context.Context, owner, id, token string) error {
			change := registryChange{PrepareAnchor: owner, PrepareID: id, DashboardStateOnly: true}
			for range 2 {
				if _, err := registryAccess(ctx, s.workspace, "hermes", change); err != nil {
					return err
				}
			}
			return nil
		},
	}
	id, err := s.provision(t.Context(), "hermes", anchor, 1, ops)
	if err != nil {
		t.Fatal(err)
	}
	roots := instanceRoots(s.workspace, "hermes", id)
	if st, e := os.Lstat(roots[0]); e != nil || !st.IsDir() || st.Mode().Perm() != 0700 {
		t.Fatal("missing private state", e)
	}
	for _, unused := range roots[1:] {
		if _, e := os.Lstat(unused); !os.IsNotExist(e) {
			t.Fatal("unexpected guarded-engine directory", e)
		}
	}
	if _, e := registryLocal(s.workspace, "hermes", registryChange{PrepareAnchor: anchor, PrepareID: id, DashboardStateOnly: true}); e == nil {
		t.Fatal("out-of-stage dashboard preparation accepted")
	}
}
