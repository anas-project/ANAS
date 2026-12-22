package hostaction

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consolejobs"
)

// Home and shared-directory usage limits. Core keeps the intended limits; these
// actions write one limit into the Btrfs quota of an existing, recorded
// subvolume and read its usage back, or (kind quota, on an administrator's
// request) turn quota accounting on or off. They never create, move or delete
// a directory.
const (
	ActionUserdataLimitApply  = "userdata.limit.apply"
	ActionUserdataLimitRead   = "userdata.limit.read"
	UserdataLimitActionSchema = "anas.host-action.userdata-limit/v1"
	UserdataLimitHome         = "home"
	UserdataLimitShare        = "share"
	// UserdataQuota turns Btrfs quota accounting on or off for the filesystem
	// holding userdata. Off drops every kernel limit; Core keeps its record.
	UserdataQuota = "quota"
)

var userdataAnchor = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type UserdataLimitParameters struct {
	Schema      string `json:"schema"`
	WorkspaceID string `json:"workspace_id"`
	Kind        string `json:"kind"`
	Anchor      string `json:"anchor,omitempty"`
	Share       string `json:"share,omitempty"`
	LimitBytes  int64  `json:"limit_bytes"`
	Enabled     bool   `json:"enabled,omitempty"`
}

// UserdataLimitResult reports what the kernel enforces. Supported is false on
// a filesystem without Btrfs quotas; that is not "unlimited".
type UserdataLimitResult struct {
	Schema    string `json:"schema"`
	Kind      string `json:"kind"`
	Anchor    string `json:"anchor,omitempty"`
	Share     string `json:"share,omitempty"`
	Supported bool   `json:"supported"`
	// Filesystem state, filled for every kind.
	Btrfs        bool   `json:"btrfs"`
	QuotaEnabled bool   `json:"quota_enabled"`
	Rescanning   bool   `json:"rescanning"`
	UsageKnown   bool   `json:"usage_known"`
	UsedBytes    uint64 `json:"used_bytes"`
	HasLimit     bool   `json:"has_limit"`
	LimitBytes   uint64 `json:"limit_bytes"`
}

func isUserdataLimitAction(action string) bool {
	return action == ActionUserdataLimitApply || action == ActionUserdataLimitRead
}

// isWorkspaceAction is the family a registered non-root daemon peer may call:
// each request names one registered workspace that peer owns.
func isWorkspaceAction(action string) bool {
	return action == ActionBackupCopy || isRuntimeLimitsAction(action) || isUserdataLimitAction(action)
}

// IsWorkspaceAction reports the workspace-scoped family a registered non-root
// daemon may run.
func IsWorkspaceAction(action string) bool { return isWorkspaceAction(action) }

// IsUserdataLimitAction reports the Home and shared-directory limit actions.
func IsUserdataLimitAction(action string) bool { return isUserdataLimitAction(action) }

func validShareName(name string) bool {
	return name != "" && len(name) <= 255 && name != "." && name != ".." && name != "Home" && !strings.ContainsAny(name, "/\\\x00")
}

func DecodeUserdataLimitParameters(action string, body []byte) (UserdataLimitParameters, error) {
	var p UserdataLimitParameters
	if strictDecode(body, &p) != nil || p.Schema != UserdataLimitActionSchema || !runtimeWorkspaceID.MatchString(p.WorkspaceID) || p.LimitBytes < 0 {
		return UserdataLimitParameters{}, ErrRequest
	}
	switch p.Kind {
	case UserdataLimitHome:
		if !userdataAnchor.MatchString(p.Anchor) || p.Share != "" || p.Enabled {
			return UserdataLimitParameters{}, ErrRequest
		}
	case UserdataLimitShare:
		if p.Anchor != "" || !validShareName(p.Share) || p.Enabled {
			return UserdataLimitParameters{}, ErrRequest
		}
	case UserdataQuota:
		if p.Anchor != "" || p.Share != "" || p.LimitBytes != 0 || action == ActionUserdataLimitRead && p.Enabled {
			return UserdataLimitParameters{}, ErrRequest
		}
	default:
		return UserdataLimitParameters{}, ErrRequest
	}
	if action == ActionUserdataLimitRead && p.LimitBytes != 0 {
		return UserdataLimitParameters{}, ErrRequest
	}
	return p, nil
}

