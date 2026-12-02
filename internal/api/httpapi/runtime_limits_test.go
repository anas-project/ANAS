package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
)

func TestHostRuntimeLimitsRouteOwnerAndSelectorBoundary(t *testing.T) {
	p := hostaction.RuntimeLimitsParameters{Schema: hostaction.RuntimeLimitsActionSchema, WorkspaceID: "main", DeploymentID: "dep-1", Module: "gopeed", Instance: "u-1", Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64)}
	raw, _ := json.Marshal(p)
	for _, role := range []string{"owner", "reader"} {
		calls := 0
		h, _ := hostRouteFixture(t, StateFull, ListenerDirect, true, func(*http.Request, AuthorizationRequest) (Principal, error) {
			return Principal{ID: "account", Role: role, Source: "local"}, nil
		}, func(context.Context, string, string, string) (consolejobs.CreateResult, error) {
			return consolejobs.CreateResult{}, hostaction.ErrRequest
		})
		h.(*handler).hostActions.InvokeRuntimeLimits = func(_ context.Context, actor, workspace, action string, got hostaction.RuntimeLimitsParameters, key string) (consolejobs.CreateResult, error) {
			calls++
			if actor != "account" || workspace != "main" || action != hostaction.ActionRuntimePrepare || got != p {
				t.Fatal("wrong admission binding")
			}
			return consolejobs.CreateResult{Job: consolejobs.Job{ID: "runtime-job"}}, nil
		}
		path := "/api/v1/workspaces/main/host/actions/runtime/limits.prepare"
		w := hostRouteRequest(h, "POST", path, string(raw), "key", true)
		if role == "owner" {
			if w.Code != 202 || calls != 1 {
				t.Fatal(w.Code, w.Body.String(), calls)
			}
		} else if w.Code != 403 || calls != 0 {
			t.Fatal("non-owner prepared host", w.Code, calls)
		}
		if role == "owner" {
			for _, body := range []string{strings.Replace(string(raw), `"main"`, `"other"`, 1), string(raw[:len(raw)-1]) + `,"path":"/data"}`} {
				w := hostRouteRequest(h, "POST", path, body, "next", true)
				if w.Code != 400 || calls != 1 {
					t.Fatal("unsafe selectors admitted", w.Code, calls)
				}
			}
		}
	}
}
