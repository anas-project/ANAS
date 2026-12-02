package jobexecutor

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
)

func TestRuntimePreparationCannotUseSystemCheckAuthority(t *testing.T) {
	s, _, _, _ := serviceFixture(t, nil)
	p := hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: "main", DeploymentID: "dep-1", Module: "gopeed", Instance: "u-1", Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64)}
	for _, action := range []string{hostaction.ActionRuntimePrepare, hostaction.ActionRuntimeQuotaApply} {
		if s.authorizeAction(context.Background(), SystemSyncActor, "main", action) == nil {
			t.Fatal("internal read may mutate host", action)
		}
	}
	if s.authorizeAction(context.Background(), SystemSyncActor, "main", hostaction.ActionRuntimeLimitsCheck) != nil {
		t.Fatal("internal check unavailable")
	}
	s.mu.Lock()
	s.available = true
	s.mu.Unlock()
	if _, err := s.InvokeRuntimeLimits(context.Background(), "owner", "other", hostaction.ActionRuntimePrepare, p, "key"); err == nil {
		t.Fatal("request selected another workspace")
	}
	created, err := s.InvokeRuntimeLimits(context.Background(), "owner", "main", hostaction.ActionRuntimePrepare, p, "key")
	if err != nil || created.Job.Action == nil || created.Job.Action.Name != hostaction.ActionRuntimePrepare || !created.Job.Mutating {
		t.Fatal(created, err)
	}
	if !s.requestMatches(created.Job) {
		t.Fatal("runtime job cannot reach shared worker")
	}
}

func TestRuntimeCheckTraversesSharedJobWorker(t *testing.T) {
	s, r, store, lease := serviceFixture(t, nil)
	p := hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: "main", DeploymentID: "dep-1", Module: "gopeed", Instance: "u-1", Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64)}
	want := hostaction.RuntimeLimitsResult{Schema: hostaction.RuntimeLimitsActionSchema, DeploymentID: p.DeploymentID, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest, QuotaVerified: true}
	r.execute = func(ctx context.Context, id string, o consolejobs.JobCommitObserver) (consolejobs.Job, error) {
		job, err := store.Get(ctx, id)
		if err != nil {
			return job, err
		}
		body, _ := json.Marshal(want)
		changed := false
		return store.CompleteActionObserved(ctx, lease, actionabi.Event{ABI: actionabi.Version, JobID: id, InvocationID: job.Action.InvocationID, Type: "result", Result: &actionabi.Result{Outcome: actionabi.Succeeded, Changed: &changed, Value: body}}, o)
	}
	cancel, done := runServiceFixture(t, s)
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	got, err := s.CheckRuntimeLimits(ctx, p)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRuntimeOnlyQueueRefusesOldRootActionsAndStoredWork(t *testing.T) {
	s, _, _, _ := serviceFixture(t, nil)
	s.available = true
	// Freeze an old root job before switching to the limited service profile.
	old, err := s.InvokePreflight(t.Context(), "owner", "main", "old-root")
	if err != nil {
		t.Fatal(err)
	}
	s.options.RuntimeOnly = true
	if !s.RuntimeOnly() || s.requestMatches(old.Job) {
		t.Fatal("old root request survived runtime-only profile")
	}
	for _, action := range []string{hostaction.ActionStatus, hostaction.ActionInstallPlan, hostaction.ActionInstall, hostaction.ActionTraefikSync, hostaction.ActionPortsSync} {
		if s.actionAdmission(action) || s.authorizeAction(t.Context(), "owner", "main", action) == nil || s.authorizeAction(t.Context(), SystemSyncActor, "main", action) == nil {
			t.Fatal("root authority admitted", action)
		}
	}
	if _, err := s.InvokePreflight(t.Context(), "owner", "main", "new-root"); err == nil {
		t.Fatal("root action enqueued")
	}
	if _, err := s.InvokeSync(t.Context(), "main", hostaction.ActionPortsSync); err == nil {
		t.Fatal("root sync enqueued")
	}
	for _, action := range []string{hostaction.ActionRuntimePrepare, hostaction.ActionRuntimeQuotaApply, hostaction.ActionRuntimeLimitsCheck} {
		if !s.actionAdmission(action) || s.authorizeAction(t.Context(), "owner", "main", action) != nil {
			t.Fatal("runtime blocked", action)
		}
	}
}

func TestRuntimeGuardIsInternalAndUsesBoundJob(t *testing.T) {
	s, r, store, lease := serviceFixture(t, nil)
	p := hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: "main", DeploymentID: "dep-1", Module: "gopeed", Instance: "u-1", Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64)}
	want := hostaction.RuntimeLimitsResult{Schema: hostaction.RuntimeLimitsActionSchema, DeploymentID: p.DeploymentID, Instance: p.Instance, Generation: p.Generation, LimitsDigest: p.LimitsDigest, QuotaVerified: true, SpaceKnown: true, SpaceVerified: true, NetworkVerified: true, GuardVerified: true, Ready: true}
	r.execute = func(ctx context.Context, id string, o consolejobs.JobCommitObserver) (consolejobs.Job, error) {
		job, err := store.Get(ctx, id)
		if err != nil {
			return job, err
		}
		if job.CreatedBy != SystemSyncActor || job.Action.Name != hostaction.ActionRuntimeGuard || !job.Mutating {
			t.Fatal("unscoped guard execution", job)
		}
		body, _ := json.Marshal(want)
		changed := true
		return store.CompleteActionObserved(ctx, lease, actionabi.Event{ABI: actionabi.Version, JobID: id, InvocationID: job.Action.InvocationID, Type: "result", Result: &actionabi.Result{Outcome: actionabi.Succeeded, Changed: &changed, Value: body}}, o)
	}
	cancel, done := runServiceFixture(t, s)
	if _, err := s.InvokeRuntimeLimits(t.Context(), "owner", "main", hostaction.ActionRuntimeGuard, p, "user-guard"); err == nil {
		t.Fatal("public admission exposed internal renewal")
	}
	ctx, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	got, err := s.GuardRuntimeLimits(ctx, p)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
