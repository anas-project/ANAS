package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newLocalTestHandler(t *testing.T, state ConsoleState) http.Handler {
	t.Helper()
	registry, _ := testRegistry(t, "main")
	handler, err := New(Options{Registry: registry, Security: SecurityOptions{
		State:       func(context.Context) (ConsoleState, error) { return state, nil },
		HostAllowed: LocalSocketHostPolicy, Listener: ListenerLocal, Authorize: LocalPeerAuthorizer(),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return LocalPeerOnly(handler)
}

func serveLocal(handler http.Handler, path string, peer *LocalPeer) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "http://anasd"+path, nil)
	if peer != nil {
		request = request.WithContext(WithLocalPeer(request.Context(), *peer))
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// The terminal socket serves owner routes over plain HTTP to an allowed peer:
// the unix socket counts as a protected transport (cli-via-anasd.md §3).
func TestLocalSocketGrantsOwnerRoutesToAllowedPeer(t *testing.T) {
	handler := newLocalTestHandler(t, StateFull)
	response := serveLocal(handler, "/api/v1/workspaces", &LocalPeer{UID: 1000, Name: "nan", Allowed: true})
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"id":"main"`) {
		t.Fatalf("workspaces = %d %s", response.Code, response.Body.String())
	}
}

func TestLocalSocketRejectsPeersOutsideTheAnasGroup(t *testing.T) {
	handler := newLocalTestHandler(t, StateFull)
	for name, peer := range map[string]*LocalPeer{"unknown": nil, "outsider": {UID: 1001, Name: "guest"}} {
		response := serveLocal(handler, "/api/v1/system", peer)
		if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "local_peer_forbidden") {
			t.Fatalf("%s = %d %s", name, response.Code, response.Body.String())
		}
	}
}

// Before the owner is enrolled, workspace routes take bootstrap credentials,
// which the socket does not stand in for.
func TestLocalSocketDoesNotReplaceBootstrapCredentials(t *testing.T) {
	handler := newLocalTestHandler(t, StateBootstrap)
	response := serveLocal(handler, "/api/v1/workspaces", &LocalPeer{UID: 0, Name: "root", Allowed: true})
	if response.Code == http.StatusOK {
		t.Fatalf("bootstrap workspaces = %d %s", response.Code, response.Body.String())
	}
}

func TestLocalPeerPrincipalNamesTheAccount(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "http://anasd/api/v1/workspaces", nil)
	request = withConsoleState(request.WithContext(WithLocalPeer(request.Context(), LocalPeer{UID: 1000, Name: "nan", Allowed: true})), StateFull)
	policy := RoutePolicy{Access: map[ConsoleState]RouteAccess{StateFull: {Authentication: AuthenticationOwner}}}
	principal, err := LocalPeerAuthorizer()(request, AuthorizationRequest{Policy: policy})
	if err != nil {
		t.Fatal(err)
	}
	if principal.ID != "local:1000/nan" || principal.Source != LocalPeerSource || principal.Role != "owner" {
		t.Fatalf("principal = %#v", principal)
	}
}

// TERMINAL-R-022: the console learns which workspace owners still need the
// anas group.
func TestWorkspaceListReportsTerminalOwner(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	handler, err := New(Options{Registry: registry, System: &SystemOptions{
		TerminalOwner: func(string) *TerminalOwner { return &TerminalOwner{Account: "nan", InAnasGroup: false} },
	}, Security: SecurityOptions{
		State:       func(context.Context) (ConsoleState, error) { return StateFull, nil },
		HostAllowed: LocalSocketHostPolicy, Listener: ListenerLocal, Authorize: LocalPeerAuthorizer(),
	}})
	if err != nil {
		t.Fatal(err)
	}
	response := serveLocal(LocalPeerOnly(handler), "/api/v1/workspaces", &LocalPeer{UID: 0, Name: "root", Allowed: true})
	if !strings.Contains(response.Body.String(), `"terminal_owner":{"account":"nan","in_anas_group":false}`) {
		t.Fatalf("workspaces = %d %s", response.Code, response.Body.String())
	}
}
