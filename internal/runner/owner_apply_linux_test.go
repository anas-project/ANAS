package runner

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestOwnerApplyFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("non-root workspace owner")
	}
	ws := t.TempDir()
	check := func() error { return prepareOwnerFiles(ws, os.Geteuid(), os.Getegid()) }
	p := filepath.Join(ws, "config.yml")
	if err := os.WriteFile(p, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := check(); err != nil {
		t.Fatal(err)
	}
	if prepareOwnerFiles(ws, os.Geteuid()+1, os.Getegid()) == nil {
		t.Fatal("accepted changed owner")
	}
	if err := os.Link(p, p+".other"); err != nil {
		t.Fatal(err)
	}
	if check() == nil {
		t.Fatal("accepted hard link")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(p+".other", p); err != nil {
		t.Fatal(err)
	}
	if check() == nil {
		t.Fatal("accepted symlink")
	}
}

func TestOwnerViewRejectsForeignBundle(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("ANAS_MODULE_CACHE", cache)
	dir := filepath.Join(cache, "views", "sha256", strings.Repeat("a", 64), "modules")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "gopeed")); err != nil {
		t.Fatal(err)
	}
	if copyOwnerView(dir, t.TempDir(), os.Getegid()) == nil {
		t.Fatal("accepted outside cache")
	}
}

func TestOwnerBridgeOperations(t *testing.T) {
	env := map[string]string{"VLAN_BRIDGE_INTERFACE": macvlanBridgeName, "VLAN_BRIDGE_IP": "10.0.2.241", "VLAN_SUBNET_MASK": "28", "HOST_LAN_IP": "10.0.2.242", "INTERFACE": "enp0s2"}
	if !validOwnerBridge(bridgeUpArgs(env)) || !validOwnerBridge(bridgeDownArgs(env)) {
		t.Fatal("valid bridge refused")
	}
	for _, args := range [][]string{nil, {"bridge"}, {"bridge", "down", "--name", "other"}, {"restore-macvlan"}, append(bridgeUpArgs(env), "--route", "192.0.2.1/32")} {
		if validOwnerBridge(args) {
			t.Fatal("unexpected helper operation")
		}
	}
}

func TestManagedDaemonLockScope(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root")
	}
	ws := t.TempDir()
	dir := filepath.Join(ws, ".anas/state")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{ws, filepath.Dir(dir), dir} {
		if err := os.Chmod(p, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(p, 1000, 1000); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, body string
		want       bool
	}{{"lock", "", true}, {"other", "", false}, {"lock", "x", false}} {
		p := filepath.Join(dir, tc.name)
		if err := os.WriteFile(p, []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		file, err := openManagedWorkspaceFile(ws, p)
		if err == nil {
			file.close()
		}
		if (err == nil) != tc.want {
			t.Fatalf("%+v: %v", tc, err)
		}
	}
}

// Collabora declares a temporary directory owned by UID 0, and an earlier
// deployment without Gopeed leaves root-owned state. The owner's apply process
// must handle both, and root must accept the registry it writes.
func TestOwnerApplySharesTemporaryStorageWithRoot(t *testing.T) {
	const workspaceEnv = "ANAS_TEST_OWNER_APPLY_WORKSPACE"
	appFor := func(workspace string) *app {
		useTemporaryStorageFixture(t)
		declaration := TemporaryDirectory{Name: "documents", Service: "app", Target: "/temporary", Lifecycle: "container", Mode: "0700", MinFreeBytes: 1, MinFreeInodes: 1}
		return &app{workspace: workspace, base: stateDir(workspace), artifactRoot: filepath.Join(stateDir(workspace), "deployments", "deployment-one", "modules"),
			env: map[string]string{}, reg: map[string]Module{"demo": {Name: "demo", RuntimeType: "compose", TemporaryDirectories: []TemporaryDirectory{declaration}}}, order: []string{"demo"}}
	}
	if workspace := os.Getenv(workspaceEnv); workspace != "" {
		if os.Geteuid() == 0 {
			t.Fatal("worker kept root")
		}
		hostStateUID = func() int { return 0 }
		if _, err := os.ReadFile(activeStatePath(stateDir(workspace))); err != nil {
			t.Fatal(err)
		}
		a := appFor(workspace)
		if err := a.preflightTemporaryStorage(a.order); err != nil {
			t.Fatal(err)
		}
		if err := a.prepareModuleTemporaryStorage(a.reg["demo"]); err != nil {
			t.Fatal(err)
		}
		a.restrictedProcessEnvironment = true
		startTemporaryTestContainer(t, a, workspace)
		if err := a.verifyModuleTemporaryStorage("demo"); err != nil {
			t.Fatal(err)
		}
		if err := a.commitTemporaryStorage(); err != nil {
			t.Fatal(err)
		}
		return
	}
	if os.Geteuid() != 0 {
		t.Skip("requires root")
	}
	const owner = 12345
	workspace, err := os.MkdirTemp("/tmp", "owner-apply-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(workspace)
	active := activeStatePath(stateDir(workspace))
	if err := os.MkdirAll(filepath.Dir(active), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(active, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{workspace, stateDir(workspace)} {
		if err := os.Chown(dir, owner, owner); err != nil {
			t.Fatal(err)
		}
	}
	// The compiled test may live below a directory only root can enter.
	binary := filepath.Join(workspace, "worker")
	body, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, body, 0755); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		cmd := exec.Command(binary, "-test.run=^TestOwnerApplySharesTemporaryStorageWithRoot$")
		cmd.Dir, cmd.Env = "/", []string{workspaceEnv + "=" + workspace}
		cmd.SysProcAttr = ownerApplyProcess(&syscall.Credential{Uid: owner, Gid: owner, Groups: []uint32{}})
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: %v\n%s", when, err, out.String())
		}
		a := appFor(workspace)
		registry, err := a.loadTemporaryRegistry(false)
		if err != nil || len(registry.Leases) != 1 {
			t.Fatalf("%s: root cannot use the registry: %+v, %v", when, registry, err)
		}
		if err := validateTemporaryLease(registry, &registry.Leases[0]); err != nil {
			t.Fatalf("%s: root rejects the lease: %v", when, err)
		}
	}
	check("first deployment")
	// Root rewrites the registry (restart, garbage collection), then the
	// owner's process applies again.
	if err := appFor(workspace).commitTemporaryStorage(); err != nil {
		t.Fatal(err)
	}
	check("second deployment")
	if err := os.Chown(temporaryStatePath(stateDir(workspace)), owner, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := appFor(workspace).loadTemporaryRegistry(false); err == nil {
		t.Fatal("root accepted a registry the workspace owner wrote")
	}
}
