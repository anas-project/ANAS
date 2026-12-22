package hostaction

import (
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleconfig"
)

// TEST_CASES: FILEACCESS-T-020
func TestRuntimeWriteProfileUsesOnlyExplicitRootRegistrations(t *testing.T) {
	c := consoleconfig.Config{HostActions: true, Workspaces: []consoleconfig.Workspace{{ID: "main", Path: "/srv/anas/main", RuntimeFileAccessRoot: "/srv/anas/main/userdata"}, {ID: "other", Path: "/home/service/workspace"}}}
	result, err := RuntimeWriteProfile(c)
	if err != nil || !strings.Contains(result, "BindReadOnlyPaths=/srv/anas/main\n") || !strings.Contains(result, "BindPaths=/srv/anas/main/userdata\n") ||
		strings.Count(result, "BindPaths=") != 1 || strings.Contains(result, "ReadWritePaths=") || strings.Contains(result, "/home") {
		t.Fatal(result, err)
	}
	for _, path := range []string{"/data/private/../private", "/private", "/data/%n/private", "/data/a b/private", "/data/other"} {
		c.Workspaces[0].RuntimeFileAccessRoot = path
		if _, err := RuntimeWriteProfile(c); err == nil {
			t.Fatal("unsafe unit path accepted", path)
		}
	}
}

// TEST_CASES: FILEACCESS-T-020
func TestRestoreProfileAllowsInitiallyAbsentUserdata(t *testing.T) {
	c := consoleconfig.Config{HostActions: true, Workspaces: []consoleconfig.Workspace{{ID: "restored", Path: "/srv/restored", RuntimeFileAccessRoot: "/srv/restored/userdata"}}, BackupTargets: []consoleconfig.BackupTarget{{ID: "copy", Path: "/backup"}}}
	v, err := RuntimeWriteProfile(c)
	if err != nil || !strings.Contains(v, "BindPaths=-/srv/restored/userdata\n") || !strings.Contains(v, "BindReadOnlyPaths=/srv/restored\n") || strings.Contains(v, "BindPaths=-/srv/restored\n") {
		t.Fatal(v, err)
	}
}
