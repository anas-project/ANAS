package main

import (
	"context"
	"sync"
	"testing"
	"time"
)

type pendingFixture struct {
	mu           sync.Mutex
	pending      map[string]time.Time
	changes      chan struct{}
	confirmed    chan struct{}
	reads, calls int
}

func (f *pendingFixture) PendingStops() map[string]time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	r := map[string]time.Time{}
	for a, c := range f.pending {
		r[a] = c
	}
	return r
}
func (f *pendingFixture) PendingStopChanges() <-chan struct{} { return f.changes }
func (f *pendingFixture) ConfirmStopped(anchor string, cutoff time.Time) error {
	f.mu.Lock()
	delete(f.pending, anchor)
	f.mu.Unlock()
	f.confirmed <- struct{}{}
	return nil
}
func TestPendingStopsSleepAfterConfirmationAndWakeOnChange(t *testing.T) {
	f := &pendingFixture{pending: map[string]time.Time{"one": time.Now()}, changes: make(chan struct{}, 1), confirmed: make(chan struct{}, 2)}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		runPendingStops(ctx, f, func(context.Context, string) error { f.mu.Lock(); f.calls++; f.mu.Unlock(); return nil }, time.Second)
	}()
	select {
	case <-f.confirmed:
	case <-time.After(3 * time.Second):
		t.Fatal("initial pending work not handled")
	}
	// Exceed the removed one-second tick: neither inspections nor pending-map
	// scans should happen after a confirmed stop without a new event.
	time.Sleep(1100 * time.Millisecond)
	f.mu.Lock()
	reads, calls := f.reads, f.calls
	f.pending["two"] = time.Now()
	f.mu.Unlock()
	if reads != 1 || calls != 1 {
		t.Fatal("confirmed work was polled", reads, calls)
	}
	f.changes <- struct{}{}
	select {
	case <-f.confirmed:
	case <-time.After(3 * time.Second):
		t.Fatal("new revocation not handled")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("idle worker did not stop")
	}
}
