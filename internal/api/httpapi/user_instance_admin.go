package httpapi

import (
	"context"
	"net/http"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
)

type InstanceAdmin func(ctx context.Context, workspace, workspaceID, actor string, q userinstance.AdminRequest) ([]userinstance.AdminEntry, error)

func (h *handler) administerInstances(w http.ResponseWriter, r *http.Request, params map[string]string) {
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := supportedQuery(w, r); !ok {
		return
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok || principal.Role != "owner" || principal.ID == "" {
		writeProblem(w, 403, "forbidden", "owner required")
		return
	}
	ws, ok := h.registry.Resolve(params["ws"])
	if !ok {
		writeProblem(w, 404, "workspace_not_found", "workspace not found")
		return
	}
	var q userinstance.AdminRequest
	if !decodeAuthJSONLimitChecked(w, r, &q, 1024, func(raw []byte) bool { return actionabi.DecodeTypedObject(raw, &q) == nil }) {
		return
	}
	if !q.Valid() || q.Action != "list" && (!deployment.ValidManagedInstanceID(q.Module) || deployment.ValidateID(q.Deployment) != nil) {
		writeProblem(w, 400, "managed_instance_request_invalid", "invalid instance request")
		return
	}
	rows, err := h.instanceAdmin(r.Context(), ws, params["ws"], principal.ID, q)
	if err != nil {
		writeProblem(w, 503, "managed_instance_outcome_unknown", "refresh to confirm instance state")
		return
	}
	writeJSON(w, 200, map[string]any{"instances": rows})
}

func inventoryInstanceAdmin(context.Context, string, string, string, userinstance.AdminRequest) ([]userinstance.AdminEntry, error) {
	return nil, ErrForbidden
}
