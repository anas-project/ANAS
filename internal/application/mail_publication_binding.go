package application

import "time"

// MailPublicationBindingRequest is private service-to-service input. A handle
// identifies one previously observed runtime; it conveys no authorization.
// Bind requires the original, unexpired A receipt. Observe needs only the
// current restricted service grant and never captures or renews an A receipt.
type MailPublicationBindingRequest struct {
	Action      string `json:"action"`
	OperationID string `json:"operation_id"`
	SourceID    string `json:"source_id"`
	Generation  string `json:"generation"`
	Mode        string `json:"mode,omitempty"`
	Actor       string `json:"actor,omitempty"`
	Receipt     string `json:"receipt,omitempty"`
	Handle      string `json:"handle,omitempty"`
}

func (MailPublicationBindingRequest) String() string {
	return "[private mail publication binding request]"
}
func (r MailPublicationBindingRequest) GoString() string { return r.String() }

// MailPublicationBindingResult is an observation, never an activation or
// provider permission. Complete observes the exact original private versions
// and current runtime. The caller separately enforces its durable activated
// gate, original source identity, current gate/probe versions and PG epoch.
// Verification is present only for Bind and contains the unchanged A result.
// None of this DTO is a browser response, public ledger or audit payload.
type MailPublicationBindingResult struct {
	Schema       string                         `json:"schema"`
	State        string                         `json:"state"`
	Reason       string                         `json:"reason"`
	CheckedAt    time.Time                      `json:"checked_at"`
	ExpiresAt    *time.Time                     `json:"expires_at,omitempty"`
	Handle       string                         `json:"handle,omitempty"`
	Binding      *MailVerificationPublicBinding `json:"binding,omitempty"`
	Verification *MailVerificationBindingResult `json:"verification,omitempty"`
}

func (MailPublicationBindingResult) String() string {
	return "[private mail publication binding result]"
}
func (r MailPublicationBindingResult) GoString() string { return r.String() }

func MailPublicationBindingReason(reason string) bool {
	if MailVerificationBindingReason(reason) {
		return true
	}
	switch reason {
	case "publication_binding_unknown", "publication_binding_scope_mismatch",
		"publication_binding_capacity", "publication_binding_changed", "publication_binding_revoked":
		return true
	default:
		return false
	}
}
