package jobexecutor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
)

// InvokeRuntimeLimits prepares/checks only an administrator-frozen runtime
// policy. It uses the existing jobs, release binding, audit and hostd runner.
// There is no direct privileged call from an HTTP/service request.
func (s *HostActionService) InvokeRuntimeLimits(ctx context.Context, actor, workspace, action string, p hostaction.RuntimeLimitsParameters, key string) (consolejobs.CreateResult, error) {
	if action != hostaction.ActionRuntimePrepare && action != hostaction.ActionRuntimeQuotaApply && action != hostaction.ActionRuntimeLimitsCheck {
		return consolejobs.CreateResult{}, hostaction.ErrRequest
	}
	return s.invokeRuntimeLimits(ctx, actor, workspace, action, p, key)
}

func (s *HostActionService) invokeRuntimeLimits(ctx context.Context, actor, workspace, action string, p hostaction.RuntimeLimitsParameters, key string) (consolejobs.CreateResult, error) {
	if s == nil || !s.actionAdmission(action) {
		return consolejobs.CreateResult{}, hostaction.ErrUnavailable
	}
	if p.WorkspaceID != workspace || s.authorizeAction(ctx, actor, workspace, action) != nil {
		return consolejobs.CreateResult{}, hostaction.ErrDenied
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return consolejobs.CreateResult{}, hostaction.ErrRequest
	}
	request, err := HostActionRequest(action, s.options.Release, raw)
	if err != nil {
		return consolejobs.CreateResult{}, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return consolejobs.CreateResult{}, hostaction.ErrUnavailable
	}
	spec, _ := hostaction.LookupAction(action)
	result, err := s.options.Store.CreateActionWithPolicyObserved(ctx, consolejobs.CreateSpec{WorkspaceID: workspace, Request: request, Mutating: spec.Mutating,
		Idempotency: consolejobs.IdempotencyInput{Principal: actor, Method: "POST", CanonicalPath: "/host/" + action, Key: key}}, action, hex.EncodeToString(random[:]), spec.Policy, s.observer())
	return s.finishInvoke(ctx, actor, result, err)
}

// CheckRuntimeLimits is an internal daemon read, owned by the existing action
// worker. A service authorization must be checked by Core before/after it;
// the system actor has no authority for runtime preparation or mutations.
func (s *HostActionService) CheckRuntimeLimits(ctx context.Context, p hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error) {
	return s.waitRuntimeLimits(ctx, p, hostaction.ActionRuntimeLimitsCheck)
}

// Guard is daemon-internal: service HTTP callers cannot enqueue this action.
func (s *HostActionService) GuardRuntimeLimits(ctx context.Context, p hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error) {
	return s.waitRuntimeLimits(ctx, p, hostaction.ActionRuntimeGuard)
}

func (s *HostActionService) waitRuntimeLimits(ctx context.Context, p hostaction.RuntimeLimitsParameters, action string) (hostaction.RuntimeLimitsResult, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return hostaction.RuntimeLimitsResult{}, hostaction.ErrUnavailable
	}
	created, err := s.invokeRuntimeLimits(ctx, SystemSyncActor, p.WorkspaceID, action, p, hex.EncodeToString(random[:]))
	if err != nil {
		return hostaction.RuntimeLimitsResult{}, err
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		job, err := s.options.Store.Get(ctx, created.Job.ID)
		if err != nil {
			return hostaction.RuntimeLimitsResult{}, hostaction.ErrUnavailable
		}
		if job.Status == consolejobs.StatusSucceeded {
			if job.Action == nil {
				return hostaction.RuntimeLimitsResult{}, hostaction.ErrUnavailable
			}
			var r hostaction.RuntimeLimitsResult
			body, err := json.Marshal(job.Result["value"])
			if err != nil || json.Unmarshal(body, &r) != nil || r.Validate() != nil || r.DeploymentID != p.DeploymentID || r.Instance != p.Instance || r.Generation != p.Generation || r.LimitsDigest != p.LimitsDigest {
				return hostaction.RuntimeLimitsResult{}, hostaction.ErrUnavailable
			}
			return r, nil
		}
		if job.Status != consolejobs.StatusQueued && job.Status != consolejobs.StatusRunning {
			return hostaction.RuntimeLimitsResult{}, hostaction.ErrUnavailable
		}
		select {
		case <-ctx.Done():
			return hostaction.RuntimeLimitsResult{}, ctx.Err()
		case <-ticker.C:
		}
	}
}

// ExpireRuntimeGuardHistory is daemon maintenance, not an HTTP operation.
// Audit persists before the existing journal records its exact deletion set.
func (s *HostActionService) ExpireRuntimeGuardHistory(ctx context.Context) error {
	if s == nil {
		return hostaction.ErrUnavailable
	}
	for batch := 0; batch < 16; batch++ {
		count, err := s.options.Store.ExpireRuntimeGuards(ctx, func(ctx context.Context, count int, cutoff time.Time) error {
			_, err := s.options.Journal.AppendContext(ctx, audit.Event{Type: "host_guard_history_prune", Actor: SystemSyncActor, Outcome: "admitted", Details: map[string]any{"count": count, "terminal_before": cutoff.Format(time.RFC3339Nano)}})
			if err != nil {
				return hostaction.ErrAudit
			}
			return nil
		})
		if err != nil {
			return err
		}
		if count < 4096 {
			return nil
		}
	}
	return nil
}
