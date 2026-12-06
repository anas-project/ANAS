//go:build linux

package runner

// TEST_CASES: GPD-T-025
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/compose"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

func applyPreflightFixture() bool { return os.Getenv("ANAS_GOPEED_APPLY_PREFLIGHT") == "1" }

func TestGopeedInstalledApplyPreflight(t *testing.T) {
	if !applyPreflightFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("fresh isolated native apply-preflight guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

type applyPreflightCheckpoint struct {
	Sequence int    `json:"sequence"`
	Mode     string `json:"mode"`
	Code     string `json:"code,omitempty"`
	Passed   bool   `json:"passed"`
}

// The ready candidate is a fixed test input, not a claim that materialization
// or selective policy publication is complete. The actual CLI Apply service
// must refuse this candidate before it can snapshot or tear down the Module.
func serviceGopeedApplyPreflight(t *testing.T, workspace string, sequence *int) {
	t.Helper()
	if !applyPreflightFixture() || os.Geteuid() != 1000 || workspace != dockerFileFixture+"/workspace" {
		t.Fatal("unexpected isolated apply coordinator")
	}
	body, err := os.ReadFile(filepath.Join(workspace, "apply-preflight-request.json"))
	if os.IsNotExist(err) {
		return
	}
	var r applyPreflightCheckpoint
	if err != nil || len(body) > 1024 || json.Unmarshal(body, &r) != nil || r.Sequence < 1 || r.Sequence > 3 || r.Code != "" || r.Passed {
		t.Fatal("invalid fixed apply checkpoint")
	}
	if r.Sequence == *sequence {
		return
	}
	if r.Sequence != *sequence+1 || r.Mode != "apply-running" && r.Mode != "check-stopped" {
		t.Fatal("unexpected apply checkpoint")
	}
	base := stateDir(workspace)
	currentRoot := deploymentArtifactDir(base, "dep-admission")
	candidateRoot := deploymentArtifactDir(base, "dep-apply-preflight")
	current, err := loadDeploymentManifest(currentRoot)
	if err != nil {
		t.Fatal(err)
	}
	if *sequence == 0 {
		if _, err := copyDeploymentTree(currentRoot, candidateRoot); err != nil {
			t.Fatal("new fixed candidate", err)
		}
		target, err := loadDeploymentManifest(currentRoot)
		if err != nil {
			t.Fatal(err)
		}
		target.ID = "dep-apply-preflight"
		mod := target.Modules["gopeed"]
		mod.ArtifactDeployment = target.ID
		mod.RuntimeLimits = mod.RuntimeLimits.Clone()
		mod.RuntimeLimits.MinFreeBytes /= 2
		limits, _ := json.Marshal(mod.RuntimeLimits)
		dir := filepath.Join(candidateRoot, "modules/gopeed")
		if err := os.WriteFile(filepath.Join(dir, "runtime-limits-candidate.json"), limits, 0600); err != nil {
			t.Fatal(err)
		}
		mod.RenderDigest, err = normalizedModuleDigest(dir, candidateRoot)
		if err != nil {
			t.Fatal(err)
		}
		target.Modules["gopeed"] = mod
		if writeYAMLAtomic(filepath.Join(candidateRoot, "deployment.yml"), target, 0600) != nil || saveDeploymentState(base, deploymentState{ID: target.ID, Status: "ready"}) != nil {
			t.Fatal("fixed ready candidate")
		}
	}
	activeBefore, err := os.ReadFile(activeStatePath(base))
	if err != nil {
		t.Fatal(err)
	}
	manifestBefore, err := os.ReadFile(filepath.Join(currentRoot, "deployment.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Mode == "apply-running" {
		_, err = newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), "", nil).Apply(t.Context(), application.ApplyRequest{DeploymentID: "dep-apply-preflight", Confirmed: true, Snapshot: true, AllowRisky: true})
		problem, ok := application.ErrorOf(err)
		if !ok || problem.Code != "managed_instances_running" {
			t.Fatal("real apply did not reject before mutation", err)
		}
		r.Code, r.Passed = problem.Code, true
	} else {
		unlock, check, err := acquireManagedRuntimeLock(t.Context(), workspace)
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer unlock()
			if check() != nil {
				t.Fatal("preflight scope changed")
			}
			a, _, _, err := loadDeploymentApp(base, current.ID, compose.CLI{Bin: []string{"/usr/local/bin/docker", "--host", "unix:///run/docker.sock", "compose"}})
			if err != nil {
				t.Fatal(err)
			}
			a.commandContext = t.Context()
			a.restrictedProcessEnvironment = true
			target, err := loadDeploymentManifest(candidateRoot)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.requireManagedApplyStopped(current, target, false); err != nil {
				t.Fatal("both actually stopped failed preflight", err)
			}
			r.Passed = true
		}()
	}
	activeAfter, e := os.ReadFile(activeStatePath(base))
	manifestAfter, e2 := os.ReadFile(filepath.Join(currentRoot, "deployment.yml"))
	state, e3 := loadDeploymentState(base, "dep-apply-preflight")
	if e != nil || e2 != nil || e3 != nil || !bytes.Equal(activeBefore, activeAfter) || !bytes.Equal(manifestBefore, manifestAfter) || state.Status != "ready" {
		t.Fatal("preflight changed frozen/active state")
	}
	body, _ = json.Marshal(r)
	if writeFileAtomic(filepath.Join(workspace, "apply-preflight-response.json"), body, 0600) != nil {
		t.Fatal("fixed checkpoint response")
	}
	*sequence = r.Sequence
}

