package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
)

const PermissionManagedInstanceControl Permission = "runtime.instances.control"

type ManagedInstanceAuditEvent struct {
	ClientID, WorkspaceID, Module, Instance, DeploymentID, Action, RequestID, Outcome string
}

var managedGeneration = regexp.MustCompile(`^[0-9a-f]{64}$`)

var managedRequestID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,127}$`)

func (h *handler) controlServiceManagedInstance(w http.ResponseWriter, r *http.Request, params map[string]string) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := supportedQuery(w, r); !ok {
		return
	}
	var body struct {
		DeploymentID       string `json:"deployment_id"`
		RequestID          string `json:"request_id"`
		TimeoutSeconds     int64  `json:"timeout_seconds"`
		ExpectedGeneration string `json:"expected_generation,omitempty"`
	}
	if !decodeAuthJSONLimitChecked(w, r, &body, 4096, func(raw []byte) bool { return actionabi.DecodeTypedObject(raw, &body) == nil }) {
		return
	}
	if !deployment.ValidManagedInstanceID(params["application"]) || !deployment.ValidManagedInstanceID(params["instance"]) || deployment.ValidateID(body.DeploymentID) != nil || !managedRequestID.MatchString(body.RequestID) || body.TimeoutSeconds < 1 || body.TimeoutSeconds > 300 {
		writeProblem(w, 400, "managed_instance_request_invalid", "managed instance request is invalid")
		return
	}
	if params["action"] != "inspect" && params["action"] != "start" && params["action"] != "stop" {
		writeProblem(w, 400, "managed_instance_request_invalid", "managed instance action is invalid")
		return
	}
	if params["action"] != "inspect" && !managedGeneration.MatchString(body.ExpectedGeneration) {
		writeProblem(w, 400, "managed_instance_request_invalid", "instance generation is required for changes")
		return
	}
	if h.serviceAPI.ManagedInstances == nil || h.serviceAPI.ManagedInstanceAudit == nil {
		writeProblem(w, 503, "managed_instance_unavailable", "managed instance service is unavailable")
		return
	}
	workspace, ok := h.registry.Resolve(params["ws"])
	if !ok {
		writeProblem(w, 404, "workspace_not_found", "workspace was not found")
		return
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok || principal.Role != "service" {
		writeProblem(w, 401, "unauthorized", "service authentication is required")
		return
	}
	service := h.serviceAPI.ManagedInstances(workspace)
	if service == nil {
		writeProblem(w, 503, "managed_instance_unavailable", "managed instance service is unavailable")
		return
	}
	_, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	check := func(ctx context.Context) error {
		id, err := h.serviceAPI.Authenticate(ctx, token, string(PermissionManagedInstanceControl), params["ws"], params["application"])
		if err != nil || id != principal.ID {
			return ErrForbidden
		}
		return nil
	}
	request := application.ManagedInstanceRequest{Module: params["application"], Instance: params["instance"], Action: params["action"], DeploymentID: body.DeploymentID, RequestID: body.RequestID, TimeoutSeconds: body.TimeoutSeconds}
	request.ExpectedGeneration = body.ExpectedGeneration
	record := func(ctx context.Context, outcome string) error {
		return h.serviceAPI.ManagedInstanceAudit(ctx, ManagedInstanceAuditEvent{ClientID: principal.ID, WorkspaceID: params["ws"], Module: request.Module, Instance: request.Instance, DeploymentID: request.DeploymentID, Action: request.Action, RequestID: request.RequestID, Outcome: outcome})
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(time.Duration(body.TimeoutSeconds+10) * time.Second))
	result, err := service.ControlManagedInstance(r.Context(), application.ManagedInstanceCall{Request: request, Check: check, Record: record})
	if err == nil && check(r.Context()) != nil {
		err = ErrForbidden
	}
	if err != nil {
		var applicationError *application.Error
		if errors.As(err, &applicationError) && applicationError.Kind != application.ErrorKindInternal {
			writeApplicationError(w, err)
		} else {
			writeProblem(w, 503, "managed_instance_outcome_unknown", "managed instance operation could not be confirmed")
		}
		return
	}
	if result.DashboardEndpoint != "" && (!userinstance.ValidDashboardEndpoint(result.DashboardEndpoint) || result.State != "running" || result.LimitsPrepared || result.LimitsReady || result.LimitsProblem != "") || result.LimitsReady && (!result.LimitsPrepared || result.State != "running" || result.LimitsProblem != "") || result.LimitsProblem != "" && result.LimitsProblem != "space_low" && result.LimitsProblem != "limits_unavailable" || result.DeploymentID != request.DeploymentID || result.Instance != request.Instance || !managedResultState(result.State, result.Health) || !managedGeneration.MatchString(result.Generation) {
		writeProblem(w, 503, "managed_instance_outcome_unknown", "managed instance operation could not be confirmed")
		return
	}
	writeJSON(w, 200, result)
}

func managedResultState(state, health string) bool {
	switch state {
	case "created", "running", "paused", "restarting", "removing", "exited", "dead":
	default:
		return false
	}
	switch health {
	case "none", "starting", "healthy", "unhealthy":
		return true
	}
	return false
}
