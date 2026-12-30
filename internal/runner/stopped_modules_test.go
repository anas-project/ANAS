package runner

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
)

// stoppedModulesFixture has two Compose Modules, app depending on db, and an
// unrelated one, web. Every deployment it writes changes all three.
func stoppedModulesFixture(t *testing.T) (service application.DeploymentService, base string, write func(id string, modules ...string), log func() string, events *runtimeWarningEvents) {
	t.Helper()
	a, first, logPath := temporaryLifecycleFixture(t)
	base = a.base
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + logPath + "'\ncase \"$*\" in *'config --services'*) printf 'service\\n';; esac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(logPath), "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	write = func(id string, modules ...string) {
		t.Helper()
		root := deploymentArtifactDir(base, id)
		manifest, err := loadDeploymentManifest(deploymentArtifactDir(base, first))
		if err != nil {
			t.Fatal(err)
		}
		manifest.ID, manifest.ModuleOrder, manifest.Modules = id, modules, map[string]deploymentModule{}
		for _, name := range modules {
			module := deploymentModule{Name: name, RuntimeType: "compose", ComposeFile: "docker-compose.yml", RenderDigest: "sha256:" + id}
			if name == "app" {
				module.Dependencies = []string{"db"}
			}
			manifest.Modules[name] = module
			dir := filepath.Join(root, "modules", name)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte("services:\n  service: {image: test}\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := writeEnv(filepath.Join(dir, ".env"), map[string]string{}); err != nil {
				t.Fatal(err)
			}
		}
		if err := writeEnv(filepath.Join(root, "modules", globalEnvFile), map[string]string{"DATA_PATH": dataDir(workspaceOf(base))}); err != nil {
			t.Fatal(err)
		}
		if err := writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0600); err != nil {
			t.Fatal(err)
		}
		if err := saveDeploymentState(base, deploymentState{ID: id, Status: "ready"}); err != nil {
			t.Fatal(err)
		}
	}
	log = func() string {
		body, _ := os.ReadFile(logPath)
		_ = os.Remove(logPath)
		return string(body)
	}
	events = &runtimeWarningEvents{}
	service = newCLIDeploymentPlanService(a.workspace, workspaceConfigPath(a.workspace), "", events)
	write("dep-one", "db", "app", "web")
	if err := saveActiveState(base, &activeDeploymentState{ActiveDeployment: "dep-one", RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
	return service, base, write, log, events
}

func startedModules(log string) []string {
	started := []string{}
	for _, line := range strings.Split(log, "\n") {
		if !strings.Contains(line, " up -d") {
			continue
		}
		for _, name := range []string{"db", "app", "web"} {
			if strings.Contains(line, "modules/"+name+"/") || strings.Contains(line, "_"+name+" ") {
				started = append(started, name)
			}
		}
	}
	return started
}

func requireStoppedRecord(t *testing.T, base, status string, want ...string) {
	t.Helper()
	active, err := loadActiveState(base)
	if err != nil {
		t.Fatal(err)
	}
	if active.RuntimeStatus != status || strings.Join(active.StoppedModules, ",") != strings.Join(want, ",") {
		t.Fatalf("active state = %+v, want status %s and stopped %v", active, status, want)
	}
}

func TestApplyLeavesManuallyStoppedModulesDown(t *testing.T) {
	service, base, write, log, events := stoppedModulesFixture(t)
	ctx := context.Background()
	lifecycle := func(action application.LifecycleAction, modules ...string) {
		t.Helper()
		if _, err := service.ExecuteLifecycle(ctx, application.LifecycleRequest{Action: action, Modules: modules}); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(id string, want ...string) {
		t.Helper()
		log()
		if _, err := service.Apply(ctx, application.ApplyRequest{DeploymentID: id, Confirmed: true}); err != nil {
			t.Fatal(err)
		}
		if got := startedModules(log()); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("apply %s started %v, want %v", id, got, want)
		}
	}

	// Stopping db also stops app; both stay down, web is still updated.
	lifecycle(application.LifecycleStop, "db")
	requireStoppedRecord(t, base, "running", "db", "app")
	write("dep-two", "db", "app", "web")
	apply("dep-two", "web")
	requireStoppedRecord(t, base, "running", "db", "app")
	if len(events.warnings) != 1 || events.warnings[0].Code != "stopped_modules_skipped" || !strings.Contains(events.warnings[0].Message, "db, app") {
		t.Fatalf("warnings = %+v", events.warnings)
	}

	// Rollback respects the record too.
	log()
	if _, err := service.Rollback(ctx, application.RollbackRequest{DeploymentID: "dep-one"}); err != nil {
		t.Fatal(err)
	}
	if got := startedModules(log()); !reflect.DeepEqual(got, []string{"web"}) {
		t.Fatalf("rollback started %v", got)
	}

	// After a whole-deployment stop the apply restores the rest only.
	lifecycle(application.LifecycleStop)
	requireStoppedRecord(t, base, "stopped", "db", "app")
	write("dep-three", "db", "app", "web")
	apply("dep-three", "web")
	requireStoppedRecord(t, base, "running", "db", "app")

	// Starting app starts its dependency as well and clears both records.
	log()
	lifecycle(application.LifecycleStart, "app")
	if got := startedModules(log()); !reflect.DeepEqual(got, []string{"db", "app"}) {
		t.Fatalf("start app started %v", got)
	}
	requireStoppedRecord(t, base, "running")
	write("dep-four", "db", "app", "web")
	apply("dep-four", "db", "app", "web")

	// Restart clears the record; removing the Module does too.
	lifecycle(application.LifecycleStop, "app")
	lifecycle(application.LifecycleRestart, "app")
	requireStoppedRecord(t, base, "running")
	lifecycle(application.LifecycleStop, "app")
	write("dep-five", "db", "web")
	apply("dep-five", "db", "web")
	requireStoppedRecord(t, base, "running")

	// Nothing runs when every Module was stopped by name.
	lifecycle(application.LifecycleStop, "db", "web")
	requireStoppedRecord(t, base, "stopped", "db", "web")
	write("dep-six", "db", "web")
	apply("dep-six")
	requireStoppedRecord(t, base, "stopped", "db", "web")
	lifecycle(application.LifecycleStart)
	requireStoppedRecord(t, base, "running")
}

func TestApplyRefusesNewModuleNeedingManuallyStoppedDependency(t *testing.T) {
	service, base, write, log, _ := stoppedModulesFixture(t)
	write("dep-two", "db", "web")
	if err := saveActiveState(base, &activeDeploymentState{ActiveDeployment: "dep-two", RuntimeStatus: "running", StoppedModules: []string{"db"}}); err != nil {
		t.Fatal(err)
	}
	write("dep-three", "db", "app", "web")
	log()
	_, err := service.Apply(context.Background(), application.ApplyRequest{DeploymentID: "dep-three", Confirmed: true})
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "module_dependency_stopped")
	failure, _ := application.ErrorOf(err)
	if reason, _ := failure.Detail[application.PublicReasonDetailKey].(string); !strings.Contains(reason, "app needs db") {
		t.Fatalf("reason = %q", reason)
	}
	if output := log(); strings.Contains(output, " up ") || strings.Contains(output, " down") {
		t.Fatalf("refused apply changed containers: %s", output)
	}
}

