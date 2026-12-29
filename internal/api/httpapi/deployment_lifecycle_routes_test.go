package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/deploymentaudit"
)

type fakeDeploymentService struct {
	lifecyclePreview application.LifecyclePreviewResult
	rollbackPreview  application.RollbackPreviewResult
}

func (*fakeDeploymentService) Plan(context.Context, application.PlanRequest) (application.PlanResult, error) {
	return application.PlanResult{}, nil
}
func (*fakeDeploymentService) Apply(context.Context, application.ApplyRequest) (application.ApplyResult, error) {
	return application.ApplyResult{}, nil
}
func (service *fakeDeploymentService) PreviewLifecycle(context.Context, application.LifecyclePreviewRequest) (application.LifecyclePreviewResult, error) {
	return service.lifecyclePreview, nil
}
func (*fakeDeploymentService) ExecuteLifecycle(context.Context, application.LifecycleRequest) (application.LifecycleResult, error) {
	return application.LifecycleResult{}, nil
}
func (service *fakeDeploymentService) PreviewRollback(context.Context, application.RollbackPreviewRequest) (application.RollbackPreviewResult, error) {
	return service.rollbackPreview, nil
}
func (*fakeDeploymentService) Rollback(context.Context, application.RollbackRequest) (application.RollbackResult, error) {
	return application.RollbackResult{}, nil
}
func (*fakeDeploymentService) CheckCompensation(context.Context) error { return nil }

func TestLifecyclePreviewMustConfirmRunnerExpandedChainBeforeJobCreation(t *testing.T) {
	registry, workspacePaths := testRegistry(t, "main")
	store := openHTTPJobStore(t, consolejobs.Options{})
	service := &fakeDeploymentService{lifecyclePreview: application.LifecyclePreviewResult{
		Workspace: workspacePaths[0], DeploymentID: "dep-active", Action: application.LifecycleRestart,
		RequestedModules: []string{"app"}, AffectedModules: []string{"postgres", "app"}, Digest: deploymentTestDigest,
	}}
	notified := 0
	handler := newLifecycleRouteHandler(t, registry, store, service, func(string) { notified++ })

	previewResponse := fullDeploymentRequest(handler, http.MethodPost,
		"/api/v1/workspaces/main/modules/actions/restart", `{"modules":["app"]}`, "")
	if previewResponse.Code != http.StatusOK {
		t.Fatalf("preview = %d, %s", previewResponse.Code, previewResponse.Body.String())
	}
	var preview lifecyclePreviewResponse
	decodeResponse(t, previewResponse, &preview)
	if len(preview.Preview.AffectedModules) != 2 || preview.Preview.AffectedModules[0] != "postgres" || preview.Preview.AffectedModules[1] != "app" {
		t.Fatalf("preview chain = %#v", preview.Preview.AffectedModules)
	}

	wrong := fullDeploymentRequest(handler, http.MethodPost,
		"/api/v1/workspaces/main/modules/actions/restart",
		`{"modules":["app"],"expected_deployment_id":"dep-active","expected_digest":"`+deploymentTestDigest+`","confirmed_modules":["app"]}`,
		"lifecycle-restart")
	if wrong.Code != http.StatusConflict {
		t.Fatalf("wrong confirmation = %d, %s", wrong.Code, wrong.Body.String())
	}

	confirmed := fullDeploymentRequest(handler, http.MethodPost,
		"/api/v1/workspaces/main/modules/actions/restart",
		`{"modules":["app"],"expected_deployment_id":"dep-active","expected_digest":"`+deploymentTestDigest+`","confirmed_modules":["postgres","app"]}`,
		"lifecycle-restart")
	if confirmed.Code != http.StatusAccepted {
		t.Fatalf("confirmed = %d, %s", confirmed.Code, confirmed.Body.String())
	}
	jobs, err := store.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Kind != deploymentaudit.ActionRestart || notified != 1 {
		t.Fatalf("jobs = %#v, notified = %d", jobs, notified)
	}
	encoded, _ := json.Marshal(jobs[0].Request)
	if string(encoded) != `{"action":"restart","expected_deployment_id":"dep-active","expected_digest":"`+deploymentTestDigest+`","expected_modules":["postgres","app"],"modules":["app"]}` {
		t.Fatalf("stored lifecycle request = %s", encoded)
	}
	service.lifecyclePreview.DeploymentID = "dep-after-job"
	retry := fullDeploymentRequest(handler, http.MethodPost,
		"/api/v1/workspaces/main/modules/actions/restart",
		`{"modules":["app"],"expected_deployment_id":"dep-active","expected_digest":"`+deploymentTestDigest+`","confirmed_modules":["postgres","app"]}`,
		"lifecycle-restart")
	if retry.Code != http.StatusAccepted || !strings.Contains(retry.Body.String(), `"existing":true`) || notified != 1 {
		t.Fatalf("idempotent retry after runtime drift = %d, %s, notified=%d", retry.Code, retry.Body.String(), notified)
	}
}

