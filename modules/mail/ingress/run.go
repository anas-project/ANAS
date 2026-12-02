package ingress

import (
	"context"
	"errors"
	"sync"
	"time"
)

type pollRetry struct {
	Until time.Time
	Cause error
}

func (e *pollRetry) Error() string { return "mail source poll deferred" }
func (e *pollRetry) Unwrap() error { return e.Cause }

// A wake may advance a healthy poll, but never a failed source's durable
// deadline. The DB claim repeats this check after restart and for other callers.
func waitForSourcePoll(ctx context.Context, kick <-chan struct{}, result error) bool {
	until := time.Now().Add(time.Minute)
	var deferred *pollRetry
	backoff := errors.As(result, &deferred)
	if backoff {
		until = deferred.Until
	}
	timer := time.NewTimer(time.Until(until))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return true
		case <-kick:
			if !backoff || !time.Now().Before(until) {
				return true
			}
		}
	}
}

// Run separates periodic source listing from existing delivery recovery. A
// failing AD/login bootstrap or slow cloud page cannot block a durable native
// receipt/ack task. Notifications wake the same paths; they never add another
// delivery mechanism. All errors remain in their PG task/poll records.
func (c *Consumer) Run(ctx context.Context, wake <-chan struct{}) error {
	if !c.valid() {
		return ErrConfiguration
	}
	pollKick, jobKick := make(chan struct{}, 1), make(chan struct{}, 1)
	kick := func(ch chan struct{}) {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	var workers sync.WaitGroup
	workers.Add(3)
	go func() {
		defer workers.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case _, open := <-wake:
				if !open {
					wake = nil
					continue
				}
				kick(pollKick)
				kick(jobKick)
			}
		}
	}()
	go func() {
		defer workers.Done()
		for {
			if ctx.Err() != nil {
				return
			}
			result := c.Poll(ctx)
			kick(jobKick)
			if !waitForSourcePoll(ctx, pollKick, result) {
				return
			}
		}
	}()
	go func() {
		defer workers.Done()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			_ = c.Notices(ctx)
			_ = c.Work(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-jobKick:
			}
		}
	}()
	workers.Wait()
	return ctx.Err()
}