// workspaceOfAction returns the registered workspace a workspace-family
// request names, for the invocation ledger and peer checks.
func workspaceOfAction(action string, body []byte) (string, error) {
	if action == ActionBackupCopy {
		p, err := DecodeBackupCopyParameters(body)
		return p.WorkspaceID, err
	}
	if isRuntimeLimitsAction(action) {
		p, err := DecodeRuntimeLimitsParameters(body)
		return p.WorkspaceID, err
	}
	if isUserdataLimitAction(action) {
		p, err := DecodeUserdataLimitParameters(action, body)
		return p.WorkspaceID, err
	}
	return "", ErrRequest
}

func (r UserdataLimitResult) Validate() error {
	if r.Schema != UserdataLimitActionSchema || (r.Kind != UserdataLimitHome && r.Kind != UserdataLimitShare && r.Kind != UserdataQuota) ||
		r.Kind == UserdataLimitHome && !userdataAnchor.MatchString(r.Anchor) || r.Kind == UserdataLimitShare && !validShareName(r.Share) ||
		r.Kind == UserdataQuota && (r.Anchor != "" || r.Share != "" || r.UsageKnown || r.HasLimit) ||
		r.QuotaEnabled && !r.Btrfs || r.Rescanning && !r.QuotaEnabled || r.Supported && !r.QuotaEnabled ||
		!r.Supported && (r.UsageKnown || r.HasLimit) || !r.HasLimit && r.LimitBytes != 0 {
		return ErrRequest
	}
	return nil
}

// Package-private fixture seam. Production always uses the compiled backend.
var runUserdataLimit = executeLocalUserdataLimit

func executeUserdataLimit(ctx context.Context, call *Invocation, journal AuditJournal) (actionabi.Event, error) {
	if ctx == nil || call == nil || !call.peer.verified || journal == nil || !isUserdataLimitAction(call.request.Action) || !call.used.CompareAndSwap(false, true) {
		return actionabi.Event{}, ErrUnavailable
	}
	p, err := DecodeUserdataLimitParameters(call.request.Action, call.request.Parameters)
	if err != nil {
		return actionabi.Event{}, err
	}
	return executeAuditedWorkspace(ctx, call, journal, "userdata_limit_failed", "Usage limit could not be confirmed", func(ctx context.Context) ([]byte, error) {
		r, err := runUserdataLimit(ctx, call.request.Action, p)
		if err != nil || r.Validate() != nil {
			return nil, ErrActionFailed
		}
		return json.Marshal(r)
	})
}

func executeRegisteredBackup(ctx context.Context, call *Invocation, journal AuditJournal) (actionabi.Event, error) {
	if ctx == nil || call == nil || !call.peer.verified || journal == nil || call.request.Action != ActionBackupCopy || !call.used.CompareAndSwap(false, true) {
		return actionabi.Event{}, ErrUnavailable
	}
	p, err := DecodeBackupCopyParameters(call.request.Parameters)
	if err != nil {
		return actionabi.Event{}, err
	}
	return executeAuditedWorkspace(ctx, call, journal, "backup_copy_failed", "Backup copy could not be confirmed", func(ctx context.Context) ([]byte, error) {
		if err := executeBackupCopy(ctx, call.peer, p); err != nil {
			return nil, err
		}
		return json.Marshal(p)
	})
}

func executeAuditedWorkspace(ctx context.Context, call *Invocation, journal AuditJournal, code, message string, run func(context.Context) ([]byte, error)) (actionabi.Event, error) {
	spec, ok := LookupAction(call.request.Action)
	if !ok {
		return actionabi.Event{}, ErrRequest
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(spec.Timeout)*time.Second)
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
	body, runErr := run(ctx)
	e := actionabi.Event{ABI: actionabi.Version, JobID: call.request.JobID, InvocationID: call.request.InvocationID, Type: "error", Error: &actionabi.Failure{Outcome: actionabi.Failed, Code: code, Message: message}}
	outcome := actionabi.Failed
	if runErr == nil && ctx.Err() == nil {
		e.Type, e.Error, e.Result = "result", nil, &actionabi.Result{Outcome: actionabi.Succeeded, Changed: &spec.Mutating, Value: body}
		outcome = actionabi.Succeeded
	}
	finish, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer done()
	if _, err := journal.AppendContext(finish, auditEvent("host_action_completed", string(outcome))); err != nil {
		return actionabi.Event{}, ErrAudit
	}
	return e, nil
}
