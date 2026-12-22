package hostaction

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleconfig"
)

func TestBackupCopyRegistration(t *testing.T) {
	p := BackupCopyParameters{Schema: BackupCopySchema, WorkspaceID: "main", TargetID: "usb", BackupID: "20261220T010203Z-12345678", Tree: "data", Direction: "save"}
	raw, _ := json.Marshal(p)
	canonical, err := CanonicalWireParameters(ActionBackupCopy, raw)
	if err != nil || !IsWorkspaceAction(ActionBackupCopy) {
		t.Fatal(err)
	}
	if id, e := workspaceOfAction(ActionBackupCopy, canonical); e != nil || id != "main" {
		t.Fatal(id, e)
	}
	for _, pair := range [][2]string{{"main", "../main"}, {"usb", "/mnt/files"}, {"20261220T010203Z-12345678", ".."}, {"data", "secrets"}, {"save", "erase"}, {"{", `{"path":"/tmp",`}} {
		bad := strings.Replace(string(raw), pair[0], pair[1], 1)
		if _, e := CanonicalWireParameters(ActionBackupCopy, []byte(bad)); e == nil {
			t.Fatal("accepted", bad)
		}
	}
	cfg := consoleconfig.Config{HostActions: true, Workspaces: []consoleconfig.Workspace{{ID: "main", Path: "/srv/main"}}, BackupTargets: []consoleconfig.BackupTarget{{ID: "usb", Path: "/mnt/files"}}}
	profile, err := RuntimeWriteProfile(cfg)
	if err != nil || !strings.Contains(profile, "BindPaths=-/mnt/files\n") || !strings.Contains(profile, "BindPaths=-/srv/main/.anas-restore-data\n") || !strings.Contains(profile, "BindReadOnlyPaths=/srv/main\n") {
		t.Fatal(profile, err)
	}
	cfg.BackupTargets[0].Path = "/mnt/%i"
	if _, err := RuntimeWriteProfile(cfg); err == nil {
		t.Fatal("unsafe unit path")
	}
}

func TestBackupCopyRebindScope(t *testing.T) {
	p := BackupCopyParameters{Schema: BackupCopySchema, WorkspaceID: "restored", TargetID: "fixture", BackupID: "20261220T010203Z-12345678", Direction: "rebind", Tree: "samba_fs"}
	for _, test := range []struct {
		direction, tree string
		valid           bool
	}{{"rebind", "samba_fs", true}, {"restore", "samba_fs", false}, {"save", "samba_fs", false}, {"rebind", "data", false}, {"rebind", "../samba_fs", false}} {
		p.Direction, p.Tree = test.direction, test.tree
		raw, _ := json.Marshal(p)
		_, err := CanonicalWireParameters(ActionBackupCopy, raw)
		if (err == nil) != test.valid {
			t.Fatal(test, err)
		}
	}
}

func TestBackupCopyVolumeDigestScope(t *testing.T) {
	p := BackupCopyParameters{Schema: BackupCopySchema, WorkspaceID: "main", TargetID: "usb", BackupID: "20261220T010203Z-12345678", Direction: "restore", Tree: "userdata"}
	for _, tc := range []struct {
		direction, tree, digest string
		ok                      bool
	}{
		{"restore", "userdata", strings.Repeat("a", 64), true},
		{"restore", "userdata", "", false}, {"restore", "userdata", "../x", false},
		{"save", "userdata", strings.Repeat("a", 64), false},
		{"restore", "data", strings.Repeat("a", 64), false},
		{"rebind", "samba_fs", strings.Repeat("a", 64), false},
	} {
		p.Direction, p.Tree, p.VolumeDigest = tc.direction, tc.tree, tc.digest
		raw, _ := json.Marshal(p)
		got, e := DecodeBackupCopyParameters(raw)
		if (e == nil) != tc.ok || tc.ok && got != p {
			t.Fatal("invalid index scope", tc, e)
		}
	}
}
