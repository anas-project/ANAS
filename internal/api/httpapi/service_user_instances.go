package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// InstanceProvisionCall contains only the resolved scope and gateway-verified
// subject. The controller must check both its grant and live group membership
// under the workspace lock before making any changes.
type InstanceProvisionCall struct {
	Workspace, Module, Anchor string
	Check                     func(context.Context) error
}

func (h *handler) provisionServiceInstance(w http.ResponseWriter, r *http.Request, params map[string]string) {
	h.serviceInstanceOperation(w, r, params, "provision")
}
func (h *handler) serviceInstancePreferences(w http.ResponseWriter, r *http.Request, params map[string]string) {
	h.serviceInstanceOperation(w, r, params, "preferences")
}
func (h *handler) serviceInstanceUsage(w http.ResponseWriter, r *http.Request, params map[string]string) {
	h.serviceInstanceOperation(w, r, params, "usage")
}
func (h *handler) serviceInstanceAdministrator(w http.ResponseWriter, r *http.Request, params map[string]string) {
	h.serviceInstanceOperation(w, r, params, "administrator")
}
func (h *handler) serviceInstanceOperation(w http.ResponseWriter, r *http.Request, params map[string]string, operation string) {
	preferences := operation == "preferences"
	admin := operation == "administrator"
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := supportedQuery(w, r); !ok {
		return
	}
	var pref userinstance.PreferenceRequest
	action := operation
	var body struct {
		Anchor string `json:"anchor"`
	}
	var role struct {
		Anchor     string `json:"anchor"`
		Deployment string `json:"deployment"`
	}
	usage := operation == "usage"
	var query userinstance.UsageRequest
	if usage {
		if !decodeAuthJSONLimitChecked(w, r, &query, 512, func(raw []byte) bool { return actionabi.DecodeTypedObject(raw, &query) == nil }) {
			return
		}
		if deployment.ValidateID(query.Deployment) != nil || !userinstance.ValidID(query.Instance) {
			writeProblem(w, 400, "managed_instance_request_invalid", "invalid usage request")
			return
		}
		body.Anchor = query.Anchor
	} else if admin {
		if !decodeAuthJSONLimitChecked(w, r, &role, 512, func(raw []byte) bool { return actionabi.DecodeTypedObject(raw, &role) == nil }) {
			return
		}
		if deployment.ValidateID(role.Deployment) != nil {
			writeProblem(w, 400, "managed_instance_request_invalid", "invalid deployment")
			return
		}
		body.Anchor = role.Anchor
	} else if preferences {
		if !decodeAuthJSONLimitChecked(w, r, &pref, 512, func(raw []byte) bool { return actionabi.DecodeTypedObject(raw, &pref) == nil }) {
			return
		}
		if !userinstance.ValidPreferenceAction(pref.Action) || deployment.ValidateID(pref.Deployment) != nil {
			writeProblem(w, 400, "managed_instance_request_invalid", "invalid preference")
			return
		}
		body.Anchor = pref.Anchor
		action = "preferences." + pref.Action
	} else if !decodeAuthJSONLimitChecked(w, r, &body, 512, func(raw []byte) bool { return actionabi.DecodeTypedObject(raw, &body) == nil }) {
		return
	}
	module := params["application"]
	if !deployment.ValidManagedInstanceID(module) || !userinstance.ValidAnchor(body.Anchor) {
		writeProblem(w, 400, "managed_instance_request_invalid", "invalid instance request")
		return
	}
	ws, ok := h.registry.Resolve(params["ws"])
	if !ok {
		writeProblem(w, 404, "workspace_not_found", "workspace was not found")
		return
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok || principal.Role != "service" {
		writeProblem(w, 401, "unauthorized", "service authentication required")
		return
	}
	_, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	check := func(ctx context.Context) error {
		id, err := h.serviceAPI.Authenticate(ctx, token, string(PermissionManagedInstanceControl), params["ws"], module)
		if err != nil || id != principal.ID {
			return ErrForbidden
		}
		return nil
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	event := ManagedInstanceAuditEvent{ClientID: principal.ID, WorkspaceID: params["ws"], Module: module, Action: action, RequestID: hex.EncodeToString(nonce[:]), Outcome: "requested"}
	if admin {
		event.DeploymentID = role.Deployment
	}
	if usage {
		event.DeploymentID = query.Deployment
		event.Instance = query.Instance
	}
	ctx := r.Context()
	unavailable := func() {
		writeProblem(w, 503, "managed_instance_unavailable", "instance operation could not be confirmed")
	}
	available := usage && h.serviceAPI.InstanceUsage != nil || preferences && h.serviceAPI.InstancePreferences != nil ||
		admin && h.serviceAPI.VerifyAdministrator != nil ||
		operation == "provision" && h.serviceAPI.ProvisionInstance != nil
	if !available || h.serviceAPI.ManagedInstanceAudit == nil || check(ctx) != nil || h.serviceAPI.ManagedInstanceAudit(ctx, event) != nil {
		unavailable()
		return
	}
	if usage {
		v, err := h.serviceAPI.InstanceUsage(ctx, ws, module, query, check)
		event.Outcome = "failed"
		if err == nil && v.Valid() && check(ctx) == nil {
			event.Outcome = "completed"
		}
		if h.serviceAPI.ManagedInstanceAudit(ctx, event) != nil {
			unavailable()
			return
		}
		if errors.Is(err, userinstance.ErrUsageDenied) {
			writeProblem(w, 403, "forbidden", "usage unavailable")
			return
		}
		if event.Outcome != "completed" {
			unavailable()
			return
		}
		writeJSON(w, 200, v)
		return
	}
	if admin {
		event.Outcome = "failed"
		if h.serviceAPI.VerifyAdministrator(ctx, ws, module, role.Anchor, role.Deployment, check) == nil && check(ctx) == nil {
			event.Outcome = "completed"
		}
		if h.serviceAPI.ManagedInstanceAudit(ctx, event) != nil {
			unavailable()
			return
		}
		if event.Outcome != "completed" {
			writeProblem(w, 403, "forbidden", "administrator access required")
			return
		}
		writeJSON(w, 200, map[string]bool{"allowed": true})
		return
	}
	var id string
	var err error
	var result userinstance.Preferences
	if preferences {
		if pref.Action == "visit" || pref.Action == "activity" {
			// A verified account rename can require the same stopped-engine
			// rebuild as provisioning. Ordinary reads retain the default deadline.
			const budget = 120 * time.Second
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(budget + 10*time.Second))
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, budget)
			defer cancel()
		}
		result, err = h.serviceAPI.InstancePreferences(ctx, ws, module, pref, check)
		if result.Valid() {
			id = result.Instance
		}
	} else {
		// The default 30s write deadline can expire during directory checks
		// and Compose creation. Bound only the authorized operation and leave
		// time for the final grant check, audit and response.
		const budget = 120 * time.Second
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(budget + 10*time.Second))
		callCtx, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		id, err = h.serviceAPI.ProvisionInstance(callCtx, InstanceProvisionCall{Workspace: ws, Module: module, Anchor: body.Anchor, Check: check})
		if err == nil {
			err = callCtx.Err()
		}
	}
	event.Outcome = "failed"
	if err == nil && userinstance.ValidID(id) && check(ctx) == nil {
		event.Outcome = "completed"
		event.Instance = id
	}
	if h.serviceAPI.ManagedInstanceAudit(ctx, event) != nil {
		unavailable()
		return
	}
	if event.Outcome != "completed" {
		if errors.Is(err, userinstance.ErrEnrollmentLimit) && check(ctx) == nil {
			writeProblem(w, http.StatusConflict, "instance_enrollment_limit", "application enrollment limit reached")
			return
		}
		var ae *application.Error
		if errors.As(err, &ae) && ae.Kind != application.ErrorKindInternal {
			writeApplicationError(w, err)
			return
		}
		unavailable()
		return
	}
	if preferences {
		writeJSON(w, 200, result)
		return
	}
	writeJSON(w, 200, map[string]string{"instance": id})
}
