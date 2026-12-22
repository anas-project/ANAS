package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/hostaction"
	"gopkg.in/yaml.v3"
)

const managedRegistry = `{"schema":"anas.managed-instances/v1","controller_service":"gateway","instances":{"opaque_a":"engine_a","opaque_b":"engine_b"}}`
const managedCompose = "services:\n  gateway:\n    image: fixture/gateway:1\n  engine_a:\n    image: fixture/engine:1\n    restart: 'no'\n  engine_b:\n    image: fixture/engine:1\n    restart: 'no'\n"

func managedDirectory(t *testing.T) (Module, string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"instances.json": managedRegistry, "docker-compose.yml": managedCompose} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return Module{Name: "demo", RuntimeType: "compose", ComposeFile: "docker-compose.yml", InstancesFile: "instances.json"}, dir
}

func TestManagedRegistryReadsOnlyDeclaredSafeFileAndServices(t *testing.T) {
	mod, dir := managedDirectory(t)
	d, err := readManagedInstances(mod, dir)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, instances, err := managedServiceSelection([]string{"engine_a", "gateway", "engine_b"}, d)
	if err != nil || !reflect.DeepEqual(ordinary, []string{"gateway"}) || !reflect.DeepEqual(instances, []string{"engine_a", "engine_b"}) {
		t.Fatal(ordinary, instances, err)
	}
	for _, file := range []string{"../other", "/tmp/other", "./instances.json", "x/../instances.json", "..", "a\\b", "$OTHER"} {
		if _, err := normalizeInstancesFile("compose", file); err == nil {
			t.Fatal("unsafe registry path", file)
		}
	}
	if _, err := normalizeInstancesFile("builtin", "instances.json"); err == nil {
		t.Fatal("builtin opted into Compose control")
	}
	if err := os.Remove(filepath.Join(dir, "instances.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "outside"), filepath.Join(dir, "instances.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := readManagedInstances(mod, dir); err == nil {
		t.Fatal("symlink registry accepted")
	}
}

func TestManagedManifestFreezeUsesVersionGateAndPreservesRegistry(t *testing.T) {
	mod, source := managedDirectory(t)
	workspace := t.TempDir()
	base := stateDir(workspace)
	id := "dep-instances"
	staging := filepath.Join(base, "staging", id, "modules", "demo")
	if err := copyDir(source, staging); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(workspace, "anas.yml")
	if err := os.WriteFile(cfgPath, []byte("api_version: anas.config/v1\nglobal: {}\nmodules: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a := &app{workspace: workspace, base: base, cfg: &config.File{}, reg: map[string]Module{"demo": mod}, order: []string{"demo"}, env: map[string]string{}}
	manifest, err := buildDeploymentManifest(a, id, cfgPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.APIVersion != deployment.ManagedInstancesManifestAPIVersion || manifest.Modules["demo"].ManagedInstances.Instances["opaque_a"] != "engine_a" {
		t.Fatal("managed registry was not frozen behind a version gate", manifest)
	}
	if !supportedDeploymentVersion(deploymentAPIVersion) || !supportedDeploymentVersion(manifest.APIVersion) || supportedDeploymentVersion("anas.deployment/v999") {
		t.Fatal("invalid deployment version support")
	}
	dir := filepath.Join(base, "deployments", id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeYAMLAtomic(filepath.Join(dir, "deployment.yml"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadDeploymentManifest(dir)
	if err != nil || loaded.APIVersion != deployment.ManagedInstancesManifestAPIVersion {
		t.Fatal(loaded, err)
	}
	read, _, err := deployment.NewReader(workspace).Manifest(context.Background(), id)
	if err != nil || read == nil || read.Modules["demo"].ManagedInstances.ControllerService != "gateway" {
		t.Fatal(read, err)
	}
}

func TestManagedRegistryRejectsImplicitEngineStartupAndOverrides(t *testing.T) {
	for name, body := range map[string]string{
		"depends":   strings.Replace(managedCompose, "  gateway:\n", "  gateway:\n    depends_on: [engine_a]\n", 1),
		"namespace": strings.Replace(managedCompose, "  gateway:\n", "  gateway:\n    network_mode: service:engine_a\n", 1),
		"volumes":   strings.Replace(managedCompose, "  gateway:\n", "  gateway:\n    volumes_from: [engine_a:ro]\n", 1),
		"links":     strings.Replace(managedCompose, "  gateway:\n", "  gateway:\n    links: [engine_a:alias]\n", 1),
		"restart":   strings.ReplaceAll(managedCompose, "restart: 'no'", "restart: unless-stopped"),
		"replicas":  strings.Replace(managedCompose, "  engine_a:\n", "  engine_a:\n    deploy: {replicas: 2}\n", 1),
		"extends":   strings.Replace(managedCompose, "  engine_a:\n", "  engine_a:\n    extends: {file: other.yml, service: base}\n", 1),
	} {
		t.Run(name, func(t *testing.T) {
			mod, dir := managedDirectory(t)
			os.WriteFile(filepath.Join(dir, mod.ComposeFile), []byte(body), 0600)
			if _, err := readManagedInstances(mod, dir); err == nil {
				t.Fatal("unsafe Compose accepted")
			}
		})
	}
}

func TestManagedAdministrativeStartupCreatesStoppedInstancesAndStartsOnlyController(t *testing.T) {
	mod, dir := managedDirectory(t)
	mod.ManagedInstances, _ = readManagedInstances(mod, dir)
	workspace := t.TempDir()
	log := filepath.Join(workspace, "calls")
	bin := filepath.Join(t.TempDir(), "compose")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + log + "'\n"
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	old := inspectComposeProjectOwners
	inspectComposeProjectOwners = func(string) ([]string, error) { return nil, nil }
	t.Cleanup(func() { inspectComposeProjectOwners = old })
	a := &app{workspace: workspace, compose: compose.CLI{Bin: []string{bin}}}
	if err := a.startModuleContainers(moduleRun{mod: mod, dir: dir, env: map[string]string{}, services: []string{"gateway", "engine_a", "engine_b"}}); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(log)
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "create --no-build engine_a engine_b") || !strings.HasSuffix(lines[1], "up -d --remove-orphans gateway") {
		t.Fatal("unexpected startup scope", string(body))
	}
}

func TestManagedServiceRejectsStaleDeploymentBeforeDocker(t *testing.T) {
	workspace := newWorkspace(t)
	if err := saveActiveState(stateDir(workspace), &activeDeploymentState{ActiveDeployment: "current", RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	call := application.ManagedInstanceCall{Request: application.ManagedInstanceRequest{Module: "demo", Instance: "opaque_a", Action: "start", DeploymentID: "old", RequestID: "req-1", TimeoutSeconds: 10, ExpectedGeneration: strings.Repeat("a", 64)}, Check: func(context.Context) error { return nil }, Record: func(context.Context, string) error { calls++; return nil }}
	_, err := NewWorkspaceManagedInstanceService(workspace).ControlManagedInstance(context.Background(), call)
	var problem *application.Error
	if !errors.As(err, &problem) || problem.Code != "managed_instance_deployment_changed" || calls != 0 {
		t.Fatal(err, calls)
	}
	call.Request.DeploymentID = "current"
	call.Check = func(context.Context) error { return errors.New("revoked") }
	_, err = NewWorkspaceManagedInstanceService(workspace).ControlManagedInstance(context.Background(), call)
	if !errors.As(err, &problem) || problem.Code != "managed_instance_grant_changed" {
		t.Fatal(err)
	}
}

func TestManagedObservationRequiresUniqueOwnedContainerAndConfigHash(t *testing.T) {
	mod, dir := managedDirectory(t)
	workspace := filepath.Join(t.TempDir(), "workspace")
	mod.SourceDir = dir
	project := "anas_demo"
	id := strings.Repeat("a", 64)
	hash := strings.Repeat("b", 64)
	working := filepath.Join(workspace, ".anas/deployments/dep/modules/demo")
	observation := managedContainerObservation{ID: id, State: "exited", Health: "none", StartedAt: "2026-11-03T00:00:00Z", Labels: map[string]string{"com.docker.compose.project": project, "com.docker.compose.service": "engine_a", "com.docker.compose.project.working_dir": working, "com.docker.compose.config-hash": hash}}
	for _, mode := range []string{"valid", "two", "wrong-owner", "wrong-hash", "wrong-service"} {
		t.Run(mode, func(t *testing.T) {
			binDir := t.TempDir()
			o := observation
			o.Labels = cloneMap(observation.Labels)
			ids := id
			switch mode {
			case "two":
				ids += "\n" + strings.Repeat("c", 64)
			case "wrong-owner":
				o.Labels["com.docker.compose.project.working_dir"] = "/other/.anas/deployments/dep/modules/demo"
			case "wrong-hash":
				o.Labels["com.docker.compose.config-hash"] = strings.Repeat("c", 64)
			case "wrong-service":
				o.Labels["com.docker.compose.service"] = "gateway"
			}
			body, _ := json.Marshal(o)
			script := "#!/bin/sh\ncase \"$1\" in\n ps) printf '%s\\n' '" + ids + "' ;;\n inspect) printf '%s\\n' '" + string(body) + "' ;;\n *) printf '%s\\n' 'engine_a " + hash + "' ;;\nesac\n"
			bin := filepath.Join(binDir, "docker")
			if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			a := &app{workspace: workspace, compose: compose.CLI{Bin: []string{bin, "compose"}}, commandContext: context.Background(), restrictedProcessEnvironment: true}
			_, err := a.observeManagedContainer(context.Background(), mod, map[string]string{}, project, "engine_a")
			if (err == nil) != (mode == "valid") {
				t.Fatal(mode, err)
			}
		})
	}
}

// TEST_CASES: GPD-T-002
func TestManagedServiceUsesFrozenArtifactAndOnlyOneExistingService(t *testing.T) {
	for _, mode := range []string{"start", "stop", "inspect", "audit-failure", "controller-stopped", "artifact-drift", "stale-generation", "limits-incomplete", "limits-stale", "limits-guarded", "limits-release-failure", "limits-inspect-no-job", "start-uncertain", "audit-after-release", "grant-after-release", "cleanup-unconfirmed"} {
		t.Run(mode, func(t *testing.T) {
			workspace := newWorkspace(t)
			base := stateDir(workspace)
			dep := "dep-managed"
			root := filepath.Join(base, "deployments", dep)
			dir := filepath.Join(root, "modules", "demo")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			composeBody := managedCompose
			if strings.HasPrefix(mode, "limits-") {
				for _, service := range []string{"engine_a", "engine_b"} {
					composeBody = strings.Replace(composeBody, "  "+service+":\n", "  "+service+":\n    entrypoint: [/file-access-guard, /engine-guard]\n    command: []\n", 1)
				}
			}
			for name, body := range map[string]string{"docker-compose.yml": composeBody, "instances.json": managedRegistry, ".env": "CONTAINER_PREFIX=anas_\nMODULE_NAME=demo\n"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			d, _ := deployment.ParseManagedInstances([]byte(managedRegistry))
			digest, err := normalizedModuleDigest(dir, root)
			if err != nil {
				t.Fatal(err)
			}
			manifest := &deploymentManifest{APIVersion: deploymentAPIVersion, ID: dep, ModuleOrder: []string{"demo"}, Modules: map[string]deploymentModule{"demo": {Name: "demo", RuntimeType: "compose", ComposeFile: "docker-compose.yml", ManagedInstances: d, ArtifactDeployment: dep, RenderDigest: digest}}}
			if strings.HasPrefix(mode, "limits-") {
				m := manifest.Modules["demo"]
				m.RuntimeLimits = &deployment.RuntimeLimits{Schema: deployment.RuntimeLimitsSchema, MinFreeBytes: 1, Instances: map[string]deployment.InstanceLimits{"opaque_a": {Service: "engine_a", FileTarget: "/downloads"}, "opaque_b": {Service: "engine_b", FileTarget: "/downloads"}}}
				manifest.Modules["demo"] = m
				configureManagedCurrentFileFixture(t, manifest, workspace, dep)
			}
			if err := writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0600); err != nil {
				t.Fatal(err)
			}
			if err := saveActiveState(base, &activeDeploymentState{ActiveDeployment: dep, RuntimeStatus: "running"}); err != nil {
				t.Fatal(err)
			}
			binDir := t.TempDir()
			id := strings.Repeat("a", 64)
			controllerID := strings.Repeat("c", 64)
			hash := strings.Repeat("b", 64)
			observation := func(service, id, state string) string {
				startedAt := "2026-11-03T00:00:00Z"
				if state == "running" || mode == "stop" {
					startedAt = "2026-11-03T00:00:01Z"
				}
				body, _ := json.Marshal(managedContainerObservation{ID: id, State: state, Health: "none", StartedAt: startedAt, Labels: map[string]string{"com.docker.compose.project": "anas_demo", "com.docker.compose.service": service, "com.docker.compose.project.working_dir": dir, "com.docker.compose.config-hash": hash}})
				return string(body)
			}
			controllerState := "running"
			if mode == "controller-stopped" {
				controllerState = "exited"
			}
			files := map[string]string{"running.json": observation("engine_a", id, "running"), "exited.json": observation("engine_a", id, "exited"), "controller.json": observation("gateway", controllerID, controllerState)}
			files["engine.json"] = files["exited.json"]
			if mode == "stop" || mode == "limits-inspect-no-job" {
				files["engine.json"] = files["running.json"]
			}
			for name, body := range files {
				if err := os.WriteFile(filepath.Join(binDir, name), []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			}
			log := filepath.Join(binDir, "calls")
			script := `#!/bin/sh
printf '%s\n' "$*" >> '` + log + `'
case "$1" in
compose)
 case " $* " in
 *" version "*) exit 0 ;;
 *" config --hash engine_a "*) printf '%s\n' 'engine_a ` + hash + `' ;;
 *" config --hash gateway "*) printf '%s\n' 'gateway ` + hash + `' ;;
 *" start engine_a "*) cp '` + binDir + `/running.json' '` + binDir + `/engine.json' ;;
 *" stop --timeout 10 engine_a "*|*" stop --timeout 1 engine_a "*) cp '` + binDir + `/exited.json' '` + binDir + `/engine.json' ;;
 *" exec --no-TTY --interactive=false --env ANAS_FILE_ACCESS_REQUEST files /fixture-inspect "*)
 case "$ANAS_FILE_ACCESS_REQUEST" in *downloads_opaque_a*) cat '` + filepath.Join(root, "provider-opaque_a.json") + `' ;; *) cat '` + filepath.Join(root, "provider-opaque_b.json") + `' ;; esac ;;
 *) exit 51 ;;
 esac ;;
ps)
 case " $* " in
 *" --quiet "*) case " $* " in *"service=gateway"*) printf '%s\n' '` + controllerID + `' ;; *) printf '%s\n' '` + id + `' ;; esac ;;
 *) case " $* " in *anas_files*) printf '%s\n' '` + filepath.Join(root, "modules/files") + `' ;; *) printf '%s\n' '` + dir + `' ;; esac ;;
 esac ;;
stop) cp '` + binDir + `/exited.json' '` + binDir + `/engine.json' ;;
inspect)
 case " $* " in *` + controllerID + `*) cat '` + binDir + `/controller.json' ;; *) cat '` + binDir + `/engine.json' ;; esac ;;
*) exit 52 ;;
esac
`
			if mode == "start-uncertain" {
				script = strings.Replace(script, "/engine.json' ;;", "/engine.json'; exit 57 ;;", 1)
			}
			if mode == "cleanup-unconfirmed" {
				script = strings.Replace(script, "stop) cp '"+binDir+"/exited.json' '"+binDir+"/engine.json' ;;", "stop) exit 0 ;;", 1)
			}
			if err := os.WriteFile(filepath.Join(binDir, "docker"), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("DOCKER_HOST", "unix:///nonexistent-managed-test.sock")
			t.Setenv("DOCKER_CONTEXT", "")
			if mode == "artifact-drift" {
				os.WriteFile(filepath.Join(dir, ".env"), []byte("CONTAINER_PREFIX=foreign_\n"), 0600)
			}
			expectedGeneration := managedContainerObservation{ID: id, StartedAt: "2026-11-03T00:00:00Z"}.generation()
			if mode == "stop" {
				expectedGeneration = managedContainerObservation{ID: id, StartedAt: "2026-11-03T00:00:01Z"}.generation()
			}
			if mode == "stale-generation" {
				expectedGeneration = strings.Repeat("e", 64)
			}
			action := mode
			if mode == "limits-inspect-no-job" {
				action = "inspect"
			}
			if mode != "stop" && mode != "inspect" && mode != "limits-inspect-no-job" {
				action = "start"
			}
			audits := []string{}
			call := application.ManagedInstanceCall{Request: application.ManagedInstanceRequest{Module: "demo", Instance: "opaque_a", Action: action, DeploymentID: dep, RequestID: "request-1", TimeoutSeconds: 10, ExpectedGeneration: expectedGeneration}, Check: func(context.Context) error {
				if mode == "grant-after-release" && len(audits) > 0 {
					return errors.New("grant revoked")
				}
				return nil
			}, Record: func(_ context.Context, outcome string) error {
				audits = append(audits, outcome)
				if mode == "audit-failure" || outcome == "observed" && (mode == "audit-after-release" || mode == "cleanup-unconfirmed") {
					return errors.New("private-audit-error")
				}
				return nil
			}}
			serviceAPI := NewWorkspaceManagedInstanceService(workspace)
			limitChecks := 0
			if strings.HasPrefix(mode, "limits-") {
				check := func(ctx context.Context, p hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error) {
					limitChecks++
					want, _ := manifest.Modules["demo"].RuntimeLimits.Digest()
					if p.WorkspaceID != "main" || p.Module != "demo" || p.Instance != "opaque_a" || p.Generation != expectedGeneration || p.LimitsDigest != want {
						t.Fatal("host check not bound to observed frozen instance")
					}
					r := hostaction.RuntimeLimitsResult{Schema: hostaction.RuntimeLimitsActionSchema, DeploymentID: dep, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest, QuotaVerified: true, SpaceKnown: true, SpaceVerified: true}
					if mode == "limits-stale" {
						r.NetworkVerified = true
						r.Ready = true
						r.Generation = strings.Repeat("f", 64)
					}
					return r, nil
				}
				if mode == "limits-guarded" || mode == "limits-release-failure" || mode == "limits-inspect-no-job" {
					serviceAPI = NewWorkspaceManagedInstanceServiceWithGuard(workspace, "main", check, func(ctx context.Context, p hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error) {
						fresh := managedContainerObservation{ID: id, StartedAt: "2026-11-03T00:00:01Z"}.generation()
						if p.Generation != fresh || p.Generation == expectedGeneration {
							t.Fatal("release did not bind new running generation")
						}
						if mode == "limits-release-failure" {
							return hostaction.RuntimeLimitsResult{}, hostaction.ErrDenied
						}
						return hostaction.RuntimeLimitsResult{Schema: hostaction.RuntimeLimitsActionSchema, DeploymentID: dep, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest, QuotaVerified: true, SpaceKnown: true, SpaceVerified: true, NetworkVerified: true, GuardVerified: true, Ready: true}, nil
					})
				} else {
					serviceAPI = NewWorkspaceManagedInstanceServiceWithLimits(workspace, "main", check)
				}
			}
			result, err := serviceAPI.ControlManagedInstance(context.Background(), call)
			if strings.HasPrefix(mode, "limits-") && mode != "limits-inspect-no-job" && limitChecks != 1 {
				t.Fatal("start did not check host proof", err)
			}
			body, _ := os.ReadFile(log)
			if mode == "cleanup-unconfirmed" {
				var p *application.Error
				if !errors.As(err, &p) || p.Code != "managed_instance_outcome_unknown" {
					t.Fatal("unverified stop reported certain outcome", err)
				}
			}
			if mode == "limits-inspect-no-job" {
				if err != nil || limitChecks != 0 || result.LimitsReady || result.Health != "unhealthy" {
					t.Fatal("ordinary inspection created a host job or trusted a missing fence", result, limitChecks, err)
				}
				if strings.Contains(string(body), " start ") || strings.Contains(string(body), " stop ") {
					t.Fatal("inspection mutated engine", string(body))
				}
			} else if mode == "start" || mode == "stop" || mode == "inspect" || mode == "limits-guarded" {
				if err != nil {
					t.Fatal(err, string(body))
				}
				expected := "running"
				if mode != "start" && mode != "limits-guarded" {
					expected = "exited"
				}
				expectedAudits := 2
				if mode == "inspect" {
					expectedAudits = 0
				}
				if result.State != expected || result.Instance != "opaque_a" || len(audits) != expectedAudits {
					t.Fatal(result, audits)
				}
				if mode == "start" {
					if result.Generation == expectedGeneration {
						t.Fatal("new start did not change generation")
					}
					stale := call
					stale.Request.Action = "stop"
					_, err := NewWorkspaceManagedInstanceService(workspace).ControlManagedInstance(context.Background(), stale)
					var problem *application.Error
					if !errors.As(err, &problem) || problem.Code != "managed_instance_generation_changed" {
						t.Fatal("late old stop was not rejected", err)
					}
					after, _ := os.ReadFile(log)
					if strings.Contains(string(after), " stop --timeout") {
						t.Fatal("late stop changed the new process")
					}
				}
			} else {
				if err == nil || strings.Contains(err.Error(), "private-audit-error") {
					t.Fatal("unsafe execution succeeded", err)
				}
				if mode == "limits-release-failure" || mode == "start-uncertain" || mode == "audit-after-release" || mode == "grant-after-release" || mode == "cleanup-unconfirmed" {
					if !strings.Contains(string(body), " start engine_a") || !strings.Contains(string(body), "stop --timeout 1 "+id) {
						t.Fatal("failed release left an engine running", string(body))
					}
				} else if strings.Contains(string(body), " start engine_a") {
					t.Fatal("rejected action mutated runtime", string(body))
				}
			}
			if strings.Contains(string(body), " up ") || strings.Contains(string(body), " create ") || strings.Contains(string(body), " rm ") {
				t.Fatal("service call exceeded fixed operations", string(body))
			}
		})
	}
}

// Current declarations and protected Core projection for subprocess-orchestration
// unit tests. The Provider response is synthetic, not a live directory proof;
// installed admission tests separately exercise the kernel and real hostd.
func configureManagedCurrentFileFixture(t *testing.T, manifest *deploymentManifest, workspace, dep string) {
	t.Helper()
	root := filepath.Join(workspace, ".anas/deployments", dep)
	providerDir := filepath.Join(root, "modules/files")
	if os.MkdirAll(providerDir, 0700) != nil {
		t.Fatal("Provider fixture")
	}
	providerRoot := filepath.Join(workspace, "userdata/files")
	if err := writeEnv(filepath.Join(providerDir, ".env"), map[string]string{"CONTAINER_PREFIX": "anas_", fileAccessProviderRootEnv: providerRoot}); err != nil {
		t.Fatal(err)
	}
	if os.WriteFile(filepath.Join(providerDir, "compose.yml"), []byte("services:\n  files:\n    image: fixture\n"), 0600) != nil {
		t.Fatal("Provider compose")
	}
	declaration := &fileaccess.Declaration{Schema: fileaccess.DeclarationSchema, PreparationService: "prepare", Instances: []fileaccess.InstanceRequest{}}
	state := fileAccessRuntimeState{Schema: fileAccessRuntimeStateSchema, DeploymentID: dep, Module: "demo", Instances: map[string]fileaccess.RuntimeSet{}}
	overrides := map[string]any{}
	for _, id := range []string{"opaque_a", "opaque_b"} {
		service := manifest.Modules["demo"].ManagedInstances.Instances[id]
		spec := fileaccess.Spec{Actor: fileAccessTestAnchor, Scope: "personal", Purpose: "downloads", Access: "read_write", Service: service, Target: "/downloads", DeletionPolicy: "retain"}
		resource := ResourceRequest{Consumer: "demo", ID: "downloads_" + id, Contract: fileaccess.Contract, ContractVersion: fileaccess.Version, Provider: "files", Interface: fileaccess.Interface}
		raw, _ := json.Marshal(spec)
		json.Unmarshal(raw, &resource.Spec)
		request, err := fileAccessRequest(resource, dep)
		if err != nil {
			t.Fatal(err)
		}
		response := fileAccessTestResult(request, fileaccess.StagePrepared, providerRoot)
		resultBody, _ := json.Marshal(response)
		if os.WriteFile(filepath.Join(root, "provider-"+id+".json"), resultBody, 0600) != nil {
			t.Fatal("Provider observation")
		}
		binding := fileaccess.RuntimeBinding{Request: request, Result: response}
		set := fileaccess.RuntimeSet{Schema: fileaccess.RuntimeSchema, DeploymentID: dep, Consumer: "demo", Service: service, ControllerUID: uint32(os.Geteuid()), Bindings: []fileaccess.RuntimeBinding{binding}}
		state.Instances[id] = set
		declaration.Instances = append(declaration.Instances, fileaccess.InstanceRequest{ID: id, Service: service, IPCTargets: []string{"/run/anas/guard"}, Resources: []fileaccess.ResourceIntent{{ID: resource.ID, Spec: spec}}})
		projection, _ := binding.Projection(providerRoot)
		overrides[service] = map[string]any{"user": projection.User, "group_add": projection.GroupAdd, "volumes": []any{map[string]any{"type": "bind", "source": projection.Source, "target": projection.Target, "read_only": projection.ReadOnly, "bind": map[string]any{"create_host_path": false}}}}
		manifest.Resources = append(manifest.Resources, deployment.Resource{Consumer: resource.Consumer, ID: resource.ID, Contract: resource.Contract, ContractVersion: resource.ContractVersion, Provider: resource.Provider, Interface: resource.Interface, Spec: resource.Spec})
	}
	compose, err := yaml.Marshal(map[string]any{"services": overrides})
	if err != nil {
		t.Fatal(err)
	}
	state.Compose = string(compose)
	runtimeDir := filepath.Join(workspace, ".anas/runtime-state/deployments", dep, "demo/file-access")
	if os.MkdirAll(runtimeDir, 0700) != nil {
		t.Fatal("runtime fixture")
	}
	raw, _ := json.Marshal(state)
	if os.WriteFile(filepath.Join(runtimeDir, "runtime.json"), raw, 0600) != nil || os.WriteFile(filepath.Join(runtimeDir, "compose.yml"), compose, 0600) != nil {
		t.Fatal("runtime files")
	}
	mod := manifest.Modules["demo"]
	mod.FileAccess = declaration
	manifest.Modules["demo"] = mod
	manifest.APIVersion = deployment.FileAccessManifestAPIVersion
	manifest.Bindings = map[string]map[string]string{"demo": {fileaccess.Contract: "files", fileaccess.Contract + ".interface": fileaccess.Interface}}
	manifest.Modules["files"] = deploymentModule{Name: "files", RuntimeType: "compose", ComposeFile: "compose.yml", Providers: []ContractProvider{{Name: fileaccess.Contract, Version: fileaccess.Version, Interface: fileaccess.Interface, Operations: map[string]ProviderOperation{"inspect": {Runtime: "compose_exec", Service: "files", Command: []string{"/fixture-inspect"}}}}}}
}

func TestManagedStartBlockedDuringMaintenance(t *testing.T) {
	for _, scenario := range []string{"stopped", "configuration", "transaction"} {
		t.Run(scenario, func(t *testing.T) {
			workspace := newWorkspace(t)
			base := stateDir(workspace)
			status, code := "running", "managed_instance_maintenance"
			var marker string
			switch scenario {
			case "stopped":
				status, code = "stopped", "managed_instance_module_stopped"
			case "configuration":
				marker = configTransactionDirectory(workspace)
			case "transaction":
				marker = filepath.Join(transactionsDir(base), "pending")
			}
			if err := saveActiveState(base, &activeDeploymentState{ActiveDeployment: "current", RuntimeStatus: status}); err != nil {
				t.Fatal(err)
			}
			if marker != "" {
				if err := os.MkdirAll(marker, 0700); err != nil {
					t.Fatal(err)
				}
			}
			service := NewWorkspaceManagedInstanceService(workspace)
			call := application.ManagedInstanceCall{
				Request: application.ManagedInstanceRequest{Module: "demo", Instance: "opaque_a", Action: "start", DeploymentID: "current", RequestID: "request", TimeoutSeconds: 10, ExpectedGeneration: strings.Repeat("a", 64)},
				Check:   func(context.Context) error { return nil },
				Record:  func(context.Context, string) error { t.Fatal("unexpected managed action"); return nil },
			}
			_, err := service.ControlManagedInstance(t.Context(), call)
			var problem *application.Error
			if !errors.As(err, &problem) || problem.Code != code {
				t.Fatalf("expected %s, got %v", code, err)
			}
			if marker != "" {
				if _, err := os.Stat(marker); err != nil {
					t.Fatal("start modified pending transaction", err)
				}
			}
		})
	}
}
