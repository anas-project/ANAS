package runner

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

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
