package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"
)

// TEST_CASES: GPD-T-002
func TestManagedContainerHealthCanBeAbsentWithoutLosingIdentity(t *testing.T) {
	for _, health := range []string{"", "healthy", "starting", "unhealthy"} {
		t.Run(health, func(t *testing.T) {
			state := map[string]any{"Pid": 0, "Status": "created", "StartedAt": "0001-01-01T00:00:00Z"}
			if health != "" {
				state["Health"] = map[string]any{"Status": health}
			}
			value := map[string]any{"Image": "sha256:" + strings.Repeat("b", 64), "Id": strings.Repeat("a", 64), "State": state, "Config": map[string]any{"Labels": map[string]string{"test": "fixture"}}}
			body := bytes.Buffer{}
			tmpl := template.Must(template.New("docker-inspect").Option("missingkey=error").Funcs(template.FuncMap{"json": func(v any) string { b, _ := json.Marshal(v); return string(b) }}).Parse(managedContainerFormat))
			if err := tmpl.Execute(&body, value); err != nil {
				t.Fatal("Docker optional health rejected", err)
			}
			var result managedContainerObservation
			want := health
			if want == "" {
				want = "none"
			}
			if json.Unmarshal(body.Bytes(), &result) != nil || result.ImageID != value["Image"] || result.Health != want || result.ID != strings.Repeat("a", 64) || result.Labels["test"] != "fixture" {
				t.Fatal("observation lost identity", body.String())
			}
		})
	}
}

// TEST_CASES: GPD-T-002
func TestManagedFailureStopIsExactAndRequiresObservedExit(t *testing.T) {
	for _, mode := range []string{"stopped", "still-running", "wrong-id", "stop-error", "inspection-error", "bad-json"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			id := strings.Repeat("a", 64)
			trace := filepath.Join(dir, "calls")
			observation := `{"id":"` + id + `","pid":0,"state":"exited"}`
			switch mode {
			case "still-running":
				observation = `{"id":"` + id + `","pid":123,"state":"running"}`
			case "wrong-id":
				observation = strings.ReplaceAll(observation, id, strings.Repeat("b", 64))
			case "bad-json":
				observation = `{`
			}
			stop := "exit 0"
			if mode == "stop-error" {
				stop = "exit 3"
			}
			inspect := "printf '%s' '" + observation + "'"
			if mode == "inspection-error" {
				inspect = "exit 5"
			}
			script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + trace + "'\ncase \"$1\" in stop) " + stop + " ;; inspect) " + inspect + " ;; *) exit 99 ;; esac\n"
			if os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0700) != nil {
				t.Fatal("fixture")
			}
			t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
			a := &app{}
			err := a.stopAttemptedManagedContainer(context.Background(), nil, id)
			if (err == nil) != (mode == "stopped") {
				t.Fatal("unconfirmed cleanup", mode, err)
			}
			calls, _ := os.ReadFile(trace)
			if !strings.HasPrefix(string(calls), "stop --timeout 1 "+id+"\n") || strings.Contains(string(calls), "compose") || mode == "stop-error" && strings.Contains(string(calls), "inspect") {
				t.Fatal("cleanup scope", string(calls))
			}
		})
	}
}
