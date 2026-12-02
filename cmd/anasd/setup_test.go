package main

import (
	"errors"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/hostaction"
)

func TestSetupStatusOpensOnlyBeforeTheFirstWorkspace(t *testing.T) {
	oldPolicy, oldUID := installedSetupPolicy, setupDaemonUID
	t.Cleanup(func() { installedSetupPolicy, setupDaemonUID = oldPolicy, oldUID })
	policy := hostaction.SetupPolicy{Enabled: true, CLI: "/usr/local/bin/anas"}
	var policyErr error
	installedSetupPolicy = func() (hostaction.SetupPolicy, error) { return policy, policyErr }
	uid := 0
	setupDaemonUID = func() int { return uid }
	empty := consoleconfig.Config{HostActions: true}
	registered := consoleconfig.Config{HostActions: true, Workspaces: []consoleconfig.Workspace{{ID: "anas", Path: "/srv/anas"}}}
	onDisk := empty
	reload := func() (consoleconfig.Config, error) { return onDisk, nil }

	if got := setupStatus(empty, reload); !got.Available {
		t.Fatalf("fresh host = %+v", got)
	}
	onDisk = registered
	if got := setupStatus(empty, reload); got.Available || got.Reason != "restart_required" {
		t.Fatalf("after registration = %+v", got)
	}
	if got := setupStatus(registered, reload); got.Reason != "workspace_registered" {
		t.Fatalf("restarted = %+v", got)
	}
	onDisk = empty
	for reason, change := range map[string]func(){
		"runtime_identity": func() { uid = 1000 },
		"host_actions_off": func() { empty.HostActions = false },
		"setup_disabled":   func() { policy.Enabled = false },
	} {
		u, e, p := uid, empty, policy
		change()
		if got := setupStatus(empty, reload); got.Available || got.Reason != reason {
			t.Fatalf("%s: %+v", reason, got)
		}
		uid, empty, policy = u, e, p
	}
	policyErr = errors.New("unreadable")
	if got := setupStatus(empty, reload); got.Reason != "setup_disabled" {
		t.Fatalf("unreadable policy = %+v", got)
	}
}
