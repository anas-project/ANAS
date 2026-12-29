package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/consoleauth"
	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/hostconfirmation"
)

type setupHostActions interface {
	InvokeSetup(context.Context, string, string, json.RawMessage, string) (consolejobs.CreateResult, error)
	IssueSetupConfirmation(context.Context, string, string, string) (hostconfirmation.IssueResult, error)
	InvokeSetupConfirmed(context.Context, string, string, string, hostconfirmation.RawToken, string) (consolejobs.CreateResult, error)
}

// installedSetupPolicy is a seam for tests; production reads hostd's pinned
// installation policy.
var (
	installedSetupPolicy = hostaction.InstalledSetupPolicy
	setupDaemonUID       = os.Getuid
)

// setupStatus decides whether first-time setup is open (SETUP-R-001 to R-003).
// The running configuration says whether this daemon still has no workspace;
// the file on disk says whether setup has registered one that a restart must
// load. hostd checks the same file again before every action.
func setupStatus(running consoleconfig.Config, reload func() (consoleconfig.Config, error)) httpapi.SetupStatus {
	policy, err := installedSetupPolicy()
	switch {
	case setupDaemonUID() != 0:
		return httpapi.SetupStatus{Reason: "runtime_identity"}
	case !running.HostActions:
		return httpapi.SetupStatus{Reason: "host_actions_off"}
	case err != nil || !policy.Enabled:
		return httpapi.SetupStatus{Reason: "setup_disabled"}
	case len(running.Workspaces) > 0:
		return httpapi.SetupStatus{Reason: "workspace_registered"}
	}
	if reload != nil {
		if current, err := reload(); err == nil && len(current.Workspaces) > 0 {
			return httpapi.SetupStatus{Reason: "restart_required"}
		}
	}
	return httpapi.SetupStatus{Available: true}
}

// setupOptions exposes first-time setup when this root daemon runs host
// actions and has no workspace yet. Restarting is the daemon's own last step:
// it happens after the workspace job is recorded, so no job is running when
// the service stops.
func setupOptions(config consoleconfig.Config, reload func() (consoleconfig.Config, error), host daemonHostActions, logger *log.Logger) *httpapi.SetupOptions {
	service, ok := host.(setupHostActions)
	if !ok || hostRuntimeOnly(host) || len(config.Workspaces) > 0 {
		return nil
	}
	var once sync.Once
	return &httpapi.SetupOptions{
		Status:         func(context.Context) httpapi.SetupStatus { return setupStatus(config, reload) },
		Invoke:         service.InvokeSetup,
		Confirm:        service.IssueSetupConfirmation,
		InvokeApproved: service.InvokeSetupConfirmed,
		Restart: func(context.Context) error {
			once.Do(func() { restartConsoleService(logger) })
			return nil
		},
	}
}

// setupJobAuthorizer extends the Owner check to first-time setup jobs, which
// the bootstrap transaction may also own: on first run no Owner exists yet.
func setupJobAuthorizer(auth *consoleauth.Store, current func(context.Context) (consoleauth.ConsoleState, error), issuer, group string) func(context.Context, string, string) error {
	return func(ctx context.Context, actor, workspace string) error {
		kind, transaction, scoped := consolejobs.ParseTransactionPrincipal(actor)
		if !scoped {
			return auth.CheckJobOwner(ctx, actor, issuer, group)
		}
		if workspace != hostaction.SetupWorkspaceID || kind != consolejobs.PrincipalBootstrap || current == nil {
			return consoleauth.ErrSessionUnauthorized
		}
		state, err := current(ctx)
		if err != nil || state != consoleauth.StateBootstrap {
			return consoleauth.ErrSessionUnauthorized
		}
		active, err := auth.CurrentBootstrapTransaction(ctx, consoleauth.StateBootstrap)
		if err != nil || active != transaction {
			return consoleauth.ErrSessionUnauthorized
		}
		return nil
	}
}

// Flush the successful response before asking systemd to replace this process.
func restartConsoleService(logger *log.Logger) {
	time.AfterFunc(time.Second, func() {
		if err := exec.Command("systemctl", "restart", "--no-block", "anasd.service").Run(); err != nil && logger != nil {
			logger.Printf("restart after setup failed: %v", err)
		}
	})
}
