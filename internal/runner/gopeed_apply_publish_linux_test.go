//go:build linux

package runner

// TEST_CASES: GPD-T-026, GPD-T-028, GPD-T-032, GPD-T-037, GPD-T-040
import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/modulestore"
	"github.com/anas-project/ANAS/internal/serviceauth"
	"github.com/anas-project/ANAS/internal/userinstance"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	gopeedconfig "github.com/anas-project/ANAS/modules/gopeed/config"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
	"gopkg.in/yaml.v3"
)

func applyPublishFixture() bool { return os.Getenv("ANAS_GOPEED_APPLY_PUBLISH") == "1" }

func TestGopeedInstalledApplyPublish(t *testing.T) {
	if !applyPublishFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("new isolated native publication guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

// This is explicitly a fixture Module bundle, not the release Gopeed package.
// Its fixed private transport and existing test credentials feed the real
// Config/Plan/materializer/sealer/Apply. No frozen active manifest is edited.
type gopeedPublicationSeed struct {
	Compose      json.RawMessage              `json:"compose"`
	Registry     *deployment.ManagedInstances `json:"registry,omitempty"`
	Files        *fileaccess.Declaration      `json:"files,omitempty"`
	Limits       *deployment.RuntimeLimits    `json:"limits,omitempty"`
	RuntimeFiles map[string]string            `json:"runtime_files,omitempty"`
	ProviderRoot string                       `json:"provider_root,omitempty"`
}

// The precompiled test binary is frozen by Core's normal go-Hook path. Its
// only test entry point reads a private fixed seed in that exact Module tree.
func TestGopeedPublicationFixtureHook(t *testing.T) {
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	if err != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || os.Geteuid() != 1000 {
		t.Skip("not isolated publication Hook")
	}
	stage := "scope"
	fail := func() { fmt.Fprintln(os.Stderr, "isolated publication Hook rejected input at "+stage); os.Exit(2) }
	cwd, err := os.Getwd()
	workspace := dockerFileFixture + "/workspace"
	if strings.HasPrefix(cwd, dockerFileFixture+"/empty-restore/.anas/deployments/") {
		workspace = dockerFileFixture + "/empty-restore"
	}
	if err != nil || !(strings.HasPrefix(cwd, workspace+"/publication-bundle/modules/") || strings.HasPrefix(cwd, workspace+"/.anas/deployments/")) {
		fail()
	}
	var r hookRequest
	stage = "request"
	if json.NewDecoder(io.LimitReader(os.Stdin, 4<<20)).Decode(&r) != nil || r.ABI != currentModuleABI || (r.Module != "gopeed" && r.Module != "sample_files") {
		fail()
	}
	var seed gopeedPublicationSeed
	stage = "private-seed"
	body, err := os.ReadFile(filepath.Join(cwd, "fixture-seed.json"))
	if err != nil || json.Unmarshal(body, &seed) != nil {
		fail()
	}
	out := hookResponse{}
	if r.Module == "sample_files" {
		if r.Env["DATA_PATH"] == dockerFileFixture+"/empty-restore/data" || workspace == dockerFileFixture+"/empty-restore" {
			workspace = dockerFileFixture + "/empty-restore"
			seed.ProviderRoot = strings.ReplaceAll(seed.ProviderRoot, dockerFileFixture+"/workspace/", workspace+"/")
			seed.Compose = bytes.ReplaceAll(seed.Compose, []byte(dockerFileFixture+"/workspace/"), []byte(workspace+"/"))
		}
		if seed.ProviderRoot != filepath.Join(workspace, "userdata/sample_files") && seed.ProviderRoot != filepath.Join(workspace, "userdata/samba_fs") {
			fail()
		}
		switch r.Phase {
		case "validate", "runtime_restore":
		case "after_start":
			// The real Provider must finish joining and start Winbind before
			// Core asks it to resolve existing userdata identities.
			waitGopeedADMember(t)
		case "calculate", "render_env":
			out.Env = map[string]string{fileAccessProviderRootEnv: seed.ProviderRoot}
			if r.Phase == "render_env" {
				out.Files = map[string]string{"compose.json": string(seed.Compose)}
			}
		default:
			fail()
		}
	} else {
		stage = "free-space"
		free, e := strconv.ParseInt(r.Env["GOPEED_MIN_FREE_BYTES"], 10, 64)
		if e != nil || free <= 0 || seed.Limits == nil {
			fail()
		}
		switch r.Phase {
		case "validate", "calculate":
		case "render_env", "runtime_restore":
			stage = "deployment-binding"
			id := r.Env["ANAS_DEPLOYMENT_ID"]
			if validateDeploymentID(id) != nil || !strings.HasPrefix(r.Workdir, workspace+"/.anas/deployments/") {
				fail()
			}
			limits := seed.Limits.Clone()
			limits.MinFreeBytes = free
			stage = "intent"
			if limits.Validate() != nil || seed.Files.Validate() != nil || seed.Registry.Validate() != nil {
				fail()
			}
			out.RuntimeFiles = make(map[string]string, len(seed.RuntimeFiles))
			for name, value := range seed.RuntimeFiles {
				out.RuntimeFiles[name] = value
			}
			var controller gateway.Config
			stage = "controller"
			if json.Unmarshal([]byte(out.RuntimeFiles["controller/config.json"]), &controller) != nil {
				fail()
			}
			controller.DeploymentID = id
			controller.Policy.MinFreeBytes = free
			cfg, e := json.Marshal(controller)
			if e != nil {
				fail()
			}
			out.RuntimeFiles["controller/config.json"] = string(cfg)
			out.RuntimeFiles["controller/deployment-id"] = id
			if r.Phase == "render_env" {
				oldRuntime := filepath.Join(workspace, ".anas/runtime-state/deployments/dep-admission")
				newRuntime := filepath.Join(workspace, ".anas/runtime-state/deployments", id)
				registry, _ := json.Marshal(seed.Registry)
				files, _ := seed.Files.Marshal()
				rates, _ := json.Marshal(limits)
				out.Files = map[string]string{"compose.json": strings.ReplaceAll(string(seed.Compose), oldRuntime, newRuntime), "instances.json": string(registry), "file-access.json": string(files), "runtime-limits.json": string(rates)}
			}
		default:
			fail()
		}
	}
	if json.NewEncoder(os.Stdout).Encode(out) != nil {
		fail()
	}
	os.Exit(0) // Do not append the Go test runner's PASS to the Hook protocol.
}

type gopeedPublishCheckpoint struct {
	Sequence   int    `json:"sequence"`
	Mode       string `json:"mode"`
	Deployment string `json:"deployment,omitempty"`
	Passed     bool   `json:"passed"`
}

func publicationWrite(t *testing.T, path string, v any) {
	t.Helper()
	body, err := json.Marshal(v)
	if err != nil || writeFileAtomic(path, body, 0600) != nil {
		t.Fatal("private publication fixture write", err)
	}
}

func prepareGopeedPublicationBundle(t *testing.T, workspace string) string {
	t.Helper()
	bundle := filepath.Join(workspace, "publication-bundle")
	root := filepath.Join(bundle, "modules")
	currentRoot := deploymentArtifactDir(stateDir(workspace), "dep-admission")
	current, err := loadDeploymentManifest(currentRoot)
	if err != nil {
		t.Fatal(err)
	}
	if err := copyDir("/inputs/file-access-contract", filepath.Join(bundle, "contracts/file_access")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sample_files", "gopeed"} {
		if name == "gopeed" && formalHookFixture() {
			continue
		}
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Join(dir, "hook/bin/linux-amd64"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := copyFileMode(os.Args[0], filepath.Join(dir, "hook/bin/linux-amd64/anas-hook"), 0700); err != nil {
			t.Fatal(err)
		}
		m := current.Modules[name]
		compose, err := os.ReadFile(filepath.Join(currentRoot, "modules", name, m.ComposeFile))
		if err != nil {
			t.Fatal(err)
		}
		// Registry loading validates that the declared Compose source exists
		// before any trusted render Hook can replace it in staging.
		if err := os.WriteFile(filepath.Join(dir, "compose.json"), compose, 0600); err != nil {
			t.Fatal("fixture Compose source", err)
		}
		seed := gopeedPublicationSeed{Compose: compose}
		manifest := map[string]any{
			"api_version": "anas.module/v1", "kind": "Module", "name": name,
			"version": "1.0.0", "revision": 1, "status": "developing",
			"abi":     map[string]any{"supports": []string{currentModuleABI}},
			"upgrade": map[string]any{"data_breaking": []string{}},
			"runtime": map[string]any{"type": "compose", "compose_file": "compose.json"},
			"logic":   map[string]any{"hook": map[string]any{"command": []string{"go", "run", "./hook", "-test.run=^TestGopeedPublicationFixtureHook$"}, "phases": []string{"validate", "calculate", "render_env", "runtime_restore"}}},
		}
		if name == "sample_files" {
			seed.ProviderRoot = filepath.Join(workspace, gopeedFixtureData())
			manifest["logic"].(map[string]any)["hook"].(map[string]any)["phases"] = []string{"validate", "calculate", "render_env", "runtime_restore", "after_start"}
			manifest["config"] = map[string]any{"exports": []string{fileAccessProviderRootEnv}}
			manifest["contracts"] = map[string]any{"provides": []any{map[string]any{"name": fileaccess.Contract, "version": fileaccess.Version, "interface": fileaccess.Interface, "implementation": "provider.yml"}}}
			operations := map[string]any{}
			for _, action := range []string{"ensure", "inspect", "revoke"} {
				operations[action] = map[string]any{"runtime": "compose_exec", "service": "files", "command": []string{"/usr/local/bin/anas-samba-file-access", action}}
			}
			if formalHookFixture() {
				// Application membership is required even without workspace copying.
				if hermesFixture() || os.Getenv("ANAS_RELEASE_COPY") == "1" {
					operations["inspect_application"] = map[string]any{"runtime": "compose_exec", "service": "files", "command": []string{"/usr/local/bin/anas-samba-file-access", "inspect-application"}}
				}
				operations["reconcile_home"] = map[string]any{"runtime": "compose_exec", "service": "files", "command": []string{"/usr/local/bin/anas-samba-file-access", "reconcile-home"}}
				operations["inspect_identity"] = map[string]any{"runtime": "compose_exec", "service": "files", "command": []string{"/usr/local/bin/anas-samba-file-access", "inspect-identity"}}
			}
			provider, _ := yaml.Marshal(map[string]any{"api_version": "anas.provider/v1", "kind": "ContractProvider", "contract": fileaccess.Contract, "contract_version": fileaccess.Version, "interface": fileaccess.Interface, "operations": operations})
			if err := os.WriteFile(filepath.Join(dir, "provider.yml"), provider, 0600); err != nil {
				t.Fatal(err)
			}
		} else {
			seed.Registry, seed.Files, seed.Limits = m.ManagedInstances.Clone(), m.FileAccess.Clone(), m.RuntimeLimits.Clone()
			seed.RuntimeFiles = map[string]string{}
			for _, id := range []string{httpFixtureInstance, multiHTTPInstance} {
				name := "applications/" + id + "/config.json"
				body, err := os.ReadFile(filepath.Join(workspace, ".anas/runtime-state/deployments/dep-admission/gopeed", name))
				if err != nil {
					t.Fatal(err)
				}
				seed.RuntimeFiles[name] = string(body)
			}
			body, err := os.ReadFile(filepath.Join(workspace, ".anas/runtime-state/deployments/dep-admission/gopeed/controller/config.json"))
			if err != nil {
				t.Fatal(err)
			}
			seed.RuntimeFiles["controller/config.json"] = string(body)
			manifest["runtime"] = map[string]any{"type": "compose", "compose_file": "compose.json", "instances_file": "instances.json", "file_access_file": "file-access.json", "limits_file": "runtime-limits.json"}
			manifest["dependencies"] = map[string]any{"contracts": []any{map[string]any{"name": fileaccess.Contract, "version": ">=1.0.0 <2.0.0", "selected_by": "file_access_interface", "interfaces": []string{fileaccess.Interface}, "default": fileaccess.Interface}}}
			manifest["config"] = map[string]any{"env_prefix": "GOPEED", "defaults": map[string]any{"file_access_interface": fileaccess.Interface}, "consumes": []string{"ANAS_DEPLOYMENT_ID"},
				"input_required": []string{"min_free_bytes"},
				"types":          map[string]any{"min_free_bytes": map[string]any{"kind": "int", "constraints": map[string]any{"minimum": 1}}},
				"changes":        map[string]any{"min_free_bytes": map[string]any{"effect": "container_recreate"}}}
		}
		publicationWrite(t, filepath.Join(dir, "fixture-seed.json"), seed)
		body, err := yaml.Marshal(manifest)
		if err != nil || os.WriteFile(filepath.Join(dir, "module.yml"), body, 0600) != nil {
			t.Fatal("publication module declaration", err)
		}
	}
	source := filepath.Join(bundle, "desired.yml")
	config := "module_source: official\nglobal:\n  base_domain: fixture.test\n  email: owner@fixture.test\n  timezone: UTC\n  container_prefix: admission_\n  network_prefix: admission_\nmodules:\n  sample_files: {}\n  gopeed:\n    config:\n      min_free_bytes: 4194304\n"
	if err := os.WriteFile(source, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	if formalHookFixture() {
		source = prepareFormalGopeedBundle(t, workspace, root)
	}
	reg, err := loadRegistryDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := importConfigIntoWorkspace(workspace, source, reg); err != nil {
		t.Fatal("actual config import", err)
	}
	if err := runLock([]string{"-w", workspace, "--root", root}, false); err != nil {
		t.Fatal("explicit bundle lock", err)
	}
	if err := saveWorkspaceModuleView(workspace, modulestore.View{APIVersion: "anas.module-view/v1", ModuleRoot: root, Digest: "fixture-publication-view"}); err != nil {
		t.Fatal(err)
	}
	return root
}

func serviceGopeedPublication(t *testing.T, workspace string, last *gopeedPublishCheckpoint, queue backupTreeCopier) {
	t.Helper()
	if !applyPublishFixture() || os.Geteuid() != 1000 || workspace != dockerFileFixture+"/workspace" {
		t.Fatal("wrong publication owner")
	}
	body, err := os.ReadFile(filepath.Join(workspace, "publication-request.json"))
	if os.IsNotExist(err) {
		return
	}
	var request gopeedPublishCheckpoint
	maxSequence := 4
	removal := gopeedRemovalFixture()
	if removal {
		maxSequence = 6
	}
	copyMode := os.Getenv("ANAS_RELEASE_COPY") == "1" && releaseStackFixture()
	if copyMode {
		maxSequence = 5
	}
	if selectiveApplyFixture() {
		maxSequence = 9
	}
	if err != nil || len(body) > 1024 || json.Unmarshal(body, &request) != nil || request.Sequence < 1 || request.Sequence > maxSequence || request.Passed || request.Deployment != "" {
		t.Fatal("invalid publication checkpoint")
	}
	if request.Sequence == last.Sequence {
		return
	}
	removeStep := removal && (request.Sequence == 5 && request.Mode == "stop" || request.Sequence == 6 && request.Mode == "uninstall")
	if request.Sequence != last.Sequence+1 || !removeStep && (request.Mode != "publish" && request.Mode != "observe" && !(copyMode && request.Mode == "copy" && request.Sequence == 5) && !(selectiveApplyFixture() && request.Sequence == 5 && request.Mode == "reject")) {
		t.Fatal("publication checkpoint order")
	}
	defer func() {
		if t.Failed() {
			// Report a definite coordinator failure promptly, rather than
			// making its observer mistake it for a missing response timeout.
			failed, _ := json.Marshal(gopeedPublishCheckpoint{Sequence: request.Sequence, Mode: request.Mode})
			_ = writeFileAtomic(filepath.Join(workspace, "publication-response.json"), failed, 0600)
		}
	}()
	base := stateDir(workspace)
	if removeStep {
		request.Deployment = changeGopeedModule(t, workspace, request.Mode, last.Deployment)
	} else if request.Mode == "copy" {
		runPublishedBackup(t, workspace, queue)
		request.Deployment = last.Deployment
	} else if request.Mode == "publish" || request.Mode == "reject" {
		bundle := filepath.Join(workspace, "publication-bundle/modules")
		if request.Sequence == 1 {
			bundle = prepareGopeedPublicationBundle(t, workspace)
		} else if request.Sequence == 3 {
			for key, value := range map[string]string{"min_free_bytes": "1048576"} {
				if err := runConfig([]string{"set", "gopeed." + key, value, "--defer", "-w", workspace, "--root", bundle}, false); err != nil {
					t.Fatal("actual deferred config change", err)
				}
			}
		}
		if powerFixture() && request.Sequence == 5 {
			stagePowerUpgrade(t, bundle)
		} else if selectiveApplyFixture() && (request.Sequence == 5 || request.Sequence == 8) {
			if request.Sequence == 5 {
				rejectSelectiveCapacityReduction(t, workspace, bundle, last.Deployment)
			}
			setSelectivePolicy(t, workspace, bundle, request.Sequence == 8)
		}
		service := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), bundle, nil)
		plan, err := service.Plan(t.Context(), application.PlanRequest{})
		if err != nil || plan.Digest == "" {
			t.Fatal("actual publication plan", err)
		}
		result, err := service.Apply(t.Context(), application.ApplyRequest{Confirmed: true, NoSnapshot: true, AllowRisky: request.Sequence == 1})
		if request.Mode == "reject" {
			assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "managed_instances_running")
			active, e := loadActiveState(base)
			if e != nil || active.ActiveDeployment != last.Deployment {
				t.Fatal("rejected selective apply changed active deployment")
			}
			request.Deployment, request.Passed = active.ActiveDeployment, true
			publicationWrite(t, filepath.Join(workspace, "publication-response.json"), request)
			*last = request
			return
		}
		if err != nil || result.DeploymentID == "" {
			t.Fatal("actual materialization/activation", err)
		}
		request.Deployment = result.DeploymentID
		m, err := loadDeploymentManifest(deploymentArtifactDir(base, result.DeploymentID))
		if err != nil {
			t.Fatal("deployment manifest", err)
		}
		policyName := "runtime-limits.json"
		var floor int64
		deployed := m.Modules["gopeed"]
		if formalHookFixture() {
			policyName = "user-instance.json"
			u := deployed.UserInstance
			if m.APIVersion != deployment.UserInstanceManifestAPIVersion || u.Validate() != nil || u.Guard == nil || deployed.ManagedInstances != nil || deployed.RuntimeLimits != nil || deployed.FileAccess != nil {
				t.Fatal("expected frozen instance template only")
			}
			floor = u.Guard.MinFreeBytes
		} else {
			if deployed.RuntimeLimits == nil {
				t.Fatal("materialized policy missing")
			}
			floor = deployed.RuntimeLimits.MinFreeBytes
		}
		want := int64(4194304)
		if request.Sequence >= 3 {
			want = 1048576
		}
		if floor != want {
			t.Fatal("configured free-space floor not frozen")
		}
		for _, name := range []string{"deployment.yml", "modules/gopeed/.env"} {
			info, err := os.Stat(filepath.Join(deploymentArtifactDir(base, result.DeploymentID), name))
			if err != nil || info.Mode().Perm() != 0400 {
				t.Fatal("publication is not actually sealed", name, err)
			}
		}
		// Rendered public policy assets are 0644 before sealing (subject to
		// the process umask), not private manifest/.env files. The sealer
		// removes write bits without inventing a new confidentiality policy.
		info, err := os.Stat(filepath.Join(deploymentArtifactDir(base, result.DeploymentID), "modules/gopeed", policyName))
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0400 == 0 || info.Mode().Perm()&0333 != 0 {
			t.Fatal("published policy asset retained write or execute permission", err)
		}
		t.Log("REAL_PUBLICATION_ACTIVATED", request.Sequence)
	} else {
		active, err := loadActiveState(base)
		if err != nil || active.ActiveDeployment != last.Deployment {
			t.Fatal("publication target changed", err)
		}
		a, _, m, err := loadDeploymentApp(base, active.ActiveDeployment, compose.CLI{Bin: []string{"/usr/local/bin/docker", "--host", "unix:///run/docker.sock", "compose"}})
		if err != nil {
			t.Fatal(err)
		}
		a.commandContext = t.Context()
		mod := a.reg["gopeed"]
		env := a.moduleEnv(mod.SourceDir)
		project, err := composeProjectName("gopeed", env)
		if err != nil {
			t.Fatal(err)
		}
		instance := httpFixtureInstance
		var c managedContainerObservation
		if formalHookFixture() {
			instance = publishedOwners(t, workspace)[0].ID
			service := workspaceManagedInstances{workspace: workspace}
			hash, _, e := service.resolveGuardedControl(t.Context(), a, m, &mod, instance, project, false)
			if e != nil {
				t.Fatal("resolve registered engine", e)
			}
			c, err = a.observeManagedContainerHash(t.Context(), mod, env, project, mod.ManagedInstances.Instances[instance], hash)
		} else {
			c, err = a.observeManagedContainer(t.Context(), mod, env, project, httpFixtureEngine)
		}
		if err != nil || c.PID != 0 || c.State != "created" && !(formalHookFixture() && c.State == "exited") {
			t.Fatal("activation started an engine", err)
		}
		request.Deployment = active.ActiveDeployment
	}
	request.Passed = true
	publicationWrite(t, filepath.Join(workspace, "publication-response.json"), request)
	*last = request
}

func exerciseGopeedPublication(t *testing.T, workspace string, previous *engineRuntime.Client) {
	t.Helper()
	if !applyPublishFixture() || os.Geteuid() != 0 {
		t.Fatal("wrong publication observer")
	}
	proof := map[string]any{"scope": "real Config/Plan/materialize/seal/Apply and stopped-state inspection; fixed transport/renderer bundle, not release Module packaging, administrator Web or selective per-user apply"}
	if formalHookFixture() {
		startFormalHookTransport(t)
		proof["scope"] = "actual Gopeed manifest and Hook; actual Core publication, file Provider and hostd; fixed dependency metadata/startup discovery, assembled offline runtime image; not formal-origin login, complete image build or selective per-user apply"
	}
	if releaseStackFixture() {
		proof["scope"] = "real Core publication of original Gopeed/Traefik/LLNG/PostgreSQL Modules and release images; actual application browser chain; explicit directory/certificate bootstrap and bounded Core service API adapter, not a fresh full-platform installer"
	}
	if publicTargetsFixture() {
		proof["scope"] = "current public-target Module/Hook/controller/guard/patched engine in real Core two-generation publication; exact original UI with explicit current-runtime test derivative; directory/certificate bootstrap and Core service adapter remain"
		proof["public_targets"] = true
	}
	if publicReleaseFixture() {
		proof["original_release_image"] = true
		proof["scope"] = "original Dockerfile rebuilt public-target runtime with rebuilt official UI in real Core publication; no runtime derivative; directory/certificate bootstrap and Core service adapter remain"
	}
	t.Cleanup(func() {
		raw, _ := json.MarshalIndent(proof, "", "  ")
		_ = os.WriteFile("/fixture/logs/apply-publication.json", raw, 0600)
	})
	ids := []string{httpFixtureInstance, multiHTTPInstance}
	tokens := []string{admissionToken, multiHTTPToken}
	if formalHookFixture() {
		owners := publishedOwners(t, workspace)
		for i, r := range owners {
			ids[i] = r.ID
			tokens[i] = publishedEngineToken(t, workspace, r)
		}
	}
	names := []string{"alice", "bob"}
	type retained struct {
		info os.FileInfo
		body []byte
	}
	files := map[string]retained{}
	var ui struct{ Tasks []struct{ Person, ID string } }
	body, err := os.ReadFile("/fixture/iam-ui-browser-result.json")
	if err != nil || json.Unmarshal(body, &ui) != nil || len(ui.Tasks) != 2 {
		t.Fatal("original UI task evidence")
	}
	taskIDs := map[string]string{}
	for _, v := range ui.Tasks {
		taskIDs[v.Person] = v.ID
	}
	for i, name := range []string{"admission.bin", "bob-ui.bin"} {
		path := filepath.Join(workspace, gopeedFixtureData()+"/Home", names[i], "Downloads", name)
		info, err := os.Stat(path)
		body, readErr := os.ReadFile(path)
		if err != nil || readErr != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("original file evidence")
		}
		files[path] = retained{info, body}
	}
	claimPath := filepath.Join(workspace, gopeedFixtureClaims(), "homes.json")
	claimInfo, err := os.Stat(claimPath)
	claimBody, claimErr := os.ReadFile(claimPath)
	if err != nil || claimErr != nil || claimInfo.Mode().Perm() != 0600 || claimInfo.Sys().(*syscall.Stat_t).Uid != 0 || len(claimBody) == 0 {
		t.Fatal("persistent Provider ownership witness missing")
	}
	retainResourceRecords := func() func() {
		t.Helper()
		records := map[string]retained{}
		paths := []string{}
		if formalHookFixture() {
			// Registration activity timestamps may advance. The per-owner
			// credential must remain the very same private file throughout.
			for i, r := range publishedOwners(t, workspace) {
				if r.ID != ids[i] || r.TokenDigest != userinstance.TokenDigest(tokens[i]) {
					t.Fatal("publication changed ownership or token")
				}
				paths = append(paths, filepath.Join(dataDir(workspace), ".user-instances", "gopeed", "tokens", r.ID+".json"))
			}
		} else {
			for _, resource := range []string{"downloads", "downloads_bob"} {
				paths = append(paths, filepath.Join(workspace, ".anas/state/resources", "gopeed."+resource+".yml"))
			}
		}
		for _, path := range paths {
			info, err := os.Stat(path)
			body, readErr := os.ReadFile(path)
			if err != nil || readErr != nil || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != 1000 {
				t.Fatal("service verification took ownership of lifecycle record")
			}
			records[path] = retained{info, body}
		}
		return func() {
			t.Helper()
			for path, before := range records {
				info, err := os.Stat(path)
				body, readErr := os.ReadFile(path)
				if err != nil || readErr != nil || !os.SameFile(info, before.info) || info.Mode() != before.info.Mode() || info.Sys().(*syscall.Stat_t).Uid != 1000 || !bytes.Equal(body, before.body) {
					t.Fatal("service lifecycle rewrote administrator resource record")
				}
			}
		}
	}
	stop := func(api *engineRuntime.Client) {
		t.Helper()
		for _, id := range ids {
			v, err := api.Control(t.Context(), id, "inspect", "", 30)
			if err != nil {
				t.Fatal("publication stop observation", err)
			}
			v, err = api.Control(t.Context(), id, "stop", v.Generation, 30)
			if err != nil || !v.Stopped() {
				t.Fatal("publication explicit stop", err)
			}
		}
	}
	if !selectiveApplyFixture() {
		proof["engine_rates"] = measurePublishedRates(t, workspace, ids, tokens)
	}
	checkInitialRecords := retainResourceRecords()
	stop(previous)
	checkInitialRecords()
	sequence := 0
	step := func(mode string) string {
		t.Helper()
		sequence++
		raw, _ := json.Marshal(gopeedPublishCheckpoint{Sequence: sequence, Mode: mode})
		if writeFileAtomic(filepath.Join(workspace, "publication-request.json"), raw, 0644) != nil {
			t.Fatal("publication checkpoint")
		}
		var reply gopeedPublishCheckpoint
		budget := 130 * time.Second
		if mode == "copy" {
			budget = 260 * time.Second
		}
		adRecoveryWait(t, "publication owner response", budget, func() bool {
			raw, err := os.ReadFile(filepath.Join(workspace, "publication-response.json"))
			if os.IsNotExist(err) {
				return false
			}
			if err != nil || json.Unmarshal(raw, &reply) != nil {
				t.Fatal("publication response")
			}
			if reply.Sequence < sequence {
				return false
			}
			if reply.Sequence != sequence || reply.Mode != mode || !reply.Passed || validateDeploymentID(reply.Deployment) != nil {
				if mode == "copy" || hermesFixture() {
					if output, e := os.ReadFile("/fixture/http-core.log"); e == nil {
						for _, line := range strings.Split(string(output), "\n") {
							if strings.Contains(line, "gopeed_admission_docker_linux_test.go:") && (hermesFixture() || strings.Contains(line, "workspace copy") || strings.Contains(line, "empty restore")) {
								t.Logf("owner diagnostic: %.350s", line)
							}
						}
					}
				}
				t.Fatal("unexpected publication response")
			}
			return true
		})
		return reply.Deployment
	}
	cert, err := os.ReadFile("/etc/anas/http-tls/cert.pem")
	pool := x509.NewCertPool()
	if err != nil || !pool.AppendCertsFromPEM(cert) {
		t.Fatal("TLS authority")
	}
	httpClient := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}, Timeout: 40 * time.Second}
	defer httpClient.CloseIdleConnections()
	var resumeTask string
	var generations []map[string]any
	var providerBefore string
	var priorGeneration [2]string
	for round := 0; round < 2; round++ {
		id := step("publish")
		if formalHookFixture() {
			verifyFormalGopeedArtifact(t, workspace, id)
			refreshPublishedOwners(t, workspace, httpClient, ids)
		}
		if publicTargetsFixture() && round == 0 {
			// The new authorized shared purpose appends one record to homes.json.
			// Verify all old Home claims exactly, then require the combined journal
			// to retain this same object and bytes through runtime and rate update.
			info, e := os.Stat(claimPath)
			body, readErr := os.ReadFile(claimPath)
			set, setErr := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(workspace, "gopeed", ids[0])[1], "runtime-binding.json"))
			if e != nil || readErr != nil || setErr != nil || len(set.Bindings) != 2 || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != 0 || info.Sys().(*syscall.Stat_t).Nlink != 1 {
				t.Fatal("new public ownership record unavailable")
			}
			shared := set.Bindings[1]
			rootInfo, rootErr := os.Stat(filepath.Dir(shared.Result.Binding.Source))
			if rootErr != nil || shared.Request.Spec.Scope != "shared" || shared.Request.Spec.Target != "/shared-downloads" {
				t.Fatal("unexpected public ownership object")
			}
			st := rootInfo.Sys().(*syscall.Stat_t)
			if err := verifyPublicJournalAppend(claimBody, body, shared.Result.Identity.Authority, st.Gid, publicJournalObject{uint64(st.Dev), st.Ino}, publicJournalObject{shared.Result.Binding.Device, shared.Result.Binding.Inode}); err != nil {
				t.Fatal(err)
			}
			transition, _ := json.MarshalIndent(map[string]any{"personal_claims_preserved": true, "exact_shared_purpose_added": true, "before_sha256": fmt.Sprintf("%x", sha256.Sum256(claimBody)), "after_sha256": fmt.Sprintf("%x", sha256.Sum256(body))}, "", "  ")
			if os.WriteFile("/fixture/logs/public-claim-transition.json", transition, 0600) != nil {
				t.Fatal("public ownership evidence")
			}
			claimInfo, claimBody = info, body
			proof["personal_claims_preserved_on_shared_grant"] = true
		}
		checkResourceRecords := retainResourceRecords()
		// Control enforces the individual request deadline. Do not clip a
		// 60-second start at the observer's 40-second default.
		controlClient := *httpClient
		controlClient.Timeout = 0
		api, err := engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: httpFixtureAPI, Workspace: "main", DeploymentID: id, TokenFile: "/fixture/http-credentials/downloads/token", HTTPClient: &controlClient})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := previous.Control(t.Context(), ids[0], "inspect", "", 30); err == nil {
			t.Fatal("old deployment still authorized")
		}
		var stopped [2]engineRuntime.Result
		for i, instance := range ids {
			stopped[i], err = api.Control(t.Context(), instance, "inspect", "", 30)
			if err != nil || stopped[i].State != "created" && !(formalHookFixture() && stopped[i].State == "exited") {
				t.Fatal("apply implicitly started payload", err)
			}
			if _, e := previous.Control(t.Context(), instance, "start", stopped[i].Generation, 30); e == nil {
				t.Fatal("obsolete deployment authorized start")
			}
			if round == 1 {
				if priorGeneration[i] == stopped[i].Generation {
					t.Fatal("old generation remained after start and republish")
				}
				if _, e := api.Control(t.Context(), instance, "start", priorGeneration[i], 30); e == nil {
					t.Fatal("stale generation authorized start")
				}
			}
			after, e := api.Control(t.Context(), instance, "inspect", "", 30)
			if e != nil || after.Generation != stopped[i].Generation || !after.Stopped() {
				t.Fatal("refused start mutated payload")
			}
			priorGeneration[i] = after.Generation
		}
		if round == 0 && os.Getenv("ANAS_RELEASE_RENAME") == "1" {
			verifyBlockedPublishedWake(t, workspace, httpClient, api, stopped)
		}
		if step("observe") != id {
			t.Fatal("observation changed deployment")
		}
		// Exercise the published start budget, not the stop timeout.
		startBudget := int64(30)
		if formalHookFixture() {
			raw, e := os.ReadFile("/inputs/gopeed-policy.json")
			policy, err := gopeedconfig.Decode(raw)
			if e != nil || err != nil {
				t.Fatal("published startup budget")
			}
			startBudget = policy.StartupTimeoutSeconds
		}
		for i, instance := range ids {
			started := time.Now()
			v, err := api.Control(t.Context(), instance, "start", stopped[i].Generation, startBudget)
			if err != nil || !v.Ready() || !v.LimitsReady {
				elapsed := time.Since(started).Milliseconds()
				observation, inspectErr := api.Control(t.Context(), instance, "inspect", "", 15)
				t.Fatalf("published engine not admitted owner=%d elapsed_ms=%d state=%s health=%s limits=%s inspect_failed=%t error=%v", i, elapsed, observation.State, observation.Health, observation.LimitsProblem, inspectErr != nil, err)
			}
			directory, err := os.Open(filepath.Join(workspace, ".anas/runtime-state/shared/gopeed/communications", instance))
			if err != nil {
				t.Fatal("published private socket directory", err)
			}
			t.Cleanup(func() { _ = directory.Close() })
			socket := fmt.Sprintf("/proc/self/fd/%d/api.sock", directory.Fd())
			tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", socket)
			}}
			t.Cleanup(tr.CloseIdleConnections)
			token := tokens[i]
			client := bandwidthAPI{http: &http.Client{Transport: tr, Timeout: 5 * time.Second}, token: token}
			adRecoveryWait(t, "original task after materialized apply", 20*time.Second, func() bool {
				var task bandwidthTask
				return client.call(t.Context(), "GET", "tasks/"+taskIDs[names[i]], nil, &task) == nil && task.ID == taskIDs[names[i]] && task.Status == "done" && task.Progress.Downloaded == int64(len(admissionContent()))
			})
			name := fmt.Sprintf("published-%d-%s.bin", round, names[i])
			var taskID string
			source := "http://11.254.91.2:18080/"
			if formalHookFixture() {
				source = formalHookSource
			}
			if err := client.call(t.Context(), "POST", "tasks", map[string]any{"req": map[string]any{"url": source + name}, "opts": map[string]any{"name": name}}, &taskID); err != nil {
				t.Fatal("published download", err)
			}
			adRecoveryWait(t, "published task completion", 25*time.Second, func() bool {
				var task bandwidthTask
				return client.call(t.Context(), "GET", "tasks/"+taskID, nil, &task) == nil && task.Status == "done" && task.Progress.Downloaded == int64(len(admissionContent()))
			})
			path := filepath.Join(workspace, gopeedFixtureData()+"/Home", names[i], "Downloads", name)
			info, err := os.Stat(path)
			body, e := os.ReadFile(path)
			var binding fileaccess.RuntimeBinding
			if formalHookFixture() {
				binding = publishedBinding(t, workspace, i)
			} else {
				binding = actualADBinding(t, workspace, instance)
			}
			if err != nil || e != nil || info.Mode().Perm() != 0600 || !bytes.Equal(body, admissionContent()) || info.Sys().(*syscall.Stat_t).Uid != binding.Result.Identity.UID {
				t.Fatal("published file identity/content")
			}
			files[path] = retained{info, body}
		}
		provider, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Id}} {{.State.Pid}} {{.State.StartedAt}} {{.RestartCount}}", "admission_sample_files-files-1")
		if err != nil {
			t.Fatal("Provider observation", err)
		}
		if round == 0 {
			providerBefore = string(provider)
		} else if string(provider) != providerBefore {
			t.Fatal("unrelated Provider restarted on floor-only apply")
		}
		manifestBody, _ := os.ReadFile(filepath.Join(deploymentArtifactDir(stateDir(workspace), id), "deployment.yml"))
		generations = append(generations, map[string]any{"round": round, "deployment": id, "manifest_sha256": fmt.Sprintf("%x", sha256.Sum256(manifestBody)), "sealed": true, "isolation_ready": true, "obsolete_start_refused": true, "original_tasks": true, "new_downloads": true})
		if formalOriginFixture() && round == 1 {
			stop(api)
			exercisePublishedOrigin(t, workspace, api)
			proof["published_origin_login"] = true
		}
		if releaseStackFixture() {
			verifyReleaseStackArtifacts(t, workspace, id)
			if round == 1 {
				stop(api)
				joining := os.Getenv("ANAS_RELEASE_JOIN") == "1" || os.Getenv("ANAS_RELEASE_ROLE_CHANGE") == "1"
				if joining {
					checkResourceRecords()
					preparePublishedJoin(t, workspace)
				}
				exerciseReleaseStackOrigin(t, workspace, api)
				if joining {
					owners := publishedOwners(t, workspace)
					if owners[0].ID == ids[0] || owners[0].TokenDigest == userinstance.TokenDigest(tokens[0]) ||
						owners[1].ID != ids[1] || owners[1].TokenDigest != userinstance.TokenDigest(tokens[1]) {
						t.Fatal("unexpected ownership after joining")
					}
					ids[0], tokens[0] = owners[0].ID, publishedEngineToken(t, workspace, owners[0])
					checkResourceRecords = retainResourceRecords()
					proof["post_apply_app_all_join_and_admin_access"] = true
					t.Log("RELEASE_JOIN_VERIFIED app_all_fresh=true admin_existing=true")
				}
				proof["release_stack_origin"] = true
				verifyPublishedIsolation(t, workspace)
				if os.Getenv("ANAS_RELEASE_COPY") == "1" {
					resumeTask = pauseCopyDownload(t, selectiveEngineClient(t, workspace, ids[0], tokens[0]))
				}
				proof["private_socket_isolation"] = true
				if os.Getenv("ANAS_RELEASE_SEED") == "1" {
					if os.Getenv("ANAS_RELEASE_DUAL_UPLOAD") == "1" {
						proof["dual_seed_convergence_ms"] = verifyDualSeed(t, workspace, ids, tokens)
					} else {
						proof["seed_bytes_per_second"] = verifyPublishedSeed(t, workspace, ids[1], tokens[1])
					}
				}
				if operation := os.Getenv("ANAS_RELEASE_REVOCATION"); operation != "" {
					exercisePublishedRevocation(t, workspace, api, operation)
					proof["directory_stop"] = operation
				}
			}
		}
		if round == 0 || !gopeedRemovalFixture() && !selectiveApplyFixture() && !(releaseStackFixture() && os.Getenv("ANAS_RELEASE_REVOCATION") != "") {
			stop(api)
		}
		checkResourceRecords()
		previous = api
	}
	if powerFixture() {
		stop(previous)
		beforePowerCut(t, taskIDs)
		step("publish")
		t.Fatal("upgrade unexpectedly reached commit")
	}
	if selectiveApplyFixture() {
		exerciseSelectiveGopeedApply(t, workspace, taskIDs["alice"], previous, step)
		proof["selective_instance_update"] = true
	}
	for path, saved := range files {
		info, err := os.Stat(path)
		body, e := os.ReadFile(path)
		if err != nil || e != nil || !os.SameFile(saved.info, info) || info.Mode() != saved.info.Mode() || info.Sys().(*syscall.Stat_t).Uid != saved.info.Sys().(*syscall.Stat_t).Uid || info.Sys().(*syscall.Stat_t).Gid != saved.info.Sys().(*syscall.Stat_t).Gid || !bytes.Equal(saved.body, body) {
			t.Fatal("publication changed original file object")
		}
	}
	claimAfter, err := os.Stat(claimPath)
	claimReadback, claimErr := os.ReadFile(claimPath)
	if err != nil || claimErr != nil || !os.SameFile(claimInfo, claimAfter) || claimAfter.Mode() != claimInfo.Mode() || claimAfter.Sys().(*syscall.Stat_t).Uid != 0 || !bytes.Equal(claimBody, claimReadback) {
		t.Fatal("publication replaced or reconstructed Provider ownership witness")
	}
	proof["provider_ownership_record_preserved"] = true
	if releaseStackFixture() && os.Getenv("ANAS_RELEASE_REVOCATION") == "" {
		if gopeedRemovalFixture() {
			verifyGopeedRemoval(t, workspace, httpClient, previous, step)
			proof["module_removal"] = true
		} else if os.Getenv("ANAS_RELEASE_POLICY") == "1" {
			verifyPublishedPolicy(t, workspace, previous)
			proof["console_and_policy_restore"] = true
			if hermesFixture() {
				hermesBrowser(t, "source")
				verifyHermesLive(t, workspace, httpClient, false)
			}
		} else if os.Getenv("ANAS_RELEASE_COPY") == "1" {
			var old [2]userinstance.Record
			if hermesFixture() {
				hermesBrowser(t, "source")
				restartHermes(t, workspace, httpClient)
				old = verifyHermesLive(t, workspace, httpClient, true)
			}
			verifyPublishedAdministrator(t, workspace, httpClient)
			if gopeedHomeFixture() {
				gopeedShareLimit(t, workspace, true)
			}
			step("copy")
			verifyPublishedBackup(t, workspace)
			if gopeedHomeFixture() {
				target := dockerFileFixture + "/empty-restore"
				gopeedHomeReading(t, target, 0, false)
				gopeedHomeReading(t, target, 1, false)
				gopeedShareLimit(t, target, false)
				t.Log("RESTORED_HOME_AND_SHARE_LIMITS verified=3")
			}
			restored := dockerFileFixture + "/empty-restore"
			active, err := loadActiveState(stateDir(restored))
			if err != nil || validateDeploymentID(active.ActiveDeployment) != nil {
				t.Fatal("restored deployment unavailable", err)
			}
			verifyFormalGopeedArtifact(t, restored, active.ActiveDeployment)
			if gopeedHomeFixture() {
				if err := writeFileAtomic("/fixture/restored-ready", []byte("ready"), 0600); err != nil {
					t.Fatal(err)
				}
				adRecoveryWait(t, "restore browser proof", 60*time.Second, func() bool {
					body, err := os.ReadFile("/fixture/restored-result.json")
					if os.IsNotExist(err) {
						return false
					}
					var result struct {
						Schema string
						Passed bool
						Checks map[string]bool
					}
					if err != nil || json.Unmarshal(body, &result) != nil || result.Schema != publishedBrowserSchema ||
						!result.Passed || !result.Checks["sessions_before_backup"] || !result.Checks["restored_sessions_denied"] {
						t.Fatal("restored browser sessions not proven denied")
					}
					return true
				})
				proof["restored_sessions_denied"] = true
				t.Log("RESTORED_SESSIONS_DENIED owners=2 session=401 tasks=401")
			}
			refreshPublishedOwners(t, restored, httpClient, ids)
			t.Log("RESTORED_ADMISSION verified=2")
			restoredAPI, err := engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: httpFixtureAPI, Workspace: "restored", DeploymentID: active.ActiveDeployment, TokenFile: "/fixture/http-credentials/restored-downloads/token", HTTPClient: httpClient})
			if err != nil {
				t.Fatal(err)
			}
			for i, id := range ids {
				v, e := restoredAPI.Control(t.Context(), id, "inspect", "", 30)
				if e != nil || !v.Stopped() {
					t.Fatal("restore started engine before admission", i, e)
				}
				v, e = restoredAPI.Control(t.Context(), id, "start", v.Generation, 30)
				if e != nil || !v.Ready() || !v.LimitsReady {
					t.Fatal("restored engine not admitted", i, e)
				}
				c := selectiveEngineClient(t, restored, id, tokens[i])
				adRecoveryWait(t, "restored original task", 20*time.Second, func() bool {
					var task bandwidthTask
					return c.call(t.Context(), "GET", "tasks/"+taskIDs[names[i]], nil, &task) == nil && task.ID == taskIDs[names[i]] && task.Status == "done" && task.Progress.Downloaded == int64(len(admissionContent()))
				})
				if i == 0 {
					resumeCopyDownload(t, c, resumeTask, restored)
				}
			}
			if os.Getenv("ANAS_RELEASE_RENAME") == "1" {
				verifyPublishedRename(t, restored, httpClient, restoredAPI, ids, tokens, taskIDs)
				proof["renamed_owners"] = true
			}
			stop(restoredAPI)
			if hermesFixture() {
				hermesBrowser(t, "enrolled")
				current := verifyHermesLive(t, restored, httpClient, false)
				for i, r := range old {
					if r.ID != current[i].ID || r.TokenDigest != current[i].TokenDigest || r.Engine.Container == current[i].Engine.Container {
						t.Fatal("wrong dashboard restore identity", i)
					}
				}
				revokeRestoredHermes(t, restored, httpClient, current)
				proof["hermes_restore"] = true
				t.Log("HERMES_RESTORED owners=2 fresh_containers=true")
			}
			proof["restored_http_resume"] = true
			proof["workspace_copy_restore"] = true
		} else {
			if os.Getenv("ANAS_RELEASE_OWNER_UI") == "1" {
				if !publicReleaseFixture() {
					t.Fatal("public owner fixture required")
				}
				alice := publishedOwners(t, workspace)[0]
				obs, e := previous.Control(t.Context(), alice.ID, "inspect", "", 30)
				if e != nil || !obs.Stopped() {
					t.Fatal("missing stopped UI target", e)
				}
				started, e := previous.Control(t.Context(), alice.ID, "start", obs.Generation, 60)
				if e != nil || started.State != "running" {
					t.Fatal("start UI target", e)
				}
			}
			exercisePublishedDeletion(t, workspace)
			proof["confirmed_instance_deletion_and_new_enrollment"] = true
		}
	}
	if formalHookFixture() {
		proof["formal_module_and_hook_unchanged"], proof["formal_gateway_healthy"] = true, true
	}
	proof["root_runtime_verification_did_not_rewrite_owner_records"] = true
	proof["generations"], proof["retained_files"], proof["provider_unchanged_on_floor_update"], proof["passed"] = generations, len(files), true, true
	t.Log("REAL_SEALED_PUBLICATION_VERIFIED generations=2 isolation_ready=true old_deployment_refused=true original_tasks=true files_retained=true")
	if releaseStackFixture() && os.Getenv("ANAS_RELEASE_REBOOT") == "1" {
		recordReleaseBoot(t, workspace, proof)
	}
}

