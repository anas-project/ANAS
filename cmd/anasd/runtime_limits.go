package main

import (
	"context"
	"time"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/runner"
)

type runtimeLimitsChecker interface {
	CheckRuntimeLimits(context.Context, hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error)
}

type runtimeLimitsGuard interface {
	GuardRuntimeLimits(context.Context, hostaction.RuntimeLimitsParameters) (hostaction.RuntimeLimitsResult, error)
}

type runtimeLimitsAdmission interface {
	InvokeRuntimeLimits(context.Context, string, string, string, hostaction.RuntimeLimitsParameters, string) (consolejobs.CreateResult, error)
}

func hostRuntimeOnly(host daemonHostActions) bool {
	profile, ok := host.(interface{ RuntimeOnly() bool })
	return ok && profile.RuntimeOnly()
}

func bindRuntimeLimitsAdmission(options *httpapi.HostActionOptions, host daemonHostActions) {
	if options != nil {
		options.RuntimeOnly = hostRuntimeOnly(host)
	}
	if admission, ok := host.(runtimeLimitsAdmission); ok && options != nil {
		options.InvokeRuntimeLimits = admission.InvokeRuntimeLimits
	}
}

func bindRuntimeLimitsChecks(api *httpapi.ServiceAPIOptions, config consoleconfig.Config, host daemonHostActions) {
	checker, ok := host.(runtimeLimitsChecker)
	if api == nil || !ok {
		return
	}
	ids := map[string]string{}
	for _, w := range config.Workspaces {
		ids[w.Path] = w.ID
	}
	api.ManagedInstances = func(workspace string) application.ManagedInstanceService {
		id := ids[workspace]
		if id == "" {
			return runner.NewWorkspaceManagedInstanceService(workspace)
		}
		if guard, ok := host.(runtimeLimitsGuard); ok {
			return runner.NewWorkspaceManagedInstanceServiceWithGuard(workspace, id, checker.CheckRuntimeLimits, guard.GuardRuntimeLimits)
		}
		return runner.NewWorkspaceManagedInstanceServiceWithLimits(workspace, id, checker.CheckRuntimeLimits)
	}
}

// Only expired startup-action history is maintained. No periodic instance
// inventory, kernel recheck, repair or startup release is performed here.
func runRuntimeGuardHistory(ctx context.Context, host daemonHostActions) {
	maintenance, ok := host.(interface{ ExpireRuntimeGuardHistory(context.Context) error })
	if !ok {
		return
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		cleanup, cancel := context.WithTimeout(ctx, 5*time.Second)
		_ = maintenance.ExpireRuntimeGuardHistory(cleanup)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
