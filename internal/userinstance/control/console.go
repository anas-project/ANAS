package control

import (
	"context"
	"time"
)

// OwnerAction uses the same gate and generation checks as request-driven
// wake and idle stop. Viewing status never creates or wakes an instance.
func (l *Lifecycle) OwnerAction(ctx context.Context, anchor, action string) (string, error) {
	u, unlock, err := l.lock(ctx, anchor)
	if err != nil {
		return "", err
	}
	defer unlock()
	if err := l.authorized(ctx, anchor, u); err != nil {
		return "", err
	}
	switch action {
	case "status":
		r, err := l.inspect(ctx, u)
		if err != nil {
			return "", err
		}
		if r.Stopped() {
			return "stopped", nil
		}
		if r.Ready() {
			return "running", nil
		}
		return "", ErrTransition
	case "stop", "restart":
		if l.preferences != nil {
			if _, err := l.preference(ctx, anchor, u, "stop"); err != nil {
				return "", err
			}
		}
		u.activityMu.Lock()
		for _, cancel := range u.leases {
			cancel()
		}
		u.activityMu.Unlock()
		if err := l.stopUser(ctx, anchor, u); err != nil {
			return "", err
		}
		if action == "stop" {
			return "stopped", nil
		}
	case "start":
	default:
		return "", ErrDenied
	}
	if err := l.wake(ctx, anchor, u); err != nil {
		return "", err
	}
	u.activityMu.Lock()
	u.lastRequest = time.Now()
	u.activityMu.Unlock()
	l.changed()
	return "running", nil
}