// Keep both engines running at the first change. After the original owner
// leaves the name, the other independent SID takes it with its own assets.
func verifyPublishedRename(t *testing.T, workspace string, client *http.Client, api *engineRuntime.Client, ids, tokens []string, tasks map[string]string) {
	t.Helper()
	if !publicReleaseFixture() || hermesFixture() || workspace != dockerFileFixture+"/empty-restore" {
		t.Fatal("unexpected rename scope")
	}
	root := filepath.Join(workspace, gopeedFixtureData(), "Home")
	for i, op := range []string{"rename-alice", "reuse-alice"} {
		old, next := []string{"alice", "bob"}[i], []string{"alice2", "alice"}[i]
		name := []string{"admission.bin", "bob-ui.bin"}[i]
		before := publishedOwners(t, workspace)
		b := publishedBinding(t, workspace, i)
		original, err := os.Stat(filepath.Join(root, old, "Downloads", name))
		if err != nil {
			t.Fatal(err)
		}
		adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", op)
		waitPublishedAccount(t, next, b.Result.Identity.UID, true)
		visitRenamedOwner(t, workspace, client, []string{fileAccessTestAnchor, multiHTTPAnchor}[i], ids[i], []string{"visit", "activity"}[i], before[i].Engine.Container, next)
		after := publishedOwners(t, workspace)
		updated := publishedBinding(t, workspace, i)
		dest := filepath.Join(root, next, "Downloads")
		current, e := os.Stat(filepath.Join(dest, name))
		if e != nil || !os.SameFile(original, current) || updated.Result.Binding.Source != dest || updated.Result.Identity.Principal != b.Result.Identity.Principal || updated.Result.Identity.UID != b.Result.Identity.UID {
			t.Fatal("renamed binding or file changed", i)
		}
		if _, e = os.Lstat(filepath.Join(root, old)); !os.IsNotExist(e) {
			t.Fatal("old Home retained")
		}
		if _, e = os.Lstat(filepath.Join(dest, []string{"bob-ui.bin", "admission.bin"}[i])); !os.IsNotExist(e) {
			t.Fatal("peer file inherited")
		}
		for j, r := range after {
			if r.ID != ids[j] || r.TokenDigest != userinstance.TokenDigest(tokens[j]) || (r.Engine.Container != before[j].Engine.Container) != (i == j) {
				t.Fatal("instance or credential reassigned", j)
			}
		}
		v, e := api.Control(t.Context(), ids[i], "inspect", "", 30)
		if e != nil || !v.Stopped() {
			t.Fatal("renamed engine was not stopped", i, e)
		}
		v, e = api.Control(t.Context(), ids[i], "start", v.Generation, 30)
		if e != nil || !v.Ready() || !v.LimitsReady {
			t.Fatal("renamed engine was not admitted", i, e)
		}
		c := selectiveEngineClient(t, workspace, ids[i], tokens[i])
		adRecoveryWait(t, "original task after rename", 20*time.Second, func() bool {
			var task bandwidthTask
			return c.call(t.Context(), "GET", "tasks/"+tasks[old], nil, &task) == nil && task.ID == tasks[old] && task.Status == "done"
		})
		t.Logf("HOME_RENAME_VERIFIED owner=%d same_file=true original_task=true isolated=true", i)
	}
	// A third, newly created domain object receives the freed login name.
	// Leave a free registration slot so capacity cannot mask an ownership bug.
	const anchor = "77777777-7777-4777-8777-777777777777"
	prior := publishedBinding(t, workspace, 1)
	adDocker(t, "exec", adFixtureDC, "samba-tool", "user", "create", "newfixtureowner", "--random-password", "--userou=OU=People")
	adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", "new-bob")
	waitPublishedAccount(t, "bob", prior.Result.Identity.UID, false)
	id := retryNewPublishedOwner(t, workspace, client, anchor, filepath.Join(root, "bob"))
	raw, err := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances", "gopeed", "registry.json"))
	reg, e := userinstance.DecodeRegistry(raw, "gopeed")
	owner, readyErr := reg.ReadyOwner(id, 3)
	if err != nil || e != nil || readyErr != nil || owner != anchor || len(reg.People) != 3 {
		t.Fatal("new owner not independently registered")
	}
	for j, old := range []string{fileAccessTestAnchor, multiHTTPAnchor} {
		r := reg.People[old]
		if r.ID != ids[j] || r.ID == id || r.TokenDigest != userinstance.TokenDigest(tokens[j]) || r.TokenDigest == reg.People[anchor].TokenDigest {
			t.Fatal("new user inherited prior credentials")
		}
	}
	set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(workspace, "gopeed", id)[1], "runtime-binding.json"))
	dir := filepath.Join(root, "bob", "Downloads")
	contents, readErr := os.ReadDir(dir)
	if err != nil || len(set.Bindings) == 0 || set.Bindings[0].Result.Identity.Anchor != anchor || set.Bindings[0].Result.Identity.Principal == prior.Result.Identity.Principal || set.Bindings[0].Result.Identity.UID == prior.Result.Identity.UID || set.Bindings[0].Result.Binding.Source != dir || readErr != nil || len(contents) != 0 {
		t.Fatal("new login inherited old Home")
	}
	containers := adDocker(t, "ps", "-aq", "--no-trunc", "--filter", "label=com.docker.compose.service="+set.Service)
	if reg.People[anchor].Engine == nil || strings.TrimSpace(string(containers)) != reg.People[anchor].Engine.Container {
		t.Fatal("new owner has no unique container")
	}
	t.Log("FRESH_OWNER_VERIFIED independent_registration=true empty_downloads=true")
	verifyRegistrationLimit(t, workspace, client, "stopped")
	rows, err := AdministerWorkspaceInstances(t.Context(), workspace, userinstance.AdminRequest{Action: "list"})
	if err != nil || len(rows) != 3 {
		t.Fatal("registration list unavailable", err)
	}
	for _, row := range rows {
		if row.Owner == anchor && row.Instance == id && row.Module == "gopeed" && row.State == "created" {
			_, err = AdministerWorkspaceInstances(t.Context(), workspace, userinstance.AdminRequest{Action: "disable", Module: row.Module, Instance: id, Generation: row.Generation, Deployment: row.Deployment})
			if err != nil {
				t.Fatal("cannot disable stopped registration", err)
			}
			verifyRegistrationLimit(t, workspace, client, "disabled")
			return
		}
	}
	t.Fatal("new stopped registration not found")
}

