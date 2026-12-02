package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const PermissionUserdataLimitRead Permission = "userdata.limits.read"
const PermissionUserdataLimitWrite Permission = "userdata.limits.write"

var (
	ErrServiceUserdataUnsupported = errors.New("usage limits are unsupported")
	ErrServiceUserdataBelowUsage  = errors.New("limit is below current usage")
	serviceUserdataAnchor         = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// ServiceUserdataLimitCall reads (Apply false) or writes one Home or
// shared-directory limit. The portal decides who is an administrator; Core
// only checks the service grant and the exact request.
type ServiceUserdataLimitCall struct {
	WorkspaceID, WorkspacePath, ClientID, Actor string
	Kind, Anchor                                string
	LimitBytes                                  int64
	Enabled                                     bool
	Apply                                       bool
}

type ServiceUserdataUsage struct {
	Kind            string `json:"kind"`
	Anchor          string `json:"anchor,omitempty"`
	ConfiguredBytes int64  `json:"configured_bytes"`
	Supported       bool   `json:"supported"`
	Btrfs           bool   `json:"btrfs"`
	QuotaEnabled    bool   `json:"quota_enabled"`
	Rescanning      bool   `json:"rescanning"`
	UsageKnown      bool   `json:"usage_known"`
	UsedBytes       uint64 `json:"used_bytes"`
	HasLimit        bool   `json:"has_limit"`
	EnforcedBytes   uint64 `json:"enforced_bytes"`
}

type serviceUserdataLimitRequest struct {
	Actor      string `json:"actor"`
	Kind       string `json:"kind"`
	Anchor     string `json:"anchor,omitempty"`
	LimitBytes *int64 `json:"limit_bytes,omitempty"`
	Enabled    *bool  `json:"enabled,omitempty"`
}

func userdataLimitFields(body []byte) bool {
	var object map[string]json.RawMessage
	if json.Unmarshal(body, &object) != nil {
		return false
	}
	for key := range object {
		if key != "actor" && key != "kind" && key != "anchor" && key != "limit_bytes" && key != "enabled" {
			return false
		}
	}
	return true
}

func (h *handler) invokeServiceUserdataLimitRead(w http.ResponseWriter, r *http.Request, params map[string]string) {
	h.serviceUserdataLimit(w, r, params, false)
}

func (h *handler) invokeServiceUserdataLimitApply(w http.ResponseWriter, r *http.Request, params map[string]string) {
	h.serviceUserdataLimit(w, r, params, true)
}

func (h *handler) serviceUserdataLimit(w http.ResponseWriter, r *http.Request, params map[string]string, apply bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if _, ok := supportedQuery(w, r); !ok {
		return
	}
	if h.serviceAPI == nil || h.serviceAPI.UserdataLimit == nil {
		writeProblem(w, http.StatusServiceUnavailable, "service_unavailable", "usage limits are unavailable")
		return
	}
	var input serviceUserdataLimitRequest
	if !decodeAuthJSONLimitChecked(w, r, &input, 1024, userdataLimitFields) {
		return
	}
	quota := input.Kind == "quota"
	valid := validServiceAuditValue(input.Actor, 256) &&
		(input.Kind == "home" && serviceUserdataAnchor.MatchString(input.Anchor) || (input.Kind == "share" || quota) && input.Anchor == "") &&
		(!apply && input.LimitBytes == nil && input.Enabled == nil ||
			apply && !quota && input.LimitBytes != nil && *input.LimitBytes >= 0 && input.Enabled == nil ||
			apply && quota && input.Enabled != nil && input.LimitBytes == nil)
	if !valid {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "usage limit request is invalid")
		return
	}
	path, ok := h.registry.Resolve(params["ws"])
	if !ok {
		writeProblem(w, http.StatusNotFound, "workspace_not_found", "workspace was not found")
		return
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok || principal.Role != "service" {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "service authentication is required")
		return
	}
	permission := PermissionUserdataLimitRead
	if apply {
		permission = PermissionUserdataLimitWrite
	}
	_, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if id, err := h.serviceAPI.Authenticate(ctx, token, string(permission), params["ws"], "userdata"); err != nil || id != principal.ID {
		writeProblem(w, http.StatusForbidden, "forbidden", "service permission denied")
		return
	}
	call := ServiceUserdataLimitCall{WorkspaceID: params["ws"], WorkspacePath: path, ClientID: principal.ID, Actor: input.Actor, Kind: input.Kind, Anchor: input.Anchor, Apply: apply}
	if apply && quota {
		call.Enabled = *input.Enabled
	} else if apply {
		call.LimitBytes = *input.LimitBytes
	}
	usage, err := h.serviceAPI.UserdataLimit(ctx, call)
	switch {
	case errors.Is(err, ErrServiceUserdataUnsupported):
		writeProblem(w, http.StatusConflict, "usage_limit_unsupported", "usage limits need Btrfs with quotas enabled")
	case errors.Is(err, ErrServiceUserdataBelowUsage):
		writeProblem(w, http.StatusConflict, "usage_limit_below_usage", "the limit is below current usage")
	case err != nil:
		writeProblem(w, http.StatusServiceUnavailable, "usage_limit_unknown", "usage limit could not be confirmed")
	default:
		writeJSON(w, http.StatusOK, usage)
	}
}
