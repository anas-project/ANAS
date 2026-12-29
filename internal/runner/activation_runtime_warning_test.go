package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
)

type runtimeWarningEvents struct {
	application.NopEventSink
	warnings []application.WarningEvent
	logs     []string
}

func (r *runtimeWarningEvents) Warning(event application.WarningEvent) {
	r.warnings = append(r.warnings, event)
}

func (r *runtimeWarningEvents) Log(event application.LogEvent) {
	r.logs = append(r.logs, event.Message)
}

func TestActivationWarnsAboutUnstableModules(t *testing.T) {
	id := strings.Repeat("a", 64)
	row := func(state, health, exit string) string {
		return `{"ID":"` + id + `","Service":"anas_core","State":"` + state + `","Health":"` + health + `","ExitCode":` + exit + `}`
	}
	for _, tc := range []struct {
		name, ps, restarts, want string
		fail                     bool
	}{
		{name: "restarting", ps: row("restarting", "", "1"), restarts: "7", want: "core: anas_core (restarting)"},
		{name: "unhealthy", ps: row("running", "unhealthy", "0"), restarts: "0", want: "core: anas_core (unhealthy)"},
		{name: "restart limit reached", ps: row("exited", "", "1"), restarts: "3", want: "core: anas_core (exited after repeated restarts)"},
		{name: "starting", ps: row("running", "starting", "0"), restarts: "0"},
		{name: "healthy", ps: row("running", "healthy", "0"), restarts: "0"},
		{name: "one-shot exited 0", ps: row("exited", "", "0"), restarts: "0"},
		{name: "query error", fail: true},
	} {
		for _, reapply := range []bool{false, true} {
			name := tc.name + "/first activation"
			if reapply {
				name = tc.name + "/active deployment again"
			}
			t.Run(name, func(t *testing.T) {
				a, deployment, log := temporaryLifecycleFixture(t)
				if !reapply {
					if err := saveActiveState(a.base, &activeDeploymentState{APIVersion: activeStateVersion}); err != nil {
						t.Fatal(err)
					}
				}
				ps := "printf '%s\\n' '" + tc.ps + "'"
				if tc.fail {
					ps = "exit 1"
				}
				script := "#!/bin/sh\ncase \"$*\" in\n" +
					"*'config --services'*) printf 'anas_core\\n';;\n" +
					"*' ps --all --no-trunc '*) " + ps + ";;\n" +
					"'inspect --type container '*) printf '%s\\n' '" + id + " 2026-12-26T00:00:00Z 2026-12-26T00:00:00Z " + tc.restarts + " false';;\n" +
					"esac\n"
				if err := os.WriteFile(filepath.Join(filepath.Dir(log), "docker"), []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
				events := &runtimeWarningEvents{}
				if err := activateDeployment(a.base, deployment, activateOptions{ctx: context.Background(), events: events}); err != nil {
					t.Fatal(err)
				}
				active, err := loadActiveState(a.base)
				if err != nil || active.ActiveDeployment != deployment || active.RuntimeStatus != "running" {
					t.Fatalf("active state = %+v, %v", active, err)
				}
				if tc.fail != (len(events.logs) == 1 && strings.Contains(events.logs[0], "core")) {
					t.Fatalf("logs = %q", events.logs)
				}
				if tc.want == "" {
					if len(events.warnings) != 0 {
						t.Fatalf("unexpected warnings: %+v", events.warnings)
					}
					return
				}
				if len(events.warnings) != 1 || events.warnings[0].Code != "module_containers_unstable" || !strings.Contains(events.warnings[0].Message, tc.want) {
					t.Fatalf("warnings = %+v", events.warnings)
				}
			})
		}
	}
}