func verifyRegistrationLimit(t *testing.T, workspace string, client *http.Client, state string) {
	t.Helper()
	const fourth = "55555555-5555-4555-8555-555555555555"
	path := filepath.Join(dataDir(workspace), ".user-instances", "gopeed", "registry.json")
	before, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	c := *client
	c.Timeout = 135 * time.Second
	res, err := c.Do(publishedProvisionRequest(t, workspace, fourth))
	if err != nil {
		t.Fatal("capacity check unavailable")
	}
	defer res.Body.Close()
	var problem struct{ Code string }
	if res.StatusCode != http.StatusConflict || json.NewDecoder(io.LimitReader(res.Body, 4097)).Decode(&problem) != nil || problem.Code != "instance_enrollment_limit" {
		t.Fatal("new eligible actor not denied by registration limit", state, res.StatusCode)
	}
	after, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("capacity refusal changed prior registrations", state)
	}
	homes := filepath.Join(workspace, gopeedFixtureData(), "Home")
	if _, e = os.Lstat(filepath.Join(homes, "o_brien")); !os.IsNotExist(e) {
		t.Fatal("capacity refusal prepared fourth Home")
	}
	for name, file := range map[string]string{"alice2": "admission.bin", "alice": "bob-ui.bin"} {
		body, e := os.ReadFile(filepath.Join(homes, name, "Downloads", file))
		if e != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("capacity refusal lost original download", state)
		}
	}
	t.Logf("REGISTRATION_LIMIT_VERIFIED state=%s status=409 retained=true", state)

}

