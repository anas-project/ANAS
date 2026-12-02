package runner

// TEST_CASES: GPD-T-025
import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/modulestore"
)

func managedApplyFixture(t *testing.T) (string, *app, *deploymentManifest, *deploymentManifest) {
	t.Helper()
	workspace := newWorkspace(t)
	base := stateDir(workspace)
	var registry deployment.ManagedInstances
	if json.Unmarshal([]byte(managedRegistry), &registry) != nil {
		t.Fatal("invalid fixed registry")
	}
	manifests := []*deploymentManifest{}
	for _, id := range []string{"dep-before", "dep-candidate"} {
		dir := filepath.Join(deploymentArtifactDir(base, id), "modules", "demo")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		body := managedCompose
		if id == "dep-candidate" {
			body = strings.Replace(body, "  engine_a:\n", "  engine_a:\n    mem_limit: 268435456\n", 1)
		}
		for name, content := range map[string]string{"docker-compose.yml": body, ".env": "CONTAINER_PREFIX=anas_test_\n"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
		digest, err := normalizedModuleDigest(dir, deploymentArtifactDir(base, id))
		if err != nil {
			t.Fatal(err)
		}
		m := &deploymentManifest{APIVersion: deployment.ManagedInstancesManifestAPIVersion, ID: id, ModuleOrder: []string{"demo"},
			Modules: map[string]deploymentModule{"demo": {Name: "demo", Version: "1.0.0", Revision: 1, RuntimeType: "compose",
				ComposeFile: "docker-compose.yml", ArtifactDeployment: id, RenderDigest: digest, ManagedInstances: registry.Clone()}}}
		if err := writeYAMLAtomic(filepath.Join(deploymentArtifactDir(base, id), "deployment.yml"), m, 0600); err != nil {
			t.Fatal(err)
		}
		if err := saveDeploymentState(base, deploymentState{ID: id, Status: "ready"}); err != nil {
			t.Fatal(err)
		}
		manifests = append(manifests, m)
	}
	if err := saveActiveState(base, &activeDeploymentState{ActiveDeployment: "dep-before", RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
	a, _, _, err := loadDeploymentApp(base, "dep-before", compose.CLI{Bin: []string{"docker", "compose"}})
	if err != nil {
		t.Fatal(err)
	}
	a.commandContext = t.Context()
	return workspace, a, manifests[0], manifests[1]
}

// This fake is only a unit/contract oracle. The installed test uses the guest's
// actual Docker objects and invokes the same public Apply service as CLI.
func managedApplyDocker(t *testing.T, workspace, mode string) string {
	t.Helper()
	bin, trace := t.TempDir(), filepath.Join(t.TempDir(), "docker-commands")
	dir := filepath.Join(workspace, ".anas/deployments/dep-before/modules/demo")
	var rows [2]string
	for i, service := range []string{"engine_a", "engine_b"} {
		state, pid := "exited", 0
		if mode == "running" || mode == "second-running" && i == 1 {
			state, pid = "running", 4321+i
		}
		if mode == "paused" {
			state, pid = "paused", 4321+i
		}
		if mode == "restarting" {
			state, pid = "restarting", 4321+i
		}
		if mode == "exited-with-pid" {
			pid = 4321 + i
		}
		id := strings.Repeat(string(rune('a'+i)), 64)
		row := map[string]any{"id": id, "state": state, "pid": pid, "health": "none", "started_at": "2026-11-12T00:00:00Z",
			"labels": map[string]string{"com.docker.compose.project": "anas_test_demo", "com.docker.compose.service": service,
				"com.docker.compose.project.working_dir": dir, "com.docker.compose.config-hash": strings.Repeat("c", 64)}}
		if mode == "missing-pid" {
			delete(row, "pid")
		}
		if mode == "null-pid" {
			row["pid"] = nil
		}
		if mode == "wrong-owner" {
			row["labels"].(map[string]string)["com.docker.compose.project.working_dir"] = "/other/.anas/deployments/dep/modules/demo"
		}
		if mode == "bad-json" {
			rows[i] = "{"
		} else {
			raw, _ := json.Marshal(row)
			rows[i] = string(raw)
		}
	}
	script := `#!/bin/sh
printf '%s\n' "$*" >> '` + trace + `'
case "$*" in
  *version*) printf '2.40.0\n'; exit 0;;
  *'config --services'*) printf 'gateway\nengine_a\nengine_b\n'; exit 0;;
  *'config --hash engine_a'*) printf 'engine_a ` + strings.Repeat("c", 64) + `\n'; exit 0;;
  *'config --hash engine_b'*) printf 'engine_b ` + strings.Repeat("c", 64) + `\n'; exit 0;;
esac
case "$1" in
 ps)
  case "$*" in *--format*) printf '%s\n' '` + dir + `'; exit 0;; esac
  case '` + mode + `' in absent) exit 0;; query-failed) exit 2;; two) printf '%s\n%s\n' '` + strings.Repeat("a", 64) + `' '` + strings.Repeat("b", 64) + `'; exit 0;; esac
  case "$*" in *engine_a*) printf '%s\n' '` + strings.Repeat("a", 64) + `';; *engine_b*) printf '%s\n' '` + strings.Repeat("b", 64) + `';; *) exit 4;; esac;;
 inspect)
  case "$*" in *` + strings.Repeat("a", 64) + `*) printf '%s\n' '` + rows[0] + `';; *` + strings.Repeat("b", 64) + `*) printf '%s\n' '` + rows[1] + `';; *) exit 6;; esac;;
 *) exit 99;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return trace
}

func TestManagedApplyPreflightRequiresActualExitWithoutMutation(t *testing.T) {
	for _, mode := range []string{"exited", "absent", "running", "second-running", "paused", "restarting", "exited-with-pid", "missing-pid", "null-pid", "two", "wrong-owner", "bad-json", "query-failed"} {
		t.Run(mode, func(t *testing.T) {
			workspace, a, current, target := managedApplyFixture(t)
			trace := managedApplyDocker(t, workspace, mode)
			err := a.requireManagedApplyStopped(current, target, false)
			want := mode == "exited" || mode == "absent"
			if (err == nil) != want {
				t.Fatalf("mode=%s: %v", mode, err)
			}
			commands, _ := os.ReadFile(trace)
			for _, forbidden := range []string{" down", " stop", " up ", " create ", " start", " rm ", " kill"} {
				if strings.Contains(" "+string(commands), forbidden) {
					t.Fatal("preflight mutated a container", string(commands))
				}
			}
		})
	}
}

func TestManagedApplyUnchangedModuleDoesNotInspectOrStopInstances(t *testing.T) {
	workspace, a, current, _ := managedApplyFixture(t)
	trace := managedApplyDocker(t, workspace, "running")
	if err := a.requireManagedApplyStopped(current, current, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(trace); !os.IsNotExist(err) {
		t.Fatal("unchanged module was inspected")
	}
	if err := a.requireManagedApplyStopped(current, current, true); err == nil {
		t.Fatal("workspace-wide quiesce bypassed managed protection")
	}
}

func TestManagedApplyPublicApplyRefusesBeforeSnapshotAndTeardown(t *testing.T) {
	for _, risky := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "allow-risky"}[risky], func(t *testing.T) {
			workspace, _, _, _ := managedApplyFixture(t)
			trace := managedApplyDocker(t, workspace, "second-running")
			before, _ := os.ReadFile(activeStatePath(stateDir(workspace)))
			_, err := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), "", nil).Apply(t.Context(), application.ApplyRequest{DeploymentID: "dep-candidate", Confirmed: true, Snapshot: true, AllowRisky: risky})
			assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "managed_instances_running")
			after, _ := os.ReadFile(activeStatePath(stateDir(workspace)))
			state, e := loadDeploymentState(stateDir(workspace), "dep-candidate")
			if e != nil || state.Status != "ready" || !bytes.Equal(before, after) {
				t.Fatal("rejected apply changed durable deployment state", e)
			}
			commands, _ := os.ReadFile(trace)
			for _, forbidden := range []string{" down", " stop", " up ", " create ", "btrfs"} {
				if strings.Contains(string(commands), forbidden) {
					t.Fatal("apply crossed a mutation before refusal", string(commands))
				}
			}
		})
	}
}

func TestManagedApplyPlanBindsCurrentScopeAndProjectsNoPrivateValues(t *testing.T) {
	workspace, _, current, _ := managedApplyFixture(t)
	read := func() application.PlanResult {
		result := application.PlanResult{ModulePlans: map[string]map[string]string{"demo": {"managed_update_mode": "unsafe-hook-value"}}}
		if err := addManagedApplyPlans(stateDir(workspace), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	before, _ := os.ReadFile(activeStatePath(stateDir(workspace)))
	first := read()
	hint := first.ModulePlans["demo"]
	if hint["managed_update_mode"] != "explicit_stop_before_changed_module" || hint["managed_instance_count"] != "2" || hint["managed_instances"] != "opaque_a,opaque_b" || len(hint["managed_active_digest"]) != 64 {
		t.Fatal("missing truthful managed scope", hint)
	}
	one, _ := deploymentPlanDigest(first)
	for _, project := range []any{first, planResultCLIMap(first)} {
		raw, _ := json.Marshal(project)
		if bytes.Contains(raw, []byte(workspace)) || bytes.Contains(raw, []byte("fixture/engine")) {
			t.Fatal("private render detail escaped", string(raw))
		}
	}
	if !strings.Contains(planResultCLIText(first), "managed_update_mode=explicit_stop_before_changed_module") {
		t.Fatal("CLI omitted managed scope")
	}
	current.Modules["demo"].ManagedInstances.Instances["opaque_b"] = "engine_replaced"
	if err := writeYAMLAtomic(filepath.Join(deploymentArtifactDir(stateDir(workspace), current.ID), "deployment.yml"), current, 0600); err != nil {
		t.Fatal(err)
	}
	two, _ := deploymentPlanDigest(read())
	after, _ := os.ReadFile(activeStatePath(stateDir(workspace)))
	if one == two || !bytes.Equal(before, after) {
		t.Fatal("changed predecessor did not invalidate read-only plan")
	}
}

func TestManagedConfigCommitFeedsRealCLIAndDaemonPlans(t *testing.T) {
	workspace, _, current, _ := managedApplyFixture(t)
	bundle := t.TempDir()
	root := filepath.Join(bundle, "modules")
	dir := filepath.Join(root, "demo")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(bundle, "contracts"), 0700); err != nil {
		t.Fatal(err)
	}
	manifest := `api_version: anas.module/v1
kind: Module
name: demo
version: 1.0.0
revision: 1
status: release
abi:
  supports: [anas.module-hook/v1]
runtime:
  type: builtin
config:
  env_prefix: DEMO
  types:
    rate: {kind: int, constraints: {minimum: 0}}
  changes:
    rate: {effect: container_recreate}
`
	if err := os.WriteFile(filepath.Join(dir, "module.yml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	body := []byte("modules:\n  demo:\n    config:\n      rate: 262144\nglobal:\n  base_domain: nas.test\n  email: admin@nas.test\n")
	if err := os.WriteFile(workspaceConfigPath(workspace), body, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeManagedConfigState(workspace, "managed-apply-test"); err != nil {
		t.Fatal(err)
	}
	if err := saveWorkspaceModuleView(workspace, modulestore.View{APIVersion: "anas.module-view/v1", ModuleRoot: root, Digest: "sha256:fixture"}); err != nil {
		t.Fatal(err)
	}
	if _, err := captureRunnerStdout(t, func() error { return runLock([]string{"-w", workspace, "--root", root}, false) }); err != nil {
		t.Fatal(err)
	}
	service := NewWorkspaceConfigService(workspace)
	snapshot, err := service.GetConfig(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	planService := NewWorkspaceDeploymentService(workspace)
	oldPlan, err := planService.Plan(t.Context(), application.PlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	candidate := publicCandidateFromConfigSnapshot(t, snapshot)
	candidate.Document["modules"].(map[string]any)["demo"].(map[string]any)["config"].(map[string]any)["rate"] = 131072
	observer := &configApplicationTestObserver{}
	put, err := service.PutConfig(t.Context(), application.ConfigPutRequest{OperationID: configTransactionTestOperationID, Candidate: candidate, Precondition: application.ConfigPreconditionMatch, ExpectedValidator: snapshot.Validator}, observer)
	if err != nil || observer.calls != 1 || put.Validator == snapshot.Validator {
		t.Fatal("real audited config transaction", err)
	}
	newPlan, err := planService.Plan(t.Context(), application.PlanRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if newPlan.ConfigValidator != put.Validator || newPlan.Digest == oldPlan.Digest || newPlan.ModulePlans["demo"]["managed_active_deployment"] != current.ID {
		t.Fatal("plan omitted committed config or active managed scope")
	}
	_, err = planService.Apply(t.Context(), application.ApplyRequest{ExpectedConfigValidator: oldPlan.ConfigValidator, ExpectedPlanDigest: oldPlan.Digest, Confirmed: true})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "plan_changed")
	cli, err := captureRunnerStdout(t, func() error { return runPlan([]string{"-w", workspace, "--root", root}, true) })
	if err != nil || !strings.Contains(cli, "explicit_stop_before_changed_module") {
		t.Fatal("actual CLI plan boundary", err, cli)
	}
	// This is the real CLI desired-state transaction, not a direct config.yml edit.
	_, err = captureRunnerStdout(t, func() error {
		return runConfig([]string{"set", "demo.rate", "393216", "--defer", "-w", workspace, "--root", root}, true)
	})
	if err != nil {
		t.Fatal("CLI config transaction", err)
	}
	last, err := planService.Plan(context.Background(), application.PlanRequest{})
	if err != nil || last.ConfigValidator == newPlan.ConfigValidator || last.Digest == newPlan.Digest {
		t.Fatal("CLI commit did not invalidate daemon plan", err)
	}
	active, err := loadActiveState(stateDir(workspace))
	if err != nil || active.ActiveDeployment != current.ID {
		t.Fatal("desired-state commit activated runtime", err)
	}
}
