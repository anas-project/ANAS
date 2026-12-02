package runtimeguard

import (
	"context"
	"errors"
	"os"
	"time"
)

// ErrShutdownRequested is an in-process cause supplied by the trusted PID 1
// signal handler, never an IPC request or a reason to bypass a startup proof.
var ErrShutdownRequested = errors.New("runtime guard shutdown requested")

func finishCanceledPayload(ctx context.Context, signal func() error, exited <-chan error, grace time.Duration) error {
	if ctx == nil || ctx.Err() == nil || signal == nil || exited == nil || grace <= 0 {
		return ErrGuard
	}
	if err := signal(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return ErrGuard
	}
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case err, confirmed := <-exited:
		if !confirmed {
			return ErrGuard
		}
		return payloadExitResult(ctx, err)
	case <-timer.C:
		// The PID 1 caller still stops/kills remaining namespace members.
		// An unconfirmed payload may never become a successful normal exit.
		return ErrGuard
	}
}

func payloadExitResult(ctx context.Context, err error) error {
	if ctx.Err() != nil && context.Cause(ctx) != ErrShutdownRequested {
		return context.Cause(ctx)
	}
	return err
}