// Winbind may already map the new login to a SID while its cached passwd
// entry still carries the former name. Wait for both, without flushing it.
func waitPublishedAccount(t *testing.T, name string, uid uint32, same bool) {
	t.Helper()
	start := time.Now()
	ctx, cancel := context.WithTimeout(t.Context(), 330*time.Second)
	defer cancel()
	for {
		out, err := fileInstallDocker(ctx, nil, "exec", "admission_sample_files-files-1", "wbinfo", "--user-info=FACCESS+"+name)
		fields := strings.Split(strings.TrimSpace(string(out)), ":")
		if err == nil && len(fields) == 7 {
			account := strings.ToLower(fields[0])
			actual, e := strconv.ParseUint(fields[2], 10, 32)
			if e == nil && actual > 0 && (uint32(actual) == uid) == same && (account == name || account == "faccess+"+name || account == "faccess\\"+name) {
				t.Logf("WINBIND_NAME_VERIFIED same_uid=%t elapsed_ms=%d", same, time.Since(start).Milliseconds())
				return
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("Winbind did not confirm current account name and UID")
		case <-time.After(3 * time.Second):
		}
	}
}

// Fail the first attempt on a directory that belongs to nobody in the
// ownership catalog. Remove only that empty fixture object, then race two
// real requests for the same subject through the service listener.
func retryNewPublishedOwner(t *testing.T, workspace string, client *http.Client, anchor, home string) string {
	t.Helper()
	if workspace != dockerFileFixture+"/empty-restore" || home != filepath.Join(workspace, gopeedFixtureData(), "Home", "bob") || os.Mkdir(home, 0700) != nil {
		t.Fatal("failed to create isolated collision fixture")
	}
	before, err := os.Lstat(home)
	if err != nil {
		t.Fatal(err)
	}
	c := *client
	c.Timeout = 135 * time.Second
	send := func(req *http.Request) (int, string) {
		res, e := c.Do(req)
		if e != nil {
			return 0, ""
		}
		defer res.Body.Close()
		var v struct{ Instance string }
		if json.NewDecoder(io.LimitReader(res.Body, 4097)).Decode(&v) != nil {
			return 0, ""
		}
		return res.StatusCode, v.Instance
	}
	request := func() *http.Request { return publishedProvisionRequest(t, workspace, anchor) }
	status, instance := send(request())
	raw, e := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances", "gopeed", "registry.json"))
	reg, decodeErr := userinstance.DecodeRegistry(raw, "gopeed")
	r := reg.People[anchor]
	after, statErr := os.Lstat(home)
	if e != nil || decodeErr != nil || status != 503 || instance != "" || !userinstance.ValidID(r.ID) || r.Stage != "directory" || r.Failure != "directory_failed" || r.Engine != nil || r.TokenDigest != "" || statErr != nil || !os.SameFile(before, after) {
		t.Fatal("directory conflict changed an asset or lost registration", status, r.Stage, r.Failure)
	}
	adDocker(t, "exec", adFixtureDC, "samba-tool", "group", "addmembers", "APP_gopeed", "o_brien")
	verifyRegistrationLimit(t, workspace, client, "failed")
	if err := os.Remove(home); err != nil {
		t.Fatal(err)
	}
	results := make(chan bool, 2)
	start := make(chan struct{})
	for _, req := range []*http.Request{request(), request()} {
		go func() { <-start; code, id := send(req); results <- code == 200 && id == r.ID }()
	}
	close(start)
	first, second := <-results, <-results
	if !first || !second {
		t.Fatal("concurrent retry failed to reuse registration")
	}
	provisionPublishedOwner(t, workspace, client, anchor, 2, r.ID)
	t.Log("ENROLLMENT_RETRY_VERIFIED collision=503 concurrent=2 repeated=1 stable_id=true")
	return r.ID
}

func visitRenamedOwner(t *testing.T, workspace string, client *http.Client, anchor, id, action, previousContainer, next string) {
	t.Helper()
	active, e := loadActiveState(stateDir(workspace))
	token, err := os.ReadFile("/fixture/http-credentials/restored-downloads/token")
	if e != nil || err != nil || len(token) == 0 {
		t.Fatal("restored visit unavailable")
	}
	payload, _ := json.Marshal(userinstance.PreferenceRequest{Anchor: anchor, Deployment: active.ActiveDeployment, Action: action})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, httpFixtureAPI+"/api/v1/service/workspaces/restored/applications/gopeed/instances/preferences", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	c := *client
	c.Timeout = 135 * time.Second
	start := time.Now()
	res, err := c.Do(req)
	t.Logf("HOME_VISIT action=%s elapsed_ms=%d", action, time.Since(start).Milliseconds())
	if err != nil {
		t.Fatal("visit transport unavailable")
	}
	defer res.Body.Close()
	var reply userinstance.Preferences
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4097)).Decode(&reply) != nil || !reply.Valid() || reply.Instance != id {
		logRenewalFailure(t, workspace, anchor, id)
		raw, _ := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances", "gopeed", "registry.json"))
		reg, e := userinstance.DecodeRegistry(raw, "gopeed")
		engine := reg.People[anchor].Engine
		_, statErr := os.Lstat(filepath.Join(workspace, gopeedFixtureData(), "Home", next))
		t.Logf("RENAME_FAILURE target_present=%t registry_ok=%t replaced=%t", statErr == nil, e == nil, engine != nil && engine.Container != previousContainer)
		t.Fatal("renamed visit failed", action, res.StatusCode)
	}
}