// REQUIREMENTS: CONSOLE-R-117
func TestRollbackRequiresExplicitTargetImpactConfirmationAndStepUp(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	store := openHTTPJobStore(t, consolejobs.Options{})
	service := &fakeDeploymentService{rollbackPreview: testRollbackPreview()}
	stepUp := &fakeDeploymentStepUp{}
	handler := newRollbackRouteHandler(t, registry, store, service, stepUp, Principal{ID: consolejobs.PrincipalLocalOwner, Role: "owner", Source: "local"})

	preview := fullDeploymentRequest(handler, http.MethodPost, rollbackPath, `{"deployment_id":"dep-previous"}`, "")
	if preview.Code != http.StatusOK || !json.Valid(preview.Body.Bytes()) {
		t.Fatalf("rollback preview = %d, %s", preview.Code, preview.Body.String())
	}
	assertProblem(t, fullDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, ""), "rollback"),
		http.StatusPreconditionRequired, "step_up_required")
	assertProblem(t, fullDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, "sup_short"), "rollback"),
		http.StatusBadRequest, "step_up_invalid")
	assertProblem(t, fullDeploymentRequest(handler, http.MethodPost, rollbackPath,
		`{"deployment_id":"dep-previous","step_up_proof":"`+unissuedStepUpProof+`"}`, "rollback"),
		http.StatusPreconditionRequired, "rollback_confirmation_required")
	assertNoJobs(t, store)

	proof := issueRollbackProof(t, handler, "dep-previous")
	confirmed := fullDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, proof), "rollback")
	if confirmed.Code != http.StatusAccepted {
		t.Fatalf("rollback confirmed = %d, %s", confirmed.Code, confirmed.Body.String())
	}
	jobs, err := store.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].Kind != deploymentaudit.ActionRollback || jobs[0].Request["deployment_id"] != "dep-previous" {
		t.Fatalf("rollback jobs = %#v", jobs)
	}
	if stored, _ := json.Marshal(jobs[0]); strings.Contains(string(stored), proof) {
		t.Fatal("rollback job stored the raw proof")
	}

	// A lost response is retried with a new proof and finds the original job.
	retry := fullDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, unissuedStepUpProof), "rollback")
	if retry.Code != http.StatusAccepted || !strings.Contains(retry.Body.String(), `"existing":true`) {
		t.Fatalf("rollback retry = %d, %s", retry.Code, retry.Body.String())
	}
	assertProblem(t, fullDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, proof), "rollback-again"),
		http.StatusConflict, "step_up_invalid")
}

