package jobexecutor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/deploymentaudit"
)

type fakeDeploymentService struct {
	apply      func(context.Context, application.ApplyRequest) (application.ApplyResult, error)
	lifecycle  func(context.Context, application.LifecycleRequest) (application.LifecycleResult, error)
	rollback   func(context.Context, application.RollbackRequest) (application.RollbackResult, error)
	compensate func(context.Context) error
}

type fakeModuleService struct {
	update    func(context.Context, application.ModuleUpdateRequest) (application.ModuleUpdateResult, error)
	configure func(context.Context, application.ModuleEnabledRequest, application.ConfigCommitObserver) (application.ModuleEnabledResult, error)
}

type fakeMaintenanceService struct {
	create func(context.Context, application.SnapshotCreateRequest) (application.SnapshotRecord, error)
}

func (*fakeMaintenanceService) ListSnapshots(context.Context) (application.SnapshotListResult, error) {
	return application.SnapshotListResult{}, nil
}
func (service *fakeMaintenanceService) CreateSnapshot(ctx context.Context, request application.SnapshotCreateRequest) (application.SnapshotRecord, error) {
	return service.create(ctx, request)
}
func (*fakeMaintenanceService) SetSnapshotPinned(context.Context, application.SnapshotPinRequest) (application.SnapshotRecord, error) {
	return application.SnapshotRecord{}, nil
}
func (*fakeMaintenanceService) VerifySnapshots(context.Context, application.SnapshotVerifyRequest) (application.SnapshotVerifyResult, error) {
	return application.SnapshotVerifyResult{}, nil
}
func (*fakeMaintenanceService) PlanBackup(context.Context, application.BackupPlanRequest) (application.BackupPlanResult, error) {
	return application.BackupPlanResult{}, nil
}
func (*fakeMaintenanceService) ListBackups(context.Context, application.BackupListRequest) (application.BackupListResult, error) {
	return application.BackupListResult{}, nil
}
func (*fakeMaintenanceService) ListLocalAdmins(context.Context) (application.LocalAdminListResult, error) {
	return application.LocalAdminListResult{}, nil
}
func (*fakeMaintenanceService) RotateLocalAdmin(context.Context, application.LocalAdminTarget) (application.LocalAdminRecord, error) {
	return application.LocalAdminRecord{}, nil
}
func (*fakeMaintenanceService) RevealLocalAdmin(context.Context, application.LocalAdminTarget) (application.LocalAdminCredential, error) {
	return application.LocalAdminCredential{}, nil
}
func (*fakeMaintenanceService) PreviewTerminalAction(context.Context, application.TerminalActionRequest) (application.TerminalActionDescriptor, error) {
	return application.TerminalActionDescriptor{}, nil
}
func (*fakeMaintenanceService) StepUpStateDigest(context.Context, string, string) (string, error) {
	return "", nil
}

func (*fakeModuleService) ListModules(context.Context) (application.ModuleListResult, error) {
	return application.ModuleListResult{}, nil
}

func (*fakeModuleService) CatalogModules(context.Context, application.ModuleCatalogRequest) (application.ModuleCatalogResult, error) {
	return application.ModuleCatalogResult{}, nil
}

func (*fakeModuleService) SyncModules(context.Context, application.ModuleSyncRequest) (application.ModuleSyncResult, error) {
	return application.ModuleSyncResult{}, nil
}

func (service *fakeModuleService) UpdateModules(ctx context.Context, request application.ModuleUpdateRequest) (application.ModuleUpdateResult, error) {
	return service.update(ctx, request)
}

func (*fakeModuleService) ModuleIcon(context.Context, string) (application.ModuleIcon, error) {
	return application.ModuleIcon{}, nil
}

func (service *fakeModuleService) SetModuleEnabled(ctx context.Context, request application.ModuleEnabledRequest, observer application.ConfigCommitObserver) (application.ModuleEnabledResult, error) {
	return service.configure(ctx, request, observer)
}

type recordingDeploymentAudit struct {
	mu     sync.Mutex
	events []deploymentaudit.Event
	err    error
}

func (sink *recordingDeploymentAudit) RecordDeploymentEvent(_ context.Context, event deploymentaudit.Event) error {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	sink.events = append(sink.events, event)
	return sink.err
}

func (sink *recordingDeploymentAudit) snapshot() []deploymentaudit.Event {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	return append([]deploymentaudit.Event(nil), sink.events...)
}

func (*fakeDeploymentService) Plan(context.Context, application.PlanRequest) (application.PlanResult, error) {
	return application.PlanResult{}, nil
}

func (service *fakeDeploymentService) Apply(ctx context.Context, request application.ApplyRequest) (application.ApplyResult, error) {
	return service.apply(ctx, request)
}

func (*fakeDeploymentService) PreviewLifecycle(context.Context, application.LifecyclePreviewRequest) (application.LifecyclePreviewResult, error) {
	return application.LifecyclePreviewResult{}, nil
}

func (service *fakeDeploymentService) ExecuteLifecycle(ctx context.Context, request application.LifecycleRequest) (application.LifecycleResult, error) {
	if service.lifecycle == nil {
		return application.LifecycleResult{}, errors.New("unexpected lifecycle call")
	}
	return service.lifecycle(ctx, request)
}