// The observer replays the restricted Core request after each publication
// for the two owners already authenticated in the initial browser run.
// This verifies receipt renewal separately from the formal-origin login.
func refreshPublishedOwners(t *testing.T, workspace string, client *http.Client, ids []string) {
	t.Helper()
	for i, anchor := range []string{fileAccessTestAnchor, multiHTTPAnchor} {
		provisionPublishedOwner(t, workspace, client, anchor, i, ids[i])
	}
	for i := range ids {
		publishedBinding(t, workspace, i)
	}
}

func publishedProvisionRequest(t *testing.T, workspace, anchor string) *http.Request {
	t.Helper()
	clientID, workspaceID := "downloads", "main"
	if workspace == dockerFileFixture+"/empty-restore" {
		clientID, workspaceID = "restored-downloads", "restored"
	}
	token, err := os.ReadFile("/fixture/http-credentials/" + clientID + "/token")
	if err != nil || len(token) == 0 || len(token) > 4096 {
		t.Fatal("service credential unavailable")
	}
	payload, _ := json.Marshal(map[string]string{"anchor": anchor})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, httpFixtureAPI+"/api/v1/service/workspaces/"+workspaceID+"/applications/gopeed/instances/provision", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return req
}

func provisionPublishedOwner(t *testing.T, workspace string, client *http.Client, anchor string, i int, expected string) string {
	t.Helper()
	provisionClient := *client
	provisionClient.Timeout = 135 * time.Second
	req := publishedProvisionRequest(t, workspace, anchor)
	started := time.Now()
	res, err := provisionClient.Do(req)
	if err != nil {
		// Do not include the request, body or credentials in error evidence.
		t.Fatalf("receipt renewal request failed owner=%d elapsed_ms=%d timeout=%t transport=%T", i, time.Since(started).Milliseconds(), errors.Is(err, context.DeadlineExceeded), errors.Unwrap(err))
	}
	t.Logf("RECEIPT_RENEWAL owner=%d elapsed_ms=%d status=%d", i, time.Since(started).Milliseconds(), res.StatusCode)
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4097))
	res.Body.Close()
	var reply struct{ Instance string }
	if res.StatusCode != 200 || err != nil || len(raw) > 4096 || json.Unmarshal(raw, &reply) != nil || !userinstance.ValidID(reply.Instance) || expected != "" && reply.Instance != expected {
		logRenewalFailure(t, workspace, anchor, expected)
		t.Fatal("receipt renewal changed owner or failed", i, res.StatusCode)
	}
	return reply.Instance
}

// Observe the failed attempt without replaying provisioning or disclosing
// provider output. DecodeRegistry restricts both stage and failure codes.
func logRenewalFailure(t *testing.T, workspace, anchor, expected string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances", "gopeed", "registry.json"))
	reg, e := userinstance.DecodeRegistry(raw, "gopeed")
	if err != nil || e != nil {
		t.Log("RENEWAL_FAILURE registry=unavailable")
		return
	}
	r, ok := reg.People[anchor]
	if !ok || r.ID != expected {
		t.Log("RENEWAL_FAILURE registered_owner=false")
		return
	}
	t.Logf("RENEWAL_FAILURE stage=%s failure=%s bound=%t", r.Stage, r.Failure, r.Engine != nil)
	if r.Engine == nil || !managedContainerID.MatchString(r.Engine.Container) {
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	state, err := fileInstallDocker(ctx, nil, "inspect", "--format", "{{.State.Running}}", r.Engine.Container)
	t.Logf("RENEWAL_ENGINE inspect_ok=%t running=%t", err == nil, strings.TrimSpace(string(state)) == "true")
}

// Sample completed payload bytes independently of the gateway's speed inputs.
// Both owners have already authenticated and downloaded via the official UI.
func measurePublishedRates(t *testing.T, workspace string, ids, tokens []string) map[string]any {
	t.Helper()
	clients := [2]bandwidthAPI{}
	tasks := [2]string{}
	type limits struct {
		Download int64 `json:"downloadSpeedLimit"`
		Upload   int64 `json:"uploadSpeedLimit"`
	}
	personal := [2]limits{{8 << 20, 1 << 20}, {7 << 20, 512 << 10}}
	read := func(i int) limits {
		var got limits
		if err := clients[i].call(t.Context(), "GET", "config", nil, &got); err != nil {
			t.Fatal("engine limits readback", i)
		}
		return got
	}
	for i, id := range ids {
		clients[i] = selectiveEngineClient(t, workspace, id, tokens[i])
		if read(i) != personal[i] {
			t.Fatal("initial personal rates not applied", i)
		}
	}
	started := time.Now()
	for i, c := range clients {
		request := map[string]any{"req": map[string]any{"url": "http://11.254.91.2:18080/selective-live.bin"}, "opts": map[string]any{"name": "rate-probe.bin"}}
		if c.call(t.Context(), "POST", "tasks", request, &tasks[i]) != nil || tasks[i] == "" {
			t.Fatal("rate supply unavailable", i)
		}
	}
	progress := func() (downloaded [2]int64) {
		for i, c := range clients {
			var task bandwidthTask
			if c.call(t.Context(), "GET", "tasks/"+tasks[i], nil, &task) != nil || task.ID != tasks[i] || task.Status == "error" {
				t.Fatal("rate task observation", i)
			}
			downloaded[i] = task.Progress.Downloaded
		}
		return
	}
	const budget = 6 << 20
	var peak int64
	last := started
	var previous [2]int64
	var stable int
	var converged time.Duration
	var measured []int64
	for time.Since(started) < 90*time.Second {
		select {
		case <-t.Context().Done():
			t.Fatal("rate deadline")
		case <-time.After(2 * time.Second):
		}
		now := time.Now()
		v := progress()
		delta := [2]int64{v[0] - previous[0], v[1] - previous[1]}
		rate := int64(float64(delta[0]+delta[1]) / now.Sub(last).Seconds())
		measured = append(measured, rate)
		peak = max(peak, rate)
		if v[0] == selectiveContentSize && v[1] == selectiveContentSize {
			if peak <= budget*11/10 || converged == 0 || converged > 20*time.Second {
				t.Fatal("missing excess or sustained convergence", measured)
			}
			adRecoveryWait(t, "restore personal rates", 15*time.Second, func() bool { return read(0) == personal[0] && read(1) == personal[1] })
			return map[string]any{"peak_bps": peak, "samples_bps": measured, "convergence_ms": converged.Milliseconds(), "bytes": v, "personal_readback": true, "restored": true}
		}
		a, b := read(0), read(1)
		if a.Upload != personal[0].Upload || b.Upload != personal[1].Upload || a.Download <= 0 || b.Download <= 0 || a.Download > personal[0].Download || b.Download > personal[1].Download {
			t.Fatal("engine policy escaped personal limits")
		}
		if delta[0] > 0 && delta[1] > 0 && rate >= budget*7/10 && rate <= budget*12/10 && (a.Download < personal[0].Download || b.Download < personal[1].Download) {
			stable++
			if stable >= 3 && converged == 0 {
				converged = now.Sub(started)
			}
		} else {
			stable = 0
		}
		previous = v
		last = now
	}
	t.Fatal("rate transfer did not complete", measured)
	return nil
}

// Change only the synthetic accounts in the disposable release domain.
// Start the browser with no registration for Alice and no direct application
// group for either person. Nothing can call apply between joining and login.
func preparePublishedJoin(t *testing.T, workspace string) {
	t.Helper()
	if !releaseStackFixture() || !adUIFixture() || workspace != dockerFileFixture+"/workspace" || os.Geteuid() != 0 {
		t.Fatal("unexpected directory join scope")
	}
	group := func(action, name, members string) {
		adDocker(t, "exec", adFixtureDC, "samba-tool", "group", action, name, members)
	}
	group("removemembers", "APP_gopeed", "alice")
	if os.Getenv("ANAS_RELEASE_ROLE_CHANGE") == "1" {
		group("removemembers", "APP_gopeed", "bob")
		group("addmembers", "Admins", "bob")
	}
	deletePublishedAlice(t, workspace)
	raw, err := os.ReadFile(filepath.Join(dataDir(workspace), ".user-instances", "gopeed", "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	reg, err := userinstance.DecodeRegistry(raw, "gopeed")
	if err != nil || len(reg.People) != 1 || reg.People[multiHTTPAnchor].ID == "" {
		t.Fatal("expected only Bob before the directory change", err)
	}
	group("addmembers", "APP_all", "alice")
	if os.Getenv("ANAS_RELEASE_ROLE_CHANGE") == "1" {
		// Wait for the real file Provider to see the directory update. The
		// old receipt must be refused, including during Winbind cache lag.
		s := workspaceManagedInstances{workspace: workspace}
		a, m, err := s.loadManagedDeployment(t.Context(), "", true)
		if err != nil {
			t.Fatal("role change manifest", err)
		}
		id := reg.People[multiHTTPAnchor].ID
		set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join(instanceRoots(workspace, "gopeed", id)[1], "runtime-binding.json"))
		if err != nil {
			t.Fatal("previous receipt", err)
		}
		start := time.Now()
		attempts := 0
		adRecoveryWait(t, "directory group convergence", 330*time.Second, func() bool {
			attempts++
			e := a.verifyInstanceFiles("gopeed", set.DeploymentID, multiHTTPAnchor, id, 1000, set)
			if attempts == 1 || attempts%10 == 0 || e == errInstanceGroupsChanged {
				t.Logf("RELEASE_ROLE_OBSERVATION elapsed_ms=%d unchanged=%t groups_changed=%t deployment=%t", time.Since(start).Milliseconds(), e == nil, e == errInstanceGroupsChanged, m.ID == set.DeploymentID)
			}
			if e != errInstanceGroupsChanged {
				time.Sleep(2 * time.Second)
			}
			return e == errInstanceGroupsChanged
		})
	}
	t.Log("RELEASE_JOIN_READY registrations=1 app_direct_members_removed=true")
}

// Called only after explicit stops in the disposable two-owner release guest.
func deletePublishedAlice(t *testing.T, workspace string) {
	t.Helper()
	before := publishedOwners(t, workspace)
	ctx := t.Context()
	command := func(action string) userinstance.AdminRequest {
		t.Helper()
		rows, err := AdministerWorkspaceInstances(ctx, workspace, userinstance.AdminRequest{Action: "list"})
		if err != nil || len(rows) != 2 {
			t.Fatal("list release instances", err, len(rows))
		}
		for _, row := range rows {
			if row.Owner != fileAccessTestAnchor {
				continue
			}
			if row.Instance != before[0].ID || row.Generation == "" || row.State != "exited" || row.Module != "gopeed" {
				t.Fatal("unverified stopped instance", row.State)
			}
			return userinstance.AdminRequest{Action: action, Module: row.Module, Instance: row.Instance, Deployment: row.Deployment, Generation: row.Generation}
		}
		t.Fatal("release owner absent")
		return userinstance.AdminRequest{}
	}
	run := func(q userinstance.AdminRequest, want bool) {
		t.Helper()
		if _, err := AdministerWorkspaceInstances(ctx, workspace, q); (err == nil) != want {
			t.Fatal("release admin action", q.Action, err)
		}
	}
	q := command("delete")
	q.ConfirmInstance = q.Instance
	run(q, false)
	run(command("disable"), true)
	run(q, false)
	grant := func(context.Context) error { return nil }
	if _, err := ProvisionWorkspaceInstance(ctx, workspace, "gopeed", fileAccessTestAnchor, grant); err == nil {
		t.Fatal("disabled owner provisioned")
	}
	q = command("delete")
	run(q, false)
	q.ConfirmInstance = q.Instance
	run(q, true)
	run(q, false)
	roots := instanceRoots(workspace, "gopeed", q.Instance)
	for _, path := range append(roots[:], filepath.Join(dataDir(workspace), ".user-instances/gopeed/tokens", q.Instance+".json")) {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatal("private object left after deletion", err)
		}
	}
}

func exercisePublishedDeletion(t *testing.T, workspace string) {
	t.Helper()
	before := publishedOwners(t, workspace)
	if os.Getenv("ANAS_RELEASE_OWNER_UI") == "1" {
		if !publicReleaseFixture() || workspace != dockerFileFixture+"/workspace" || os.Geteuid() != 0 {
			t.Fatal("unexpected management scenario")
		}
		t.Log("OWNER_BROWSER_READY")
		adRecoveryWait(t, "management browser did not finish", 240*time.Second, func() bool {
			data, err := os.ReadFile("/fixture/owner-browser-passed")
			return err == nil && string(data) == "verified"
		})
		id := before[0].ID
		roots := instanceRoots(workspace, "gopeed", id)
		for _, path := range append(roots[:], filepath.Join(dataDir(workspace), ".user-instances/gopeed/tokens", id+".json")) {
			if _, e := os.Lstat(path); !os.IsNotExist(e) {
				t.Fatal("unexpected retained private state", e)
			}
		}
		rows, err := AdministerWorkspaceInstances(t.Context(), workspace, userinstance.AdminRequest{Action: "list"})
		if err != nil || len(rows) != 1 || rows[0].Instance != before[1].ID {
			t.Fatal("wrong surviving registration", err)
		}
		t.Log("OWNER_BROWSER_DELETE_VERIFIED")
	} else {
		deletePublishedAlice(t, workspace)
	}
	files := []string{"Home/alice/Downloads/origin-alice.bin", "Home/bob/Downloads/origin-bob.bin"}
	if publicTargetsFixture() {
		files = append(files, "CollectiveDownloads/Downloads/browser-public-alice.bin")
	}
	for _, name := range files {
		body, err := os.ReadFile(filepath.Join(workspace, gopeedFixtureData(), name))
		if err != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("deleted retained download", err)
		}
	}
	id, err := ProvisionWorkspaceInstance(t.Context(), workspace, "gopeed", fileAccessTestAnchor, func(context.Context) error { return nil })
	if err != nil || id == before[0].ID {
		t.Fatal("fresh enrollment", err)
	}
	after := publishedOwners(t, workspace)
	if after[0].ID != id || after[0].TokenDigest == before[0].TokenDigest || after[1].ID != before[1].ID || after[1].TokenDigest != before[1].TokenDigest || after[1].Engine == nil || before[1].Engine == nil || *after[1].Engine != *before[1].Engine {
		t.Fatal("wrong registration changed")
	}
	publishedBinding(t, workspace, 0)
	t.Log("CONFIRMED_INSTANCE_DELETION_VERIFIED downloads_retained=true new_registration=true other_owner_unchanged=true")
}