// A proof authorizes one target and the impact shown when it was issued.
func TestRollbackRejectsProofForAnotherActionTargetOrImpact(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, http.Handler, *fakeDeploymentService, *fakeDeploymentStepUp) string{
		"impact": func(t *testing.T, handler http.Handler, service *fakeDeploymentService, _ *fakeDeploymentStepUp) string {
			reviewed := service.rollbackPreview
			service.rollbackPreview.Digest = strings.Repeat("e", 64)
			proof := issueRollbackProof(t, handler, "dep-previous")
			service.rollbackPreview = reviewed
			return proof
		},
		"target": func(t *testing.T, handler http.Handler, service *fakeDeploymentService, _ *fakeDeploymentStepUp) string {
			reviewed := service.rollbackPreview
			service.rollbackPreview.TargetDeployment = "dep-older"
			proof := issueRollbackProof(t, handler, "dep-older")
			service.rollbackPreview = reviewed
			return proof
		},
		"action": func(t *testing.T, handler http.Handler, _ *fakeDeploymentService, stepUp *fakeDeploymentStepUp) string {
			proof := issueRollbackProof(t, handler, "dep-previous")
			stepUp.credential.Action = deploymentaudit.ActionApply
			return proof
		},
	} {
		t.Run(name, func(t *testing.T) {
			registry, _ := testRegistry(t, "main")
			store := openHTTPJobStore(t, consolejobs.Options{})
			service := &fakeDeploymentService{rollbackPreview: testRollbackPreview()}
			stepUp := &fakeDeploymentStepUp{}
			handler := newRollbackRouteHandler(t, registry, store, service, stepUp, Principal{ID: consolejobs.PrincipalLocalOwner, Role: "owner", Source: "local"})
			proof := prepare(t, handler, service, stepUp)
			assertProblem(t, fullDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, proof), "rollback"),
				http.StatusConflict, "step_up_invalid")
			assertNoJobs(t, store)
		})
	}
}

func TestRollbackStepUpRequiresATargetDeployment(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	stepUp := &fakeDeploymentStepUp{}
	handler := newRollbackRouteHandler(t, registry, openHTTPJobStore(t, consolejobs.Options{}),
		&fakeDeploymentService{rollbackPreview: testRollbackPreview()}, stepUp, Principal{ID: consolejobs.PrincipalLocalOwner, Role: "owner", Source: "local"})
	for _, target := range []string{``, `,"target_id":"dep-previous"`} {
		assertProblem(t, fullDeploymentRequest(handler, http.MethodPost, "/api/v1/auth/step-up",
			`{"password":"owner-password","action":"deployment.rollback","workspace_id":"main"`+target+`}`, ""),
			http.StatusBadRequest, "step_up_request_invalid")
	}
	if stepUp.issueCalls != 0 {
		t.Fatalf("a refused request issued %d proofs", stepUp.issueCalls)
	}
}

// An identity-service session uses its recent authentication, never a password.
func TestRollbackThroughIdentityServiceUsesProxyStepUp(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	stepUp := &fakeDeploymentStepUp{}
	handler := newRollbackRouteHandler(t, registry, openHTTPJobStore(t, consolejobs.Options{}),
		&fakeDeploymentService{rollbackPreview: testRollbackPreview()}, stepUp, Principal{
			ID: "oidc:subject", Role: "owner", Source: "oidc_proxy", Issuer: "https://iam.example.test", Subject: "subject-123",
			SemanticRole: "platform_admin", DirectoryGroup: "NAS Admins", AuthenticatedAt: time.Now().UTC().Add(-time.Minute),
			IdentityExpiresAt: time.Now().UTC().Add(time.Hour), AssertionDigest: strings.Repeat("a", 64),
		})
	assertProblem(t, fullProxyDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, ""), "rollback"),
		http.StatusPreconditionRequired, "step_up_required")
	issuedResponse := fullProxyDeploymentRequest(handler, http.MethodPost, "/api/v1/auth/step-up",
		`{"action":"deployment.rollback","workspace_id":"main","deployment_id":"dep-previous"}`, "")
	if issuedResponse.Code != http.StatusOK {
		t.Fatalf("proxy step-up = %d, %s", issuedResponse.Code, issuedResponse.Body.String())
	}
	var issued localStepUpResponse
	decodeResponse(t, issuedResponse, &issued)
	accepted := fullProxyDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, issued.Proof), "rollback")
	if accepted.Code != http.StatusAccepted || stepUp.proxyIssueCalls != 1 || stepUp.proxyAuthCalls != 1 {
		t.Fatalf("proxy rollback = %d issue=%d auth=%d body=%s", accepted.Code, stepUp.proxyIssueCalls, stepUp.proxyAuthCalls, accepted.Body.String())
	}
}

