package httpapi

import (
	"context"
	"encoding/json"
	"github.com/anas-project/ANAS/internal/serviceauth"
	"net/http"
	"strings"
	"time"
)

type ServiceMailTransferCall struct {
	WorkspaceID, WorkspacePath, ClientID string
	Token                                string `json:"-"`
	Envelope                             serviceauth.MailTransferEnvelope
	Ticket                               string `json:"-"`
	Reauthorize                          func(context.Context) error
}

func transferTicketFields(raw []byte, consume bool, authority ...bool) bool {
	reverse := len(authority) == 1 && authority[0]
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	expected := 4
	if reverse {
		expected++
	}
	if consume {
		expected++
	}
	if len(fields) != expected {
		return false
	}
	for k, b := range fields {
		if k != "source" && k != "target" && k != "action" && k != "body_sha256" && !(consume && k == "ticket") && !(reverse && k == "not_after") {
			return false
		}
		var v string
		if string(b) == "null" || json.Unmarshal(b, &v) != nil || v == "" {
			return false
		}
	}
	return true
}
func (h *handler) transferTicketCall(w http.ResponseWriter, r *http.Request, params map[string]string, consume bool) (ServiceMailTransferCall, bool) {
	var empty ServiceMailTransferCall
	authorityRoute := strings.Contains(r.URL.Path, "/mail-address-transfer-authority-ticket")
	mailSide := !consume && !authorityRoute || consume && authorityRoute
	fromMailSocket, _ := r.Context().Value(mailInstallListenerContextKey{}).(bool)
	if mailSide != fromMailSocket {
		writeProblem(w, 404, "not_found", "resource was not found")
		return empty, false
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if _, ok := supportedQuery(w, r); !ok {
		return empty, false
	}
	if params["application"] != "mail" {
		writeProblem(w, 404, "not_found", "resource was not found")
		return empty, false
	}
	var in struct {
		serviceauth.MailTransferEnvelope
		Ticket string `json:"ticket,omitempty"`
	}
	if !decodeAuthJSONLimitChecked(w, r, &in, 1024, func(b []byte) bool {
		return transferTicketFields(b, consume, strings.Contains(r.URL.Path, "/mail-address-transfer-authority-ticket"))
	}) {
		return empty, false
	}
	if !in.MailTransferEnvelope.Valid() || consume && len(in.Ticket) != 69 || !consume && in.Ticket != "" {
		writeProblem(w, 400, "invalid_request", "mail transfer machine request is invalid")
		return empty, false
	}
	path, ok := h.registry.Resolve(params["ws"])
	if !ok {
		writeProblem(w, 404, "workspace_not_found", "workspace was not found")
		return empty, false
	}
	p, ok := PrincipalFromContext(r.Context())
	if !ok || p.Role != "service" {
		writeProblem(w, 401, "unauthorized", "service authentication is required")
		return empty, false
	}
	_, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	permission, consumePermission, _ := serviceauth.TransferPermissions(in.MailTransferEnvelope)
	if consume {
		permission = consumePermission
	}
	authorityPath := strings.Contains(r.URL.Path, "/mail-address-transfer-authority-ticket")
	if authorityPath != (in.Action == "authority") {
		writeProblem(w, 400, "invalid_request", "mail transfer purpose does not match route")
		return empty, false
	}
	reauth := func(ctx context.Context) error {
		id, e := h.serviceAPI.Authenticate(ctx, token, permission, params["ws"], "mail")
		if e != nil || id != p.ID {
			return ErrForbidden
		}
		return nil
	}
	return ServiceMailTransferCall{WorkspaceID: params["ws"], WorkspacePath: path, ClientID: p.ID, Token: token, Envelope: in.MailTransferEnvelope, Ticket: in.Ticket, Reauthorize: reauth}, true
}
func (h *handler) issueServiceMailTransfer(w http.ResponseWriter, r *http.Request, params map[string]string) {
	call, ok := h.transferTicketCall(w, r, params, false)
	if !ok {
		return
	}
	if h.serviceAPI.MailTransferIssue == nil {
		writeProblem(w, 503, "mail_transfer_unavailable", "mail transfer machine binding is unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	result, revoke, e := h.serviceAPI.MailTransferIssue(ctx, call)
	valid := result.Schema == "anas.mail-address-transfer-ticket/v1" && result.MailTransferEnvelope == call.Envelope && result.Workspace == call.WorkspaceID && len(result.Ticket) == 69 && strings.HasPrefix(result.Ticket, "mat1-") && !result.IssuedAt.IsZero() && result.ExpiresAt.After(result.IssuedAt) && result.ExpiresAt.Sub(result.IssuedAt) <= serviceauth.MailTransferTicketLifetime && time.Now().Before(result.ExpiresAt)
	if e != nil || !valid || call.Reauthorize(ctx) != nil {
		if revoke != nil {
			revoke()
		}
		writeProblem(w, 503, "mail_transfer_unavailable", "mail transfer machine binding could not be confirmed")
		return
	}
	writeJSON(w, 200, result)
}
func (h *handler) consumeServiceMailTransfer(w http.ResponseWriter, r *http.Request, params map[string]string) {
	call, ok := h.transferTicketCall(w, r, params, true)
	if !ok {
		return
	}
	if h.serviceAPI.MailTransferConsume == nil {
		writeProblem(w, 503, "mail_transfer_unavailable", "mail transfer machine binding is unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	result, e := h.serviceAPI.MailTransferConsume(ctx, call)
	if e != nil || result.Schema != "anas.mail-address-transfer-machine/v1" || result.MailTransferEnvelope != call.Envelope || result.Workspace != call.WorkspaceID || result.TargetClientID != call.ClientID || result.SourceClientID == "" || result.SourceClientID == result.TargetClientID || result.CheckedAt.IsZero() || call.Reauthorize(ctx) != nil {
		writeProblem(w, 503, "mail_transfer_unavailable", "mail transfer machine binding could not be confirmed")
		return
	}
	writeJSON(w, 200, result)
}
