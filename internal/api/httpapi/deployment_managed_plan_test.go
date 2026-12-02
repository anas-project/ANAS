package httpapi

// TEST_CASES: GPD-T-025
import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/consolejobs"
)

// HTTP preserves the existing shared-plan metadata and confirmation binding.
// This is a transport contract test, not native authentication or activation.
func TestDeploymentHTTPPreservesManagedStopCondition(t *testing.T) {
	registry, paths := testRegistry(t, "main")
	store := openHTTPJobStore(t, consolejobs.Options{})
	hints := map[string]string{
		"managed_update_mode":         "explicit_stop_before_changed_module",
		"managed_active_deployment":   "dep-before",
		"managed_active_digest":       strings.Repeat("a", 64),
		"managed_instance_count":      "2",
		"managed_instances":           "opaque_a,opaque_b",
		"managed_process_observation": "apply_checks_actual_state_and_pid",
		"managed_restart_mode":        "on_demand_not_automatic",
	}
	planner := &fakeDeploymentPlanService{result: application.PlanResult{
		Workspace: paths[0], ConfigPath: "/private/config.yml", ModuleRoot: "/private/modules",
		ConfigValidator: deploymentTestValidator, Digest: deploymentTestDigest,
		Modules: []string{"demo"}, ModulePlans: map[string]map[string]string{"demo": hints},
	}}
	handler := newDeploymentRouteHandler(t, registry, store, StateBootstrap, Principal{
		ID: "bootstrap:managed-plan", Role: "bootstrap", Source: "bootstrap", TransactionID: "managed-plan",
	}, planner, &recordingDeploymentAuditSink{}, func(string) {})
	response := deploymentRequest(handler, http.MethodPost, "/api/v1/workspaces/main/plans", `{}`, "")
	if response.Code != http.StatusOK {
		t.Fatalf("plan response = %d: %s", response.Code, response.Body.String())
	}
	var result deploymentPlanResponse
	decodeResponse(t, response, &result)
	if !reflect.DeepEqual(result.Plan.ModulePlans["demo"], hints) || result.Confirmation.PlanDigest != deploymentTestDigest ||
		result.Confirmation.ConfigValidator != deploymentTestValidator || result.Confirmation.PlanJobID != result.Job.ID {
		t.Fatal("HTTP dropped the managed scope or confirmation binding")
	}
	if strings.Contains(response.Body.String(), "/private/") || strings.Contains(response.Body.String(), paths[0]) {
		t.Fatal("HTTP plan exposed a host path")
	}
}
