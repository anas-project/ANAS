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
	if s == nil || !s.actionAdmission(action) {
		return hostaction.UserdataLimitResult{}, hostaction.ErrUnavailable
	}
	if s.authorizeAction(ctx, SystemSyncActor, p.WorkspaceID, action) != nil {
		return hostaction.UserdataLimitResult{}, hostaction.ErrDenied
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return hostaction.UserdataLimitResult{}, hostaction.ErrRequest
	}
	if _, err := hostaction.DecodeUserdataLimitParameters(action, raw); err != nil {
		return hostaction.UserdataLimitResult{}, err
	}
	request, err := HostActionRequest(action, s.options.Release, raw)
	if err != nil {
		return hostaction.UserdataLimitResult{}, err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return hostaction.UserdataLimitResult{}, hostaction.ErrUnavailable
	}
	key := hex.EncodeToString(random[:])
	spec, _ := hostaction.LookupAction(action)
	created, err := s.options.Store.CreateActionWithPolicyObserved(ctx, consolejobs.CreateSpec{WorkspaceID: p.WorkspaceID, Request: request, Mutating: spec.Mutating,
		Idempotency: consolejobs.IdempotencyInput{Principal: SystemSyncActor, Method: "POST", CanonicalPath: "/host/" + action, Key: key}}, action, key, spec.Policy, s.observer())
	created, err = s.finishInvoke(ctx, SystemSyncActor, created, err)
	if err != nil {
		return hostaction.UserdataLimitResult{}, err
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		job, err := s.options.Store.Get(ctx, created.Job.ID)
		if err != nil {
			return hostaction.UserdataLimitResult{}, hostaction.ErrUnavailable
		}
		switch job.Status {
		case consolejobs.StatusSucceeded:
			var r hostaction.UserdataLimitResult
			body, err := json.Marshal(job.Result["value"])
			if job.Action == nil || err != nil || json.Unmarshal(body, &r) != nil || r.Validate() != nil || r.Kind != p.Kind || r.Anchor != p.Anchor || r.Share != p.Share {
				return hostaction.UserdataLimitResult{}, hostaction.ErrUnavailable
			}
			return r, nil
		case consolejobs.StatusQueued, consolejobs.StatusRunning:
		default:
			return hostaction.UserdataLimitResult{}, hostaction.ErrUnavailable
		}
		select {
		case <-ctx.Done():
			return hostaction.UserdataLimitResult{}, ctx.Err()
		case <-ticker.C:
		}
	}
}
