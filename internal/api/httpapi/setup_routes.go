package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/hostconfirmation"
)

// SetupStatus is what the console needs to decide whether to offer
// first-time setup (SETUP-R-001 to R-003).
type SetupStatus struct {
	// Available: setup can start now.
	Available bool `json:"available"`
	// Reason is a stable code when it cannot: setup_disabled,
	// host_actions_off, runtime_identity, workspace_registered or
	// restart_required (a workspace was registered and anasd must restart).
	Reason string `json:"reason,omitempty"`
}

// SetupOptions exposes first-time setup through the daemon-owned host action
// service. Every callback runs as the request's principal; anasd itself
// decides nothing about the host.
type SetupOptions struct {
	Status         func(context.Context) SetupStatus
	Invoke         func(ctx context.Context, actor, action string, parameters json.RawMessage, key string) (consolejobs.CreateResult, error)
	Confirm        func(ctx context.Context, actor, planJobID, action string) (hostconfirmation.IssueResult, error)
	InvokeApproved func(ctx context.Context, actor, action, planJobID string, token hostconfirmation.RawToken, key string) (consolejobs.CreateResult, error)
	// Restart asks anasd to restart itself so it loads the new workspace.
	Restart func(context.Context) error
}

type setupStatusResponse struct {
	APIVersion string `json:"api_version"`
	SetupStatus
}

type setupCheckHTTPRequest struct {
	Path     string `json:"path,omitempty"`
	OwnerUID int    `json:"owner_uid,omitempty"`
}

type setupPackagesHTTPRequest struct {
	DockerSource string `json:"docker_source"`
	Speedup      bool   `json:"chinese_speedup"`
	OwnerUID     int    `json:"owner_uid,omitempty"`
}

type setupWorkspaceHTTPRequest struct {
	Path           string `json:"path"`
	OwnerUID       int    `json:"owner_uid"`
	WorkspaceID    string `json:"workspace_id"`
	UseNonEmpty    bool   `json:"use_nonempty"`
	AcceptNonBtrfs bool   `json:"accept_non_btrfs"`
}

type setupConfirmHTTPRequest struct {
	PlanJobID string `json:"plan_job_id"`
}

type setupApplyHTTPRequest struct {
	PlanJobID         string `json:"plan_job_id"`
	ConfirmationToken string `json:"confirmation_token"`
}

// setupPrincipal admits the bootstrap transaction (first run, before any
// Owner exists) and the full Owner.
func (h *handler) setupPrincipal(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	if _, ok := supportedQuery(w, r); !ok {
		return Principal{}, false
	}
	principal, state, ok := h.jobRequestPrincipal(w, r)
	if !ok {
		return Principal{}, false
	}
	if state != StateBootstrap && !(state == StateFull && principal.Role == "owner") {
		writeProblem(w, http.StatusForbidden, "forbidden", "request is not permitted")
		return Principal{}, false
	}
	if h.setup == nil || h.setup.Status == nil {
		writeProblem(w, http.StatusServiceUnavailable, "setup_unavailable", "first-time setup is unavailable")
		return Principal{}, false
	}
	return principal, true
}

func (h *handler) getSetupStatus(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	if _, ok := h.setupPrincipal(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, setupStatusResponse{APIVersion: APIVersion, SetupStatus: h.setup.Status(r.Context())})
}

// setupOpen refuses a step while setup is not available.
func (h *handler) setupOpen(w http.ResponseWriter, r *http.Request) bool {
	if status := h.setup.Status(r.Context()); !status.Available {
		writeProblem(w, http.StatusConflict, "setup_not_available", "first-time setup is not available: "+status.Reason)
		return false
	}
	return true
}

func (h *handler) invokeSetupStep(w http.ResponseWriter, r *http.Request, action string) {
	principal, ok := h.setupPrincipal(w, r)
	if !ok || !h.setupOpen(w, r) {
		return
	}
	var parameters any
	switch action {
	case hostaction.ActionSetupCheck:
		var p setupCheckHTTPRequest
		if !decodeStrictHostActionJSON(w, r, &p) {
			return
		}
		parameters = hostaction.SetupCheckParameters{Schema: hostaction.SetupActionSchema, Path: p.Path, OwnerUID: p.OwnerUID}
	case hostaction.ActionSetupPackagesPlan:
		var p setupPackagesHTTPRequest
		if !decodeStrictHostActionJSON(w, r, &p) {
			return
		}
		parameters = hostaction.SetupPackagesRequest{Schema: hostaction.SetupActionSchema, DockerSource: p.DockerSource, Speedup: p.Speedup, OwnerUID: p.OwnerUID}
	case hostaction.ActionSetupWorkspacePlan:
		var p setupWorkspaceHTTPRequest
		if !decodeStrictHostActionJSON(w, r, &p) {
			return
		}
		parameters = hostaction.SetupWorkspaceRequest{Schema: hostaction.SetupActionSchema, Path: p.Path, OwnerUID: p.OwnerUID,
			WorkspaceID: p.WorkspaceID, UseNonEmpty: p.UseNonEmpty, AcceptNonBtrfs: p.AcceptNonBtrfs}
	}
	raw, err := json.Marshal(parameters)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_json", "request is invalid")
		return
	}
	canonical, err := hostaction.CanonicalParameters(action, raw)
	if err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_setup_request", "setup request is invalid")
		return
	}
	key, ok := deploymentIdempotencyKey(w, r)
	if !ok {
		return
	}
	created, err := h.setup.Invoke(r.Context(), principal.ID, action, canonical, key)
	h.writeHostActionCreate(w, r, created, err)
}

