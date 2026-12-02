package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

var ErrMailVerificationUnknown = errors.New("mail runtime binding unavailable")
var serviceMailVerificationOperation = regexp.MustCompile(`^verify-[a-f0-9]{32}$`)
var serviceMailVerificationReceipt = regexp.MustCompile(`^mvr-[a-f0-9]{64}$`)

type ServiceMailVerificationCall struct {
	WorkspaceID, WorkspacePath, ClientID string
	Request                              application.MailVerificationBindingRequest
	Reauthorize                          func(context.Context) error
}

type ServiceMailVerificationResult struct {
	Binding    application.MailVerificationBindingResult
	Invalidate func()
}

func mailVerificationFields(raw []byte) bool {
	var object map[string]json.RawMessage
	if json.Unmarshal(raw, &object) != nil || object == nil {
		return false
	}
	for key := range object {
		switch key {
		case "action", "actor", "operation_id", "receipt":
		default:
			return false
		}
	}
	var action string
	if json.Unmarshal(object["action"], &action) != nil {
		return false
	}
	if _, present := object["receipt"]; action == "capture" && present {
		return false
	}
	return true
}

func (h *handler) invokeServiceMailVerification(w http.ResponseWriter, r *http.Request, params map[string]string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if _, ok := supportedQuery(w, r); !ok {
		return
	}
	if params["application"] != "mail" {
		writeProblem(w, http.StatusNotFound, "not_found", "resource was not found")
		return
	}
	if h.serviceAPI.MailVerification == nil {
		writeProblem(w, http.StatusServiceUnavailable, "service_unavailable", "mail runtime binding is unavailable")
		return
	}
	var input application.MailVerificationBindingRequest
	if !decodeAuthJSONLimitChecked(w, r, &input, 2048, mailVerificationFields) {
		return
	}
	if !validServiceAuditValue(input.Actor, 256) || !serviceMailVerificationOperation.MatchString(input.OperationID) ||
		(input.Action != "capture" && input.Action != "revalidate") ||
		input.Action == "capture" && input.Receipt != "" ||
		input.Action == "revalidate" && !serviceMailVerificationReceipt.MatchString(input.Receipt) {
		writeProblem(w, http.StatusBadRequest, "invalid_request", "mail runtime binding request is invalid")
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
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	observed, err := h.serviceAPI.MailVerification(ctx, ServiceMailVerificationCall{
		WorkspaceID: params["ws"], WorkspacePath: path, ClientID: principal.ID, Request: input, Reauthorize: reauthorize,
	})
	if err == nil && reauthorize(ctx) != nil {
		err = ErrMailVerificationUnknown
	}
	result := observed.Binding
	valid := result.Schema == "anas.mail-runtime-binding/v1" && application.MailVerificationBindingReason(result.Reason) && !result.CheckedAt.IsZero()
	switch result.State {
	case "complete":
		valid = valid && result.Reason == "bound" && serviceMailVerificationReceipt.MatchString(result.Receipt) &&
			result.Binding != nil && result.ExpiresAt != nil && result.ExpiresAt.After(result.CheckedAt)
	case "mismatch", "unknown":
		valid = valid && result.Reason != "bound" && result.Receipt == "" && result.Binding == nil && result.ExpiresAt == nil
	default:
		valid = false
	}
	if err != nil || !valid {
		if observed.Invalidate != nil {
			observed.Invalidate()
		}
		writeProblem(w, http.StatusServiceUnavailable, "mail_verification_unknown", "mail runtime binding could not be confirmed")
		return
	}
	// All three states are successful observations. They are not readiness or
	// activation decisions, and mismatch/unknown never carry a usable receipt.
	writeJSON(w, http.StatusOK, result)
}
