package consolejobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
)

func TestRuntimeGuardExpiryRetainsSafetyAndPersistsThroughCompaction(t *testing.T) {
	store, dir := openStoreForTest(t, Options{})
	now := time.Date(2026, 11, 5, 1, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	lease, err := AcquireExecutionLease(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	create := func(label, action, actor string) Job {
		t.Helper()
		spec := invocationTestSpec(label, actor, label)
		spec.Mutating = true
		spec.WorkspaceID = label
		result, err := store.CreateActionWithPolicyObserved(t.Context(), spec, action, "invoke-"+label, ActionCoalesce, invocationTestObserver())
		if err != nil {
			t.Fatal(err)
		}
		return result.Job
	}
	finish := func(job Job, outcome actionabi.Outcome) Job {
		t.Helper()
		_, err := store.StartActionObserved(t.Context(), job.ID, lease, invocationTestObserver())
		if err != nil {
			t.Fatal(err)
		}
		changed := true
		event := actionabi.Event{ABI: actionabi.Version, JobID: job.ID, InvocationID: job.Action.InvocationID, Type: "result", Result: &actionabi.Result{Outcome: outcome, Changed: &changed, Value: json.RawMessage(`{}`)}}
		if outcome != actionabi.Succeeded {
			event.Type = "error"
			event.Result = nil
			event.Error = &actionabi.Failure{Outcome: outcome, Code: "fixture_failure", Message: "fixture failure"}
		}
		result, err := store.CompleteActionObserved(t.Context(), lease, event, invocationTestObserver())
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	success := finish(create("success", InternalRuntimeGuardAction, InternalSystemActor), actionabi.Succeeded)
	failure := finish(create("known-failure", InternalRuntimeGuardAction, InternalSystemActor), actionabi.Failed)
	if _, err := store.AcknowledgeCompensation(t.Context(), failure.ID, "host effect confirmed failed"); err != nil {
		t.Fatal(err)
	}
	normal := finish(create("ordinary", invocationTestAction, InternalSystemActor), actionabi.Succeeded)
	user := finish(create("user", InternalRuntimeGuardAction, "owner"), actionabi.Succeeded)
	queued := create("queued", InternalRuntimeGuardAction, InternalSystemActor)
	pending := finish(create("pending-compensation", InternalRuntimeGuardAction, InternalSystemActor), actionabi.Failed)
	unknown := finish(create("unknown", InternalRuntimeGuardAction, InternalSystemActor), actionabi.Unknown)
	// A separate handle remembers terminal jobs before another handle prunes.
	peer, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if _, err := peer.Get(t.Context(), success.ID); err != nil {
		t.Fatal(err)
	}
	auditCalls := 0
	observed := func(context.Context, int, time.Time) error { auditCalls++; return nil }
	now = now.Add(time.Hour - time.Nanosecond)
	if n, err := store.ExpireRuntimeGuards(t.Context(), observed); err != nil || n != 0 || auditCalls != 0 {
		t.Fatal("early expiry", n, err)
	}
	now = now.Add(time.Nanosecond)
	denied := errors.New("audit unavailable")
	if n, err := store.ExpireRuntimeGuards(t.Context(), func(context.Context, int, time.Time) error { return denied }); !errors.Is(err, denied) || n != 0 {
		t.Fatal("audit bypass", n, err)
	}
	if _, err := store.Get(t.Context(), success.ID); err != nil {
		t.Fatal("audit failure deleted a record")
	}
	n, err := store.ExpireRuntimeGuards(t.Context(), observed)
	// Pending compensation, unknown, user jobs and queued observations remain.
	if err != nil || n != 2 || auditCalls != 1 {
		t.Fatal("wrong expiry set", n, err)
	}
	for _, job := range []Job{success, failure} {
		if _, err := store.Get(t.Context(), job.ID); !errors.Is(err, ErrNotFound) {
			t.Fatal("expired job retained", job.ID, err)
		}
	}
	for _, job := range []Job{normal, user, queued, unknown, pending} {
		if _, err := store.Get(t.Context(), job.ID); err != nil {
			t.Fatal("protected job removed", job.ID, err)
		}
	}
	watermark := store.state.lastEventID
	if err := store.Compact(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := peer.Get(t.Context(), success.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("stale handle failed safe adoption", err)
	}
	reopened, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.state.lastEventID != watermark || reopened.state.runtimePrunedAt != now.UnixNano() {
		t.Fatal("compaction lost expiry/event watermark")
	}
	if _, err := reopened.Get(t.Context(), unknown.ID); err != nil {
		t.Fatal("unknown result removed after reopen", err)
	}
	now = now.Add(-time.Minute)
	spec := invocationTestSpec("rollback", InternalSystemActor, "rollback")
	spec.Mutating = true
	if _, err := store.CreateActionWithPolicyObserved(t.Context(), spec, InternalRuntimeGuardAction, "rollback", ActionCoalesce, invocationTestObserver()); !errors.Is(err, ErrConflict) {
		t.Fatal("clock rollback resurrected history", err)
	}
}

func TestRuntimeGuardExpiryJournalRejectsUnconfirmedAndOrdinaryJobs(t *testing.T) {
	now := time.Date(2026, 11, 5, 3, 0, 0, 0, time.UTC)
	finished := now.Add(-2 * time.Hour)
	for _, change := range []func(*Job){
		func(j *Job) { j.Action.Outcome = actionabi.Unknown },
		func(j *Job) { j.NeedsCompensationCheck = true },
		func(j *Job) { j.Status = StatusRunning; j.FinishedAt = nil },
		func(j *Job) { j.Status = StatusQueued; j.FinishedAt = nil },
		func(j *Job) { j.CreatedBy = "owner" },
		func(j *Job) { j.Action.Name = invocationTestAction },
	} {
		job := Job{ID: "guard-job", Kind: ActionJobKind, CreatedBy: InternalSystemActor, CreatedAt: finished, FinishedAt: &finished, Status: StatusFailed, Action: &ActionState{Name: InternalRuntimeGuardAction, Outcome: actionabi.Failed}}
		change(&job)
		state := newStoreState()
		state.jobs[job.ID] = job
		err := state.applyRuntimeGuardExpiry(journalRecord{Kind: recordRuntimeGuardsExpired, RecordedAt: now, RuntimePrune: []string{job.ID}})
		if err == nil || len(state.jobs) != 1 {
			t.Fatal("unsafe expiry accepted", fmt.Sprintf("%+v", job))
		}
	}
}
