package control

import (
	"context"
	"errors"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"

	"github.com/anas-project/ANAS/internal/userinstance"
)

type PreferenceAccess func(context.Context, string, string) (userinstance.Preferences, error)

// SetPreferenceAccess wires the Core service before serving requests.
func (l *Lifecycle) SetPreferenceAccess(access PreferenceAccess) { l.preferences = access }

// The caller holds the person's gate, including across the Core reply.
func (l *Lifecycle) preference(ctx context.Context, anchor string, u *managedUser, action string) (userinstance.Preferences, error) {
	var empty userinstance.Preferences
	if l.preferences == nil {
		return empty, ErrDenied
	}
	p, err := l.preferences(ctx, anchor, action)
	if err != nil {
		return empty, err
	}
	if !p.Valid() || p.Instance != u.instance || (action == "visit" || action == "activity") && p.ManualStop || action == "stop" && !p.ManualStop || userinstance.ValidPolicy(action) && p.Policy != action {
		return empty, ErrDenied
	}
	u.activityMu.Lock()
	u.runPolicy = p.Policy
	u.activityMu.Unlock()
	l.changed()
	return p, nil
}

func (l *Lifecycle) OwnerPolicy(ctx context.Context, anchor, action string) (userinstance.Preferences, error) {
	var empty userinstance.Preferences
	if action != "read" && !userinstance.ValidPolicy(action) {
		return empty, ErrDenied
	}
	u, unlock, err := l.lock(ctx, anchor)
	if err != nil {
		return empty, err
	}
	defer unlock()
	if l.authorized(ctx, anchor, u) != nil {
		return empty, ErrDenied
	}
	return l.preference(ctx, anchor, u, action)
}

// RestorePolicy may only start an existing, explicitly always-on engine.
// The local cutoff is checked throughout wake. Core verifies live file
// authority both when returning the policy and when starting the container.
func (l *Lifecycle) RestorePolicy(ctx context.Context, anchor string, local Admission) error {
	// The listener can start before apply releases its lock. Retry only a
	// failed read, never a start or stop whose outcome is unknown. Release
	// the person’s gate between attempts and repeat the local admission.
	for delay := time.Second; ; delay *= 2 {
		retry, err := l.restoreOnce(ctx, anchor, local)
		if !retry || delay > 16*time.Second {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

func (l *Lifecycle) restoreOnce(ctx context.Context, anchor string, local Admission) (bool, error) {
	u, unlock, err := l.lock(ctx, anchor)
	if err != nil {
		return false, err
	}
	defer unlock()
	if local == nil || !u.enabled || local(ctx, anchor) != nil {
		return false, ErrDenied
	}
	p, err := l.preference(ctx, anchor, u, "read")
	if err != nil {
		return errors.Is(err, engineRuntime.ErrUnknown), err
	}
	if p.ManualStop {
		return false, l.stopUser(ctx, anchor, u)
	}
	if p.Policy != "always" {
		return false, nil
	}
	return false, l.wakeWithAdmission(ctx, anchor, u, local)
}
