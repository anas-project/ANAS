package hostaction

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/runtimequota"
)

const (
	ActionRuntimePrepare      = "runtime.limits.prepare"
	ActionRuntimeQuotaApply   = "runtime.quota.apply"
	ActionRuntimeLimitsCheck  = "runtime.limits.check"
	ActionRuntimeGuard        = consolejobs.InternalRuntimeGuardAction
	RuntimeLimitsActionSchema = "anas.host-action.runtime-limits/v1"
)

// Only selectors and expected identities cross the root boundary. Rates,
// paths, kernel IDs, commands and interface names come from host observations.
type RuntimeLimitsParameters struct {
	Schema       string `json:"schema"`
	WorkspaceID  string `json:"workspace_id"`
	DeploymentID string `json:"deployment_id"`
	Module       string `json:"module"`
	Instance     string `json:"instance"`
	Generation   string `json:"generation"`
	LimitsDigest string `json:"limits_digest"`
}

var runtimeWorkspaceID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// Core-generated deployment IDs contain uppercase UTC timestamp separators.
// They are artifact selectors, not managed instance IDs. Keep the same bounded
// single-component spelling as the file-access deployment context.
var runtimeDeploymentID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

func isRuntimeLimitsAction(action string) bool {
	return action == ActionRuntimePrepare || action == ActionRuntimeQuotaApply || action == ActionRuntimeLimitsCheck || action == ActionRuntimeGuard
}

func IsRuntimeLimitsAction(action string) bool { return isRuntimeLimitsAction(action) }

type runtimePeerContextKey struct{}
type runtimeGuardContextKey struct{}

func DecodeRuntimeLimitsParameters(body []byte) (RuntimeLimitsParameters, error) {
	var p RuntimeLimitsParameters
	if strictDecode(body, &p) != nil || p.Schema != RuntimeLimitsActionSchema || !runtimeWorkspaceID.MatchString(p.WorkspaceID) || !deployment.ValidManagedInstanceID(p.Module) || !deployment.ValidManagedInstanceID(p.Instance) || !runtimeDeploymentID.MatchString(p.DeploymentID) || !confirmationDigestPattern.MatchString(p.Generation) || !confirmationDigestPattern.MatchString(p.LimitsDigest) {
		return RuntimeLimitsParameters{}, ErrRequest
	}
	return p, nil
}

// Ready is deliberately conjunctive. Kernel quota/IFB availability alone must
// never be promoted to a verified running engine or an unlimited fallback.
type RuntimeLimitsResult struct {
	Schema          string             `json:"schema"`
	DeploymentID    string             `json:"deployment_id"`
	Instance        string             `json:"instance"`
	Generation      string             `json:"generation"`
	LimitsDigest    string             `json:"limits_digest"`
	QuotaVerified   bool               `json:"quota_verified"`
	SpaceKnown      bool               `json:"space_known"`
	SpaceVerified   bool               `json:"space_verified"`
	NetworkVerified bool               `json:"network_verified"`
	GuardVerified   bool               `json:"guard_verified"`
	Ready           bool               `json:"ready"`
	Quota           runtimequota.Usage `json:"quota"`
}

func (r RuntimeLimitsResult) Validate() error {
	if r.Schema != RuntimeLimitsActionSchema || !runtimeDeploymentID.MatchString(r.DeploymentID) || !deployment.ValidManagedInstanceID(r.Instance) || !confirmationDigestPattern.MatchString(r.Generation) || !confirmationDigestPattern.MatchString(r.LimitsDigest) || r.SpaceVerified && !r.SpaceKnown || r.Ready != (r.SpaceKnown && r.QuotaVerified && r.SpaceVerified && r.NetworkVerified && r.GuardVerified) {
		return ErrRequest
	}
	return nil
}

// Package-private fixture seam. Production always uses the compiled backend.
var runRuntimeLimits = executeLocalRuntimeLimits

func executeRuntimeLimits(ctx context.Context, call *Invocation, journal AuditJournal) (actionabi.Event, error) {
	if ctx == nil || call == nil || !call.peer.verified || journal == nil || !isRuntimeLimitsAction(call.request.Action) || !call.used.CompareAndSwap(false, true) {
		return actionabi.Event{}, ErrUnavailable
	}
	p, err := DecodeRuntimeLimitsParameters(call.request.Parameters)
	if err != nil {
		return actionabi.Event{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if call.runtimeOnly {
		ctx = context.WithValue(ctx, runtimePeerContextKey{}, call.peer)
	}
	auditEvent := func(kind, outcome string) audit.Event {
		return audit.Event{Type: kind, Actor: fmt.Sprintf("uid:%d", call.peer.uid), Outcome: outcome, Details: map[string]any{"action": call.request.Action, "job_id": call.request.JobID, "invocation_id": call.request.InvocationID, "parameters_digest": consolejobs.DigestRequest(call.request.Parameters)}}
	}
	if _, err := journal.AppendContext(ctx, auditEvent("host_action_started", "")); err != nil {
		return actionabi.Event{}, ErrAudit
	}
	r, runErr := runRuntimeLimits(ctx, call.request.Action, p)
	if runErr == nil {
		runErr = ctx.Err()
	}
	e := actionabi.Event{ABI: actionabi.Version, JobID: call.request.JobID, InvocationID: call.request.InvocationID, Type: "error", Error: &actionabi.Failure{Outcome: actionabi.Failed, Code: "runtime_limits_failed", Message: "Runtime limits could not be confirmed"}}
	outcome := actionabi.Failed
	if runErr == nil && r.Validate() == nil {
		body, err := json.Marshal(r)
		if err == nil {
			changed := call.request.Action == ActionRuntimePrepare || call.request.Action == ActionRuntimeGuard
			e.Type, e.Error, e.Result = "result", nil, &actionabi.Result{Outcome: actionabi.Succeeded, Changed: &changed, Value: body}
			outcome = actionabi.Succeeded
		}
	}
	finish, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer done()
	if _, err := journal.AppendContext(finish, auditEvent("host_action_completed", string(outcome))); err != nil {
		return actionabi.Event{}, ErrAudit
	}
	return e, nil
}
