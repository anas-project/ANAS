package consolejobs

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
)

// These two fixed identities describe platform observations, never user jobs.
// Retention is deliberately not a configurable deletion API.
const InternalRuntimeGuardAction = "runtime.instance.guard"
const InternalSystemActor = "system:anasd"
const runtimePruneBatch = 4096

func isInternalRuntimeGuard(j Job) bool {
	return j.Kind == ActionJobKind && j.Action != nil && j.Action.Name == InternalRuntimeGuardAction && j.CreatedBy == InternalSystemActor
}
func runtimeGuardExpired(j Job, at time.Time) bool {
	if !isInternalRuntimeGuard(j) || j.FinishedAt == nil || j.NeedsCompensationCheck || ActionContainmentLost(j) || j.Action.Outcome == actionabi.Unknown {
		return false
	}
	if j.Status != StatusSucceeded && j.Status != StatusFailed && j.Status != StatusCanceled {
		return false
	}
	if j.Action.Outcome != actionabi.Succeeded && j.Action.Outcome != actionabi.Failed && j.Action.Outcome != actionabi.Cancelled {
		return false
	}
	if j.Error != nil && j.Error.Code == "daemon_restarted" {
		return false
	}
	return !at.Before(j.FinishedAt.Add(ActionKeyRetention))
}

// ExpireRuntimeGuards retains a full one-hour terminal/retry window. The audit
// callback runs under jobs.lock before any deletion is committed. Ordinary,
// queued/running, unknown and compensation-pending jobs are never candidates.
// The existing journal and atomic compaction are the only persistence stores.
func (store *Store) ExpireRuntimeGuards(ctx context.Context, before func(context.Context, int, time.Time) error) (int, error) {
	if before == nil {
		return 0, ErrUnavailable
	}
	count := 0
	err := store.withState(ctx, func() error {
		now := store.now().UTC()
		if now.UnixNano() <= 0 || now.UnixNano() < store.state.runtimePrunedAt {
			return nil
		}
		ids := []string{}
		for id, j := range store.state.jobs {
			if runtimeGuardExpired(j, now) {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		if len(ids) > runtimePruneBatch {
			ids = ids[:runtimePruneBatch]
		}
		if len(ids) == 0 {
			return nil
		}
		if err := before(ctx, len(ids), now.Add(-ActionKeyRetention)); err != nil {
			return err
		}
		if err := store.persistRecords(ctx, []journalRecord{{Kind: recordRuntimeGuardsExpired, RecordedAt: now, RuntimePrune: ids}}); err != nil {
			return err
		}
		count = len(ids)
		return nil
	})
	return count, err
}

func (state *storeState) applyRuntimeGuardExpiry(record journalRecord) error {
	if len(record.RuntimePrune) == 0 || len(record.RuntimePrune) > runtimePruneBatch || record.Job != nil || record.Event != nil || record.Prune != nil || record.Idempotency != nil || hasSnapshotFields(record) || len(record.ActionEvents) != 0 || record.RecordedAt.UnixNano() < state.runtimePrunedAt {
		return errors.New("invalid runtime guard expiry")
	}
	previous := ""
	for _, id := range record.RuntimePrune {
		job, ok := state.jobs[id]
		if !ok || id <= previous || !runtimeGuardExpired(job, record.RecordedAt) {
			return errors.New("runtime guard expiry contains an ineligible job")
		}
		previous = id
	}
	removed := map[string]bool{}
	for _, id := range record.RuntimePrune {
		removed[id] = true
		if state.latestEventByJob[id] > state.runtimePrunedEvent {
			state.runtimePrunedEvent = state.latestEventByJob[id]
		}
		delete(state.jobs, id)
		delete(state.events, id)
		delete(state.latestEventByJob, id)
		delete(state.prunedThrough, id)
	}
	for identity, item := range state.idempotency {
		if removed[item.JobID] {
			delete(state.idempotency, identity)
		}
	}
	state.runtimePrunedAt = record.RecordedAt.UnixNano()
	state.hasObsoleteHistory = true
	if state.obsoleteRevision != ^uint64(0) {
		state.obsoleteRevision++
	}
	return nil
}

// A stale process may have seen a guard before another process finished it and
// expired it. Only these ephemeral internal jobs may disappear across a sealed
// generation; remembered unknown/compensation state is still a hard barrier.
func runtimeGuardMayBeAbsent(j Job, next *storeState) bool {
	if !isInternalRuntimeGuard(j) || next.runtimePrunedAt <= 0 || j.NeedsCompensationCheck || ActionContainmentLost(j) || j.Action.Outcome == actionabi.Unknown || j.Status == StatusInterrupted {
		return false
	}
	at := time.Unix(0, next.runtimePrunedAt)
	if j.Status.terminal() {
		return runtimeGuardExpired(j, at)
	}
	return !at.Before(j.CreatedAt.Add(ActionKeyRetention))
}
