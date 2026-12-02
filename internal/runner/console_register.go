package runner

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/hostsetup"
)

func runConsoleRegister(args []string, jsonMode bool, policy consoleconfig.FileSecurityPolicy) error {
	flags := flag.NewFlagSet("console register", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	configPath := flags.String("config", defaultConsoleConfigPath, "root-managed anasd service configuration")
	flags.StringVar(configPath, "c", defaultConsoleConfigPath, "root-managed anasd service configuration")
	id := flags.String("id", "", "workspace ID shown in the console (default: derived from the directory name)")
	yes := flags.Bool("y", false, "restart anasd without asking")
	flags.BoolVar(yes, "yes", false, "restart anasd without asking")
	registerJSONFlag(flags)
	positional, err := parseInterspersed(flags, args)
	if err != nil || len(positional) != 1 {
		return usageErrorf("usage: anas console register WORKSPACE [--id ID] [--config PATH] [-y]")
	}
	if os.Geteuid() != 0 {
		return preconditionErrorf("root_required",
			"registering a workspace changes %s and the anasd service; run: sudo anas console register %s", *configPath, positional[0])
	}
	workspace, err := filepath.Abs(positional[0])
	if err != nil {
		return usageErrorf("resolve %s: %v", positional[0], err)
	}
	workspace = filepath.Clean(workspace)
	if info, statErr := os.Stat(filepath.Join(workspace, workspaceStateDir)); statErr != nil || !info.IsDir() {
		return preconditionErrorf("workspace_missing", "%s is not a workspace; create it first with: anas init %s", workspace, workspace)
	}
	if *id == "" {
		*id = hostsetup.DefaultWorkspaceID(workspace)
	}
	unit := os.Getenv("ANAS_SYSTEMD_UNIT")
	if unit == "" {
		unit = hostsetup.AnasdUnit
	}
	result, err := registerConsoleWorkspace(*configPath, unit, *id, workspace, policy)
	if err != nil {
		return err
	}
	restarted := false
	if result.Active {
		if err := confirmDestructive("Restart anasd now so it picks up the workspace (running console jobs are interrupted)", *yes); err != nil {
			return err
		}
		if err := hostsetup.Systemctl("restart", "anasd.service"); err != nil {
			return failuref("anasd_restart_failed", "workspace was registered, but restarting anasd failed: %v", err)
		}
		restarted = true
	}
	if jsonMode {
		return emitOK(map[string]any{
			"workspace_id": *id, "workspace": workspace, "config_path": *configPath,
			"changed": result.Changed, "write_paths_drop_in": result.DropIn,
			"extra_write_paths": result.ExtraPaths, "restarted": restarted,
		})
	}
	if result.Changed {
		fmt.Printf("registered workspace %q at %s in %s\n", *id, workspace, *configPath)
	} else {
		fmt.Printf("workspace %q at %s is already registered\n", *id, workspace)
	}
	if len(result.ExtraPaths) > 0 {
		fmt.Printf("anasd may write to: %s (%s)\n", strings.Join(result.ExtraPaths, " "), result.DropIn)
	}
	if restarted {
		fmt.Println("anasd restarted; the workspace now appears in the console")
	} else {
		printLevel(os.Stdout, levelNote, "anasd is not running; the workspace appears in the console the next time it starts")
	}
	return nil
}

// registerConsoleWorkspace loads the anasd configuration under the CLI's file
// policy and registers the workspace through the shared setup code.
func registerConsoleWorkspace(configPath, unit, id, workspace string, policy consoleconfig.FileSecurityPolicy) (hostsetup.Registration, error) {
	current, err := loadConsoleCLIConfig(configPath, policy)
	if err != nil {
		return hostsetup.Registration{}, err
	}
	result, err := hostsetup.RegisterWorkspace(configPath, unit, id, workspace, current)
	var setupErr *hostsetup.Error
	if errors.As(err, &setupErr) {
		if setupErr.Precondition {
			return result, preconditionErrorf(setupErr.Code, "%s", setupErr.Message)
		}
		return result, failuref(setupErr.Code, "%s", setupErr.Message)
	}
	return result, err
}
