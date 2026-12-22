package runner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	composecli "github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// Exercises actual Compose mounts and cgroups using a local, offline image.
// No other Compose project, Docker network, or host directory participates.
func TestUserInstanceComposeResources(t *testing.T) {
	if os.Getenv("ANAS_TEST_INSTANCE_COMPOSE") != "isolated" || os.Geteuid() == 0 {
		t.Skip("requires isolated non-root Docker fixture")
	}
	var random [12]byte
	rand.Read(random[:])
	project := "uinst" + hex.EncodeToString(random[:])
	workspace := t.TempDir()
	s := workspaceManagedInstances{workspace: workspace}
	u := &deployment.UserInstanceTemplate{Controller: "gateway", Service: "app", Image: "alpine:latest", Command: []string{"sleep", "180"}, StateTarget: "/data", Port: 8000, HealthPath: "/health", Auth: "token", DefaultPolicy: "always", Policies: []string{"always"}, MemoryBytes: 64 << 20, CPUMillis: 250, MaxUsers: 2, RevokeSeconds: 60}
	services := map[string]any{}
	sources := map[string]string{}
	compose := func(args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "--project-name", project, "--file", filepath.Join(workspace, "compose.json")}, args...)...)
		cmd.Dir = workspace
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("%w: %s", err, out)
		}
		return strings.TrimSpace(string(out)), nil
	}
	t.Logf("project %s", project)
	created := false
	defer func() {
		if created {
			if _, err := compose("down", "--timeout", "1"); err != nil {
				t.Error(err)
			}
		}
	}()
	ops := instanceProvisioning{tokenAuth: true,
		authorize: func(context.Context, string) error { return nil },
		directory: func(_ context.Context, _ string, id string) error {
			src := filepath.Join(dataDir(workspace), ".user-instances", "app", "instances", id)
			sources[id] = src
			return os.MkdirAll(src, 0700)
		},
		container: func(_ context.Context, _ string, id string, _ string) error {
			c, err := s.serviceConfig("app", id, u)
			if err != nil {
				return err
			}
			c["network_mode"] = "none"
			c["user"] = fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
			services[id] = c
			raw, err := json.Marshal(map[string]any{"services": services})
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(workspace, "compose.json"), raw, 0600); err != nil {
				return err
			}
			created = true
			_, err = compose("up", "--detach", "--no-build", "--pull", "never", id)
			return err
		},
	}
	ids := []string{}
	for _, anchor := range []string{"11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"} {
		id, err := s.provision(t.Context(), "app", anchor, 2, ops)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		if _, err := compose("exec", "-T", id, "sh", "-ec", "test ! -e /data/owner && echo "+id+" > /data/owner"); err != nil {
			t.Fatal(err)
		}
	}
	if ids[0] == ids[1] || len(services) != 2 {
		t.Fatal("duplicate instance")
	}
	for _, id := range ids {
		cid, err := compose("ps", "--quiet", id)
		if err != nil || !managedContainerID.MatchString(cid) {
			t.Fatal("could not resolve container", err, cid)
		}
		data, err := exec.CommandContext(t.Context(), "docker", "inspect", "--format", "{{.HostConfig.NanoCpus}} {{.HostConfig.Memory}} {{.HostConfig.Privileged}} {{.HostConfig.NetworkMode}} {{len .Mounts}} {{(index .Mounts 0).Source}} {{(index .Mounts 0).Destination}}", cid).Output()
		if err != nil || strings.TrimSpace(string(data)) != "250000000 67108864 false none 1 "+sources[id]+" /data" {
			t.Fatalf("runtime mismatch: %v %s", err, data)
		}
		if _, err := compose("restart", "--timeout", "1", id); err != nil {
			t.Fatal(err)
		}
		got, err := compose("exec", "-T", id, "cat", "/data/owner")
		if err != nil || got != id {
			t.Fatal("wrong data after restart", err, got)
		}
		t.Logf("instance %s: %s", id, data)
	}

	dir := filepath.Join(dataDir(workspace), ".user-instances", "app", "tokens")
	cmd := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--pull=never", "--network=none", "--read-only", "--cap-drop=ALL", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()), "--mount", "type=bind,source="+dir+",target=/tokens,readonly", "alpine:latest", "sh", "-ec", `test -s "/tokens/$1.json" && test -s "/tokens/$2.json" && test ! -e /tokens/registry.json && ! touch /tokens/write`, "sh", ids[0], ids[1])
	if err := cmd.Run(); err != nil {
		t.Fatal("gateway token mount", err)
	}

	t.Run("FileProjection", func(t *testing.T) {
		// Model the directory owner with the test account. Both source directories
		// are writable on the host so only the mount can enforce read-only access.
		const id = "u-0123456789abcdef0123456789abcdef"
		const controller = 29999
		const module = "sample_editor"
		u := u.Clone()
		u.Files = []deployment.UserInstanceFile{{Scope: "personal", Purpose: "documents", Target: "/documents", Access: "read_write"}, {Scope: "shared", Purpose: "documents", Target: "/shared", Access: "read_only"}}
		u.Command = []string{"sh", "-ec", `id; id -G | grep -qw 21200; echo okay > /documents/check; test -r /shared/readable; if touch /shared/forbidden; then exit 9; fi`}
		intent, err := userinstance.FileIntent(u, fileAccessTestAnchor, id)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := fileAccessTestApp(t)
		providers := a.reg["sample_files"].ContractProviders
		for _, op := range []string{"ensure", "inspect_identity"} {
			providers[0].Operations[op] = providers[0].Operations["inspect"]
		}
		m := &deployment.Manifest{APIVersion: deployment.UserInstanceManifestAPIVersion, ID: fileAccessTestDeployment, Bindings: a.resolvedBindings, Modules: map[string]deployment.Module{module: {RuntimeType: "compose", UserInstance: u}, "sample_files": {Providers: providers}}}
		set := fileaccess.RuntimeSet{Schema: fileaccess.RuntimeSchema, ControllerUID: controller, DeploymentID: m.ID, Consumer: module, Service: intent.Service}
		root := t.TempDir()
		for _, r := range intent.Resources {
			digest, err := r.Spec.Digest()
			if err != nil {
				t.Fatal(err)
			}
			req, err := fileaccess.NewRequest(fileaccess.Context{Consumer: module, DeploymentID: m.ID, ResourceID: r.ID, Provider: "sample_files", BindingVersion: digest, RequireApplicationGroup: true}, r.Spec)
			if err != nil {
				t.Fatal(err)
			}
			result := fileAccessTestResult(req, fileaccess.StagePrepared, root)
			result.Identity.UID = uint32(os.Getuid())
			result.Identity.GID = uint32(os.Getgid())
			result.Binding.Source = filepath.Join(root, r.Spec.Scope)
			if err := os.Mkdir(result.Binding.Source, 0700); err != nil {
				t.Fatal(err)
			}
			set.Bindings = append(set.Bindings, fileaccess.RuntimeBinding{Request: req, Result: result})
		}
		if err := os.WriteFile(filepath.Join(root, "shared/readable"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		c, err := s.fileServiceConfig(m, module, fileAccessTestAnchor, id, controller, set, root)
		if err != nil {
			t.Fatal(err)
		}
		c["network_mode"] = "none"
		if err := os.MkdirAll(filepath.Join(dataDir(workspace), ".user-instances", module, "instances", id), 0700); err != nil {
			t.Fatal(err)
		}
		services[intent.Service] = c
		raw, err := json.Marshal(map[string]any{"services": services})
		if err != nil || os.WriteFile(filepath.Join(workspace, "compose.json"), raw, 0600) != nil {
			t.Fatal("projection config")
		}
		out, err := compose("run", "--rm", "--no-deps", "--pull", "never", intent.Service)
		if err != nil || !strings.Contains(out, fmt.Sprintf("uid=%d", os.Getuid())) || !strings.Contains(out, fmt.Sprintf("gid=%d", os.Getgid())) {
			t.Fatal(out, err)
		}
		t.Log(out)
		if body, err := os.ReadFile(filepath.Join(root, "personal/check")); err != nil || string(body) != "okay\n" {
			t.Fatal("personal write failed")
		}
		if _, err := os.Stat(filepath.Join(root, "shared/forbidden")); !os.IsNotExist(err) {
			t.Fatal("shared write allowed")
		}
		t.Run("GuardedCreate", func(t *testing.T) {
			u.StateTarget = "/state"
			u.Port = 0
			u.Socket = "/run/app/api.sock"
			u.Command = nil
			u.Guard = &deployment.UserInstanceGuard{FileTarget: "/documents", PreparationService: "prepare", MinFreeBytes: 1, PidsLimit: 32}
			service, err := s.fileServiceConfig(m, module, fileAccessTestAnchor, id, controller, set, root)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range service["volumes"].([]map[string]any) {
				if err := os.MkdirAll(v["source"].(string), 0700); err != nil {
					t.Fatal(err)
				}
			}
			const secret = "synthetic-never-in-compose"
			raw, err := (instanceFileService{id: id, files: set, service: service}).guardedCompose()
			if err != nil || strings.Contains(string(raw), secret) {
				t.Fatal("unsafe compose document")
			}
			name := filepath.Join(workspace, "guard.json")
			if os.WriteFile(name, raw, 0600) != nil {
				t.Fatal("write guard config")
			}
			guarded := func(args ...string) (string, error) {
				cmd := exec.CommandContext(t.Context(), "docker", append([]string{"compose", "-p", project + "guard_" + module, "-f", name}, args...)...)
				out, err := cmd.CombinedOutput()
				return strings.TrimSpace(string(out)), err
			}
			defer func() {
				if out, err := guarded("down"); err != nil {
					t.Error(out, err)
				}
			}()
			dir := filepath.Join(stateDir(workspace), "deployments", m.ID, "modules", module)
			if os.MkdirAll(dir, 0700) != nil || os.WriteFile(filepath.Join(dir, ".env"), nil, 0400) != nil {
				t.Fatal("workspace")
			}
			cli, err := composecli.Detect()
			if err != nil {
				t.Fatal(err)
			}
			controllerApp := &app{workspace: workspace, compose: cli, restrictedProcessEnvironment: true}
			mod := Module{Name: module, SourceDir: dir, UserInstance: u, RuntimeType: "compose", ComposeFile: "compose.yml", IdentityAppGroup: true}
			env := map[string]string{"CONTAINER_PREFIX": project + "guard_"}
			v := instanceFileService{id: id, files: set, service: service}
			create := func() (string, error) { return controllerApp.createGuardedEngine(t.Context(), mod, env, v) }
			cid, err := create()
			if err != nil {
				t.Fatal("create", err)
			}
			if retry, err := create(); err != nil || retry != cid {
				t.Fatal("retry", err)
			}
			service["pids_limit"] = 33
			if _, err := create(); err == nil {
				t.Fatal("accepted different config")
			}
			service["pids_limit"] = 32
			if retry, err := create(); err != nil || retry != cid {
				t.Fatal("original engine replaced", err)
			}
			controllerApp.reg = map[string]Module{module: mod}
			controllerApp.base = stateDir(workspace)
			static := `services:
  gateway: {image: "alpine:latest", network_mode: none, command: ["sleep", "90"]}
  prepare:
    image: alpine:latest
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
			if os.WriteFile(filepath.Join(dir, mod.ComposeFile), []byte(static), 0400) != nil {
				t.Fatal("static fixture")
			}
			names, err := controllerApp.services(mod, dir, env)
			if err != nil || len(names) != 1 || names[0] != "gateway" {
				t.Fatal("unexpected startup selection", names, err)
			}
			defer func() {
				if err := controllerApp.runCompose(dir, module, mod.ComposeFile, env, "down", "--timeout", "1"); err != nil {
					t.Error("gateway cleanup", err)
				}
			}()
			for i := 0; i < 2; i++ {
				if i == 1 {
					if err := controllerApp.runCompose(dir, module, mod.ComposeFile, env, "stop", "--timeout", "1", "gateway"); err != nil {
						t.Fatal(err)
					}
				}
				if err := controllerApp.startModuleContainers(moduleRun{mod: mod, dir: dir, env: env, services: names}); err != nil {
					t.Fatal("gateway start", err)
				}
				if _, err := exec.CommandContext(t.Context(), "docker", "inspect", cid).Output(); err != nil {
					t.Fatal("gateway removed engine", err)
				}
			}
			out, err := exec.CommandContext(t.Context(), "docker", "inspect", "--format", `{{.State.Status}} {{.Config.Image}} {{.HostConfig.NetworkMode}} {{.HostConfig.PidsLimit}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.RestartPolicy.Name}} {{json .Config.Entrypoint}} {{json .Config.Healthcheck.Test}}`, cid).Output()
			want := "created alpine:latest " + project + "guard_" + module + "_network_" + id[2:] + ` 32 true no ["/file-access-guard","/engine-guard"] ["NONE"]`
			if err != nil || strings.TrimSpace(string(out)) != want {
				t.Fatalf("stopped engine: %s %v", out, err)
			}
			t.Log(string(out))
		})

	})
}
