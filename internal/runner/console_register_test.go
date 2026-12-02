//go:build linux || darwin

package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleconfig"
)

func TestRegisterRequiresRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root")
	}
	workspace := t.TempDir()
	if err := os.Mkdir(filepath.Join(workspace, workspaceStateDir), 0700); err != nil {
		t.Fatal(err)
	}
	err := runConsoleWithPolicy([]string{"register", workspace}, false, consoleconfig.CurrentUIDFilePolicy())
	if ExitCode(err) != exitPrecondition || !strings.Contains(err.Error(), "sudo anas console register") {
		t.Fatalf("non-root register = %v", err)
	}
}
