package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/application"
)

// A workspace fresh from `anas init` has no Module view until the first
// Module update; the console is told so instead of a generic schema error.
func TestConfigServiceReportsAMissingModuleView(t *testing.T) {
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(workspace, ".anas", "state"), 0700); err != nil {
		t.Fatal(err)
	}
	body := []byte("global:\n  base_domain: nas.test\n  email: admin@nas.test\n")
	if err := os.WriteFile(workspaceConfigPath(workspace), body, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeManagedConfigState(workspace, "module-view-missing-test"); err != nil {
		t.Fatal(err)
	}
	_, err := NewWorkspaceConfigService(workspace).GetConfig(t.Context())
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "module_view_missing")
	_, err = NewWorkspaceModuleManagementService(workspace, nil).ListModules(t.Context())
	assertDeploymentApplicationCode(t, err, application.ErrorKindFailedPrecondition, "module_view_missing")
}
