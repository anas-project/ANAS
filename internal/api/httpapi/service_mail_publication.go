package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

var serviceMailPublicationHandle = regexp.MustCompile(`^mpb-[a-f0-9]{64}$`)
var serviceMailPublicationUUID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

type ServiceMailPublicationCall struct {
	WorkspaceID, WorkspacePath, ClientID string
	Request                              application.MailPublicationBindingRequest
	Reauthorize                          func(context.Context) error
}

type ServiceMailPublicationResult struct {
	Binding    application.MailPublicationBindingResult
	Invalidate func()
}

func mailPublicationFields(raw []byte) bool {
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return false
	}
	var action string
	if json.Unmarshal(object["action"], &action) != nil {
		return false
	}
	keys := []string{"action", "operation_id", "source_id", "generation"}
	var mode string
	if rawMode, ok := object["mode"]; ok {
		if json.Unmarshal(rawMode, &mode) != nil || mode != "nas-direct" {
			return false
		}
		keys = append(keys, "mode")
	}
	switch action {
	case "bind":
		keys = append(keys, "actor", "receipt")
	case "observe":
		keys = append(keys, "handle")
	default:
		return false
	}
	if len(object) != len(keys) {
		return false
	}
	for _, key := range keys {
		value, ok := object[key]
		var text string
		if !ok || json.Unmarshal(value, &text) != nil || text == "" && !(mode == "nas-direct" && (key == "source_id" || key == "generation")) {
			return false
		}
	}
	return true
}

func validServiceMailPublicationResult(result application.MailPublicationBindingResult, request application.MailPublicationBindingRequest, now time.Time) bool {
	if result.Schema != "anas.mail-publication-binding/v1" || !application.MailPublicationBindingReason(result.Reason) ||
		result.CheckedAt.IsZero() || result.CheckedAt.After(now.Add(2*time.Second)) || now.Sub(result.CheckedAt) > 5*time.Second {
		return false
	}
	if result.State == "unknown" || result.State == "mismatch" {
		return result.Reason != "bound" && result.Handle == "" && result.ExpiresAt == nil && result.Binding == nil && result.Verification == nil
	}
	if result.State != "complete" || result.Reason != "bound" || !serviceMailPublicationHandle.MatchString(result.Handle) ||
		result.ExpiresAt == nil || !result.ExpiresAt.Equal(result.CheckedAt.Add(60*time.Second)) || result.Binding == nil {
		return false
	}
	count, matches := 0, 0
	for _, source := range result.Binding.Sources {
		if source.ID == request.SourceID {
			count++
			if source.Generation == request.Generation {
				matches++
			}
		}
	}
	if request.Mode == "nas-direct" {
		if request.SourceID != "" || request.Generation != "" || result.Binding.NativeDirect == nil || len(result.Binding.Sources) != 0 {
			return false
		}
	} else if request.Mode != "" || count != 1 || matches != 1 {
		return false
	}
	if request.Action == "observe" {
		return result.Handle == request.Handle && result.Verification == nil
	}
	v := result.Verification
	return request.Action == "bind" && v != nil && v.Schema == "anas.mail-runtime-binding/v1" &&
		v.State == "complete" && v.Reason == "bound" && v.Receipt == request.Receipt &&
		v.Binding != nil && reflect.DeepEqual(v.Binding, result.Binding) && v.ExpiresAt != nil && v.ExpiresAt.After(now) && !v.CheckedAt.IsZero() &&
		!v.CheckedAt.After(result.CheckedAt) && result.CheckedAt.Sub(v.CheckedAt) <= 5*time.Second
}

func (h *handler) invokeServiceMailPublication(w http.ResponseWriter, r *http.Request, params map[string]string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if _, ok := supportedQuery(w, r); !ok {
		return
	}
	if params["application"] != "mail" {
		writeProblem(w, http.StatusNotFound, "not_found", "resource was not found")
		return
	}
	if h.serviceAPI.MailPublication == nil {
		writeProblem(w, http.StatusServiceUnavailable, "service_unavailable", "mail publication observation is unavailable")
		return
	}
	var input application.MailPublicationBindingRequest
	if !decodeAuthJSONLimitChecked(w, r, &input, 2048, mailPublicationFields) {
		return
	}
	if !serviceMailVerificationOperation.MatchString(input.OperationID) || !(input.Mode == "" && serviceMailPublicationUUID.MatchString(input.SourceID) && serviceMailPublicationUUID.MatchString(input.Generation) || input.Mode == "nas-direct" && input.SourceID == "" && input.Generation == "") ||
		input.Action == "bind" && (!serviceMailPublicationUUID.MatchString(input.Actor) || !serviceMailVerificationReceipt.MatchString(input.Receipt) || input.Handle != "") ||
		input.Action == "observe" && (!serviceMailPublicationHandle.MatchString(input.Handle) || input.Actor != "" || input.Receipt != "") {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "mail publication observation request is invalid")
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
	_, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	reauthorize := func(ctx context.Context) error {
		id, err := h.serviceAPI.Authenticate(ctx, token, string(PermissionMailVerificationRead), params["ws"], "mail")
		if err != nil || id != principal.ID {
			return ErrForbidden
		}
		return nil
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(35 * time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	observed, err := h.serviceAPI.MailPublication(ctx, ServiceMailPublicationCall{
		WorkspaceID: params["ws"], WorkspacePath: path, ClientID: principal.ID, Request: input, Reauthorize: reauthorize,
	})
	if err == nil && reauthorize(ctx) != nil {
		err = ErrMailVerificationUnknown
	}
	if err != nil || !validServiceMailPublicationResult(observed.Binding, input, time.Now()) {
		if observed.Invalidate != nil {
			observed.Invalidate()
		}
		writeProblem(w, http.StatusServiceUnavailable, "mail_publication_unknown", "mail publication runtime could not be confirmed")
		return
	}
	writeJSON(w, http.StatusOK, observed.Binding)
}
