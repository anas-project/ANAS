package runner

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestUserInstanceRealPreparation(t *testing.T) {
	image := os.Getenv("ANAS_TEST_PREPARE_IMAGE")
	if os.Geteuid() == 0 || !strings.HasPrefix(image, "anas-prepare-test:anas-prep.") {
		t.Skip("requires isolated helper image")
	}
	const module = "gopeed"
	a, _ := fileAccessTestApp(t)
	a.resolvedBindings[module] = a.resolvedBindings["sample_editor"]
	cli, err := detectComposeForExecution(t.Context(), true)
	if err != nil {
		t.Fatal(err)
	}
	a.compose = cli
	a.restrictedProcessEnvironment = true
	s := workspaceManagedInstances{workspace: a.workspace}
	dir := filepath.Join(a.artifactRoot, module)
	if os.MkdirAll(dir, 0700) != nil {
		t.Fatal("fixture paths")
	}
	// mktemp can include capitals. Compose project names cannot.
	prefix := strings.ToLower(strings.TrimPrefix(image, "anas-prepare-test:anas-prep.")) + "_"
	if _, err := composeProjectName(module, map[string]string{"CONTAINER_PREFIX": "fixture_" + prefix}); err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(filepath.Join(dir, ".env"), []byte("CONTAINER_PREFIX=fixture_"+prefix+"\n"), 0600) != nil {
		t.Fatal("env")
	}
	compose := `services:
  gateway: {image: "alpine:latest", network_mode: none}
  prepare:
    image: ` + image + `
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
	if os.WriteFile(filepath.Join(dir, "compose.yml"), []byte(compose), 0600) != nil {
		t.Fatal("compose")
	}
	mod := Module{Name: module, SourceDir: dir, ComposeFile: "compose.yml", RuntimeType: "compose", IdentityAppGroup: true, UserInstance: &deployment.UserInstanceTemplate{
		Controller: "gateway", Service: "engine", Image: image, StateTarget: "/state", Socket: "/run/gopeed/api.sock", HealthPath: "/health", Auth: "token", DefaultPolicy: "idle", Policies: []string{"idle"}, MemoryBytes: 64 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60,
		Files: []deployment.UserInstanceFile{{Scope: "personal", Purpose: "downloads", Access: "read_write", Target: "/downloads"}},
		Guard: &deployment.UserInstanceGuard{PreparationService: "prepare", FileTarget: "/downloads", MinFreeBytes: 1, PidsLimit: 32, TokenField: "apiToken", ConfigJSON: `{"storageDir":"/state","whiteDownloadDirs":["/downloads"],"downloadConfig":{"maxRunning":2,"downloadDir":"/downloads"}}`}}}
	a.reg[module] = mod
	if err := a.ensureResourcesFor(module, a.artifactRoot); err != nil {
		t.Fatal("controller initialization", err)
	}
	if err := validateInstanceController(mod, dir); err != nil {
		t.Fatal(err)
	}
	defer func() {
		// Restore ownership of this disposable workspace so testing can remove it.
		cmd := exec.Command("docker", "run", "--rm", "--network=none", "--pull=never", "--read-only", "-v", a.workspace+":/fixture", "alpine:latest", "chown", "-R", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "/fixture")
		if err := cmd.Run(); err != nil {
			t.Error("cleanup", err)
		}
	}()
	var registeredID string
	attempts := 0
	ops := instanceProvisioning{authorize: func(context.Context, string) error { return nil }, tokenAuth: true, directory: func(context.Context, string, string) error { return nil }, container: func(ctx context.Context, anchor, id, token string) error {
		registeredID = id
		intent, err := userinstance.FileIntent(mod.UserInstance, anchor, id)
		if err != nil {
			return err
		}
		r := intent.Resources[0]
		digest, _ := r.Spec.Digest()
		req, err := fileaccess.NewRequest(fileaccess.Context{DeploymentID: fileAccessTestDeployment, Consumer: module, ResourceID: r.ID, Provider: "sample_files", BindingVersion: digest, RequireApplicationGroup: true}, r.Spec)
		if err != nil {
			return err
		}
		result := fileAccessTestResult(req, fileaccess.StagePrepared, a.env[fileAccessProviderRootEnv])
		set := fileaccess.RuntimeSet{Schema: fileaccess.RuntimeSchema, ControllerUID: uint32(os.Getuid()), DeploymentID: fileAccessTestDeployment, Consumer: module, Service: intent.Service, Bindings: []fileaccess.RuntimeBinding{{Request: req, Result: result}}}
		files, err := mod.UserInstance.PrivateConfig(token)
		if err != nil {
			return err
		}
		if err := s.prepareGuardedEngine(ctx, a, mod, anchor, id, set, files); err != nil {
			return err
		}
		roots := instanceRoots(a.workspace, module, id)
		raw, err := os.ReadFile(filepath.Join(roots[1], "config.json"))
		if err != nil || string(raw) != string(files["config.json"]) || !strings.Contains(string(raw), token) {
			t.Fatal("credential mismatch")
		}
		if err := os.WriteFile(filepath.Join(roots[1], "config.json"), nil, 0600); err == nil {
			t.Fatal("controller could overwrite engine credentials")
		}
		attempts++
		if attempts == 1 {
			return fileaccess.ErrUnverified
		}
		return nil
	}}
	for i := 1; i <= 2; i++ {
		_, err := s.provision(t.Context(), module, fileAccessTestAnchor, 2, ops)
		if attempts != i || (i == 1) != (err != nil) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}

	if err := a.ensureResourcesFor(module, a.artifactRoot); err != nil {
		t.Fatal("reapply", err)
	}
	if probe := os.Getenv("ANAS_TEST_GATEWAY_DIR"); probe != "" {
		root := filepath.Join(dataDir(s.workspace), ".user-instances", module)
		mount := func(src, dst string) string { return "type=bind,source=" + src + ",target=" + dst + ",readonly" }
		cmd := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--pull=never", "--network=none", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "--read-only", "--cap-drop=ALL",
			"--mount", mount(filepath.Join(probe, "gateway.test"), "/probe"),
			"--mount", mount(filepath.Join(probe, "policy"), "/policy"),
			"--mount", mount(filepath.Join(root, "tokens"), "/run/anas/instance-tokens"),
			"--mount", mount(filepath.Join(root, "configs"), "/run/anas/file-bindings"),
			"--mount", mount(filepath.Join(root, "registry.json"), "/run/anas/instance-registry.json"),
			"--env", "ANAS_TEST_REGISTERED_ID="+registeredID, "alpine:latest", "/probe", "-test.v", "-test.run", "^TestPreparedGatewayMounts$")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS: TestPreparedGatewayMounts") {
			t.Fatalf("gateway probe: %v %s", err, out)
		}
		t.Log("gateway verified read-only mounts and concurrent enrollment")
	}
	provider := a.reg["sample_files"]
	provider.SourceDir = filepath.Join(a.artifactRoot, "sample_files")
	for _, name := range []string{"inspect_identity", "ensure"} {
		provider.ContractProviders[0].Operations[name] = provider.ContractProviders[0].Operations["inspect"]
	}
	a.reg["sample_files"] = provider
	a.reg[module] = mod
	m := &deployment.Manifest{APIVersion: deployment.UserInstanceManifestAPIVersion, ID: fileAccessTestDeployment, Bindings: a.resolvedBindings, Modules: map[string]deployment.Module{module: {Name: module, RuntimeType: "compose", UserInstance: mod.UserInstance}, "sample_files": {Name: "sample_files", Providers: provider.ContractProviders}}}
	project, err := composeProjectName(module, a.moduleEnv(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dataDir(s.workspace), ".user-instances", module, "tokens", registeredID+".json")); err != nil {
		t.Fatal(err)
	}
	if err := a.ensureResourcesFor(module, a.artifactRoot); err == nil {
		t.Fatal("lost credential recreated")
	}
	hash, uid, err := s.resolveGuardedControl(t.Context(), a, m, &mod, registeredID, project, false)
	if err != nil || uid != 21101 || !managedContainerID.MatchString(hash) || mod.RuntimeLimits.Validate() != nil {
		t.Fatal("cannot resolve shutdown after token loss", err)
	}
	if _, _, err := s.resolveGuardedControl(t.Context(), a, m, &mod, registeredID, project, true); err == nil {
		t.Fatal("started after token loss")
	}
}
