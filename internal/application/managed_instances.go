package application

import "context"

type ManagedInstanceRequest struct {
	Module             string `json:"-"`
	Instance           string `json:"-"`
	Action             string `json:"-"`
	DeploymentID       string `json:"deployment_id"`
	RequestID          string `json:"request_id"`
	TimeoutSeconds     int64  `json:"timeout_seconds"`
	ExpectedGeneration string `json:"expected_generation,omitempty"`
}

type ManagedInstanceResult struct {
	DashboardEndpoint string `json:"dashboard_endpoint,omitempty"`
	DeploymentID      string `json:"deployment_id"`
	Instance          string `json:"instance"`
	State             string `json:"state"`
	Health            string `json:"health"`
	Generation        string `json:"generation"`
	LimitsPrepared    bool   `json:"limits_prepared,omitempty"`
	LimitsReady       bool   `json:"limits_ready,omitempty"`
	LimitsProblem     string `json:"limits_problem,omitempty"`
}

// Callbacks are trusted service wiring, never fields in an HTTP request.
// Check must re-read the caller's current service grant under the runtime lock.
// Record must durably audit before a write; failure after a write is unknown.
type ManagedInstanceCall struct {
	Request ManagedInstanceRequest
	Check   func(context.Context) error
	Record  func(context.Context, string) error
}

type ManagedInstanceService interface {
	ControlManagedInstance(context.Context, ManagedInstanceCall) (ManagedInstanceResult, error)
}