func (h *handler) invokeSetupCheck(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	h.invokeSetupStep(w, r, hostaction.ActionSetupCheck)
}

func (h *handler) invokeSetupPackagesPlan(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	h.invokeSetupStep(w, r, hostaction.ActionSetupPackagesPlan)
}

func (h *handler) invokeSetupWorkspacePlan(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	h.invokeSetupStep(w, r, hostaction.ActionSetupWorkspacePlan)
}

func setupApplyAction(step string) string {
	switch step {
	case "packages":
		return hostaction.ActionSetupPackages
	case "workspace":
		return hostaction.ActionSetupWorkspace
	}
	return ""
}

func (h *handler) confirmSetupStep(w http.ResponseWriter, r *http.Request, params map[string]string) {
	principal, ok := h.setupPrincipal(w, r)
	if !ok {
		return
	}
	action := setupApplyAction(params["step"])
	if action == "" {
		writeProblem(w, http.StatusNotFound, "not_found", "setup step was not found")
		return
	}
	if !h.setupOpen(w, r) {
		return
	}
	var body setupConfirmHTTPRequest
	if !decodeStrictHostActionJSON(w, r, &body) {
		return
	}
	if body.PlanJobID == "" {
		writeProblem(w, http.StatusBadRequest, "invalid_json", "confirmation request is invalid")
		return
	}
	issued, err := h.setup.Confirm(r.Context(), principal.ID, body.PlanJobID, action)
	if err != nil {
		h.writeHostActionError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, hostActionConfirmationResponse{APIVersion: APIVersion, Token: issued.Token.Value(), BindingDigest: issued.BindingDigest, ExpiresAt: issued.ExpiresAt})
}

func (h *handler) applySetupStep(w http.ResponseWriter, r *http.Request, params map[string]string) {
	principal, ok := h.setupPrincipal(w, r)
	if !ok {
		return
	}
	action := setupApplyAction(params["step"])
	if action == "" {
		writeProblem(w, http.StatusNotFound, "not_found", "setup step was not found")
		return
	}
	if !h.setupOpen(w, r) {
		return
	}
	var body setupApplyHTTPRequest
	if !decodeStrictHostActionJSON(w, r, &body) {
		return
	}
	if body.PlanJobID == "" || body.ConfirmationToken == "" {
		writeProblem(w, http.StatusBadRequest, "invalid_json", "apply request is invalid")
		return
	}
	key, ok := deploymentIdempotencyKey(w, r)
	if !ok {
		return
	}
	created, err := h.setup.InvokeApproved(r.Context(), principal.ID, action, body.PlanJobID, hostconfirmation.RawToken(body.ConfirmationToken), key)
	h.writeHostActionCreate(w, r, created, err)
}

// maxSetupLog is how much of a setup job's output the console shows: the
// end, where a failure is.
const maxSetupLog = 256 << 10

func (h *handler) getSetupJobLog(w http.ResponseWriter, r *http.Request, params map[string]string) {
	principal, ok := h.setupPrincipal(w, r)
	if !ok {
		return
	}
	state, _ := ConsoleStateFromContext(r.Context())
	job, ok := h.authorizedJob(w, r, params["id"], state, principal)
	if !ok {
		return
	}
	if job.WorkspaceID != hostaction.SetupWorkspaceID || job.Action == nil || !hostaction.IsSetupAction(job.Action.Name) {
		writeProblem(w, http.StatusNotFound, "job_not_found", "job was not found")
		return
	}
	body, err := readTail(filepath.Join(hostaction.SetupLogDir, filepath.Base(job.ID)+".log"), maxSetupLog)
	if errors.Is(err, os.ErrNotExist) {
		body = nil
	} else if err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "setup_log_unavailable", "setup log could not be read")
		return
	}
	// JSON, not a text download: the console offers no artifact downloads
	// (INCUS-R-083). Invalid UTF-8 from a command is replaced.
	writeJSON(w, http.StatusOK, map[string]any{"api_version": APIVersion, "log": strings.ToValidUTF8(string(body), "\uFFFD")})
}

func readTail(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	offset := info.Size() - limit
	if offset < 0 {
		offset = 0
	}
	body := make([]byte, info.Size()-offset)
	_, err = file.ReadAt(body, offset)
	return body, err
}

func (h *handler) restartForSetup(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	if _, ok := h.setupPrincipal(w, r); !ok {
		return
	}
	if !h.decodeEmptyDeploymentRequest(w, r) {
		return
	}
	if status := h.setup.Status(r.Context()); status.Reason != "restart_required" || h.setup.Restart == nil {
		writeProblem(w, http.StatusConflict, "restart_not_required", "anasd has no newly registered workspace to load")
		return
	}
	if err := h.setup.Restart(r.Context()); err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "restart_unavailable", "anasd could not schedule its restart")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"api_version": APIVersion, "restart_after": time.Second.String()})
}
