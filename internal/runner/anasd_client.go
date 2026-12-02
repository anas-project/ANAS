package runner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/consoleclient"
)

// anasdSocket is anasd's terminal socket; tests point it elsewhere.
var anasdSocket = consoleclient.DefaultLocalSocket

// connectAnasd returns a client of anasd's terminal socket after checking
// that anasd answers and accepts this user. The error says how to go on:
// join the anas group, or run the command directly with sudo
// (docs/architecture/cli-via-anasd.md §6).
func connectAnasd(ctx context.Context) (*consoleclient.Client, map[string]any, error) {
	if _, err := os.Stat(anasdSocket); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return nil, nil, anasdForbidden()
		}
		return nil, nil, preconditionErrorf("anasd_unavailable", "anasd is not running or has no terminal socket (%s); run the command with sudo to execute it directly", anasdSocket)
	}
	client := consoleclient.NewLocal(anasdSocket)
	system, err := client.Get(ctx, "/api/v1/system")
	var problem *consoleclient.ProblemError
	switch {
	case errors.Is(err, syscall.EACCES), errors.As(err, &problem) && problem.Code == "local_peer_forbidden":
		return nil, nil, anasdForbidden()
	case err != nil:
		return nil, nil, preconditionErrorf("anasd_unavailable", "anasd did not answer on %s: %v; run the command with sudo to execute it directly", anasdSocket, err)
	}
	return client, system, nil
}

func anasdForbidden() error {
	name := "your account"
	if current, err := user.Current(); err == nil {
		name = current.Username
	}
	return preconditionErrorf("anasd_forbidden", "%s may not use anasd: only root and members of the anas group can. Run `sudo usermod -aG anas %s`, then log out and back in", name, name)
}

// runConsolePing checks the terminal path to anasd end to end: the socket,
// the caller's group, and owner access to the registered workspaces.
func runConsolePing(args []string, jsonMode bool) error {
	if len(args) != 0 && !(len(args) == 1 && args[0] == "--json") {
		return usageErrorf("usage: anas console ping [--json]")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, system, err := connectAnasd(ctx)
	if err != nil {
		return err
	}
	state, _ := system["console_state"].(string)
	if state != "full" {
		// Terminal commands work in every console state (TERMINAL-R-020);
		// the workspace list needs the owner, which exists once enrolled.
		if jsonMode {
			return emitOK(map[string]any{"socket": anasdSocket, "console_state": state, "workspaces": nil})
		}
		fmt.Printf("anasd answers on %s\nConsole state: %s; registered workspaces are listed once the owner is enrolled\n", anasdSocket, state)
		return nil
	}
	listed, err := client.Get(ctx, "/api/v1/workspaces")
	if err != nil {
		return failuref("anasd_request_failed", "list workspaces through anasd: %v", err)
	}
	var workspaces []string
	items, _ := listed["items"].([]any)
	for _, item := range items {
		if entry, ok := item.(map[string]any); ok {
			if id, ok := entry["id"].(string); ok {
				workspaces = append(workspaces, id)
			}
		}
	}
	if jsonMode {
		return emitOK(map[string]any{"socket": anasdSocket, "console_state": state, "workspaces": workspaces})
	}
	fmt.Printf("anasd answers on %s\n", anasdSocket)
	fmt.Printf("Registered workspaces: %d\n", len(workspaces))
	for _, id := range workspaces {
		fmt.Printf("  %s\n", id)
	}
	return nil
}
