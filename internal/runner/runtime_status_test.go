package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

func TestParseComposePSRecordsSupportsArrayAndJSONLines(t *testing.T) {
	t.Parallel()
	want := []composePSRecord{
		{Service: "api", State: "running", Health: "healthy"},
		{Service: "worker", State: "exited", Health: ""},
	}
	for _, body := range []string{
		`[{"Service":"api","State":"running","Health":"healthy","Name":"ignored"},{"Service":"worker","State":"exited","Health":""}]`,
		"{\"Service\":\"api\",\"State\":\"running\",\"Health\":\"healthy\",\"Name\":\"ignored\"}\n{\"Service\":\"worker\",\"State\":\"exited\",\"Health\":\"\"}\n",
	} {
		got, err := parseComposePSRecords([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("records = %#v, want %#v", got, want)
		}
	}
}

func TestSummarizeRuntimeUsesLiveContainersAndHealth(t *testing.T) {
	t.Parallel()
	healthy := summarizeModuleRuntime("healthy", []composePSRecord{{State: "running", Health: "healthy"}})
	unhealthy := summarizeModuleRuntime("unhealthy", []composePSRecord{{State: "running", Health: "unhealthy"}})
	partial := summarizeModuleRuntime("partial", []composePSRecord{{State: "running"}, {State: "exited"}})
	stopped := summarizeModuleRuntime("stopped", nil)
	if healthy.Runtime != "running" || healthy.Health != "healthy" || unhealthy.Health != "unhealthy" || partial.Runtime != "degraded" || stopped.Runtime != "stopped" {
		t.Fatalf("summaries = %#v %#v %#v %#v", healthy, unhealthy, partial, stopped)
	}

	deployment := summarizeDeploymentRuntime([]application.ModuleRuntimeStatus{healthy, unhealthy})
	if deployment.Status != "running" || deployment.Healthy == nil || *deployment.Healthy {
		t.Fatalf("deployment = %#v", deployment)
	}
	degraded := summarizeDeploymentRuntime([]application.ModuleRuntimeStatus{healthy, partial, stopped})
	if degraded.Status != "degraded" {
		t.Fatalf("degraded deployment = %#v", degraded)
	}
}

func TestRuntimeCompletedDependencies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compose.yml")
	if err := os.WriteFile(path, []byte("services:\n  api:\n    depends_on:\n      init: {condition: service_completed_successfully}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	zero, failed := 0, 1
	for _, tc := range []struct {
		service string
		code    *int
		want    string
	}{
		{"init", &zero, "running"}, {"init", &failed, "degraded"}, {"init", nil, "degraded"}, {"worker", &zero, "degraded"},
		{"anas_forgejo_actions_controller", &zero, "running"}, {"anas_forgejo_actions_controller", &failed, "degraded"},
	} {
		rows := []composePSRecord{{Service: "api", State: "running"}, {Service: tc.service, State: "exited", ExitCode: tc.code}}
		markCompletedServices("forgejo", path, map[string]string{"FORGEJO_ACTIONS_ENABLED": "false"}, rows)
		got := summarizeModuleRuntime("forgejo", rows)
		if got.Runtime != tc.want || len(got.ContainerEvents) != 2 || got.ContainerEvents[1].ExitCode != tc.code {
			t.Fatalf("%+v: %+v", tc, got)
		}
	}
}

// The console loads this status on every Module page, so the total must follow
// the slowest Module instead of the sum of all of them. The fake Compose takes
// a fixed time per Module; order and results must match a serial run.
func TestRuntimeProbeInspectsModulesConcurrently(t *testing.T) {
	const modules, delay = 16, 200 * time.Millisecond
	workspace := t.TempDir()
	id := "runtime-concurrency"
	root := filepath.Join(stateDir(workspace), "deployments", id)
	manifest := &deploymentManifest{APIVersion: deploymentAPIVersion, ID: id, Modules: map[string]deploymentModule{}}
	for i := range modules {
		name := fmt.Sprintf("demo%02d", i)
		manifest.ModuleOrder = append(manifest.ModuleOrder, name)
		manifest.Modules[name] = deploymentModule{Name: name, RuntimeType: "compose", ComposeFile: "docker-compose.yml"}
		dir := filepath.Join(root, "modules", name)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := writeEnv(filepath.Join(dir, ".env"), map[string]string{"CONTAINER_PREFIX": "anas_"}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte("services: {}\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeYAMLAtomic(filepath.Join(root, "deployment.yml"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeEnv(filepath.Join(root, "modules", globalEnvFile), map[string]string{"DATA_PATH": dataDir(workspace)}); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := fmt.Sprintf(`#!/bin/sh
case "$*" in
  *' ps --all --no-trunc '*)
    sleep %.1f
    case "$*" in *anas_demo07*) exit 1;; esac
    project=${3#anas_}
    echo "{\"Service\":\"$project\",\"State\":\"running\",\"Health\":\"healthy\"}";;
esac
`, delay.Seconds())
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	started := time.Now()
	result, err := (workspaceRuntimeProbe{}).InspectRuntime(context.Background(), workspace, id)
	elapsed := time.Since(started)
	if err == nil || !strings.Contains(err.Error(), "demo07") {
		t.Fatalf("one failed Module must be reported: %v", err)
	}
	if len(result.Modules) != modules {
		t.Fatalf("modules = %+v", result.Modules)
	}
	for i, module := range result.Modules {
		want := "running"
		if i == 7 {
			want = "unknown"
		}
		if module.Module != manifest.ModuleOrder[i] || module.Runtime != want {
			t.Fatalf("module %d = %+v, want %s %s", i, module, manifest.ModuleOrder[i], want)
		}
		if i != 7 && module.ContainerEvents[0].Service != module.Module {
			t.Fatalf("module %s got the containers of %s", module.Module, module.ContainerEvents[0].Service)
		}
	}
	t.Logf("%d Modules at %s each: %s", modules, delay, elapsed)
	if serial := modules * delay; elapsed > serial*3/4 {
		t.Fatalf("status took %s, close to the serial %s", elapsed, serial)
	}
}
