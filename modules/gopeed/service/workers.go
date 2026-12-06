package main

import (
	"context"
	"errors"
	"time"

	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

// Durable pending work is the only source of revocation retries. A successful
// stop is acknowledged once; disabled-but-stopped accounts cause no polling.
type pendingStopSource interface {
	PendingStops() map[string]time.Time
	PendingStopChanges() <-chan struct{}
	ConfirmStopped(string, time.Time) error
}

func runPendingStops(ctx context.Context, authentication pendingStopSource, stopInstance func(context.Context, string) error, timeout time.Duration) {
	retry := time.Second
	for {
		failed := false
		for anchor, cutoff := range authentication.PendingStops() {
			stop, cancel := context.WithTimeout(ctx, timeout)
			err := stopInstance(stop, anchor)
			cancel()
			if err == nil {
				err = authentication.ConfirmStopped(anchor, cutoff)
			}
			if err != nil && !errors.Is(err, control.ErrDenied) {
				failed = true
			}
		}
		var wait <-chan time.Time
		var timer *time.Timer
		if failed {
			timer = time.NewTimer(retry)
			wait = timer.C
			retry = min(retry*2, min(30*time.Second, max(time.Second, timeout/4)))
		} else {
			retry = time.Second
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-authentication.PendingStopChanges():
			if timer != nil {
				timer.Stop()
			}
		case <-wait:
		}
	}
}

// There is one timer for the next eligible idle candidate. Requests and closed
// responses reschedule it; no timer runs just to scan users with live streams.
func runIdleStops(ctx context.Context, lifecycle *control.Lifecycle, observers map[string]*native.Client) {
	for {
		delay, scheduled := lifecycle.IdleDelay(time.Now())
		var wait <-chan time.Time
		var timer *time.Timer
		if scheduled {
			timer = time.NewTimer(delay)
			wait = timer.C
		}
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-lifecycle.Changes():
			if timer != nil {
				timer.Stop()
			}
			continue
		case <-wait:
		}
		for _, anchor := range lifecycle.ActiveAnchors() {
			if ctx.Err() != nil {
				return
			}
			if observer := observers[anchor]; observer != nil && lifecycle.IdleDue(anchor, time.Now()) {
				_, _ = lifecycle.StopIfIdle(ctx, anchor, control.Observer(observer.Observe))
			}
		}
	}
}
