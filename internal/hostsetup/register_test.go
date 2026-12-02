//go:build linux || darwin

package hostsetup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleconfig"
)

func TestDefaultWorkspaceIDIsAValidConsoleID(t *testing.T) {
	for path, want := range map[string]string{
		"/srv/anas":                       "anas",
		"/data":                           "data",
		"/data/My NAS":                    "my-nas",
		"/srv/_hidden.":                   "hidden",
		"/srv/家":                          "workspace",
		"/srv/" + strings.Repeat("a", 80): strings.Repeat("a", 64),
	} {
		if got := DefaultWorkspaceID(path); got != want {
			t.Errorf("DefaultWorkspaceID(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestAppendWorkspaceYAMLKeepsTheRestOfTheFile(t *testing.T) {
	source := []byte("api_version: anas.console-config/v1\n# operator note\nmode: lan\nport: 9000\nconsole_store: /var/lib/anas/console\nworkspaces: []\nbackup_targets: []\n")
	out, err := AppendWorkspaceYAML(source, "data", "/data")
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "# operator note") || !strings.Contains(text, "workspaces:\n  - id: data\n    path: /data\n") {
		t.Fatalf("unexpected result:\n%s", text)
	}
	config, err := consoleconfig.Parse(out)
	if err != nil || len(config.Workspaces) != 1 || config.Workspaces[0].Path != "/data" {
		t.Fatalf("result does not parse as one workspace: %v %+v", err, config.Workspaces)
	}
	// A file without the key gets one.
	out, err = AppendWorkspaceYAML([]byte("api_version: anas.console-config/v1\nmode: lan\nport: 9000\nconsole_store: /var/lib/anas/console\n"), "anas", "/srv/anas")
	if err != nil || !strings.Contains(string(out), "workspaces:\n  - id: anas\n") {
		t.Fatalf("missing key not added: %v\n%s", err, out)
	}
}

func TestExtraWritePathsSkipsWhatThePackagedUnitAllows(t *testing.T) {
	config := consoleconfig.Config{
		Workspaces:    []consoleconfig.Workspace{{ID: "a", Path: "/srv/anas"}, {ID: "b", Path: "/data"}, {ID: "c", Path: "/srv/anas-hlong"}},
		BackupTargets: []consoleconfig.BackupTarget{{ID: "usb", Path: "/mnt/usb/anas"}, {ID: "def", Path: "/srv/anas-backups/x"}},
	}
	got := strings.Join(ExtraWritePaths(config), " ")
	if got != "/data /mnt/usb/anas /srv/anas-hlong" {
		t.Fatalf("ExtraWritePaths = %q", got)
	}
}

func TestRegisterConsoleWorkspaceWritesConfigAndDropIn(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Load resolves registered paths, so they must exist; a temporary
	// directory stands in for the packaged /srv/anas.
	packaged := filepath.Join(dir, "srv-anas")
	data := filepath.Join(dir, "data")
	for _, path := range []string{packaged, data, filepath.Join(dir, "other")} {
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	saved := PackagedWritablePaths
	PackagedWritablePaths = []string{packaged}
	t.Cleanup(func() { PackagedWritablePaths = saved })

	configPath := filepath.Join(dir, "anasd.yml")
	if err := os.WriteFile(configPath, []byte("api_version: anas.console-config/v1\nmode: lan\nport: 9000\nconsole_store: "+filepath.Join(dir, "console")+"\nworkspaces: []\n"), 0600); err != nil {
		t.Fatal(err)
	}
	unit := filepath.Join(dir, "anasd.service")
	t.Setenv("ANAS_SYSTEMCTL", "true")
	load := func() consoleconfig.Config {
		t.Helper()
		config, err := consoleconfig.Load(configPath, consoleconfig.CurrentUIDFilePolicy())
		if err != nil {
			t.Fatal(err)
		}
		return config
	}
	dropInPath := filepath.Join(unit+".d", WorkspaceWritePathsDropIn)

	result, err := RegisterWorkspace(configPath, unit, "data", data, load())
	if err != nil || !result.Changed {
		t.Fatalf("register = %+v, %v", result, err)
	}
	dropIn, err := os.ReadFile(dropInPath)
	if err != nil || !strings.Contains(string(dropIn), "[Service]\nReadWritePaths=-"+data+"\n") {
		t.Fatalf("drop-in = %q, %v", dropIn, err)
	}
	if info, _ := os.Stat(configPath); info.Mode().Perm() != 0600 {
		t.Fatalf("config mode changed to %v", info.Mode().Perm())
	}

	// Registering the same workspace again changes nothing.
	if result, err = RegisterWorkspace(configPath, unit, "data", data, load()); err != nil || result.Changed {
		t.Fatalf("second register = %+v, %v", result, err)
	}
	// The same ID for another path, or the same path under another ID, is refused.
	if _, err = RegisterWorkspace(configPath, unit, "data", filepath.Join(dir, "other"), load()); !isPrecondition(err) {
		t.Fatalf("reused ID: %v", err)
	}
	if _, err = RegisterWorkspace(configPath, unit, "other", data, load()); !isPrecondition(err) {
		t.Fatalf("reused path: %v", err)
	}
	// A path the packaged unit already allows needs no drop-in entry.
	if _, err = RegisterWorkspace(configPath, unit, "anas", packaged, load()); err != nil {
		t.Fatal(err)
	}
	dropIn, _ = os.ReadFile(dropInPath)
	if strings.Contains(string(dropIn), packaged+" ") || !strings.HasSuffix(string(dropIn), "ReadWritePaths=-"+data+"\n") {
		t.Fatalf("drop-in after second workspace = %q", dropIn)
	}
	if _, err = RegisterWorkspace(configPath, unit, "space", filepath.Join(dir, "my nas"), load()); !isPrecondition(err) {
		t.Fatalf("path with a space: %v", err)
	}
}

func isPrecondition(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Precondition
}
