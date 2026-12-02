package consoleconfig

import (
	"strings"
	"testing"
)

// TEST_CASES: FILEACCESS-T-020
func TestRuntimeFileAccessRegistrationHasOneCurrentScope(t *testing.T) {
	const base = "api_version: anas.console-config/v1\nconsole_store: /var/lib/anas/console\nhost_actions: true\nworkspaces:\n  - id: main\n    path: /srv/anas/main\n"
	config, err := Parse([]byte(base + "    runtime_file_access_root: /srv/anas/main/userdata\n"))
	if err != nil || config.Workspaces[0].RuntimeFileAccessRoot != "/srv/anas/main/userdata" {
		t.Fatal("current registration rejected", err)
	}
	for _, tail := range []string{
		"runtime_file_access_root: /etc", "runtime_file_access_root: /srv/anas/other/userdata",
		"runtime_file_access_root: /srv/anas/main/userdata/private", "runtime_file_access_root: /",
		"runtime_private_files: /srv/anas/main/userdata/private",
	} {
		if _, err := Parse([]byte(base + "    " + tail + "\n")); err == nil {
			t.Fatalf("foreign or removed registration accepted: %s", strings.SplitN(tail, ":", 2)[0])
		}
	}
}
