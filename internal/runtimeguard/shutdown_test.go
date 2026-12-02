package runtimeguard

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// TEST_CASES: GPD-T-020
func TestRequestedShutdownConfirmsCleanPayload(t *testing.T) {
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(ErrShutdownRequested)
	exited := make(chan error, 1)
	sent := 0
	err := finishCanceledPayload(ctx, func() error { sent++; exited <- nil; return nil }, exited, time.Second)
	if err != nil || sent != 1 {
		t.Fatal("confirmed clean payload stop reported as failure", err, sent)
	}
}

// TEST_CASES: GPD-T-020
func TestRequestedShutdownDoesNotMaskFaultOrForcedExit(t *testing.T) {
	for _, mode := range []string{"child-failure", "timeout", "signal-failure", "cancelled", "guard-fault", "deadline", "first-fault-wins", "already-exited", "not-cancelled", "closed-channel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(t.Context())
			defer cancel(context.Canceled)
			cause := ErrShutdownRequested
			switch mode {
			case "cancelled":
				cause = context.Canceled
			case "guard-fault", "first-fault-wins":
				cause = ErrGuard
			case "deadline":
				cause = context.DeadlineExceeded
			}
			if mode != "not-cancelled" {
				cancel(cause)
			}
			if mode == "first-fault-wins" {
				cancel(ErrShutdownRequested)
			}
			exited := make(chan error, 1)
			signal := func() error {
				if mode == "closed-channel" {
					close(exited)
					return nil
				}
				if mode == "signal-failure" {
					return errors.New("test signal failure")
				}
				if mode != "timeout" {
					var failure error
					if mode == "child-failure" {
						failure = errors.New("test nonzero payload exit")
					}
					exited <- failure
				}
				if mode == "already-exited" {
					return os.ErrProcessDone
				}
				return nil
			}
			err := finishCanceledPayload(ctx, signal, exited, 5*time.Millisecond)
			if mode == "already-exited" {
				if err != nil {
					t.Fatal("confirmed successful exit lost", err)
				}
			} else if err == nil {
				t.Fatal("unconfirmed or unsafe stop reported successful")
			}
			if (mode == "cancelled" || mode == "guard-fault" || mode == "deadline" || mode == "first-fault-wins") && !errors.Is(err, cause) {
				t.Fatal("original cancellation cause lost", err)
			}
		})
	}
}

// TEST_CASES: GPD-T-020
func TestPayloadExitCannotHidePreviouslyObservedGuardFault(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded, ErrGuard} {
		ctx, cancel := context.WithCancelCause(t.Context())
		cancel(cause)
		cancel(ErrShutdownRequested)
		if !errors.Is(payloadExitResult(ctx, nil), cause) {
			t.Fatal("successful child exit hid a guard/observation failure")
		}
	}
	if payloadExitResult(t.Context(), nil) != nil {
		t.Fatal("uncancelled successful payload failed")
	}
}

// TEST_CASES: GPD-T-020
// run derives a plain cancellation context and its listener also cancels it
// during teardown. That cleanup must preserve the original parent's cause,
// while an earlier local listener failure must not become a graceful stop.
func TestRequestedShutdownPreservesCauseThroughRunContext(t *testing.T) {
	for _, mode := range []string{"requested-before-listener-close", "parent-fault", "listener-fault-first"} {
		t.Run(mode, func(t *testing.T) {
			parent, signal := context.WithCancelCause(t.Context())
			defer signal(context.Canceled)
			ctx, listenerClosed := context.WithCancel(parent)
			defer listenerClosed()
			want := error(nil)
			switch mode {
			case "requested-before-listener-close":
				signal(ErrShutdownRequested)
				listenerClosed()
			case "parent-fault":
				signal(ErrGuard)
				listenerClosed()
				signal(ErrShutdownRequested)
				want = ErrGuard
			case "listener-fault-first":
				listenerClosed()
				signal(ErrShutdownRequested)
				want = context.Canceled
			}
			exited := make(chan error, 1)
			err := finishCanceledPayload(ctx, func() error { exited <- nil; return nil }, exited, time.Second)
			if !errors.Is(err, want) {
				t.Fatal("run context changed the original stop classification", err, want)
			}
		})
	}
}

// TEST_CASES: GPD-T-020
func TestRequestedShutdownRejectsMissingProofBeforeSignaling(t *testing.T) {
	for _, mode := range []string{"nil-context", "live-context", "nil-signal", "nil-result", "zero-grace", "negative-grace"} {
		t.Run(mode, func(t *testing.T) {
			parent, cancel := context.WithCancelCause(t.Context())
			cancel(ErrShutdownRequested)
			var ctx context.Context = parent
			var exited <-chan error = make(chan error)
			grace := time.Second
			signals := 0
			signal := func() error { signals++; return nil }
			switch mode {
			case "nil-context":
				ctx = nil
			case "live-context":
				ctx = t.Context()
			case "nil-signal":
				signal = nil
			case "nil-result":
				exited = nil
			case "zero-grace":
				grace = 0
			case "negative-grace":
				grace = -time.Second
			}
			if !errors.Is(finishCanceledPayload(ctx, signal, exited, grace), ErrGuard) || signals != 0 {
				t.Fatal("invalid stop proof reached the payload or was accepted")
			}
		})
	}
}
