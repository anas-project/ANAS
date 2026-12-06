//go:build linux

package runner

// TEST_CASES: GPD-T-026
import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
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
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/jobexecutor"
	"github.com/anas-project/ANAS/internal/modulestore"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	gopeedconfig "github.com/anas-project/ANAS/modules/gopeed/config"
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
		if seed.ProviderRoot != filepath.Join(workspace, "userdata/sample_files") {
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
			seed.ProviderRoot = filepath.Join(workspace, "userdata/sample_files")
			manifest["logic"].(map[string]any)["hook"].(map[string]any)["phases"] = []string{"validate", "calculate", "render_env", "runtime_restore", "after_start"}
			manifest["config"] = map[string]any{"exports": []string{fileAccessProviderRootEnv}}
			manifest["contracts"] = map[string]any{"provides": []any{map[string]any{"name": fileaccess.Contract, "version": fileaccess.Version, "interface": fileaccess.Interface, "implementation": "provider.yml"}}}
			operations := map[string]any{}
			for _, action := range []string{"ensure", "inspect", "revoke"} {
				operations[action] = map[string]any{"runtime": "compose_exec", "service": "files", "command": []string{"/usr/local/bin/anas-samba-file-access", action}}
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

func serviceGopeedPublication(t *testing.T, workspace string, last *gopeedPublishCheckpoint, queue *jobexecutor.HostActionService, store *consolejobs.Store) {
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
	if selectiveApplyFixture() {
		maxSequence = 8
	}
	if err != nil || len(body) > 1024 || json.Unmarshal(body, &request) != nil || request.Sequence < 1 || request.Sequence > maxSequence || request.Passed || request.Deployment != "" {
		t.Fatal("invalid publication checkpoint")
	}
	if request.Sequence == last.Sequence {
		return
	}
	if request.Sequence != last.Sequence+1 || (request.Mode != "publish" && request.Mode != "prepare" && !(selectiveApplyFixture() && request.Sequence == 5 && request.Mode == "reject")) {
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
	if request.Mode == "publish" || request.Mode == "reject" {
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
		if selectiveApplyFixture() && request.Sequence == 5 {
			users := map[string]gopeedconfig.User{"alice": {Anchor: fileAccessTestAnchor, Enabled: true}, "bob": {Anchor: multiHTTPAnchor, Enabled: true}}
			memory, quota := int64(192<<20), int64(1<<30)
			alice := users["alice"]
			alice.Overrides.MemoryLimitBytes = &memory
			alice.Overrides.StorageQuotaBytes = &quota
			users["alice"] = alice
			raw, _ := json.Marshal(users)
			if err := runConfig([]string{"set", "gopeed.users", string(raw), "--defer", "-w", workspace, "--root", bundle}, false); err != nil {
				t.Fatal("personal configuration transaction", err)
			}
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
		if err != nil || m.Modules["gopeed"].RuntimeLimits == nil {
			t.Fatal("materialized policy missing", err)
		}
		want := int64(4194304)
		if request.Sequence >= 3 {
			want = 1048576
		}
		if m.Modules["gopeed"].RuntimeLimits.MinFreeBytes != want {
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
		info, err := os.Stat(filepath.Join(deploymentArtifactDir(base, result.DeploymentID), "modules/gopeed/runtime-limits.json"))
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
		c, err := a.observeManagedContainer(t.Context(), mod, env, project, httpFixtureEngine)
		if err != nil || c.PID != 0 || c.State != "created" {
			t.Fatal("activation started an engine", err)
		}
		digest, _ := m.Modules["gopeed"].RuntimeLimits.Digest()
		p := hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: "main", DeploymentID: active.ActiveDeployment, Module: "gopeed", Instance: httpFixtureInstance, Generation: c.generation(), LimitsDigest: digest}
		// Apply has returned and released the lifecycle lock. The administrator
		// action retains its own lock and audit; no nested privileged bypass.
		job, err := queue.InvokeRuntimeLimits(t.Context(), "fixture-owner", "main", hostaction.ActionRuntimePrepare, p, fmt.Sprintf("publication-%d", request.Sequence))
		if err != nil {
			t.Fatal("publication pool job", err)
		}
		waitAdmissionJob(t, store, job.Job.ID, true)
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
	proof := map[string]any{"scope": "real Config/Plan/materialize/seal/Apply and administrator prepare; fixed transport/renderer bundle, not release Module packaging, administrator Web or selective per-user apply"}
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
		path := filepath.Join(workspace, "userdata/sample_files/Home", names[i], "Downloads", name)
		info, err := os.Stat(path)
		body, readErr := os.ReadFile(path)
		if err != nil || readErr != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("original file evidence")
		}
		files[path] = retained{info, body}
	}
	claimPath := filepath.Join(workspace, "provider-state/homes.json")
	claimInfo, err := os.Stat(claimPath)
	claimBody, claimErr := os.ReadFile(claimPath)
	if err != nil || claimErr != nil || claimInfo.Mode().Perm() != 0600 || claimInfo.Sys().(*syscall.Stat_t).Uid != 0 || len(claimBody) == 0 {
		t.Fatal("persistent Provider ownership witness missing")
	}
	retainResourceRecords := func() func() {
		t.Helper()
		records := map[string]retained{}
		resources := []string{"downloads", "downloads_bob"}
		if formalHookFixture() {
			active, err := loadActiveState(stateDir(workspace))
			if err != nil {
				t.Fatal(err)
			}
			if active.ActiveDeployment != "dep-admission" {
				resources = []string{"downloads_" + strings.TrimPrefix(httpFixtureInstance, "u-"), "downloads_" + strings.TrimPrefix(multiHTTPInstance, "u-")}
			}
		}
		for _, resource := range resources {
			path := filepath.Join(workspace, ".anas/state/resources", "gopeed."+resource+".yml")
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
		adRecoveryWait(t, "publication owner response", 130*time.Second, func() bool {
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
	var generations []map[string]any
	var providerBefore string
	for round := 0; round < 2; round++ {
		id := step("publish")
		if publicTargetsFixture() && round == 0 {
			// The new authorized shared purpose appends one record to homes.json.
			// Verify all old Home claims exactly, then require the combined journal
			// to retain this same object and bytes through runtime and rate update.
			info, e := os.Stat(claimPath)
			body, readErr := os.ReadFile(claimPath)
			set, setErr := fileaccess.ReadRuntimeConfiguration(filepath.Join(workspace, "data/gopeed/configs", httpFixtureInstance, "runtime-binding.json"))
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
		if formalHookFixture() {
			verifyFormalGopeedArtifact(t, workspace, id)
		}
		checkResourceRecords := retainResourceRecords()
		api, err := engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: httpFixtureAPI, Workspace: "main", DeploymentID: id, TokenFile: "/fixture/http-credentials/downloads/token", HTTPClient: httpClient})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := previous.Control(t.Context(), ids[0], "inspect", "", 30); err == nil {
			t.Fatal("old deployment still authorized")
		}
		var stopped [2]engineRuntime.Result
		for i, instance := range ids {
			stopped[i], err = api.Control(t.Context(), instance, "inspect", "", 30)
			if err != nil || stopped[i].State != "created" {
				t.Fatal("apply implicitly started payload", err)
			}
			if round == 1 {
				if _, err := api.Control(t.Context(), instance, "start", stopped[i].Generation, 30); err == nil {
					t.Fatal("old pool admitted changed limits")
				}
				after, err := api.Control(t.Context(), instance, "inspect", "", 30)
				if err != nil || after.Generation != stopped[i].Generation || !after.Stopped() {
					t.Fatal("refused new start mutated payload")
				}
			}
		}
		if step("prepare") != id {
			t.Fatal("preparation changed deployment")
		}
		for i, instance := range ids {
			v, err := api.Control(t.Context(), instance, "start", stopped[i].Generation, 30)
			if err != nil || !v.Ready() {
				t.Fatal("published engine not admitted", err)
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
			token := admissionToken
			if i == 1 {
				token = multiHTTPToken
			}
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
			path := filepath.Join(workspace, "userdata/sample_files/Home", names[i], "Downloads", name)
			info, err := os.Stat(path)
			body, e := os.ReadFile(path)
			binding := actualADBinding(t, workspace, instance)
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
			t.Fatal("unrelated Provider restarted on rate-only apply")
		}
		manifestBody, _ := os.ReadFile(filepath.Join(deploymentArtifactDir(stateDir(workspace), id), "deployment.yml"))
		generations = append(generations, map[string]any{"round": round, "deployment": id, "manifest_sha256": fmt.Sprintf("%x", sha256.Sum256(manifestBody)), "sealed": true, "prepared": true, "original_tasks": true, "new_downloads": true})
		if formalOriginFixture() && round == 1 {
			stop(api)
			exercisePublishedOrigin(t, workspace, api)
			proof["published_origin_login"] = true
		}
		if releaseStackFixture() {
			verifyReleaseStackArtifacts(t, workspace, id)
			if round == 1 {
				stop(api)
				exerciseReleaseStackOrigin(t, workspace, api)
				proof["release_stack_origin"] = true
			}
		}
		if !selectiveApplyFixture() || round == 0 {
			stop(api)
		}
		checkResourceRecords()
		previous = api
	}
	if selectiveApplyFixture() {
		exerciseSelectiveGopeedApply(t, workspace, previous, step)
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
	if formalHookFixture() {
		proof["formal_module_and_hook_unchanged"], proof["formal_gateway_healthy"] = true, true
	}
	proof["root_runtime_verification_did_not_rewrite_owner_records"] = true
	proof["generations"], proof["retained_files"], proof["provider_unchanged_on_rate_update"], proof["passed"] = generations, len(files), true, true
	t.Log("REAL_SEALED_PUBLICATION_VERIFIED generations=2 current_prepare=true old_deployment_refused=true old_pool_refused=true original_tasks=true files_retained=true")
}
