package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
)

// captureOwnerOperation pretends this process is root and records what would
// be handed to the workspace owner's process.
func captureOwnerOperation(t *testing.T, event ownerApplyEvent, failure error) *[]ownerApplyInput {
	t.Helper()
	if os.Geteuid() == 0 || os.Getegid() == 0 {
		t.Skip("needs a workspace owned by a non-root account")
	}
	uid, operation := processUID, ownerOperation
	t.Cleanup(func() { processUID, ownerOperation = uid, operation })
	processUID = func() int { return 0 }
	got := &[]ownerApplyInput{}
	ownerOperation = func(s *workspaceDeploymentPlanApplication, _ context.Context, uid, gid int, in ownerApplyInput) (ownerApplyEvent, error) {
		if wantUID, wantGID, err := s.ownerFor(true); err != nil || uid != wantUID || gid != wantGID || uid == 0 {
			t.Errorf("owner = %d:%d, %v", uid, gid, err)
		}
		*got = append(*got, in)
		return event, failure
	}
	return got
}

func TestOwnerForOperations(t *testing.T) {
	previous := processUID
	t.Cleanup(func() { processUID = previous })
	processUID = func() int { return 0 }
	workspace := t.TempDir()
	terminal := &workspaceDeploymentPlanApplication{workspace: workspace}
	check := func(name string, s *workspaceDeploymentPlanApplication, involved bool, want int) {
		t.Helper()
		if uid, _, err := s.ownerFor(involved); err != nil || uid != want {
			t.Fatalf("%s: uid %d, %v; want %d", name, uid, err, want)
		}
	}
	check("deployment without Gopeed", terminal, false, 0)
	check("console registration", &workspaceDeploymentPlanApplication{workspace: workspace, daemon: true, ownerUID: 1234, ownerGID: 1234}, true, 1234)
	check("console without registration", &workspaceDeploymentPlanApplication{workspace: workspace, daemon: true}, true, 0)
	if os.Geteuid() != 0 && os.Getegid() != 0 {
		check("root terminal", terminal, true, os.Geteuid())
	}
	var refused *application.Error
	if _, _, err := (&workspaceDeploymentPlanApplication{workspace: "/"}).ownerFor(true); !errors.As(err, &refused) || refused.Code != "owner_unavailable" || !strings.Contains(refused.Message, "non-root workspace owner") {
		t.Fatalf("root-owned workspace: %v", err)
	}
	processUID = func() int { return 1000 }
	check("owner's own terminal", terminal, true, 0)
}