// Only the marked guest may mutate its own two synthetic directory users.
// The browser must independently demonstrate denial of both existing sessions.
func exercisePublishedRevocation(t *testing.T, workspace string, api *engineRuntime.Client, operation string) {
	t.Helper()
	if !releaseStackFixture() || !adUIFixture() || workspace != dockerFileFixture+"/workspace" || operation != "disable-bob" && operation != "delete-bob" {
		t.Fatal("unexpected revocation scope")
	}
	owners := publishedOwners(t, workspace)
	state, err := loadActiveState(stateDir(workspace))
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := loadDeploymentManifest(deploymentArtifactDir(stateDir(workspace), state.ActiveDeployment))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Duration(manifest.Modules["gopeed"].UserInstance.RevokeSeconds) * time.Second
	if deadline <= 0 || deadline > 300*time.Second {
		t.Fatal("unexpected revocation deadline")
	}
	for i, op := range []string{"remove-app-alice", operation} {
		person := []string{"alice", "bob"}[i]
		adRecoveryWait(t, "authenticated before directory operation "+person, 180*time.Second, func() bool {
			b, e := os.ReadFile("/fixture/ready-" + person)
			return e == nil && string(b) == "ready"
		})
		id := owners[i].ID
		inspect := func() engineRuntime.Result {
			v, e := api.Control(t.Context(), id, "inspect", "", 15)
			if e != nil {
				t.Fatal("cannot inspect registered owner", e)
			}
			return v
		}
		if !inspect().Ready() {
			t.Fatal("owner not running before revocation")
		}
		start := time.Now()
		adDocker(t, "exec", adFixtureDC, "python3", "/fixture-input/change.py", op)
		adRecoveryWait(t, "directory stop "+op, deadline, func() bool { return inspect().Stopped() })
		if time.Since(start) > deadline {
			t.Fatal("stop exceeded policy deadline")
		}
		if i == 0 {
			other, e := api.Control(t.Context(), owners[1].ID, "inspect", "", 15)
			if e != nil || !other.Ready() {
				t.Fatal("other owner interrupted", e)
			}
		}
		t.Logf("RELEASE_DIRECTORY_STOP operation=%s elapsed_ms=%d deadline_ms=%d", op, time.Since(start).Milliseconds(), deadline.Milliseconds())
	}
	adRecoveryWait(t, "browser session denial", 60*time.Second, func() bool {
		b, e := os.ReadFile("/fixture/revocation-result.json")
		if os.IsNotExist(e) {
			return false
		}
		var result struct {
			Passed bool
			Checks map[string]bool
		}
		if e != nil || json.Unmarshal(b, &result) != nil || !result.Passed || !result.Checks["alice_revoked"] || !result.Checks["bob_revoked"] {
			t.Fatal("live browser sessions not revoked")
		}
		return true
	})
	after := publishedOwners(t, workspace)
	for i, r := range owners {
		v, e := api.Control(t.Context(), r.ID, "inspect", "", 15)
		if e != nil || !v.Stopped() || after[i].ID != r.ID || after[i].TokenDigest != r.TokenDigest {
			t.Fatal("owner state lost or restarted", e)
		}
		if st, e := os.Lstat(instanceRoots(workspace, "gopeed", r.ID)[0]); e != nil || !st.IsDir() {
			t.Fatal("private state missing")
		}
	}
	t.Log("RELEASE_DIRECTORY_SESSIONS_AND_RETENTION_VERIFIED")
}

// Probe the running containers' actual mount views, including the scratch
// engines which ship no shell. The root observer has more permissions than
// the container user. Even it must not find a route to another owner's socket.
func verifyPublishedIsolation(t *testing.T, workspace string) {
	t.Helper()
	owners := publishedOwners(t, workspace)
	root := func(name string) string {
		t.Helper()
		raw, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Pid}}", name)
		pid, e := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil || e != nil || pid <= 1 {
			t.Fatal("missing live mount view", err)
		}
		return fmt.Sprintf("/proc/%d/root", pid)
	}
	gateway := root("admission_gopeed")
	other := root("admission_postgres")
	for i, r := range owners {
		if r.Engine == nil || owners[1-i].Engine == nil {
			t.Fatal("unknown origins")
		}
		own, peer := root(r.Engine.Container), root(owners[1-i].Engine.Container)
		if gopeedHomeFixture() {
			// The two real engines must have distinct kernel limits, independent
			// of the resource settings returned by Docker inspect.
			cgroup := func(root string) string {
				t.Helper()
				raw, err := os.ReadFile(filepath.Join(filepath.Dir(root), "cgroup"))
				name, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "0::/")
				if err != nil || !ok || !filepath.IsLocal(name) || strings.Contains(name, "\n") {
					t.Fatal("missing unified engine cgroup")
				}
				return filepath.Join("/sys/fs/cgroup", name)
			}
			dir := cgroup(own)
			if dir == cgroup(peer) {
				t.Fatal("engines share cgroup")
			}
			for file, want := range map[string]string{"cpu.max": "100000 100000", "memory.max": "268435456", "pids.max": "128"} {
				raw, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil || strings.TrimSpace(string(raw)) != want {
					t.Fatalf("owner %d %s got %q, want %q: %v", i, file, raw, want, err)
				}
			}
			t.Logf("ENGINE_CGROUP owner=%d cpu=1 memory=268435456 pids=128", i)
		}
		path := filepath.Join("run/anas/engines", r.ID, "api.sock")
		info, err := os.Stat(filepath.Join(own, "run/gopeed/api.sock"))
		exposed, e := os.Stat(filepath.Join(gateway, path))
		local, le := os.Stat(filepath.Join(peer, "run/gopeed/api.sock"))
		if err != nil || e != nil || le != nil || info.Mode()&os.ModeSocket == 0 || !os.SameFile(info, exposed) || os.SameFile(info, local) {
			t.Fatal("socket ownership", err, e, le)
		}
		for _, view := range []string{gateway, peer, other} {
			conn, err := net.DialTimeout("unix", filepath.Join(view, path), time.Second)
			if conn != nil {
				conn.Close()
			}
			if view == gateway && err != nil || view != gateway && !errors.Is(err, syscall.ENOENT) {
				t.Fatal("unexpected socket visibility", err)
			}
		}
		// A differently named parent mount could also expose the same socket.
		target := instanceRoots(workspace, "gopeed", r.ID)[2]
		for _, name := range []string{owners[1-i].Engine.Container, "admission_postgres"} {
			raw, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{json .Mounts}}", name)
			var mounts []struct{ Source string }
			if err != nil || json.Unmarshal(raw, &mounts) != nil || len(mounts) == 0 {
				t.Fatal("missing mount inventory")
			}
			for _, m := range mounts {
				if m.Source == "" || strings.HasPrefix(target+"/", strings.TrimSuffix(m.Source, "/")+"/") {
					t.Fatal("private communication exposed")
				}
			}
		}
	}
	t.Log("RELEASE_PRIVATE_SOCKET_ISOLATION_VERIFIED owners=2 other_module=postgres")
}

// Exercise a real service request with the current generation. The normal
// start in the caller is its positive control after the block is removed.
func verifyBlockedPublishedWake(t *testing.T, workspace string, client *http.Client, api *engineRuntime.Client, stopped [2]engineRuntime.Result) {
	t.Helper()
	if !releaseStackFixture() || workspace != dockerFileFixture+"/workspace" || os.Geteuid() != 0 {
		t.Fatal("wrong wake guard fixture")
	}
	denied := func(reason string, status int, code string) {
		t.Helper()
		res, err := client.Do(publishedProvisionRequest(t, workspace, fileAccessTestAnchor))
		if err != nil {
			t.Fatal("provision transport", reason, err)
		}
		var problem struct{ Code string }
		err = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&problem)
		res.Body.Close()
		if err != nil || res.StatusCode != status || problem.Code != code {
			t.Fatal("expected blocked provision", reason, res.StatusCode)
		}
		if _, err := api.Control(t.Context(), stopped[0].Instance, "start", stopped[0].Generation, 30); err == nil {
			t.Fatal("unexpected start", reason)
		}
	}
	unchanged := func() {
		for _, before := range stopped {
			after, err := api.Control(t.Context(), before.Instance, "inspect", "", 30)
			if err != nil || !after.Stopped() || after.Generation != before.Generation {
				t.Fatal("wake guard changed engine", err)
			}
		}
	}
	func() {
		path := configTransactionDirectory(workspace)
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		}()
		denied("config transaction", http.StatusPreconditionFailed, "managed_instance_maintenance")
	}()
	unchanged()
	if _, err := fileInstallDocker(t.Context(), nil, "stop", "--timeout", "10", "admission_gopeed"); err != nil {
		t.Fatal("gateway stop", err)
	}
	denied("stopped gateway", http.StatusServiceUnavailable, "managed_instance_unavailable")
	if _, err := fileInstallDocker(t.Context(), nil, "start", "admission_gopeed"); err != nil {
		t.Fatal("gateway start", err)
	}
	waitForPublishedGateway(t)
	unchanged()
	t.Log("PUBLISHED_WAKE_GUARDS_VERIFIED maintenance=denied gateway_stopped=denied generations=unchanged")
}

// Check the actual backup lock while the registered copy is in progress.
// A waiting visit must not reach authorization or directory preparation.
type gopeedBackupProbe struct {
	backupTreeCopier
	workspace string
	checked   bool
}

func (p *gopeedBackupProbe) CopyBackupTree(ctx context.Context, params hostaction.BackupCopyParameters) error {
	if !p.checked {
		wait, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		called := false
		id, err := ProvisionWorkspaceInstance(wait, p.workspace, "gopeed", fileAccessTestAnchor, func(context.Context) error { called = true; return fileaccess.ErrUnverified })
		if called || id != "" || !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			return errors.New("backup did not block instance visit at workspace lock")
		}
		p.checked = true
	}
	return p.backupTreeCopier.CopyBackupTree(ctx, params)
}

