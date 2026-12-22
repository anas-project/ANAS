package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestUserInstanceAdministration(t *testing.T) {
	registry, paths := testRegistry(t, "main")
	role := "owner"
	calls := 0
	h, err := New(Options{Registry: registry, Factory: func(string) QueryService { return &fakeQueryService{} }, Security: SecurityOptions{
		InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }, Listener: ListenerDirect,
		Authorize: func(*http.Request, AuthorizationRequest) (Principal, error) {
			return Principal{ID: "local-owner", Role: role, Source: "local"}, nil
		},
	}, InstanceAdmin: func(_ context.Context, path, ws, actor string, q userinstance.AdminRequest) ([]userinstance.AdminEntry, error) {
		calls++
		if path != paths[0] || ws != "main" || actor != "local-owner" || !q.Valid() {
			t.Fatal("invalid scope")
		}
		return []userinstance.AdminEntry{}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	remove := `{"action":"delete","module":"gopeed","deployment":"d","instance":"u-11111111111111111111111111111111","confirm_instance":"u-11111111111111111111111111111111","generation":"` + strings.Repeat("a", 64) + `"}`
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"action":"list"}`, 200},
		{`{"action":"disable","module":"gopeed","deployment":"d","instance":"u-11111111111111111111111111111111","generation":"` + strings.Repeat("a", 64) + `"}`, 200},
		{`{"action":"list","owner":"x"}`, 400},
		{`{"action":"disable","module":"gopeed","deployment":"d","instance":"u-11111111111111111111111111111111"}`, 400},
		{`{"action":"delete"}`, 400},
		{strings.Replace(remove, "delete", "disable", 1), 400},
		{strings.Replace(remove, "u-111", "u-222", 1), 400},
		{remove, 200},
		{remove, 403},
		{`{"action":"list"}`, 403},
	} {
		if tc.status == 403 {
			role = "viewer"
		}
		r := httptest.NewRequest("POST", "https://console.test/api/v1/workspaces/main/user-instances", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://console.test")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.body, w.Code, w.Body.String())
		}
	}
	if calls != 3 {
		t.Fatal(calls)
	}
}