func exerciseGopeedApplyPreflight(t *testing.T, workspace string, api *engineRuntime.Client) {
	t.Helper()
	if !applyPreflightFixture() || os.Geteuid() != 0 || workspace != dockerFileFixture+"/workspace" {
		t.Fatal("unexpected isolated preflight observer")
	}
	proof := map[string]any{"scope": "real CLI Apply refusal against a prepared fixed candidate; stopped check is not full successful activation or plan/apply publication"}
	t.Cleanup(func() {
		raw, _ := json.MarshalIndent(proof, "", "  ")
		_ = os.WriteFile("/fixture/logs/apply-preflight.json", raw, 0600)
	})
	docker := func(args ...string) []byte {
		t.Helper()
		body, err := fileInstallDocker(t.Context(), nil, args...)
		if err != nil {
			t.Fatal("exact guest Docker observation", err)
		}
		return body
	}
	var containers [2]string
	for i, service := range []string{httpFixtureEngine, multiHTTPEngine} {
		containers[i] = strings.TrimSpace(string(docker("ps", "-a", "--no-trunc", "--filter", "label=com.docker.compose.project=admission_gopeed", "--filter", "label=com.docker.compose.service="+service, "--format", "{{.ID}}")))
		if !managedContainerID.MatchString(containers[i]) {
			t.Fatal("ambiguous original engine")
		}
	}
	// Status includes elapsed wall time, so use stable kernel-backed fields for
	// mutation evidence, not Docker's human-readable running duration.
	snapshot := func() map[string]string {
		t.Helper()
		result := map[string]string{}
		ids := strings.Fields(string(docker("ps", "-a", "--no-trunc", "--filter", "label=com.docker.compose.project=admission_gopeed", "--format", "{{.ID}}")))
		if len(ids) != 4 {
			t.Fatal("unexpected original project objects", len(ids))
		}
		for _, id := range ids {
			if !managedContainerID.MatchString(id) {
				t.Fatal("invalid original object")
			}
			result[id] = strings.TrimSpace(string(docker("inspect", "--format", "{{.Id}} {{.State.Status}} {{.State.Pid}} {{.State.StartedAt}} {{.RestartCount}}", id)))
		}
		return result
	}
	same := func(before map[string]string) {
		t.Helper()
		after := snapshot()
		if len(before) != len(after) {
			t.Fatal("apply changed project membership")
		}
		for k, v := range before {
			if after[k] != v {
				t.Fatal("rejected apply changed an original runtime object")
			}
		}
	}
	var ui struct{ Tasks []struct{ Person, ID string } }
	raw, err := os.ReadFile("/fixture/iam-ui-browser-result.json")
	if err != nil || json.Unmarshal(raw, &ui) != nil || len(ui.Tasks) != 2 {
		t.Fatal("original browser tasks unavailable")
	}
	checkTask := func(index int) {
		t.Helper()
		id, token, person := httpFixtureInstance, admissionToken, "alice"
		if index == 1 {
			id, token, person = multiHTTPInstance, multiHTTPToken, "bob"
		}
		task := ""
		for _, v := range ui.Tasks {
			if v.Person == person {
				task = v.ID
			}
		}
		if task == "" {
			t.Fatal("missing original task")
		}
		dir, err := os.Open(filepath.Join(workspace, ".anas/runtime-state/shared/gopeed/communications", id))
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		socket := fmt.Sprintf("/proc/self/fd/%d/api.sock", dir.Fd())
		transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", socket)
		}}
		defer transport.CloseIdleConnections()
		client := bandwidthAPI{http: &http.Client{Transport: transport, Timeout: 5 * time.Second}, token: token}
		var taskState bandwidthTask
		if client.call(t.Context(), "GET", "tasks/"+task, nil, &taskState) != nil || taskState.ID != task || taskState.Status != "done" || taskState.Progress.Downloaded != int64(len(admissionContent())) {
			t.Fatal("original task changed after refused apply")
		}
	}
	type retainedFile struct {
		info os.FileInfo
		body []byte
	}
	files := map[string]retainedFile{}
	for _, v := range []struct{ user, name string }{{"alice", "admission.bin"}, {"bob", "bob-ui.bin"}} {
		path := filepath.Join(workspace, "userdata/sample_files/Home", v.user, "Downloads", v.name)
		info, e := os.Stat(path)
		body, e2 := os.ReadFile(path)
		if e != nil || e2 != nil || !bytes.Equal(body, admissionContent()) || info.Mode().Perm() != 0600 {
			t.Fatal("original file evidence unavailable")
		}
		files[path] = retainedFile{info, body}
	}
	sequence := 0
	step := func(mode string) {
		t.Helper()
		sequence++
		request := applyPreflightCheckpoint{Sequence: sequence, Mode: mode}
		raw, _ := json.Marshal(request)
		if writeFileAtomic(filepath.Join(workspace, "apply-preflight-request.json"), raw, 0644) != nil {
			t.Fatal("checkpoint request")
		}
		adRecoveryWait(t, "real apply preflight response", 65*time.Second, func() bool {
			raw, e := os.ReadFile(filepath.Join(workspace, "apply-preflight-response.json"))
			if os.IsNotExist(e) {
				return false
			}
			var result applyPreflightCheckpoint
			if e != nil || json.Unmarshal(raw, &result) != nil {
				t.Fatal("invalid preflight response")
			}
			if result.Sequence < sequence {
				return false
			}
			if result.Sequence != sequence || result.Mode != mode || !result.Passed || mode == "apply-running" && result.Code != "managed_instances_running" || mode == "check-stopped" && result.Code != "" {
				t.Fatal("unexpected preflight result", result)
			}
			return true
		})
	}
	before := snapshot()
	step("apply-running")
	same(before)
	checkTask(0)
	checkTask(1)
	proof["both_active_apply_refused"] = true
	stop := func(id string) {
		t.Helper()
		v, e := api.Control(t.Context(), id, "inspect", "", 30)
		if e != nil || !v.Ready() {
			t.Fatal("original engine unavailable", e)
		}
		stopped, e := api.Control(t.Context(), id, "stop", v.Generation, 30)
		if e != nil || !stopped.Stopped() {
			t.Fatal("explicit managed stop", e)
		}
	}
	stop(httpFixtureInstance)
	before = snapshot()
	step("apply-running")
	same(before)
	checkTask(1)
	proof["only_other_user_active_apply_refused"] = true
	stop(multiHTTPInstance)
	before = snapshot()
	step("check-stopped")
	same(before)
	proof["explicitly_stopped_preflight_passed"] = true
	for path, saved := range files {
		info, e := os.Stat(path)
		body, e2 := os.ReadFile(path)
		if e != nil || e2 != nil || !os.SameFile(saved.info, info) || info.Mode() != saved.info.Mode() || info.Sys().(*syscall.Stat_t).Uid != saved.info.Sys().(*syscall.Stat_t).Uid || info.Sys().(*syscall.Stat_t).Gid != saved.info.Sys().(*syscall.Stat_t).Gid || !bytes.Equal(saved.body, body) {
			t.Fatal("preflight changed original file")
		}
	}
	proof["original_tasks_and_files_retained"], proof["candidate_not_activated"], proof["passed"] = true, true, true
	t.Log("REAL_MANAGED_APPLY_PREFLIGHT_VERIFIED active_refusals=2 stopped_check=true original_tasks=true files_retained=true candidate_not_activated=true")
}
