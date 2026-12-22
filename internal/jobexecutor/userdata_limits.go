package jobexecutor

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
)

// ApplyUserdataLimit writes one Home or shared-directory limit through the
// existing action queue, audit and hostd runner, and waits for the readback.
// The caller must already have authorized the service request; the system
// actor carries no other authority.
func (s *HostActionService) ApplyUserdataLimit(ctx context.Context, p hostaction.UserdataLimitParameters) (hostaction.UserdataLimitResult, error) {
	return s.waitUserdataLimit(ctx, hostaction.ActionUserdataLimitApply, p)
}

// ReadUserdataLimit reads one Home or shared-directory usage and limit.
func (s *HostActionService) ReadUserdataLimit(ctx context.Context, p hostaction.UserdataLimitParameters) (hostaction.UserdataLimitResult, error) {
	return s.waitUserdataLimit(ctx, hostaction.ActionUserdataLimitRead, p)
}

func (s *HostActionService) waitUserdataLimit(ctx context.Context, action string, p hostaction.UserdataLimitParameters) (hostaction.UserdataLimitResult, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return hostaction.UserdataLimitResult{}, hostaction.ErrRequest
	}
	if _, err := hostaction.DecodeUserdataLimitParameters(action, raw); err != nil {
		return hostaction.UserdataLimitResult{}, err
	}
	body, err := s.waitWorkspaceAction(ctx, action, p.WorkspaceID, raw)
	if err != nil {
		return hostaction.UserdataLimitResult{}, err
	}
	var r hostaction.UserdataLimitResult
	if json.Unmarshal(body, &r) != nil || r.Validate() != nil || r.Kind != p.Kind || r.Anchor != p.Anchor || r.Share != p.Share {
		return hostaction.UserdataLimitResult{}, hostaction.ErrUnavailable
	}
	return r, nil
}

// CopyBackupTree waits for a terminal result for this exact registered tree.
func (s *HostActionService) CopyBackupTree(ctx context.Context, p hostaction.BackupCopyParameters) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return hostaction.ErrRequest
	}
	if _, err = hostaction.DecodeBackupCopyParameters(raw); err != nil {
		return err
	}
	body, err := s.waitWorkspaceAction(ctx, hostaction.ActionBackupCopy, p.WorkspaceID, raw)
	if err != nil {
		return err
	}
	got, err := hostaction.DecodeBackupCopyParameters(body)
	if err != nil || got != p {
		return hostaction.ErrUnavailable
	}
	return nil
}

func (s *HostActionService) waitWorkspaceAction(ctx context.Context, action, workspace string, raw []byte) ([]byte, error) {
	if s == nil || !s.actionAdmission(action) {
		return nil, hostaction.ErrUnavailable
	}
	if s.authorizeAction(ctx, SystemSyncActor, workspace, action) != nil {
		return nil, hostaction.ErrDenied
	}
	request, err := HostActionRequest(action, s.options.Release, raw)
	if err != nil {
		return nil, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, hostaction.ErrUnavailable
	}
	key := hex.EncodeToString(random[:])
	spec, _ := hostaction.LookupAction(action)
	created, err := s.options.Store.CreateActionWithPolicyObserved(ctx, consolejobs.CreateSpec{WorkspaceID: workspace, Request: request, Mutating: spec.Mutating,
		Idempotency: consolejobs.IdempotencyInput{Principal: SystemSyncActor, Method: "POST", CanonicalPath: "/host/" + action, Key: key}}, action, key, spec.Policy, s.observer())
	created, err = s.finishInvoke(ctx, SystemSyncActor, created, err)
	if err != nil {
		return nil, err
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		job, err := s.options.Store.Get(ctx, created.Job.ID)
		if err != nil {
			return nil, hostaction.ErrUnavailable
		}
		switch job.Status {
		case consolejobs.StatusSucceeded:
			if job.Action == nil || job.Action.Name != action {
				return nil, hostaction.ErrUnavailable
			}
			return json.Marshal(job.Result["value"])
		case consolejobs.StatusQueued, consolejobs.StatusRunning:
		default:
			return nil, hostaction.ErrUnavailable
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