func runPublishedBackup(t *testing.T, workspace string, queue backupTreeCopier) {
	t.Helper()
	if !releaseStackFixture() || workspace != dockerFileFixture+"/workspace" || os.Geteuid() != 1000 {
		t.Fatal("unexpected backup scope")
	}
	unlock, verify, err := acquireManagedRuntimeLock(t.Context(), workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	dest := dockerFileFixture + "/copy-destination"
	probe := &gopeedBackupProbe{backupTreeCopier: queue, workspace: workspace}
	copier := registeredBackupCopy{ctx: t.Context(), queue: probe, workspaceID: "main", targetID: "fixture", workspace: workspace, dest: dest}
	opts := backupOptions{dest: dest, mode: backupModeCopy, registered: &copier}
	plan, err := buildBackupPlan(workspace, opts)
	if err != nil || !plan.StopContainers || verify() != nil {
		t.Fatal("workspace copy plan", err)
	}
	t.Logf("WORKSPACE_COPY_START rsync=%t", haveTool("rsync"))
	saved, err := createBackup(workspace, plan, opts)
	if err != nil {
		t.Fatal("workspace copy", err)
	}
	if !probe.checked {
		t.Fatal("registered backup visit not exercised")
	}
	t.Log("PUBLISHED_BACKUP_WAKE_BLOCKED before_authorization=true")
	backup, all, err := selectBackup(dest, saved.BackupID)
	if err != nil {
		t.Fatal(err)
	}
	restored := dockerFileFixture + "/empty-restore"
	copier.workspace = restored
	copier.workspaceID = "restored"
	if err = ensureRuntimeLayout(stateDir(restored)); err != nil {
		t.Fatal(err)
	}
	release, check, err := acquireManagedRuntimeLock(t.Context(), restored)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if check() != nil {
		t.Fatal("restore lock")
	}
	if err = stopActiveDeployment(stateDir(workspace)); err != nil {
		t.Fatal("empty restore stop source", err)
	}
	// A Compose down cannot see dynamically created engines. Retire
	// only this disposable source's stopped containers under its own lock.
	source, _, err := (&workspaceManagedInstances{workspace: workspace}).loadManagedDeployment(t.Context(), backup.DeploymentID, false)
	if err != nil {
		t.Fatal("empty restore source deployment", err)
	}
	mod := source.reg["gopeed"]
	env := source.moduleEnv(mod.SourceDir)
	project, e := composeProjectName(mod.Name, env)
	if e != nil || source.ensureComposeProjectOwnerBounded(t.Context(), project) != nil {
		t.Fatal("empty restore source owner")
	}
	for i, r := range publishedOwners(t, workspace) {
		anchor := []string{fileAccessTestAnchor, multiHTTPAnchor}[i]
		intent, e := userinstance.FileIntent(mod.UserInstance, anchor, r.ID)
		if e != nil || r.Engine == nil {
			t.Fatal("empty restore source registration")
		}
		c, e := source.stoppedEngine(t.Context(), mod, env, intent.Service, r.Engine)
		if e != nil || c.ID != r.Engine.Container || verify() != nil {
			t.Fatal("empty restore source stopped engine", i, e)
		}
		if _, e = source.managedDockerOutput(t.Context(), env, "rm", c.ID); e != nil {
			t.Fatal("empty restore release source container", e)
		}
	}
	t.Log("SOURCE_ENGINES_RETIRED count=2")
	copier.authority = &consoleconfig.Config{HostActions: true, Workspaces: []consoleconfig.Workspace{{ID: "restored", Path: restored, RuntimeFileAccessRoot: userDataDir(restored)}}, ServiceAPI: &serviceauth.Config{Directory: "/fixture/http-credentials", Clients: []serviceauth.Client{{ID: "restored-downloads", Enabled: true, Grants: []serviceauth.Grant{{Permission: "runtime.instances.control", Workspace: "restored", Resources: []string{"gopeed"}}}}}}}
	if hermesFixture() {
		retireHermesSource(t, source, workspace, verify, &copier)
	}
	if _, err = restoreAndPublish(t.Context(), restored, dest, backup, all, false, &copier, filepath.Join(workspace, "publication-bundle/modules")); err != nil {
		t.Fatal("empty restore", err)
	}
	before := publishedOwners(t, workspace)
	home := filepath.Join(dataDir(restored), ".user-instances", "gopeed")
	reg, err := readInstanceRegistry(home, "gopeed")
	if err != nil || len(reg.People) != 2 {
		t.Fatal("restored registry", err)
	}
	for i, anchor := range []string{fileAccessTestAnchor, multiHTTPAnchor} {
		r := reg.People[anchor]
		if r.Stage != "directory" || r.Engine != nil || r.ID != before[i].ID || r.TokenDigest != before[i].TokenDigest {
			t.Fatal("restored registration")
		}
		token, e := userinstance.ReadToken(filepath.Join(home, "tokens"), "gopeed", anchor, r.ID)
		if e != nil || userinstance.TokenDigest(token) != r.TokenDigest {
			t.Fatal("restored token")
		}
		m, e := loadDeploymentManifest(deploymentArtifactDir(stateDir(restored), backup.DeploymentID))
		if e != nil {
			t.Fatal("restored manifest")
		}
		u := m.Modules["gopeed"].UserInstance
		if u == nil || u.Guard == nil {
			t.Fatal("missing frozen template")
		}
		verifyConfig := func() error { return checkRestoredConfig(restored, "gopeed", anchor, r.ID, token, u) }
		if verifyConfig() != nil {
			t.Fatal("restored configuration")
		}
		verifyRegistry := func() error { return resetRestoredInstances(restored, backup.DeploymentID) }
		for _, missing := range []struct {
			path  string
			check func() error
		}{
			{filepath.Join(home, "tokens", r.ID+".json"), verifyRegistry},
			{filepath.Join(home, "registry.json"), verifyRegistry},
			{instanceRoots(restored, "gopeed", r.ID)[1], verifyConfig},
		} {
			if os.Rename(missing.path, missing.path+".held") != nil {
				t.Fatal("hold restored material")
			}
			rejected := missing.check() != nil
			_, statErr := os.Lstat(missing.path)
			if !os.IsNotExist(statErr) || os.Rename(missing.path+".held", missing.path) != nil || !rejected || missing.check() != nil {
				t.Fatal("missing material reopened or not recoverable")
			}
		}
		t.Log("RESTORE_MISSING_MATERIAL_REJECTED registry token config")
	}
}
func verifyPublishedBackup(t *testing.T, workspace string) {
	t.Helper()
	before := publishedOwners(t, workspace)
	restored := dockerFileFixture + "/empty-restore"
	for _, r := range before {
		dir := instanceRoots(restored, "gopeed", r.ID)[0]
		files := 0
		err := filepath.WalkDir(dir, func(p string, entry os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			rel, e := filepath.Rel(restored, p)
			if e != nil {
				return e
			}
			src, e := os.ReadFile(filepath.Join(workspace, rel))
			body, readErr := os.ReadFile(p)
			if e != nil || readErr != nil || !bytes.Equal(src, body) {
				return errors.New("restored engine state differs")
			}
			if len(src) > 0 {
				files++
			}
			return nil
		})
		if err != nil || files == 0 {
			t.Fatal("restored private data", err)
		}
	}
	downloads := []string{"Home/alice/Downloads/origin-alice.bin", "Home/bob/Downloads/origin-bob.bin"}
	if publicTargetsFixture() {
		downloads = append(downloads, "CollectiveDownloads/Downloads/browser-public-alice.bin")
	}
	acl := func(path, attr string) []byte {
		buf := make([]byte, 65536)
		n, err := syscall.Getxattr(path, "system.posix_acl_"+attr, buf)
		if errors.Is(err, syscall.ENODATA) {
			return nil
		}
		if err != nil {
			t.Fatal("read ACL", err)
		}
		return buf[:n]
	}
	aclCount := 0
	for _, name := range downloads {
		relative := filepath.Join(gopeedFixtureData(), name)
		for _, sub := range []string{relative, filepath.Dir(relative)} {
			for _, attr := range []string{"access", "default"} {
				if attr == "default" && sub == relative {
					continue
				}
				original := acl(filepath.Join(workspace, sub), attr)
				if !bytes.Equal(original, acl(filepath.Join(restored, sub), attr)) {
					t.Fatal("restored ACL differs", name, attr)
				}
				if len(original) > 0 {
					aclCount++
				}
			}
		}
		original, e1 := os.Stat(filepath.Join(workspace, relative))
		result, e2 := os.Stat(filepath.Join(restored, relative))
		body, e3 := os.ReadFile(filepath.Join(restored, relative))
		if e1 != nil || e2 != nil || e3 != nil || os.SameFile(original, result) || result.Mode() != original.Mode() || result.Sys().(*syscall.Stat_t).Uid != original.Sys().(*syscall.Stat_t).Uid || result.Sys().(*syscall.Stat_t).Gid != original.Sys().(*syscall.Stat_t).Gid || !bytes.Equal(body, admissionContent()) {
			t.Fatal("restored download content or file identity")
		}
	}
	type claim struct {
		Anchor, Authority, Principal, Relative string
		UID, GID                               uint32
		Device, Inode                          uint64
	}
	read := func(base string) map[string]struct{ Claim claim } {
		var catalog struct {
			Homes map[string]struct{ Claim claim }
		}
		b, e := os.ReadFile(filepath.Join(base, gopeedFixtureClaims(), "homes.json"))
		if e != nil || json.Unmarshal(b, &catalog) != nil || len(catalog.Homes) != 2 {
			t.Fatal("read restored Samba records", e)
		}
		return catalog.Homes
	}
	original, after := read(workspace), read(restored)
	for anchor, home := range original {
		c := after[anchor].Claim
		if c.Anchor != anchor || c.Principal == "" || c.Authority == "" || (c.Relative != "Home/alice" && c.Relative != "Home/bob") {
			t.Fatal("missing Home owner")
		}
		info, e := os.Lstat(filepath.Join(restored, gopeedFixtureData(), c.Relative))
		if e != nil || !info.IsDir() {
			t.Fatal("restored Home")
		}
		st := info.Sys().(*syscall.Stat_t)
		if st.Uid != c.UID || st.Gid != c.GID || st.Ino != c.Inode || uint64(st.Dev) != c.Device || c == home.Claim {
			t.Fatal("stale Home identity")
		}
		c.Inode, c.Device = home.Claim.Inode, home.Claim.Device
		if c != home.Claim {
			t.Fatal("domain binding changed")
		}
	}
	t.Log("RESTORED_SAMBA_OWNERS verified=2")
	t.Logf("RESTORED_DOWNLOADS count=%d nonempty_acls=%d", len(downloads), aclCount)
	t.Log("WORKSPACE_COPY_RESTORE_VERIFIED registrations=2 private_data=true uid_gid=true old_engine_bindings_cleared=true")
}

func verifyPublishedPolicy(t *testing.T, workspace string, api *engineRuntime.Client) {
	t.Helper()
	rows, err := AdministerWorkspaceInstances(t.Context(), workspace, userinstance.AdminRequest{Action: "list"})
	if err != nil || len(rows) != 2 {
		t.Fatal("policy list", err)
	}
	owners := publishedOwners(t, workspace)
	for _, row := range rows {
		if row.Policy != "always" || row.ManualStop || row.State != "exited" || row.Access != "allowed" {
			t.Fatal("browser policy not persisted or unverifiable", row.State, row.Access)
		}
		if row.Owner == multiHTTPAnchor {
			if _, e := AdministerWorkspaceInstances(t.Context(), workspace, userinstance.AdminRequest{Action: "stop", Module: row.Module, Deployment: row.Deployment, Instance: row.Instance, Generation: row.Generation}); e != nil {
				t.Fatal("persist manual stop", e)
			}
		}
	}
	if _, err = fileInstallDocker(t.Context(), nil, "restart", "admission_gopeed"); err != nil {
		t.Fatal("restart gateway", err)
	}
	idle, err := api.Control(t.Context(), owners[1].ID, "inspect", "", 30)
	if err != nil || !idle.Stopped() {
		t.Fatal("manual stop lost", err)
	}
	adRecoveryWait(t, "unattended startup", 85*time.Second, func() bool {
		current, e := api.Control(t.Context(), owners[0].ID, "inspect", "", 30)
		other, e2 := api.Control(t.Context(), owners[1].ID, "inspect", "", 30)
		if e2 != nil || !other.Stopped() || other.Generation != idle.Generation {
			t.Fatal("manual stop lost during recovery", e2)
		}
		return e == nil && current.Ready()
	})
	after := publishedOwners(t, workspace)
	if !after[1].ManualStop || after[0].ManualStop || after[0].Policy != "always" || after[1].Policy != "always" {
		t.Fatal("bad policy recovery")
	}
	t.Log("RELEASE_POLICY_VERIFIED browser_actions=true controller_restart=true always_started=true manual_stop_retained=true")
}

// Observe payload at the isolated peer independently of Gopeed statistics.
func startPublishedSeed(t *testing.T, workspace, id, token string, index int) func() {
	t.Helper()
	ctx := t.Context()
	api := selectiveEngineClient(t, workspace, id, token)
	var limits struct {
		Upload int `json:"uploadSpeedLimit"`
	}
	limit := []int{1 << 20, 512 << 10}[index]
	if err := api.call(ctx, "GET", "config", nil, &limits); err != nil || limits.Upload != limit {
		t.Fatal("seed rate readback", limits.Upload, err)
	}
	dir, err := os.Open(filepath.Join(workspace, ".anas/runtime-state/shared/gopeed/communications", id))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	engine, err := native.New(fmt.Sprintf("/proc/self/fd/%d/api.sock", dir.Fd()), token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { engine.Close() })
	if err = engine.SetSeeding(ctx, native.SeedingSettings{Keep: true}); err != nil {
		t.Fatal("enable seed", err)
	}
	measure := os.Getenv("ANAS_RELEASE_BT_RATE") == "1" && index == 1
	const target = 128 << 10
	if measure {
		// Change the documented Module input, not the engine API. The runner
		// owns only this disposable fixture and restores the original input.
		path := filepath.Join(dataDir(workspace), "gopeed/controller/engine-rates.json")
		info, e := os.Lstat(path)
		if workspace != dockerFileFixture+"/workspace" || e != nil || !info.Mode().IsRegular() || info.Sys().(*syscall.Stat_t).Uid != 1000 || info.Mode().Perm() != 0600 {
			t.Fatal("unexpected test rate file")
		}
		raw, e := os.ReadFile(path)
		var policy map[string]json.RawMessage
		var users map[string]map[string]int
		if e != nil || json.Unmarshal(raw, &policy) != nil || json.Unmarshal(policy["users"], &users) != nil || users[multiHTTPAnchor]["download"] != 7<<20 {
			t.Fatal("unexpected initial download rate")
		}
		users[multiHTTPAnchor]["download"] = target
		policy["users"], _ = json.Marshal(users)
		next, _ := json.Marshal(policy)
		change := func(body []byte, want int) {
			f, e := os.CreateTemp(filepath.Dir(path), ".rate-test-*")
			if e != nil {
				t.Fatal(e)
			}
			defer os.Remove(f.Name())
			_, e = f.Write(body)
			if e != nil || f.Chown(1000, int(info.Sys().(*syscall.Stat_t).Gid)) != nil || f.Close() != nil || os.Rename(f.Name(), path) != nil {
				t.Fatal("publish test rates")
			}
			adRecoveryWait(t, "live rate readback", 10*time.Second, func() bool {
				var v struct {
					Download int `json:"downloadSpeedLimit"`
					Upload   int `json:"uploadSpeedLimit"`
				}
				return api.call(ctx, "GET", "config", nil, &v) == nil && v.Download == want && v.Upload == limit
			})
		}
		change(next, target)
		defer change(raw, 7<<20)
	}
	name := btFixtureNames[1-index]
	var task string
	request := map[string]any{"req": map[string]any{"url": btFixtureURLAt(name, false, "11.254.92.2")}, "opts": map[string]any{"path": "/downloads", "name": name}}
	if err = api.call(ctx, "POST", "tasks", request, &task); err != nil || !native.ValidSeedTaskID(task) {
		t.Fatal("seed task", err)
	}
	mixed := measure && os.Getenv("ANAS_RELEASE_MIXED_RATE") == "1"
	var first time.Time
	var httpID string
	var lastBT, lastHTTP int64
	var overlap bool
	adRecoveryWait(t, "release seed completion", 55*time.Second, func() bool {
		var state bandwidthTask
		if measure && first.IsZero() {
			b, _ := os.ReadFile(filepath.Join(btFixtureSourceRoot, "requests.jsonl"))
			if bytes.Contains(b, []byte(`"kind":"piece"`)) {
				first = time.Now()
				if mixed {
					req := map[string]any{"req": map[string]any{"url": formalHookSource + "mixed-http.bin"}, "opts": map[string]any{"name": "mixed-http.bin"}}
					if err := api.call(ctx, "POST", "tasks", req, &httpID); err != nil || httpID == "" {
						t.Fatal("mixed HTTP task", err)
					}
				}
			}
		}
		if api.call(ctx, "GET", "tasks/"+task, nil, &state) != nil {
			return false
		}
		if mixed {
			var web bandwidthTask
			if httpID == "" || api.call(ctx, "GET", "tasks/"+httpID, nil, &web) != nil {
				return false
			}
			bt, h := state.Progress.Downloaded, web.Progress.Downloaded
			if bt > lastBT && h > lastHTTP && bt < btFixtureSize && h < btFixtureSize {
				overlap = true
			}
			lastBT, lastHTTP = bt, h
			if web.Status != "done" {
				return false
			}
		}
		return state.Status == "done" && state.Uploading
	})
	if measure {
		elapsed := time.Since(first)
		size := btFixtureSize
		if mixed {
			body, e := os.ReadFile(filepath.Join(workspace, gopeedFixtureData()+"/Home/bob/Downloads/mixed-http.bin"))
			if e != nil || !bytes.Equal(body, bytes.Repeat([]byte("HTTP"), btFixtureSize/4)) || !overlap || lastBT != btFixtureSize || lastHTTP != btFixtureSize {
				t.Fatalf("mixed transfer overlap=%t bt=%d http=%d file=%v", overlap, lastBT, lastHTTP, e)
			}
			size += btFixtureSize
		}
		t.Logf("RELEASE_BT_RATE bytes=%d elapsed_ms=%d limit=%d mixed=%t overlap=%t", size, elapsed.Milliseconds(), target, mixed, overlap)
		// Allow one second of initial burst and one polling interval.
		expected := time.Duration(size) * time.Second / target
		if first.IsZero() || elapsed < expected-1500*time.Millisecond || elapsed > expected+6*time.Second {
			t.Fatal("download outside limit")
		}
	}
	path := filepath.Join(workspace, gopeedFixtureData()+"/Home", []string{"alice", "bob"}[index], "Downloads", name)
	verify := func() {
		body, e := os.ReadFile(path)
		info, e2 := os.Stat(path)
		if e != nil || e2 != nil || !bytes.Equal(body, btFixtureContent(name)) || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != publishedBinding(t, workspace, index).Result.Identity.UID {
			t.Fatal("seed file")
		}
	}
	verify()
	return func() {
		if err := engine.StopSeed(ctx, task); err != nil {
			t.Fatal("stop seed", err)
		}
		verify()
	}
}

func verifyPublishedSeed(t *testing.T, workspace, id, token string) int {
	t.Helper()
	const limit = 512 << 10
	stop := startPublishedSeed(t, workspace, id, token, 1)
	if os.WriteFile(filepath.Join(btFixtureSourceRoot, "leech"), nil, 0600) != nil {
		t.Fatal("enable peer")
	}
	var initial int
	adRecoveryWait(t, "verified seed warmup", 60*time.Second, func() bool {
		var ok bool
		initial, ok = seedingReceivedBytes()
		return ok && initial >= 2*limit
	})
	start := time.Now()
	time.Sleep(12 * time.Second)
	end, ok := seedingReceivedBytes()
	elapsed := time.Since(start)
	rate := int(float64(end-initial) / elapsed.Seconds())
	t.Logf("RELEASE_SEED verified_bytes=%d elapsed_ms=%d bps=%d limit=%d", end-initial, elapsed.Milliseconds(), rate, limit)
	if !ok || rate < limit*8/10 || rate > limit*105/100 {
		t.Fatal("seed throughput outside limits")
	}
	stop()
	time.Sleep(time.Second)
	n, ok := seedingReceivedBytes()
	time.Sleep(3 * time.Second)
	if next, valid := seedingReceivedBytes(); !ok || !valid || next != n {
		t.Fatal("upload continued after stop")
	}
	return rate
}

const dualUploadBudget = 960 << 10

func verifyDualSeed(t *testing.T, workspace string, ids, tokens []string) int64 {
	t.Helper()
	stopAlice := startPublishedSeed(t, workspace, ids[0], tokens[0], 0)
	stopBob := startPublishedSeed(t, workspace, ids[1], tokens[1], 1)
	clients := [2]bandwidthAPI{}
	for i := range clients {
		clients[i] = selectiveEngineClient(t, workspace, ids[i], tokens[i])
	}
	limits := func() (v [2]int) {
		for i, api := range clients {
			var config struct {
				Upload int `json:"uploadSpeedLimit"`
			}
			if api.call(t.Context(), "GET", "config", nil, &config) != nil || config.Upload <= 0 || config.Upload > (1<<20)>>i {
				t.Fatal("invalid upload limit", i)
			}
			v[i] = config.Upload
		}
		return
	}
	count := func() (v [2]int) {
		body, err := os.ReadFile(filepath.Join(btFixtureSourceRoot, "requests.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range bytes.Split(body, []byte{'\n'}) {
			if len(line) == 0 {
				continue
			}
			var r struct {
				Kind, File string
				Length     int
			}
			if json.Unmarshal(line, &r) != nil || r.Kind == "invalid-upload" {
				t.Fatal("invalid peer evidence")
			}
			if r.Kind != "received-upload" {
				continue
			}
			if r.Length != 16384 {
				t.Fatal("invalid peer block")
			}
			switch r.File {
			case btFixtureNames[1]:
				v[0] += r.Length
			case btFixtureNames[0]:
				v[1] += r.Length
			default:
				t.Fatal("unknown upload")
			}
		}
		return
	}
	if os.WriteFile(filepath.Join(btFixtureSourceRoot, "leech"), nil, 0600) != nil {
		t.Fatal("enable peer")
	}
	var previous [2]int
	adRecoveryWait(t, "both uploaders", 60*time.Second, func() bool { previous = count(); return previous[0] > 0 && previous[1] > 0 })
	start := time.Now()
	last := start
	stable := 0
	peak := 0
	var converged int64
	for time.Since(start) < 22*time.Second {
		time.Sleep(2 * time.Second)
		current := count()
		now := time.Now()
		d0, d1 := current[0]-previous[0], current[1]-previous[1]
		speed := int(float64(d0+d1) / now.Sub(last).Seconds())
		peak = max(peak, speed)
		applied := limits()
		t.Logf("DUAL_SEED ms=%d bytes=%d,%d bps=%d limits=%d,%d", now.Sub(start).Milliseconds(), d0, d1, speed, applied[0], applied[1])
		if d0 > 0 && d1 > 0 && speed >= dualUploadBudget*7/10 && speed <= dualUploadBudget*12/10 && applied[0] < 1<<20 {
			stable++
			if stable >= 3 {
				converged = now.Sub(start).Milliseconds()
				break
			}
		} else {
			stable = 0
		}
		previous, last = current, now
	}
	if peak <= dualUploadBudget*11/10 || converged <= 0 || converged > 20000 {
		t.Fatal("missing dual upload convergence", peak, converged)
	}
	stopAlice()
	stopBob()
	adRecoveryWait(t, "personal upload restoration", 15*time.Second, func() bool { return limits() == [2]int{1 << 20, 512 << 10} })
	t.Logf("DUAL_SEED_VERIFIED peak=%d convergence_ms=%d restored=true", peak, converged)
	return converged
}

// Use the same service credential, subject and deployment across role changes.
func verifyPublishedAdministrator(t *testing.T, workspace string, client *http.Client) {
	t.Helper()
	token, e := os.ReadFile("/fixture/http-credentials/downloads/token")
	state, err := loadActiveState(stateDir(workspace))
	if e != nil || err != nil || os.Geteuid() != 0 || workspace != dockerFileFixture+"/workspace" || !publicReleaseFixture() {
		t.Fatal("wrong administrator test scope")
	}
	body, _ := json.Marshal(map[string]string{"deployment": state.ActiveDeployment, "anchor": multiHTTPAnchor})
	probe := func() int {
		req, e := http.NewRequestWithContext(t.Context(), "POST", httpFixtureAPI+"/api/v1/service/workspaces/main/applications/gopeed/instances/administrator", bytes.NewReader(body))
		if e != nil {
			return 0
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
		res, e := client.Do(req)
		if e != nil {
			return 0
		}
		defer res.Body.Close()
		raw, e := io.ReadAll(io.LimitReader(res.Body, 1024))
		if e != nil || res.StatusCode == 200 && strings.TrimSpace(string(raw)) != `{"allowed":true}` {
			return 0
		}
		return res.StatusCode
	}
	group := func(action, name string) {
		adDocker(t, "exec", adFixtureDC, "samba-tool", "group", action, name, "bob")
	}
	owners := publishedOwners(t, workspace)
	usage := func(i int, want int) {
		q, _ := json.Marshal(userinstance.UsageRequest{Anchor: multiHTTPAnchor, Deployment: state.ActiveDeployment, Instance: owners[i].ID})
		req, e := http.NewRequestWithContext(t.Context(), "POST", httpFixtureAPI+"/api/v1/service/workspaces/main/applications/gopeed/instances/usage", bytes.NewReader(q))
		if e != nil {
			t.Fatal("usage request")
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
		started := time.Now()
		res, e := client.Do(req)
		if e != nil {
			t.Fatalf("usage transport owner=%d elapsed_ms=%d error=%T timeout=%t", i, time.Since(started).Milliseconds(), errors.Unwrap(e), errors.Is(e, context.DeadlineExceeded))
		}
		defer res.Body.Close()
		data, e := io.ReadAll(io.LimitReader(res.Body, 1024))
		t.Logf("HOME_USAGE owner=%d status=%d", i, res.StatusCode)
		if e != nil || res.StatusCode != want {
			t.Fatal("unexpected Home access", i, res.StatusCode)
		}
		if want == 200 {
			var expected userinstance.HomeUsage
			if gopeedHomeFixture() {
				expected = gopeedHomeReading(t, workspace, i, false)
			}
			var got userinstance.HomeUsage
			if json.Unmarshal(data, &got) != nil || got != expected || !bytes.Contains(data, []byte(`"known":`)) {
				t.Fatal("unreliable usage published")
			}
		} else if bytes.Contains(data, []byte("used_bytes")) {
			t.Fatal("unauthorized Home usage")
		}
	}
	group("addmembers", "APP_all")
	usage(1, 200)
	usage(0, 403)
	before := probe()
	group("addmembers", "Admins")
	granted := probe()
	usage(0, 200)
	group("removemembers", "Admins")
	revoked := probe()
	usage(0, 403)
	group("removemembers", "APP_all")
	t.Logf("ADMIN_CURRENT_ROLE app_all=%d admin=%d revoked=%d", before, granted, revoked)
	if before != 403 || granted != 200 || revoked != 403 {
		t.Error("administrator membership not enforced")
	}
}

func copyTaskAction(t *testing.T, c bandwidthAPI, id, action string) {
	t.Helper()
	if id == "" || strings.ContainsAny(id, "/?#%") || (action != "pause" && action != "continue") {
		t.Fatal("unexpected task action")
	}
	req, err := http.NewRequestWithContext(t.Context(), "PUT", "http://gopeed.invalid/api/v1/tasks/"+id+"/"+action, nil)
	if err != nil {
		t.Fatal("task action request")
	}
	req.Header.Set("X-Api-Token", c.token)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal("task action transport")
	}
	defer res.Body.Close()
	var result struct{ Code *int }
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&result) != nil || result.Code == nil || *result.Code != 0 {
		t.Fatal("task action refused", action, res.StatusCode)
	}
}

func pauseCopyDownload(t *testing.T, c bandwidthAPI) string {
	var id string
	req := map[string]any{"req": map[string]any{"url": formalHookSource + "partial-active.bin"}, "opts": map[string]any{"name": "partial-active.bin"}}
	if c.call(t.Context(), "POST", "tasks", req, &id) != nil || id == "" {
		t.Fatal("create restore probe")
	}
	wait := func(status string) {
		adRecoveryWait(t, "partial before copy "+status, 25*time.Second, func() bool {
			var task bandwidthTask
			return c.call(t.Context(), "GET", "tasks/"+id, nil, &task) == nil && task.ID == id && task.Status == status && task.Progress.Downloaded > 0 && task.Progress.Downloaded < partialFileSize
		})
	}
	wait("running")
	copyTaskAction(t, c, id, "pause")
	wait("pause")
	t.Log("COPY_PARTIAL_PAUSED")
	return id
}

func resumeCopyDownload(t *testing.T, c bandwidthAPI, id, workspace string) {
	var task bandwidthTask
	if c.call(t.Context(), "GET", "tasks/"+id, nil, &task) != nil || task.ID != id || task.Status != "pause" || task.Progress.Downloaded <= 0 || task.Progress.Downloaded >= partialFileSize {
		t.Fatal("lost paused download or progress", task.Status, task.Progress.Downloaded)
	}
	if os.WriteFile(filepath.Join(partialSourceRoot, "release"), nil, 0600) != nil {
		t.Fatal("release partial source")
	}
	copyTaskAction(t, c, id, "continue")
	adRecoveryWait(t, "restored HTTP completion", 40*time.Second, func() bool {
		var done bandwidthTask
		return c.call(t.Context(), "GET", "tasks/"+id, nil, &done) == nil && done.ID == id && done.Status == "done" && done.Progress.Downloaded == partialFileSize
	})
	body, e := os.ReadFile(filepath.Join(workspace, gopeedFixtureData(), "Home/alice/Downloads/partial-active.bin"))
	if e != nil || !bytes.Equal(body, partialSourceContent()) || !partialResumeObserved(partialSourceRoot) {
		t.Fatal("missing nonzero Range or wrong restored bytes", e)
	}
	t.Logf("RESTORED_HTTP_RESUME paused_bytes=%d completed=%d nonzero_range=true", task.Progress.Downloaded, partialFileSize)
}
