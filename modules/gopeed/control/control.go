// Package control adapts Gopeed's configuration and engine work to the shared
// per-user-instance lifecycle in internal/userinstance/control. Capacity,
// wake, idle stop and revocation are implemented there, not here.
package control

import (
	"context"
	"time"

	shared "github.com/anas-project/ANAS/internal/userinstance/control"
	"github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

type (
	Lifecycle         = shared.Lifecycle
	Lease             = shared.Lease
	Binding           = shared.Binding
	Admission         = shared.Admission
	EnginePreparation = shared.EnginePreparation
	IdleDecision      = shared.IdleDecision
	CapacitySnapshot  = shared.CapacitySnapshot
)

var (
	ErrDenied          = shared.ErrDenied
	ErrCapacity        = shared.ErrCapacity
	ErrTransition      = shared.ErrTransition
	ErrRestartRequired = shared.ErrRestartRequired
	ErrLifecycleConfig = shared.ErrLifecycleConfig
)

// Work is produced by the authenticated engine adapter. Known must be false
// when listing tasks/config/extension state fails or leaves unobserved work.
// A completed BT task can still set SeedingRequired even with zero upload.
type Work struct {
	Known                                                    bool
	Queued, Downloading, Resolving, Checking, PostProcessing int64
	OtherWork, SeedingRequired                               bool
}

// Shared reduces engine work to what the shared lifecycle needs: whether the
// observation is trustworthy and why the engine must keep running. Invalid
// counters are an unknown observation, so they keep the instance running.
func (w Work) Shared() shared.Work {
	if !w.Known || w.Queued < 0 || w.Downloading < 0 || w.Resolving < 0 || w.Checking < 0 || w.PostProcessing < 0 {
		return shared.Work{}
	}
	if w.Queued > 0 || w.Downloading > 0 || w.Resolving > 0 || w.Checking > 0 || w.PostProcessing > 0 || w.OtherWork {
		return shared.Work{Known: true, Hold: "background_work"}
	}
	if w.SeedingRequired {
		return shared.Work{Known: true, Hold: "seeding_required"}
	}
	return shared.Work{Known: true}
}

// Activity mirrors the shared activity record with Gopeed's engine work.
type Activity struct {
	LastAuthenticatedRequest time.Time
	ObservationStartedAt     time.Time
	InflightResponses        int64
	Work                     Work
}

// EvaluateIdle applies the shared idle rule to Gopeed engine work.
func EvaluateIdle(now time.Time, timeout time.Duration, a Activity) IdleDecision {
	return shared.EvaluateIdle(now, timeout, shared.Activity{
		LastAuthenticatedRequest: a.LastAuthenticatedRequest,
		ObservationStartedAt:     a.ObservationStartedAt,
		InflightResponses:        a.InflightResponses,
		Work:                     a.Work.Shared(),
	})
}

// Observer adapts an engine observation for Lifecycle.StopIfIdle.
func Observer(observe func(context.Context) (Work, error)) func(context.Context) (shared.Work, error) {
	if observe == nil {
		return nil
	}
	return func(ctx context.Context) (shared.Work, error) {
		w, err := observe(ctx)
		return w.Shared(), err
	}
}

// AnchorObserver adapts a per-person engine observation for
// Lifecycle.SetWorkObserver.
func AnchorObserver(observe func(context.Context, string) (Work, error)) shared.WorkObserver {
	return func(ctx context.Context, anchor string) (shared.Work, error) {
		w, err := observe(ctx, anchor)
		return w.Shared(), err
	}
}

// Settings derives the shared lifecycle input from validated Gopeed
// configuration. The whole effective policy is the restart key: changing any
// of it for a running engine requires stopping that engine first.
func Settings(c config.Config) shared.Settings {
	users := make(map[string]shared.User, len(c.Users))
	for key, u := range c.Users {
		policy := u.Overrides.Apply(c.DefaultUserPolicy)
		users[key] = shared.User{Anchor: u.Anchor, Enabled: u.Enabled, MemoryLimitBytes: policy.MemoryLimitBytes, Restart: policy}
	}
	return shared.Settings{
		MaxRunningUsers:            c.MaxRunningUsers,
		IdleTimeoutSeconds:         c.IdleTimeoutSeconds,
		StartupTimeoutSeconds:      c.StartupTimeoutSeconds,
		StopTimeoutSeconds:         c.StopTimeoutSeconds,
		RuntimeMemoryBudgetBytes:   c.RuntimeMemoryBudgetBytes,
		ControllerMemoryLimitBytes: c.ControllerMemoryLimitBytes,
		Users:                      users,
	}
}

// NewLifecycle inspects every registered instance before admitting traffic.
func NewLifecycle(ctx context.Context, c config.Config, bindings []Binding, api instanceclient.API, admit Admission) (*Lifecycle, error) {
	return NewLifecycleWithEngine(ctx, c, bindings, api, admit, nil)
}

// NewLifecycleWithEngine validates the full Gopeed configuration before
// handing the capacity-relevant part to the shared lifecycle.
func NewLifecycleWithEngine(ctx context.Context, c config.Config, bindings []Binding, api instanceclient.API, admit Admission, prepare EnginePreparation) (*Lifecycle, error) {
	if c.Validate() != nil {
		return nil, ErrLifecycleConfig
	}
	return shared.NewLifecycleWithEngine(ctx, Settings(c), bindings, api, admit, prepare)
}
