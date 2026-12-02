package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStorageUsesOwnAnchorAndAdminOnlyChanges(t *testing.T) {
	var seen []map[string]any
	var paths []string
	f := credentialFixture(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var request map[string]any
		_ = json.Unmarshal(body, &request)
		seen, paths = append(seen, request), append(paths, r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer portal.first-token" {
			w.WriteHeader(401)
			return
		}
		if limit, ok := request["limit_bytes"].(float64); ok && limit == 1 {
			w.WriteHeader(409)
			_, _ = w.Write([]byte(`{"code":"usage_limit_below_usage"}`))
			return
		}
		respond(w, 200, storageUsage{Kind: "home", Anchor: f0(request["anchor"]), Supported: true, UsageKnown: true, UsedBytes: 10})
	})
	if w := f.request("GET", "/api/me/storage", ""); w.Code != 200 {
		t.Fatal("own storage", w.Code, w.Body.String())
	}
	if seen[0]["anchor"] != f.person.Anchor || seen[0]["kind"] != "home" || !strings.HasSuffix(paths[0], "/userdata-limits/read") {
		t.Fatal("own storage not bound to the session anchor", seen[0], paths[0])
	}
	path := "/api/users/" + f.person.Anchor + "/storage"
	if w := f.request("POST", path, `{"limit_bytes":1073741824}`); w.Code != 200 || !strings.HasSuffix(paths[len(paths)-1], "/userdata-limits/apply") {
		t.Fatal("administrator change", w.Code, w.Body.String())
	}
	if w := f.request("POST", path, `{"limit_bytes":1}`); w.Code != 409 || !strings.Contains(w.Body.String(), "usage_limit_below_usage") {
		t.Fatal("refusal not reported", w.Code, w.Body.String())
	}
	if w := f.request("POST", "/api/storage/quota", `{"enabled":false}`); w.Code != 200 || seen[len(seen)-1]["kind"] != "quota" || seen[len(seen)-1]["enabled"] != false {
		t.Fatal("quota switch", w.Code, seen[len(seen)-1])
	}
	if w := f.request("POST", "/api/storage/quota", `{}`); w.Code != 400 {
		t.Fatal("quota switch without a value accepted", w.Code)
	}
	calls := len(paths)
	for _, body := range []string{`{}`, `{"limit_bytes":-1}`, `{"limit_bytes":1,"anchor":"other"}`} {
		if w := f.request("POST", path, body); w.Code != 400 {
			t.Fatal("invalid body accepted", body, w.Code)
		}
	}
	f.server.config.Administration = false
	for _, p := range []string{path, "/api/storage/share", "/api/storage/quota"} {
		if w := f.request("POST", p, `{"limit_bytes":5}`); w.Code != 403 {
			t.Fatal("non-administrator changed storage", p, w.Code)
		}
	}
	if w := f.request("GET", path, ""); w.Code != 403 {
		t.Fatal("non-administrator read another person", w.Code)
	}
	if len(paths) != calls {
		t.Fatal("rejected requests reached Core")
	}
}

func f0(v any) string { s, _ := v.(string); return s }
