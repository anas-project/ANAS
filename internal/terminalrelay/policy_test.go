package terminalrelay

import (
	"errors"
	"testing"
)

// Rolling back from the terminal runs the forwarded command, not the console
// API, so the console's re-authentication (CONSOLE-R-117) never applies to it.
func TestRollbackIsForwardedAsATerminalCommand(t *testing.T) {
	decision, err := check(t, "/data/anas", nil, "rollback", "dep-previous", "-w", "/data/anas")
	if err != nil || !IsForwarded("rollback") || !decision.Mutating || decision.Workspace.ID != "data" {
		t.Fatalf("rollback decision = %#v, %v", decision, err)
	}
}

func identity(path string) string { return path }

func check(t *testing.T, cwd string, env map[string]string, argv ...string) (Decision, error) {
	t.Helper()
	workspaces := []Workspace{{ID: "data", Path: "/data/anas"}}
	return Check(Request{Argv: argv, Cwd: cwd, Env: env}, workspaces, []string{"/srv/anas-backups"}, identity)
}

// TERMINAL-R-011: only a registered workspace, however it was selected.
func TestCheckSelectsOnlyARegisteredWorkspace(t *testing.T) {
	for name, tc := range map[string]struct {
		cwd  string
		env  map[string]string
		argv []string
	}{
		"current directory": {"/data/anas", nil, []string{"status"}},
		"relative -w":       {"/data", nil, []string{"plan", "-w", "anas"}},
		"-w=":               {"/tmp", nil, []string{"apply", "--workspace=/data/anas"}},
		"ANAS_WORKSPACE":    {"/tmp", map[string]string{"ANAS_WORKSPACE": "/data/anas"}, []string{"status"}},
		"subdirectory":      {"/data/anas/userdata", nil, []string{"status", "-w", ".."}},
	} {
		decision, err := check(t, tc.cwd, tc.env, tc.argv...)
		if err != nil || decision.Workspace.ID != "data" {
			t.Fatalf("%s: %v %v", name, decision, err)
		}
	}
	for name, argv := range map[string][]string{
		"unregistered cwd": {"status"},
		"unregistered -w":  {"status", "-w", "/srv/other"},
	} {
		if _, err := check(t, "/home/nan", nil, argv...); !errors.Is(err, ErrNotRegistered) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	for name, argv := range map[string][]string{"local command": {"init", "/data/anas"}, "empty": {}} {
		if _, err := check(t, "/home/nan", nil, argv...); !errors.Is(err, ErrRefused) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
}

// TERMINAL-R-012: no path argument may reach outside the workspace.
func TestCheckKeepsPathsInsideTheWorkspace(t *testing.T) {
	allowed := [][]string{
		{"plan", "-c", "config.yml"},
		{"config", "--config=/data/anas/other.yml", "show"},
		{"backup", "create", "--to", "/srv/anas-backups/nightly"},
		{"backup", "restore", "--from=/srv/anas-backups"},
		{"snapshot", "restore", "./snapshots/x"},
		{"module", "forgejo", "admin", "--", "/etc/passwd"},
	}
	for _, argv := range allowed {
		if _, err := check(t, "/data/anas", nil, argv...); err != nil {
			t.Fatalf("%v: %v", argv, err)
		}
	}
	refused := [][]string{
		{"plan", "-c", "/etc/anas/anasd.yml"},
		{"plan", "--config", "../outside.yml"},
		{"backup", "create", "--to", "/tmp"},
		{"backup", "restore", "--from", "/srv/anas-backups-evil"},
		{"render", "/etc"},
		{"config", "import", "~/x.yml"},
		{"apply", "--root", "/home/nan/src"},
		{"apply", "--module-root=/tmp/m"},
		{"module", "update", "--cache-dir", "/tmp"},
	}
	for _, argv := range refused {
		if _, err := check(t, "/data/anas", nil, argv...); !errors.Is(err, ErrRefused) {
			t.Fatalf("%v: err = %v", argv, err)
		}
	}
}

// TERMINAL-R-014: read-only commands skip the queue.
func TestCheckMarksChangingCommands(t *testing.T) {
	for command, mutating := range map[string]bool{"status": false, "plan": false, "deployments": false, "issues": false, "apply": true, "config": true, "module": true} {
		decision, err := check(t, "/data/anas", nil, command)
		if err != nil || decision.Mutating != mutating {
			t.Fatalf("%s: %v %v", command, decision, err)
		}
	}
	decision, _ := check(t, "/data/anas/userdata", nil, "status", "-w", "..")
	if decision.Dir != "/data/anas/userdata" {
		t.Fatalf("dir inside the workspace = %q", decision.Dir)
	}
	decision, _ = check(t, "/tmp", nil, "status", "-w", "/data/anas")
	if decision.Dir != "/data/anas" {
		t.Fatalf("dir outside the workspace = %q", decision.Dir)
	}
}

func TestLocalCommandsAreNotForwarded(t *testing.T) {
	for _, command := range []string{"init", "console", "host", "doctor", "version", "help"} {
		if IsForwarded(command) {
			t.Fatalf("%s must stay local", command)
		}
	}
}

func TestEnvironmentAllowlist(t *testing.T) {
	for name, allowed := range map[string]bool{"LANG": true, "LC_ALL": true, "TERM": true, "NO_COLOR": true, "PATH": false, "HOME": false, "DOCKER_HOST": false, "LD_PRELOAD": false} {
		if AllowedEnv(name) != allowed {
			t.Fatalf("%s allowed = %v", name, !allowed)
		}
	}
}
