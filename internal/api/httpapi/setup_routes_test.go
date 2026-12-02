package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/hostconfirmation"
)

type setupFixture struct {
	status  SetupStatus
	actions []string
	actors  []string
	params  []string
	store   *consolejobs.Store
}

func (f *setupFixture) handler(t *testing.T, state ConsoleState, principal Principal) http.Handler {
	t.Helper()
	registry, _ := testRegistry(t, "main")
	f.store = openHTTPJobStore(t, consolejobs.Options{})
	create := func(ctx context.Context, actor, action, key string) (consolejobs.CreateResult, error) {
		return f.store.CreateActionWithPolicyObserved(ctx, consolejobs.CreateSpec{WorkspaceID: hostaction.SetupWorkspaceID, Request: map[string]any{},
			Idempotency: consolejobs.IdempotencyInput{Principal: actor, Method: "POST", CanonicalPath: "/host/" + action, Key: key}},
			action, "call-"+key, consolejobs.ActionCoalesce, consolejobs.JobCommitObserverFunc(func(context.Context, consolejobs.JobCommitIntent) error { return nil }))
	}
	opts := Options{Registry: registry, Jobs: &JobQueryOptions{Store: f.store},
		Security: SecurityOptions{InitialState: state, Listener: ListenerDirect, HostAllowed: func(*http.Request) bool { return true },
			Authorize: func(*http.Request, AuthorizationRequest) (Principal, error) { return principal, nil }},
		Setup: &SetupOptions{
			Status: func(context.Context) SetupStatus { return f.status },
			Invoke: func(ctx context.Context, actor, action string, parameters json.RawMessage, key string) (consolejobs.CreateResult, error) {
				f.actions, f.actors, f.params = append(f.actions, action), append(f.actors, actor), append(f.params, string(parameters))
				return create(ctx, actor, action, key)
			},
			Confirm: func(context.Context, string, string, string) (hostconfirmation.IssueResult, error) {
				return hostconfirmation.IssueResult{}, hostaction.ErrRequest
			},
			InvokeApproved: func(ctx context.Context, actor, action, _ string, _ hostconfirmation.RawToken, key string) (consolejobs.CreateResult, error) {
				f.actions, f.actors = append(f.actions, action), append(f.actors, actor)
				return create(ctx, actor, action, key)
			},
		}}
	h, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func bootstrapPrincipal(t *testing.T) Principal {
	id, err := consolejobs.TransactionPrincipal(consolejobs.PrincipalBootstrap, "tx-1")
	if err != nil {
		t.Fatal(err)
	}
	return Principal{ID: id, Role: "bootstrap", Source: "bootstrap", TransactionID: "tx-1"}
}

func TestSetupRoutesServeTheBootstrapTokenBeforeAnyOwnerExists(t *testing.T) {
	f := &setupFixture{status: SetupStatus{Available: true}}
	principal := bootstrapPrincipal(t)
	h := f.handler(t, StateBootstrap, principal)
	status := hostRouteRequest(h, http.MethodGet, "/api/v1/setup", "", "", false)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"available":true`) {
		t.Fatal(status.Code, status.Body.String())
	}
	check := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/check", `{"path":"/srv/anas"}`, "k1", false)
	if check.Code != http.StatusAccepted || len(f.actions) != 1 || f.actions[0] != hostaction.ActionSetupCheck || f.actors[0] != principal.ID ||
		f.params[0] != `{"schema":"anas.host-action.setup/v1","path":"/srv/anas"}` {
		t.Fatal(check.Code, check.Body.String(), f.actions, f.params)
	}
	plan := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/workspace/plan",
		`{"path":"/data","owner_uid":1000,"workspace_id":"data","use_nonempty":false,"accept_non_btrfs":true}`, "k2", false)
	if plan.Code != http.StatusAccepted || f.actions[1] != hostaction.ActionSetupWorkspacePlan {
		t.Fatal(plan.Code, plan.Body.String())
	}
	apply := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/workspace/apply", `{"plan_job_id":"p","confirmation_token":"t"}`, "k3", false)
	if apply.Code != http.StatusAccepted || f.actions[2] != hostaction.ActionSetupWorkspace {
		t.Fatal(apply.Code, apply.Body.String())
	}
	// The setup job is readable by its own bootstrap transaction.
	var accepted struct {
		Job struct{ ID string } `json:"job"`
	}
	_ = json.Unmarshal(check.Body.Bytes(), &accepted)
	if got := hostRouteRequest(h, http.MethodGet, "/api/v1/jobs/"+accepted.Job.ID, "", "", false); got.Code != http.StatusOK {
		t.Fatal("setup job is not readable", got.Code, got.Body.String())
	}
	if got := hostRouteRequest(h, http.MethodGet, "/api/v1/setup/jobs/"+accepted.Job.ID+"/log", "", "", false); got.Code != http.StatusOK {
		t.Fatal("setup log", got.Code, got.Body.String())
	}
}

func TestSetupRoutesRefuseBadInputAndClosedSetup(t *testing.T) {
	f := &setupFixture{status: SetupStatus{Available: true}}
	h := f.handler(t, StateBootstrap, bootstrapPrincipal(t))
	for _, body := range []string{
		`{"path":"/etc","owner_uid":1000,"workspace_id":"x","use_nonempty":false,"accept_non_btrfs":false}`,
		`{"path":"/srv/anas","owner_uid":0,"workspace_id":"x","use_nonempty":false,"accept_non_btrfs":false}`,
		`{"path":"/srv/anas","owner_uid":1000,"workspace_id":"x","use_nonempty":false,"accept_non_btrfs":false,"command":"id"}`,
	} {
		if got := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/workspace/plan", body, "k", false); got.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d %s", body, got.Code, got.Body.String())
		}
	}
	if got := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/packages/plan", `{"docker_source":"https://x","chinese_speedup":false}`, "k", false); got.Code != http.StatusBadRequest {
		t.Fatal(got.Code)
	}
	if got := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/other/apply", `{"plan_job_id":"p","confirmation_token":"t"}`, "k", false); got.Code != http.StatusNotFound {
		t.Fatal(got.Code)
	}
	f.status = SetupStatus{Reason: "workspace_registered"}
	if got := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/check", `{}`, "k9", false); got.Code != http.StatusConflict || len(f.actions) != 0 {
		t.Fatal(got.Code, got.Body.String())
	}
	if got := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/restart", `{}`, "", false); got.Code != http.StatusConflict {
		t.Fatal("restart without a new workspace", got.Code)
	}
}

func TestSetupRoutesRequireTheOwnerAfterBootstrap(t *testing.T) {
	f := &setupFixture{status: SetupStatus{Available: true}}
	owner := Principal{ID: "local-owner", Role: "owner", Source: "local"}
	h := f.handler(t, StateFull, owner)
	if got := hostRouteRequest(h, http.MethodGet, "/api/v1/setup", "", "", false); got.Code == http.StatusOK {
		t.Fatal("full state served setup over plaintext")
	}
	if got := hostRouteRequest(h, http.MethodPost, "/api/v1/setup/check", `{}`, "k", true); got.Code != http.StatusAccepted || f.actors[0] != "local-owner" {
		t.Fatal(got.Code, got.Body.String())
	}
}
