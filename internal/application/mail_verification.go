package application

import "time"

// MailVerificationBindingRequest is private service-to-service input. Actor is
// declared audit context, never an authorization decision. A receipt must not be
// copied into browser responses, logs, audit details or durable public views.
type MailVerificationBindingRequest struct {
	Action      string `json:"action"`
	Actor       string `json:"actor"`
	OperationID string `json:"operation_id"`
	Receipt     string `json:"receipt,omitempty"`
}

func (MailVerificationBindingRequest) String() string     { return "[private mail binding request]" }
func (r MailVerificationBindingRequest) GoString() string { return r.String() }

// MailVerificationBindingResult describes a host observation, not readiness.
// Complete never means a provider was enabled, a canary succeeded, or a message
// reached its destination. Only complete results carry a private receipt.
type MailVerificationBindingResult struct {
	Schema    string                         `json:"schema"`
	State     string                         `json:"state"`
	Reason    string                         `json:"reason"`
	CheckedAt time.Time                      `json:"checked_at"`
	ExpiresAt *time.Time                     `json:"expires_at"`
	Receipt   string                         `json:"receipt,omitempty"`
	Binding   *MailVerificationPublicBinding `json:"binding,omitempty"`
}

func (MailVerificationBindingResult) String() string     { return "[private mail binding result]" }
func (r MailVerificationBindingResult) GoString() string { return r.String() }

type MailVerificationPublicBinding struct {
	DesiredConfigVersion string                        `json:"desired_config_version"`
	DeploymentID         string                        `json:"deployment_id"`
	MailArtifactID       string                        `json:"mail_artifact_id"`
	MailVersion          string                        `json:"mail_version"`
	MailRevision         int                           `json:"mail_revision"`
	MailOrigin           string                        `json:"mail_origin"`
	WebmailOrigin        string                        `json:"webmail_origin"`
	Limits               MailVerificationLimits        `json:"limits"`
	IngressCapacityBytes int64                         `json:"ingress_capacity_bytes"`
	Sources              []MailVerificationSource      `json:"sources"`
	NativeDirect         *MailVerificationNativeDirect `json:"native_direct,omitempty"`
	Outbound             MailVerificationOutbound      `json:"outbound"`
}

// NativeDirect is emitted only from the exact managed receiving_mode=direct
// descriptor when both loaded runtimes agree and no cloud source is configured.
// It is a configuration observation, never a public-reachability assertion.
type MailVerificationNativeDirect struct {
	Generation string `json:"generation"`
	SMTPHost   string `json:"smtp_host"`
}

type MailVerificationLimits struct {
	Domains       []string `json:"domains"`
	MaxAdditional int      `json:"max_additional"`
	MaxAliases    int      `json:"max_aliases"`
	CapacityBytes int64    `json:"capacity_bytes"`
	SendPerMinute int      `json:"send_per_minute"`
}

type MailVerificationSource struct {
	ID            string   `json:"id"`
	Generation    string   `json:"generation"`
	Provider      string   `json:"provider"`
	Mode          string   `json:"mode"`
	Origin        string   `json:"origin"`
	Domains       []string `json:"domains"`
	CapacityBytes int64    `json:"capacity_bytes"`
	DeliveredDays int      `json:"delivered_days"`
	Notifications bool     `json:"notifications"`
}

type MailVerificationOutbound struct {
	Default  string                            `json:"default"`
	Domains  map[string]string                 `json:"domains"`
	Profiles []MailVerificationOutboundProfile `json:"profiles"`
}

type MailVerificationOutboundProfile struct {
	ID                 string `json:"id"`
	Provider           string `json:"provider"`
	Host               string `json:"host"`
	Port               int    `json:"port"`
	TLS                string `json:"tls"`
	UsesAuthentication bool   `json:"uses_authentication"`
}

// MailVerificationBindingReason is deliberately closed. It prevents any host,
// Docker, parser, configuration or provider error text from crossing the API.
func MailVerificationBindingReason(reason string) bool {
	switch reason {
	case "bound", "workspace_unavailable", "workspace_busy", "configuration_transaction",
		"runtime_transition", "credential_rotation", "managed_configuration_unavailable",
		"frozen_artifact_unavailable", "desired_not_applied", "secret_not_applied",
		"runtime_binding_unavailable", "policy_not_applied", "runtime_not_observed",
		"runtime_ambiguous", "runtime_not_healthy", "runtime_binding_mismatch",
		"configuration_changed", "secret_changed", "deployment_changed", "artifact_changed",
		"policy_changed", "runtime_binding_changed", "runtime_changed",
		"receipt_unknown", "receipt_expired", "receipt_scope_mismatch", "receipt_capacity",
		"observation_unavailable", "authorization_changed":
		return true
	default:
		return false
	}
}
