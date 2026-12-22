package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

func TestRestoreDedicatedGrant(t *testing.T) {
	grant := serviceauth.Grant{Permission: "runtime.instances.control", Workspace: "new", Resources: []string{"demo"}}
	cfg := consoleconfig.Config{Workspaces: []consoleconfig.Workspace{{ID: "new", Path: "/new"}}, ServiceAPI: &serviceauth.Config{Directory: "/service", Clients: []serviceauth.Client{{Enabled: true, ID: "fresh", Grants: []serviceauth.Grant{grant}}}}}
	id, path, e := restoreServiceGrant(&cfg, "/new", "demo", false)
	if e != nil || id != "new" || path != "/service/fresh" {
		t.Fatal(id, path, e)
	}
	if _, _, err := restoreServiceGrant(&cfg, "/new", "demo", true); err == nil {
		t.Fatal("missing runtime file registration accepted")
	}
	cfg.HostActions = true
	cfg.Workspaces[0].RuntimeFileAccessRoot = "/foreign/userdata"
	if _, _, err := restoreServiceGrant(&cfg, "/new", "demo", true); err == nil {
		t.Fatal("foreign userdata accepted")
	}
	cfg.Workspaces[0].RuntimeFileAccessRoot = "/new/userdata"
	if _, _, err := restoreServiceGrant(&cfg, "/new", "demo", true); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"wrong workspace", "wrong module", "disabled", "multiple", "shared"} {
		c := *cfg.ServiceAPI
		c.Clients = append([]serviceauth.Client{}, c.Clients...)
		target := cfg
		target.ServiceAPI = &c
		switch scenario {
		case "wrong workspace":
			c.Clients[0].Grants = []serviceauth.Grant{{Permission: grant.Permission, Workspace: "old", Resources: grant.Resources}}
		case "wrong module":
			c.Clients[0].Grants = []serviceauth.Grant{{Permission: grant.Permission, Workspace: "new", Resources: []string{"other"}}}
		case "disabled":
			c.Clients[0].Enabled = false
		case "multiple":
			c.Clients = append(c.Clients, c.Clients[0])
		case "shared":
			c.Clients[0].Grants = []serviceauth.Grant{grant, grant}
		}
		if _, _, e := restoreServiceGrant(&target, "/new", "demo", false); e == nil {
			t.Fatal(scenario)
		}
	}
}

func TestRestorePublicationRetryPreservesInstalledData(t *testing.T) {
	fakeBtrfs(t)
	ws, id := newSnapshotWorkspace(t)
	meta, e := createSnapshot(ws, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual})
	if e != nil {
		t.Fatal(e)
	}
	dest := t.TempDir()
	m := &backupManifest{BackupID: "publish-retry", DeploymentID: id, Mode: backupModeCopy, Complete: true}
	if e = copyTree(snapshotRoot(ws, meta.ID), backupRoot(dest, m.BackupID), func(a, b string) error { return copyFileMode(a, b, 0600) }); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", "")
	run := func() error {
		_, err := restoreAndPublish(t.Context(), ws, dest, m, nil, false, nil, filepath.Join(ws, "absent-modules"))
		return err
	}
	if e = run(); e == nil || !strings.Contains(e.Error(), "publication plan failed") {
		t.Fatalf("expected failed plan: %v", e)
	}
	if requireNoPendingPublication(stateDir(ws)) == nil {
		t.Fatal("old deployment allowed")
	}
	sentinel := filepath.Join(dataDir(ws), "retained")
	if e = os.WriteFile(sentinel, []byte("preserved"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = run(); e == nil || !strings.Contains(e.Error(), "publication plan failed") {
		t.Fatal(e)
	}
	m.BackupID = "another"
	if e = run(); e == nil || !strings.Contains(e.Error(), "changed") {
		t.Fatal(e)
	}
	if raw, e := os.ReadFile(sentinel); e != nil || string(raw) != "preserved" {
		t.Fatal("reinstalled data on retry")
	}
}