func TestFailedApplyRestoresOnlyModulesThatWereRunning(t *testing.T) {
	service, base, write, log, _ := stoppedModulesFixture(t)
	if _, err := service.ExecuteLifecycle(context.Background(), application.LifecycleRequest{Action: application.LifecycleStop, Modules: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	write("dep-two", "db", "app", "web")
	// A missing environment file fails the candidate before its containers start.
	if err := os.Remove(filepath.Join(deploymentArtifactDir(base, "dep-two"), "modules", "web", ".env")); err != nil {
		t.Fatal(err)
	}
	log()
	_, err := service.Apply(context.Background(), application.ApplyRequest{DeploymentID: "dep-two", Confirmed: true})
	assertDeploymentApplicationCode(t, err, application.ErrorKindInternal, "start_failed")
	if got := startedModules(log()); !reflect.DeepEqual(got, []string{"db", "web"}) {
		t.Fatalf("recovery started %v", got)
	}
	requireStoppedRecord(t, base, "running", "app")
}

func TestStopDuringPendingPostgresMaintenanceIsNotRecorded(t *testing.T) {
	service, base, write, _, _ := stoppedModulesFixture(t)
	write("dep-two", "db", "app", "web")
	active, err := loadActiveState(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := recordPostgresMaintenanceIntent(base, active, "dep-two"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ExecuteLifecycle(context.Background(), application.LifecycleRequest{Action: application.LifecycleStop, Modules: []string{"db"}}); err != nil {
		t.Fatal(err)
	}
	requireStoppedRecord(t, base, "stopped")
}

func TestStoppedModuleIsNotCheckedAfterActivation(t *testing.T) {
	service, base, write, log, events := stoppedModulesFixture(t)
	if _, err := service.ExecuteLifecycle(context.Background(), application.LifecycleRequest{Action: application.LifecycleStop, Modules: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	// app declares a temporary directory whose lease the stop released.
	write("dep-two", "db", "app", "web")
	path := filepath.Join(deploymentArtifactDir(base, "dep-two"), "deployment.yml")
	manifest, err := loadDeploymentManifest(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := temporaryTestApp(t)
	module := manifest.Modules["app"]
	module.TemporaryDirectories = cloneTemporaryDirectories(a.reg["demo"].TemporaryDirectories)
	manifest.Modules["app"] = module
	if err := writeYAMLAtomic(path, manifest, 0600); err != nil {
		t.Fatal(err)
	}
	log()
	if _, err := service.Apply(context.Background(), application.ApplyRequest{DeploymentID: "dep-two", Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if output := log(); strings.Count(output, " ps --all ") != 2 {
		t.Fatalf("activation checked a stopped Module: %s", output)
	}
	for _, warning := range events.warnings {
		if warning.Code == "module_containers_unstable" {
			t.Fatalf("stopped Module reported: %+v", warning)
		}
	}
}

// Only a deployment that was in effect is a rollback target, whether it is
// previewed or executed.
func TestRollbackRejectsDeploymentsThatWereNeverActive(t *testing.T) {
	service, base, write, log, _ := stoppedModulesFixture(t)
	ctx := context.Background()
	write("dep-two", "web")
	refuse := func(status string) {
		t.Helper()
		log()
		_, err := service.PreviewRollback(ctx, application.RollbackPreviewRequest{DeploymentID: "dep-two"})
		assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "rollback_target_not_activated")
		if !strings.Contains(err.Error(), status) {
			t.Fatalf("error does not name status %q: %v", status, err)
		}
		_, err = service.Rollback(ctx, application.RollbackRequest{DeploymentID: "dep-two", AllowRisky: true, Confirmed: true})
		assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "rollback_target_not_activated")
		if output := log(); strings.Contains(output, " up ") || strings.Contains(output, " down") {
			t.Fatalf("a refused rollback changed containers:\n%s", output)
		}
	}
	refuse("ready")
	if err := saveDeploymentState(base, deploymentState{ID: "dep-two", Status: "failed"}); err != nil {
		t.Fatal(err)
	}
	refuse("failed")

	// A formerly active deployment whose last rollback failed can be retried.
	if err := saveDeploymentState(base, deploymentState{ID: "dep-two", Status: "failed", ActivatedAt: "2026-12-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PreviewRollback(ctx, application.RollbackPreviewRequest{DeploymentID: "dep-two"}); err != nil {
		t.Fatal(err)
	}
}
