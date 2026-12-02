// TEST_CASES: MAILMOD-T-119
package ingress

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/cloudflare"
)

// The fixture preserves the current GET Worker response shape observed in a
// real read. Its public Worker identity and workers.dev label are anonymized.
// Metadata never replaces the expected immutable ID or Worker name.
func TestPublicWorkerCurrentMetadataKeepsIdentityBoundary(t *testing.T) {
	raw, err := os.ReadFile("testdata/cloudflare-worker-get-current.json")
	if err != nil {
		t.Fatal(err)
	}
	if !exactPublicJSON(raw) {
		t.Fatal("invalid current Worker response fixture")
	}
	source := publicRuntimeFixture()
	current := string(raw)
	replace := func(before, after string) string {
		t.Helper()
		if strings.Count(current, before) != 1 {
			t.Fatal("current response fixture mutation is not exact")
		}
		return strings.Replace(current, before, after, 1)
	}
	id := `"id": "` + source.PublicIngress.WorkerID + `"`
	name := `"name": "` + source.Cloudflare.Worker + `"`
	deployed := `"deployed_on": "2026-11-22T17:51:01.708218Z"`
	cases := []struct {
		name      string
		body      string
		wantState string
	}{
		{"current-metadata", current, ""},
		{"not-yet-deployed-metadata", replace(deployed, `"deployed_on": null`), ""},
		{"optional-deployment-time-absent", replace("    "+deployed+",\n", ""), ""},
		{"different-immutable-id", replace(id, `"id": "`+strings.Repeat("f", 32)+`"`), "conflict"},
		{"different-name", replace(name, `"name": "another-worker"`), "conflict"},
		{"unknown-top-level-field", replace(`"result": {`, `"result": {"unrecognized_worker_field": true,`), "unknown"},
		{"duplicate-id", replace(id, id+", "+id), "unknown"},
		{"duplicate-metadata-key", replace(deployed, deployed+", "+deployed), "unknown"},
		{"duplicate-nested-metadata-key", replace(`"workers": []`, `"workers": [], "workers": []`), "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			p := &publicProvider{http: &http.Client{Transport: publicTestRoundTrip(func(r *http.Request) (*http.Response, error) {
				requests++
				wantURL := publicCloudflareAPI + "accounts/" + source.PublicIngress.AccountID + "/workers/workers/" + source.PublicIngress.WorkerID
				if r.Method != http.MethodGet || r.URL.String() != wantURL ||
					r.Header.Get("Authorization") != "Bearer "+source.Credentials.Observation ||
					r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
					t.Error("Worker identity observation changed its read-only path or credential role")
					return nil, ErrPublicObservation
				}
				return publicTestResponse(http.StatusOK, "application/json", []byte(tc.body)), nil
			})}}
			err := p.workerMatches(t.Context(), source)
			if requests != 1 {
				t.Fatal("Worker match must make one original GET")
			}
			if tc.wantState == "" {
				if err != nil {
					t.Fatal("documented current Worker metadata rejected", err)
				}
				return
			}
			failure, ok := err.(publicReadError)
			if !ok || failure.state != tc.wantState {
				t.Fatalf("expected safe %s outcome, got %v", tc.wantState, err)
			}
		})
	}
}