func (*fakeDeploymentService) PreviewRollback(context.Context, application.RollbackPreviewRequest) (application.RollbackPreviewResult, error) {
	return application.RollbackPreviewResult{}, nil
}

func (service *fakeDeploymentService) Rollback(ctx context.Context, request application.RollbackRequest) (application.RollbackResult, error) {
	if service.rollback == nil {
		return application.RollbackResult{}, errors.New("unexpected rollback call")
	}
	return service.rollback(ctx, request)
}

func (service *fakeDeploymentService) CheckCompensation(ctx context.Context) error {
	if service.compensate != nil {
		return service.compensate(ctx)
	}
	return nil
}

func TestExecutorCancelsRunningJobOnlyAtRegisteredStageAndChecksCompensation(t *testing.T) {
	store := openExecutorStore(t)
	job := createApplyJob(t, store, "main", "cancel-running", application.ApplyRequest{})
	started := make(chan struct{})
	compensated := make(chan struct{})
	var startOnce, compensationOnce sync.Once
	executor, err := New(Options{
		Store: store, Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error { return nil }),
		Workspaces: []Workspace{{ID: "main", Path: "/main"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{
				apply: func(ctx context.Context, _ application.ApplyRequest) (application.ApplyResult, error) {
					startOnce.Do(func() { close(started) })
					<-ctx.Done()
					return application.ApplyResult{}, ctx.Err()
				},
				compensate: func(context.Context) error {
					compensationOnce.Do(func() { close(compensated) })
					return nil
				},
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("job did not enter its cancellable execution stage")
	}
	if _, err := executor.Cancel(context.Background(), job.ID); err != nil {
		stop()
		t.Fatal(err)
	}
	select {
	case <-compensated:
	case <-time.After(2 * time.Second):
		stop()
		t.Fatal("canceled job did not enter compensation check")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		stored, err := store.Get(context.Background(), job.ID)
		if err != nil {
			stop()
			t.Fatal(err)
		}
		if stored.Status == consolejobs.StatusCanceled && !stored.NeedsCompensationCheck {
			break
		}
		if time.Now().After(deadline) {
			stop()
			t.Fatalf("canceled job compensation was not acknowledged: %#v", stored)
		}
		time.Sleep(5 * time.Millisecond)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	page, err := store.Replay(context.Background(), job.ID, consolejobs.ReplayOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"started", "cancel_requested", "compensation_checked", "canceled"}
	if len(page.Events) != len(want) {
		t.Fatalf("cancellation events = %#v", page.Events)
	}
	for index, kind := range want {
		if page.Events[index].Kind != kind {
			t.Fatalf("event %d = %q, want %q", index, page.Events[index].Kind, kind)
		}
	}
}

func TestExecutorCancelsQueuedJobWithoutStartingIt(t *testing.T) {
	store := openExecutorStore(t)
	job := createApplyJob(t, store, "main", "cancel-queued", application.ApplyRequest{})
	executor, err := New(Options{
		Store: store, Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error { return nil }),
		Workspaces: []Workspace{{ID: "main", Path: "/main"}},
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
				t.Fatal("queued canceled job was executed")
				return application.ApplyResult{}, nil
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	canceled, err := executor.Cancel(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if canceled.Status != consolejobs.StatusCanceled || canceled.StartedAt != nil || canceled.NeedsCompensationCheck {
		t.Fatalf("queued cancellation = %#v", canceled)
	}
}

func TestExecutorRunsApplyFromDaemonContextAndPersistsEventsBeforeSuccess(t *testing.T) {
	store := openExecutorStore(t)
	request := application.ApplyRequest{
		ExpectedConfigValidator: "cfgv-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		ExpectedPlanDigest:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Snapshot:                true,
	}
	job := createApplyJob(t, store, "main", "first", request)

	requestContext, cancelRequest := context.WithCancel(context.Background())
	cancelRequest()
	_ = requestContext // A canceled enqueue/request context must not own execution.

	var gotRequest application.ApplyRequest
	auditSink := &recordingDeploymentAudit{}
	executor, err := New(Options{
		Store: store, Audit: auditSink,
		Workspaces: []Workspace{{ID: "main", Path: "/registered/main"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(path string, events application.EventSink) application.DeploymentService {
			if path != "/registered/main" {
				t.Fatalf("factory path = %q", path)
			}
			return &fakeDeploymentService{apply: func(ctx context.Context, incoming application.ApplyRequest) (application.ApplyResult, error) {
				gotRequest = incoming
				if err := ctx.Err(); err != nil {
					t.Fatalf("job context inherited canceled request: %v", err)
				}
				events.Progress(application.ProgressEvent{Phase: "activate", Current: 1, Total: 2, Unit: "modules"})
				events.Warning(application.WarningEvent{Code: "test_warning", Message: "safe warning"})
				// Plan and apply report the same warning; the job keeps one.
				events.Warning(application.WarningEvent{Code: "test_warning", Message: "safe warning"})
				return application.ApplyResult{
					Workspace: "/registered/main", DeploymentID: "dep-1", ActivatedAt: "2026-08-31T00:00:00Z",
					DeploymentPath: "/registered/main/.anas/deployments/dep-1",
				}, nil
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")

	completed := waitForJobStatus(t, store, job.ID, consolejobs.StatusSucceeded)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !gotRequest.Confirmed || gotRequest.ExpectedPlanDigest != request.ExpectedPlanDigest || !gotRequest.Snapshot {
		t.Fatalf("executor request = %#v", gotRequest)
	}
	if completed.Progress != 100 || completed.Result["deployment_id"] != "dep-1" {
		t.Fatalf("completed job = %#v", completed)
	}
	if _, exposed := completed.Result["deployment_path"]; exposed {
		t.Fatalf("job result exposed host deployment path: %#v", completed.Result)
	}
	if len(completed.Warnings) != 1 || completed.Warnings[0] != "safe warning" {
		t.Fatalf("job warnings = %#v", completed.Warnings)
	}
	page, err := store.Replay(context.Background(), job.ID, consolejobs.ReplayOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	wantKinds := []string{"started", "progress", "warning", "succeeded"}
	if len(page.Events) != len(wantKinds) {
		t.Fatalf("event count = %d, want %d: %#v", len(page.Events), len(wantKinds), page.Events)
	}
	for index, want := range wantKinds {
		if page.Events[index].Kind != want {
			t.Fatalf("event %d kind = %q, want %q", index, page.Events[index].Kind, want)
		}
	}
	auditEvents := auditSink.snapshot()
	if len(auditEvents) != 2 || auditEvents[0].Stage != deploymentaudit.StageJobStartAuthorized || auditEvents[1].Stage != deploymentaudit.StageJobSucceededAuthorized {
		t.Fatalf("deployment audit events = %#v", auditEvents)
	}
	for _, event := range auditEvents {
		if event.Action != deploymentaudit.ActionApply || event.Actor != "local-owner" || event.IdentitySource != "local" || event.WorkspaceID != "main" || event.JobID != job.ID || event.PlanJobID == "" || event.ConfigValidator != request.ExpectedConfigValidator || event.PlanDigest != request.ExpectedPlanDigest {
			t.Fatalf("deployment audit binding = %#v", event)
		}
	}
}

func TestExecutorDispatchesTypedLifecycleJobWithoutCLIProcess(t *testing.T) {
	store := openExecutorStore(t)
	request := application.LifecycleRequest{
		Action: application.LifecycleRestart, Modules: []string{"db"}, ExpectedDeploymentID: "dep-active",
		ExpectedDigest: strings.Repeat("a", 64), ExpectedModules: []string{"db", "app"},
	}
	payload, err := jsonObject(request)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.CreateOrGet(context.Background(), consolejobs.CreateSpec{
		Kind: KindDeploymentRestart, WorkspaceID: "main", Mutating: true, Request: payload,
		Idempotency: consolejobs.IdempotencyInput{
			Principal: consolejobs.PrincipalLocalOwner, Method: "POST", CanonicalPath: "/lifecycle/restart",
			Key: "restart", RequestDigest: consolejobs.DigestRequest([]byte("restart")),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var received application.LifecycleRequest
	executor, err := New(Options{
		Store: store, Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error { return nil }),
		Workspaces: []Workspace{{ID: "main", Path: "/main"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{
				apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
					return application.ApplyResult{}, nil
				},
				lifecycle: func(_ context.Context, incoming application.LifecycleRequest) (application.LifecycleResult, error) {
					received = incoming
					return application.LifecycleResult{DeploymentID: incoming.ExpectedDeploymentID, Action: incoming.Action, Modules: incoming.ExpectedModules}, nil
				},
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	completed := waitForJobStatus(t, store, created.Job.ID, consolejobs.StatusSucceeded)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !received.Confirmed || !reflect.DeepEqual(received.ExpectedModules, []string{"db", "app"}) || completed.Result["action"] != "restart" {
		t.Fatalf("typed lifecycle request = %#v, result = %#v", received, completed.Result)
	}
}

func TestExecutorDispatchesModuleJobsAndAuditsConfigCommit(t *testing.T) {
	store := openExecutorStore(t)
	updatePayload, err := jsonObject(application.ModuleUpdateRequest{Modules: []string{"demo"}})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := store.CreateOrGet(context.Background(), consolejobs.CreateSpec{
		Kind: KindModuleUpdate, WorkspaceID: "main", Mutating: true, Request: updatePayload,
		Idempotency: consolejobs.IdempotencyInput{Principal: consolejobs.PrincipalLocalOwner, Method: "POST", CanonicalPath: "/update-modules", Key: "update", RequestDigest: consolejobs.DigestRequest([]byte("update"))},
	})
	if err != nil {
		t.Fatal(err)
	}
	validator := "cfgv-" + strings.Repeat("a", 64)
	candidateValidator := "cfgv-" + strings.Repeat("b", 64)
	configurePayload, err := jsonObject(application.ModuleEnabledRequest{
		Module: "demo", Enabled: true, ExpectedConfigValidator: validator, OperationID: "cfg-0123456789abcdef0123456789abcdef",
	})
	if err != nil {
		t.Fatal(err)
	}
	configured, err := store.CreateOrGet(context.Background(), consolejobs.CreateSpec{
		Kind: KindModuleEnable, WorkspaceID: "main", Mutating: true, Request: configurePayload,
		Idempotency: consolejobs.IdempotencyInput{Principal: consolejobs.PrincipalLocalOwner, Method: "POST", CanonicalPath: "/enable", Key: "enable", RequestDigest: consolejobs.DigestRequest([]byte("enable"))},
	})
	if err != nil {
		t.Fatal(err)
	}

	auditSink := &recordingDeploymentAudit{}
	var receivedUpdate application.ModuleUpdateRequest
	var receivedConfigure application.ModuleEnabledRequest
	executor, err := New(Options{
		Store: store, Audit: auditSink,
		Workspaces: []Workspace{{ID: "main", Path: "/private/workspace"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
				return application.ApplyResult{}, nil
			}}
		},
		ModuleFactory: func(path string, _ application.EventSink) application.ModuleManagementService {
			if path != "/private/workspace" {
				t.Fatalf("Module factory path = %q", path)
			}
			return &fakeModuleService{
				update: func(_ context.Context, request application.ModuleUpdateRequest) (application.ModuleUpdateResult, error) {
					receivedUpdate = request
					return application.ModuleUpdateResult{Workspace: path, Source: "official", ViewDigest: "view"}, nil
				},
				configure: func(ctx context.Context, request application.ModuleEnabledRequest, observer application.ConfigCommitObserver) (application.ModuleEnabledResult, error) {
					receivedConfigure = request
					if err := observer.BeforeConfigCommit(ctx, application.ConfigCommitIntent{
						OperationID: request.OperationID, CurrentValidator: validator, CandidateValidator: candidateValidator,
					}); err != nil {
						return application.ModuleEnabledResult{}, err
					}
					return application.ModuleEnabledResult{Workspace: path, Module: request.Module, Enabled: request.Enabled, PreviousValidator: validator, ConfigValidator: candidateValidator}, nil
				},
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	updateJob := waitForJobStatus(t, store, updated.Job.ID, consolejobs.StatusSucceeded)
	configureJob := waitForJobStatus(t, store, configured.Job.ID, consolejobs.StatusSucceeded)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(receivedUpdate.Modules, []string{"demo"}) || receivedConfigure.Module != "demo" || !receivedConfigure.Enabled {
		t.Fatalf("Module requests update=%#v configure=%#v", receivedUpdate, receivedConfigure)
	}
	for _, job := range []consolejobs.Job{updateJob, configureJob} {
		if job.Result["workspace"] != "main" {
			t.Fatalf("Module result exposed private workspace: %#v", job.Result)
		}
		body, _ := json.Marshal(job.Result)
		if bytes.Contains(body, []byte("/private/workspace")) {
			t.Fatalf("Module result exposed host path: %s", body)
		}
	}
	events := auditSink.snapshot()
	commitFound := false
	for _, event := range events {
		if event.Stage == deploymentaudit.StageModuleConfigCommitAuthorized {
			commitFound = event.Action == deploymentaudit.ActionModuleEnable && event.TargetID == "demo" &&
				event.OperationID == receivedConfigure.OperationID && event.ConfigValidator == validator && event.CandidateConfigValidator == candidateValidator
		}
	}
	if !commitFound {
		t.Fatalf("Module config commit audit was not bound: %#v", events)
	}
}

func TestExecutorDispatchesTypedMaintenanceJobAndProjectsPublicResult(t *testing.T) {
	store := openExecutorStore(t)
	payload, err := jsonObject(application.SnapshotCreateRequest{Label: "before upgrade", IncludeUserData: false})
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.CreateOrGet(context.Background(), consolejobs.CreateSpec{
		Kind: KindSnapshotCreate, WorkspaceID: "main", Mutating: true, Request: payload,
		Idempotency: consolejobs.IdempotencyInput{Principal: consolejobs.PrincipalLocalOwner, Method: "POST", CanonicalPath: "/snapshots", Key: "snapshot", RequestDigest: consolejobs.DigestRequest([]byte("snapshot"))},
	})
	if err != nil {
		t.Fatal(err)
	}
	var received application.SnapshotCreateRequest
	executor, err := New(Options{
		Store: store, Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error { return nil }),
		Workspaces: []Workspace{{ID: "main", Path: "/private/workspace"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
				return application.ApplyResult{}, nil
			}}
		},
		MaintenanceFactory: func(path string, _ application.EventSink) application.MaintenanceService {
			if path != "/private/workspace" {
				t.Fatalf("maintenance factory path = %q", path)
			}
			return &fakeMaintenanceService{create: func(_ context.Context, request application.SnapshotCreateRequest) (application.SnapshotRecord, error) {
				received = request
				return application.SnapshotRecord{ID: "snap-1", Modules: map[string]string{}}, nil
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	completed := waitForJobStatus(t, store, created.Job.ID, consolejobs.StatusSucceeded)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if received.Label != "before upgrade" || received.IncludeUserData || completed.Result["workspace_id"] != "main" || completed.Result["id"] != "snap-1" {
		t.Fatalf("maintenance request/result = %#v / %#v", received, completed.Result)
	}
	body, _ := json.Marshal(completed.Result)
	if bytes.Contains(body, []byte("/private/workspace")) {
		t.Fatalf("maintenance job result exposed host path: %s", body)
	}
}

func TestMaintenanceStoredRequestsRejectArbitraryFieldsAndPasswords(t *testing.T) {
	if _, err := decodeSnapshotCreateRequest(map[string]any{"label": "safe", "argv": []string{"sh"}}); err == nil {
		t.Fatal("snapshot request accepted arbitrary argv")
	}
	if _, err := decodeLocalAdminTarget(map[string]any{"module": "demo", "account": "primary", "password": "chosen"}); err == nil {
		t.Fatal("local administrator rotation accepted a caller password")
	}
}

func TestExecutorFailsClosedBeforeClaimWhenAuditUnavailable(t *testing.T) {
	store := openExecutorStore(t)
	job := createApplyJob(t, store, "main", "audit-down", application.ApplyRequest{})
	auditCalled := make(chan struct{})
	var auditOnce sync.Once
	var applyCalls atomic.Int32
	executor, err := New(Options{
		Store: store,
		Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error {
			auditOnce.Do(func() { close(auditCalled) })
			return errors.New("audit unavailable")
		}),
		Workspaces:   []Workspace{{ID: "main", Path: "/main"}},
		PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
				applyCalls.Add(1)
				return application.ApplyResult{}, nil
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	select {
	case <-auditCalled:
	case <-time.After(2 * time.Second):
		t.Fatal("executor did not attempt pre-claim audit")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	stored, err := store.Get(context.Background(), job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != consolejobs.StatusQueued || applyCalls.Load() != 0 {
		t.Fatalf("job after audit failure = %#v, apply calls = %d", stored, applyCalls.Load())
	}
}

func TestExecutorAuditsExecutionFailureBeforeTerminalState(t *testing.T) {
	store := openExecutorStore(t)
	job := createApplyJob(t, store, "main", "operation-fails", application.ApplyRequest{})
	auditSink := &recordingDeploymentAudit{}
	executor, err := New(Options{
		Store: store, Audit: auditSink, Workspaces: []Workspace{{ID: "main", Path: "/main"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
				return application.ApplyResult{}, &application.Error{
					Kind: application.ErrorKindFailedPrecondition, Code: "plan_changed", Message: "plan changed",
				}
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	failed := waitForJobStatus(t, store, job.ID, consolejobs.StatusFailed)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if failed.Error == nil || failed.Error.Code != "plan_changed" {
		t.Fatalf("failed job = %#v", failed)
	}
	events := auditSink.snapshot()
	if len(events) != 2 || events[0].Stage != deploymentaudit.StageJobStartAuthorized ||
		events[1].Stage != deploymentaudit.StageJobFailedAuthorized || events[1].FailureCode != "plan_changed" {
		t.Fatalf("failure audit events = %#v", events)
	}
}

func TestPublicJobErrorProjectsOnlyGuardedChangeBlockers(t *testing.T) {
	blockers := []string{
		"global.base_domain (immutable; migrate-service-domain)",
		"samba_dc.application_dns_mode (data_migrate; migrate-application-dns-zone)",
	}
	projected := publicJobError(&application.Error{
		Kind: application.ErrorKindFailedPrecondition, Code: "guarded_changes", Message: "private runner message",
		Detail: map[string]any{"blocked": blockers, "private_path": "/srv/anas"},
	}, KindDeploymentApply)
	if projected.Code != "guarded_changes" || projected.Message != "deployment apply failed" || projected.Detail == nil {
		t.Fatalf("projected job error = %#v", projected)
	}
	if !reflect.DeepEqual(projected.Detail.Blocked, blockers) {
		t.Fatalf("projected blockers = %#v, want %#v", projected.Detail.Blocked, blockers)
	}
	body, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte("private_path")) || bytes.Contains(body, []byte("/srv/anas")) || bytes.Contains(body, []byte("private runner")) {
		t.Fatalf("projected job error leaked non-allowlisted detail: %s", body)
	}

	other := publicJobError(&application.Error{
		Kind: application.ErrorKindFailedPrecondition, Code: "plan_changed", Message: "changed",
		Detail: map[string]any{"blocked": blockers},
	}, KindDeploymentApply)
	if other.Detail != nil {
		t.Fatalf("non-guarded error exposed blocker detail: %#v", other)
	}
}

func TestPublicJobErrorNamesFailedModuleAndStepOnly(t *testing.T) {
	projected := publicJobError(&application.Error{
		Kind: application.ErrorKindInternal, Code: "start_failed", Message: "exit status 1: /srv/anas private",
		Detail: map[string]any{"primary": map[string]any{
			"code": "start_failed", "message": "exit status 1", "module": "samba_dc",
			"command": &compose.CommandFailure{Project: "anas_samba_dc", Phase: "up", ExitCode: 1, Summary: "PASSWORD=secret"},
		}},
	}, KindDeploymentApply)
	if projected.Code != "start_failed" || projected.Detail == nil || projected.Detail.Module != "samba_dc" || projected.Detail.Step != "up" {
		t.Fatalf("projected job error = %#v", projected)
	}
	body, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte("secret")) || bytes.Contains(body, []byte("/srv/anas")) || bytes.Contains(body, []byte("anas_samba_dc")) {
		t.Fatalf("projected job error leaked command detail: %s", body)
	}
	invalid := publicJobError(&application.Error{
		Kind: application.ErrorKindInternal, Code: "start_failed",
		Detail: map[string]any{"primary": map[string]any{"module": "../etc"}},
	}, KindDeploymentApply)
	if invalid.Detail != nil {
		t.Fatalf("invalid Module name was exposed: %#v", invalid)
	}
}

func TestExecutorSerializesWorkspaceMutations(t *testing.T) {
	store := openExecutorStore(t)
	first := createApplyJob(t, store, "main", "first", application.ApplyRequest{})
	second := createApplyJob(t, store, "main", "second", application.ApplyRequest{})
	var active atomic.Int32
	var maximum atomic.Int32
	executor, err := New(Options{
		Store: store, Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error { return nil }),
		Workspaces: []Workspace{{ID: "main", Path: "/main"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
				current := active.Add(1)
				for {
					observed := maximum.Load()
					if current <= observed || maximum.CompareAndSwap(observed, current) {
						break
					}
				}
				time.Sleep(20 * time.Millisecond)
				active.Add(-1)
				return application.ApplyResult{DeploymentID: "dep"}, nil
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	waitForJobStatus(t, store, first.ID, consolejobs.StatusSucceeded)
	waitForJobStatus(t, store, second.ID, consolejobs.StatusSucceeded)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if maximum.Load() != 1 {
		t.Fatalf("maximum concurrent workspace applies = %d, want 1", maximum.Load())
	}
}

// CONSOLE-R-048 requires serialization to be scoped to a workspace rather
// than turning the daemon into one global mutation queue. This complements
// TestExecutorSerializesWorkspaceMutations by proving that two registered
// workspaces can both enter their job-owned Apply operation before either one
// is released.
func TestExecutorRunsDifferentWorkspaceMutationsConcurrently(t *testing.T) {
	store := openExecutorStore(t)
	mainJob := createApplyJob(t, store, "main", "main-apply", application.ApplyRequest{})
	labJob := createApplyJob(t, store, "lab", "lab-apply", application.ApplyRequest{})
	started := make(chan string, 2)
	release := make(chan struct{})
	executor, err := New(Options{
		Store: store, Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error { return nil }),
		Workspaces: []Workspace{{ID: "main", Path: "/main"}, {ID: "lab", Path: "/lab"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(path string, _ application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(ctx context.Context, _ application.ApplyRequest) (application.ApplyResult, error) {
				select {
				case started <- path:
				case <-ctx.Done():
					return application.ApplyResult{}, ctx.Err()
				}
				select {
				case <-release:
					return application.ApplyResult{DeploymentID: "dep-" + path[1:]}, nil
				case <-ctx.Done():
					return application.ApplyResult{}, ctx.Err()
				}
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	executor.Notify("lab")

	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case path := <-started:
			seen[path] = true
		case <-time.After(2 * time.Second):
			cancel()
			<-done
			t.Fatalf("different workspace applies did not overlap; started paths = %#v", seen)
		}
	}
	if !seen["/main"] || !seen["/lab"] {
		t.Fatalf("started paths = %#v", seen)
	}
	close(release)
	waitForJobStatus(t, store, mainJob.ID, consolejobs.StatusSucceeded)
	waitForJobStatus(t, store, labJob.ID, consolejobs.StatusSucceeded)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestExecutorMarksDaemonCanceledApplyInterrupted(t *testing.T) {
	store := openExecutorStore(t)
	job := createApplyJob(t, store, "main", "cancel", application.ApplyRequest{})
	started := make(chan struct{})
	var once sync.Once
	executor, err := New(Options{
		Store: store, Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error { return nil }),
		Workspaces: []Workspace{{ID: "main", Path: "/main"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(ctx context.Context, _ application.ApplyRequest) (application.ApplyResult, error) {
				once.Do(func() { close(started) })
				<-ctx.Done()
				return application.ApplyResult{}, ctx.Err()
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("apply did not start")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	interrupted := waitForJobStatus(t, store, job.ID, consolejobs.StatusInterrupted)
	if !interrupted.NeedsCompensationCheck || interrupted.Error == nil || interrupted.Error.Code != "daemon_shutdown" {
		t.Fatalf("interrupted job = %#v", interrupted)
	}
}

func openExecutorStore(t *testing.T) *consolejobs.Store {
	t.Helper()
	store, err := consolejobs.Open(filepath.Join(t.TempDir(), "console-store"), consolejobs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func createApplyJob(t *testing.T, store *consolejobs.Store, workspaceID, key string, request application.ApplyRequest) consolejobs.Job {
	t.Helper()
	if request.ExpectedConfigValidator == "" {
		request.ExpectedConfigValidator = "cfgv-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	}
	if request.ExpectedPlanDigest == "" {
		request.ExpectedPlanDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	}
	requestMap, err := jsonObject(request)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(fmt.Sprintf("%s:%s", workspaceID, key))
	token := "cnf_" + consolejobs.DigestRequest([]byte("confirmation-token-"+key))
	planCreated, err := store.CreateOrGet(context.Background(), consolejobs.CreateSpec{
		Kind: "deployment.plan", WorkspaceID: workspaceID, Mutating: false,
		Idempotency: consolejobs.IdempotencyInput{
			Principal: "local-owner", Method: "POST", CanonicalPath: "/api/v1/workspaces/" + workspaceID + "/plans",
			Key: "plan-" + key, RequestDigest: consolejobs.DigestRequest([]byte("plan:" + key)),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(context.Background(), planCreated.Job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Transition(context.Background(), planCreated.Job.ID, consolejobs.StatusSucceeded, consolejobs.TransitionInput{
		Result: map[string]any{"confirmation": map[string]any{
			"proof_digest": consolejobs.DigestRequest([]byte(token)), "actor": "local-owner", "identity_source": "local",
			"transaction_id": "", "action": "deployment.apply", "workspace_id": workspaceID,
			"config_validator": request.ExpectedConfigValidator, "plan_digest": request.ExpectedPlanDigest,
			"expires_at": time.Now().UTC().Add(time.Minute).Format(time.RFC3339Nano),
		}},
	}); err != nil {
		t.Fatal(err)
	}
	created, err := store.CreateOrGetConfirmed(context.Background(), consolejobs.CreateSpec{
		Kind: KindDeploymentApply, WorkspaceID: workspaceID, Mutating: true, Request: requestMap,
		Idempotency: consolejobs.IdempotencyInput{
			Principal: "local-owner", Method: "POST", CanonicalPath: "/api/v1/workspaces/" + workspaceID + "/actions/apply",
			Key: key, RequestDigest: consolejobs.DigestRequest(body),
		},
	}, consolejobs.ConfirmationInput{
		PlanJobID: planCreated.Job.ID, PlanKind: "deployment.plan", Token: token,
		Actor: "local-owner", IdentitySource: "local", Action: "deployment.apply", WorkspaceID: workspaceID,
		ConfigValidator: request.ExpectedConfigValidator, PlanDigest: request.ExpectedPlanDigest,
	})
	if err != nil {
		t.Fatal(err)
	}
	return created.Job
}

func waitForJobStatus(t *testing.T, store *consolejobs.Store, jobID string, status consolejobs.Status) consolejobs.Job {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		job, err := store.Get(context.Background(), jobID)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status == status {
			return job
		}
		if job.Status == consolejobs.StatusFailed && status != consolejobs.StatusFailed {
			t.Fatalf("job failed while waiting for %s: %#v", status, job)
		}
		time.Sleep(5 * time.Millisecond)
	}
	job, err := store.Get(context.Background(), jobID)
	if err != nil && !errors.Is(err, consolejobs.ErrNotFound) {
		t.Fatal(err)
	}
	t.Fatalf("job = %#v, want status %s", job, status)
	return consolejobs.Job{}
}

// QUALITY-R-003: recovery errors persist a safe event and keep the queue blocked.
func TestFailedCompensationKeepsWorkspaceBlocked(t *testing.T) {
	store := openExecutorStore(t)
	job := createApplyJob(t, store, "main", "failed-recovery", application.ApplyRequest{})
	executor, err := New(Options{Store: store, Audit: deploymentaudit.SinkFunc(func(context.Context, deploymentaudit.Event) error { return nil }),
		Workspaces: []Workspace{{ID: "main", Path: "/main"}},
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{compensate: func(context.Context) error { return errors.New("PRIVATE-RECOVERY-TEXT") }}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, found, err := store.ClaimNextObserved(ctx, "main", executor.jobAuditObserver(deploymentaudit.StageJobStartAuthorized, "")); err != nil || !found {
		t.Fatalf("claim: %v %v", found, err)
	}
	executor.finishCanceled(ctx, "/main", job, context.Canceled)
	got, err := store.Get(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != consolejobs.StatusCanceled || !got.NeedsCompensationCheck {
		t.Fatalf("lost recovery marker: %+v", got)
	}
	page, err := store.Replay(ctx, job.ID, consolejobs.ReplayOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(page)
	if strings.Contains(string(body), "PRIVATE-RECOVERY-TEXT") || !strings.Contains(string(body), "compensation_checked") || !strings.Contains(string(body), "failed") {
		t.Fatalf("unsafe or missing recovery result: %s", body)
	}
	createApplyJob(t, store, "main", "after-failed-recovery", application.ApplyRequest{})
	if _, _, err := store.ClaimNextObserved(ctx, "main", executor.jobAuditObserver(deploymentaudit.StageJobStartAuthorized, "")); !errors.Is(err, consolejobs.ErrCompensationRequired) {
		t.Fatalf("queue not blocked: %v", err)
	}
}

// CONSOLEUX-R-067: a failed Module update says why.
func TestPublicJobErrorExplainsModuleUpdateFailures(t *testing.T) {
	projected := publicJobError(&application.Error{
		Kind: application.ErrorKindFailedPrecondition, Code: "module_update_failed", Message: "Module update failed",
		Cause: errors.New("mkdir /root/.cache/anas/modules: read-only file system"),
	}, KindModuleUpdate)
	if projected.Detail == nil || !strings.Contains(projected.Detail.Reason, "read-only file system") {
		t.Fatalf("module update failure = %#v", projected)
	}
	postgres := publicJobError(&application.Error{
		Kind: application.ErrorKindFailedPrecondition, Code: "postgres_restore_required", Message: "PostgreSQL resource photos.database remains recorded",
	}, KindDeploymentApply)
	if postgres.Detail == nil || !strings.Contains(postgres.Detail.Reason, "photos.database") {
		t.Fatalf("PostgreSQL admission failure = %#v", postgres)
	}
	for _, code := range []string{"postgres_recovery_coverage_incomplete", "postgres_recovery_point_required", "owner_unavailable"} {
		recovery := publicJobError(&application.Error{Kind: application.ErrorKindFailedPrecondition, Code: code, Message: "data contains a nested Btrfs subvolume"}, KindDeploymentApply)
		if recovery.Detail == nil || !strings.Contains(recovery.Detail.Reason, "nested Btrfs subvolume") {
			t.Fatalf("%s = %#v", code, recovery)
		}
	}
	other := publicJobError(&application.Error{Kind: application.ErrorKindInternal, Code: "start_failed", Message: "x", Cause: errors.New("PASSWORD=secret")}, KindDeploymentApply)
	if other.Detail != nil && other.Detail.Reason != "" {
		t.Fatalf("start failure exposed its cause: %#v", other)
	}
}

func TestPublicJobErrorShowsPublicReasonDetail(t *testing.T) {
	projected := publicJobError(&application.Error{
		Kind: application.ErrorKindInternal, Code: "calculate_failed", Message: "private",
		Detail: map[string]any{application.PublicReasonDetailKey: `module "nextcloud" calculate hook tries to overwrite env keys owned by another source: APPS_LIST`},
	}, KindDeploymentApply)
	if projected.Detail == nil || !strings.Contains(projected.Detail.Reason, "APPS_LIST") {
		t.Fatalf("calculate failure = %#v", projected)
	}
	started := publicJobError(&application.Error{
		Kind: application.ErrorKindInternal, Code: "start_failed", Message: "private",
		Detail: map[string]any{
			"primary":                         map[string]any{"module": "postgres", "message": "private"},
			application.PublicReasonDetailKey: "postgres hook credential_probe failed for credential postgres.superuser",
		},
	}, KindDeploymentApply)
	if started.Detail == nil || started.Detail.Module != "postgres" || !strings.Contains(started.Detail.Reason, "postgres.superuser") {
		t.Fatalf("credential barrier failure = %#v", started)
	}
}

// CONSOLEUX-R-067: the stored job and its failed event both carry the reason.
func TestExecutorStoresPreflightFailureReason(t *testing.T) {
	const reason = "module collabora temporary directory documents: operation not permitted"
	store := openExecutorStore(t)
	job := createApplyJob(t, store, "main", "preflight-fails", application.ApplyRequest{})
	executor, err := New(Options{
		Store: store, Audit: &recordingDeploymentAudit{}, Workspaces: []Workspace{{ID: "main", Path: "/main"}}, PollInterval: 5 * time.Millisecond,
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
				return application.ApplyResult{}, &application.Error{Kind: application.ErrorKindFailedPrecondition, Code: "temp_preflight_failed", Message: reason}
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	failed := waitForJobStatus(t, store, job.ID, consolejobs.StatusFailed)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if failed.Error == nil || failed.Error.Detail == nil || failed.Error.Detail.Reason != reason {
		t.Fatalf("failed job = %#v", failed.Error)
	}
	events, err := store.Replay(context.Background(), job.ID, consolejobs.ReplayOptions{})
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(events)
	if err != nil || !bytes.Contains(body, []byte(reason)) {
		t.Fatalf("events lack the reason: %s, %v", body, err)
	}
}

// CONSOLEUX-R-066: the owning session is renewed only while the job runs.
func TestExecutorKeepsSessionOnlyWhileJobRuns(t *testing.T) {
	store := openExecutorStore(t)
	job := createApplyJob(t, store, "main", "keep-session", application.ApplyRequest{})
	renewed := make(chan string, 1000)
	executor, err := New(Options{
		Store: store, Audit: &recordingDeploymentAudit{}, Workspaces: []Workspace{{ID: "main", Path: "/main"}}, PollInterval: 5 * time.Millisecond,
		KeepSession: func(_ context.Context, job consolejobs.Job) error {
			select {
			case renewed <- job.ID:
			default:
			}
			return errors.New("fixture renewal failure")
		},
		DeploymentFactory: func(string, application.EventSink) application.DeploymentService {
			return &fakeDeploymentService{apply: func(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
				for range 3 {
					select {
					case id := <-renewed:
						if id != job.ID {
							t.Errorf("renewed job %s, want %s", id, job.ID)
						}
					case <-time.After(2 * time.Second):
						t.Error("running job did not renew its session")
					}
				}
				return application.ApplyResult{}, nil
			}}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	executor.keepInterval = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- executor.Run(ctx) }()
	executor.Notify("main")
	waitForJobStatus(t, store, job.ID, consolejobs.StatusSucceeded)
	time.Sleep(20 * time.Millisecond) // Let execute return and stop the keeper.
	for len(renewed) > 0 {
		<-renewed
	}
	time.Sleep(50 * time.Millisecond)
	if len(renewed) != 0 {
		t.Fatal("session was renewed after the job ended")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