func TestConfigSetAppliesGopeedAsWorkspaceOwner(t *testing.T) {
	workspace := t.TempDir()
	path := workspaceConfigPath(workspace)
	if err := os.WriteFile(path, []byte("modules:\n  gopeed: {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got := captureOwnerOperation(t, ownerApplyEvent{Apply: &application.ApplyResult{DeploymentID: "dep-new"}}, nil)
	id, err := applyManagedConfigChangeLocked(workspace, stateDir(workspace), path, "/modules", ChangePolicy{Effect: "image_rebuild"}, true, false)
	if err != nil || id != "dep-new" {
		t.Fatalf("apply = %q, %v", id, err)
	}
	// Unconfirmed: a missing recovery point must still be refused.
	if len(*got) != 1 || (*got)[0].Apply == nil || !(*got)[0].Apply.Build || !(*got)[0].Apply.UpdateLock || (*got)[0].Confirmed {
		t.Fatalf("handed over %+v", *got)
	}

	captureOwnerOperation(t, ownerApplyEvent{}, ownerUnavailable("nan cannot use Docker"))
	_, err = applyManagedConfigChangeLocked(workspace, stateDir(workspace), path, "/modules", ChangePolicy{}, false, false)
	var cliError *CLIError
	if !errors.As(err, &cliError) || cliError.Code != "owner_unavailable" || cliError.Exit != exitPrecondition || cliError.Message != "nan cannot use Docker" {
		t.Fatalf("error = %#v", err)
	}
}

func TestLifecycleAndRollbackRunGopeedAsWorkspaceOwner(t *testing.T) {
	service, base, write, log, _ := stoppedModulesFixture(t)
	write("dep-one", "db", "app", "web", "gopeed")
	write("dep-two", "db", "app", "web")
	ctx := context.Background()
	got := captureOwnerOperation(t, ownerApplyEvent{
		Lifecycle: &application.LifecycleResult{DeploymentID: "dep-one"}, Rollback: &application.RollbackResult{DeploymentID: "dep-two"},
	}, nil)
	log()
	for _, action := range []application.LifecycleAction{application.LifecycleRestart, application.LifecycleStart} {
		*got = nil
		if _, err := service.ExecuteLifecycle(ctx, application.LifecycleRequest{Action: action}); err != nil {
			t.Fatal(err)
		}
		if len(*got) != 1 || (*got)[0].Lifecycle == nil || (*got)[0].Lifecycle.Action != action {
			t.Fatalf("%s handed over %+v", action, *got)
		}
		if output := log(); strings.Contains(output, " down") || strings.Contains(output, " up ") {
			t.Fatalf("root changed containers before handing over %s:\n%s", action, output)
		}
	}
	*got = nil
	if err := saveDeploymentState(base, deploymentState{ID: "dep-two", Status: "previous", ActivatedAt: "2026-12-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Rollback(ctx, application.RollbackRequest{DeploymentID: "dep-two", AllowRisky: true}); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 || (*got)[0].Rollback == nil || !(*got)[0].Rollback.AllowRisky || (*got)[0].Confirmed {
		t.Fatalf("rollback handed over %+v", *got)
	}
	// Other Modules and every stop keep running in this process.
	*got = nil
	if _, err := service.ExecuteLifecycle(ctx, application.LifecycleRequest{Action: application.LifecycleRestart, Modules: []string{"web"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ExecuteLifecycle(ctx, application.LifecycleRequest{Action: application.LifecycleStop, Modules: []string{"gopeed"}}); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 0 {
		t.Fatalf("handed over %+v", *got)
	}
	if err := saveActiveState(base, &activeDeploymentState{ActiveDeployment: "dep-two", RuntimeStatus: "running"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ExecuteLifecycle(ctx, application.LifecycleRequest{Action: application.LifecycleRestart}); err != nil || len(*got) != 0 {
		t.Fatalf("deployment without Gopeed: %+v, %v", *got, err)
	}
}

func TestGopeedHookExplainsRootRefusal(t *testing.T) {
	previous := processUID
	t.Cleanup(func() { processUID = previous })
	dir := t.TempDir()
	hook := filepath.Join(dir, "hook.sh")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\ncat >/dev/null\necho 'invalid Gopeed Hook configuration or binding' >&2\nexit 2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	a := &app{workspace: dir, base: dir, env: map[string]string{}, secrets: &secretStore{values: map[string]string{}}, reg: map[string]Module{}}
	run := func(uid int, name string) string {
		t.Helper()
		processUID = func() int { return uid }
		mod := Module{Name: name, SourceDir: dir, Hook: HookConfig{Command: []string{hook}, Phases: []string{"render_env"}}}
		a.reg[name] = mod
		_, err := a.runHook(mod, "render_env", dir, map[string]string{})
		if err == nil {
			t.Fatal("hook succeeded")
		}
		return err.Error()
	}
	if message := run(0, "gopeed"); !strings.Contains(message, "non-root workspace owner") || strings.Contains(message, "binding") {
		t.Fatalf("root message = %q", message)
	}
	for _, message := range []string{run(1000, "gopeed"), run(0, "demo")} {
		if !strings.Contains(message, "binding") {
			t.Fatalf("message = %q", message)
		}
	}
}