// The current provider returns an env projection of the same version bindings.
// It is optional for legacy responses and never replaces canonical bindings.
// The fixture keeps the observed response shape and its original module bytes.
// Matching cases substitute this build's modules; the original bytes predate
// notification v2 and must not be accepted as the current artifact.
func TestPublicWorkerVersionCurrentMetadataAndEnvKeepArtifactBoundary(t *testing.T) {
	raw, err := os.ReadFile("testdata/cloudflare-worker-version-get-current.json")
	if err != nil {
		t.Fatal(err)
	}
	if !exactPublicJSON(raw) {
		t.Fatal("invalid current Worker version response fixture")
	}
	source := publicRuntimeFixture()
	version := "33333333-3333-4333-8333-333333333333"
	binding := func(result map[string]any, name string) map[string]any {
		t.Helper()
		for _, item := range result["bindings"].([]any) {
			value := item.(map[string]any)
			if value["name"] == name {
				return value
			}
		}
		t.Fatal("fixture binding is absent")
		return nil
	}
	env := func(result map[string]any, name string) map[string]any {
		return result["env"].(map[string]any)[name].(map[string]any)
	}
	currentModules := map[string]string{"worker.mjs": cloudflare.WorkerSource(), "notification.mjs": cloudflare.NotificationSource()}
	observedModules := map[string]any{}
	cases := []struct {
		name      string
		change    func(map[string]any)
		duplicate string
		wantState string
	}{
		{name: "current-version-metadata-and-env"},
		{name: "legacy-response-without-env", change: func(v map[string]any) { delete(v, "env") }},
		{name: "different-version-id", change: func(v map[string]any) { v["id"] = source.Generation }, wantState: "conflict"},
		{name: "different-main-module", change: func(v map[string]any) { v["main_module"] = "another.mjs" }, wantState: "conflict"},
		{name: "different-module-bytes", change: func(v map[string]any) { v["modules"].([]any)[0].(map[string]any)["content_base64"] = "YWJj" }, wantState: "conflict"},
		{name: "superseded-notification-module", change: func(v map[string]any) {
			for _, item := range v["modules"].([]any) {
				if module := item.(map[string]any); module["name"] == "notification.mjs" {
					module["content_base64"] = observedModules["notification.mjs"]
				}
			}
		}, wantState: "conflict"},
		{name: "duplicate-module-name", change: func(v map[string]any) {
			modules := v["modules"].([]any)
			modules[1].(map[string]any)["name"] = modules[0].(map[string]any)["name"]
		}, wantState: "conflict"},
		{name: "different-bucket", change: func(v map[string]any) { binding(v, "MAIL")["bucket_name"] = "different-bucket" }, wantState: "conflict"},
		{name: "missing-control-binding", change: func(v map[string]any) {
			values := make([]any, 0, 7)
			for _, item := range v["bindings"].([]any) {
				if item.(map[string]any)["name"] != "CONTROL_TOKEN" {
					values = append(values, item)
				}
			}
			v["bindings"] = values
		}, wantState: "conflict"},
		{name: "canonical-secret-value-forbidden", change: func(v map[string]any) { binding(v, "READER_TOKEN")["text"] = "synthetic-not-a-real-secret" }, wantState: "conflict"},
		{name: "unknown-top-level-field", change: func(v map[string]any) { v["unrecognized_version_field"] = true }, wantState: "unknown"},
		{name: "null-env", change: func(v map[string]any) { v["env"] = nil }, wantState: "unknown"},
		{name: "extra-env-binding", change: func(v map[string]any) {
			v["env"].(map[string]any)["EXTRA"] = map[string]any{"type": "plain_text", "text": "unrelated"}
		}, wantState: "unknown"},
		{name: "missing-env-binding", change: func(v map[string]any) { delete(v["env"].(map[string]any), "CONTROL_TOKEN") }, wantState: "unknown"},
		{name: "conflicting-env-text", change: func(v map[string]any) { env(v, "SOURCE_ID")["text"] = source.Generation }, wantState: "conflict"},
		{name: "conflicting-env-bucket", change: func(v map[string]any) { env(v, "MAIL")["bucket_name"] = "different-bucket" }, wantState: "conflict"},
		{name: "conflicting-env-secret-type", change: func(v map[string]any) { env(v, "CONTROL_TOKEN")["type"] = "plain_text" }, wantState: "conflict"},
		{name: "unknown-env-entry-field", change: func(v map[string]any) { env(v, "SOURCE_ID")["unrecognized"] = true }, wantState: "unknown"},
		{name: "env-secret-value-forbidden", change: func(v map[string]any) { env(v, "CONTROL_TOKEN")["text"] = "synthetic-not-a-real-secret" }, wantState: "conflict"},
		{name: "duplicate-version-id", duplicate: "version-id", wantState: "unknown"},
		{name: "duplicate-env-binding", duplicate: "env-binding", wantState: "unknown"},
		{name: "duplicate-nested-env-type", duplicate: "env-type", wantState: "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var envelope map[string]any
			if err := json.Unmarshal(raw, &envelope); err != nil {
				t.Fatal(err)
			}
			result := envelope["result"].(map[string]any)
			for _, item := range result["modules"].([]any) {
				module := item.(map[string]any)
				name := module["name"].(string)
				content, ok := currentModules[name]
				if !ok {
					t.Fatal("fixture has an unexpected module")
				}
				observedModules[name] = module["content_base64"]
				module["content_base64"] = base64.StdEncoding.EncodeToString([]byte(content))
			}
			if tc.change != nil {
				tc.change(result)
			}
			encoded, err := json.Marshal(envelope)
			if err != nil {
				t.Fatal(err)
			}
			body := string(encoded)
			before, after := "", ""
			switch tc.duplicate {
			case "version-id":
				before = `"id":"` + version + `"`
				after = before + "," + before
			case "env-binding":
				before = `"env":{`
				after = before + `"CONTROL_TOKEN":{"type":"secret_text"},`
			case "env-type":
				before = `"CONTROL_TOKEN":{"type":"secret_text"}`
				after = `"CONTROL_TOKEN":{"type":"secret_text","type":"secret_text"}`
			}
			if before != "" {
				if strings.Count(body, before) != 1 {
					t.Fatal("version fixture mutation is not exact")
				}
				body = strings.Replace(body, before, after, 1)
			}
			requests := 0
			p := &publicProvider{http: &http.Client{Transport: publicTestRoundTrip(func(r *http.Request) (*http.Response, error) {
				requests++
				wantURL := publicCloudflareAPI + "accounts/" + source.PublicIngress.AccountID + "/workers/workers/" + source.PublicIngress.WorkerID + "/versions/" + version + "?include=modules"
				if r.Method != http.MethodGet || r.URL.String() != wantURL ||
					r.Header.Get("Authorization") != "Bearer "+source.Credentials.Observation ||
					r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
					t.Error("version observation changed its read-only identity or credential role")
					return nil, ErrPublicObservation
				}
				return publicTestResponse(http.StatusOK, "application/json", []byte(body)), nil
			})}}
			err = p.workerVersion(t.Context(), source, "", version)
			if requests != 1 {
				t.Fatal("Worker version observation must make one original GET")
			}
			if tc.wantState == "" {
				if err != nil {
					t.Fatal("current metadata or matching env projection rejected", err)
				}
				return
			}
			failure, ok := err.(publicReadError)
			if !ok || failure.state != tc.wantState {
				t.Fatalf("expected safe %s outcome, got %v", tc.wantState, err)
			}
		})
	}
}