// The kernel authenticates terminal socket peers, who have no console password.
func TestRollbackOverTerminalSocketNeedsNoStepUp(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	store := openHTTPJobStore(t, consolejobs.Options{})
	stepUp := &fakeDeploymentStepUp{}
	handler := newRollbackRouteHandler(t, registry, store, &fakeDeploymentService{rollbackPreview: testRollbackPreview()}, stepUp,
		Principal{ID: "local:1000/nan", Role: "owner", Source: LocalPeerSource})
	assertProblem(t, fullDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, unissuedStepUpProof), "rollback"),
		http.StatusBadRequest, "step_up_invalid")
	assertNoJobs(t, store)
	accepted := fullDeploymentRequest(handler, http.MethodPost, rollbackPath, rollbackBody(t, ""), "rollback")
	if accepted.Code != http.StatusAccepted || stepUp.authenticateCalls != 0 {
		t.Fatalf("terminal rollback = %d, step-up calls %d, %s", accepted.Code, stepUp.authenticateCalls, accepted.Body.String())
	}
}

const rollbackPath = "/api/v1/workspaces/main/actions/rollback"

var unissuedStepUpProof = "sup_" + strings.Repeat("A", 43)

func testRollbackPreview() application.RollbackPreviewResult {
	return application.RollbackPreviewResult{
		ActiveDeployment: "dep-current", TargetDeployment: "dep-previous",
		GuardedChanges: []string{"global.base_domain (immutable; migrate-service-domain)"}, Digest: deploymentTestDigest,
	}
}

func rollbackBody(t *testing.T, proof string) string {
	t.Helper()
	request := map[string]any{
		"deployment_id": "dep-previous", "expected_active_deployment": "dep-current", "expected_digest": deploymentTestDigest,
		"allow_risky": true, "confirmed_deployment_id": "dep-previous",
		"confirmed_guarded_changes": []string{"global.base_domain (immutable; migrate-service-domain)"},
	}
	if proof != "" {
		request["step_up_proof"] = proof
	}
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func issueRollbackProof(t *testing.T, handler http.Handler, target string) string {
	t.Helper()
	response := fullDeploymentRequest(handler, http.MethodPost, "/api/v1/auth/step-up",
		`{"password":"owner-password","action":"deployment.rollback","workspace_id":"main","deployment_id":"`+target+`"}`, "")
	if response.Code != http.StatusOK {
		t.Fatalf("rollback step-up = %d, %s", response.Code, response.Body.String())
	}
	var issued localStepUpResponse
	decodeResponse(t, response, &issued)
	if issued.Action != deploymentaudit.ActionRollback || issued.DeploymentID != target {
		t.Fatalf("rollback step-up binding = %#v", issued)
	}
	return issued.Proof
}

func newRollbackRouteHandler(t *testing.T, registry *Registry, store *consolejobs.Store, service application.DeploymentService, stepUp DeploymentStepUpAuthenticator, principal Principal) http.Handler {
	t.Helper()
	listener := ListenerDirect
	if principal.Source == "oidc_proxy" {
		listener = ListenerTrustedProxy
	}
	handler, err := NewHandlerWithDeployment(registry, func(string) QueryService { return &fakeQueryService{} }, SecurityOptions{
		InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }, Listener: listener,
		Authorize: func(*http.Request, AuthorizationRequest) (Principal, error) { return principal, nil },
	}, DeploymentOptions{
		PlanFactory:    func(string) application.DeploymentPlanService { return service },
		ServiceFactory: func(string) application.DeploymentService { return service },
		Store:          store, Audit: &recordingDeploymentAuditSink{}, StepUp: stepUp, Notify: func(string) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func newLifecycleRouteHandler(t *testing.T, registry *Registry, store *consolejobs.Store, service application.DeploymentService, notify func(string)) http.Handler {
	t.Helper()
	handler, err := NewHandlerWithDeployment(registry, func(string) QueryService { return &fakeQueryService{} }, SecurityOptions{
		InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }, Listener: ListenerDirect,
		Authorize: func(*http.Request, AuthorizationRequest) (Principal, error) {
			return Principal{ID: consolejobs.PrincipalLocalOwner, Role: "owner", Source: "local"}, nil
		},
	}, DeploymentOptions{
		PlanFactory:    func(string) application.DeploymentPlanService { return service },
		ServiceFactory: func(string) application.DeploymentService { return service },
		Store:          store, Audit: &recordingDeploymentAuditSink{}, Notify: notify,
	})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}
