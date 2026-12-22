package main

import (
	"context"
	"errors"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/audit"
	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/runner"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// bindUserdataLimits serves Home and shared-directory limits through the
// existing host-action executor. Without one, the routes report unavailable.
func bindUserdataLimits(api *httpapi.ServiceAPIOptions, config consoleconfig.Config, host daemonHostActions, writer *audit.Writer) {
	executor, ok := host.(runner.UserdataLimitHost)
	if api == nil || !ok {
		return
	}
	ids := map[string]string{}
	for _, w := range config.Workspaces {
		ids[w.Path] = w.ID
	}
	api.InstanceUsage = func(ctx context.Context, ws, module string, q userinstance.UsageRequest, grant func(context.Context) error) (userinstance.HomeUsage, error) {
		return runner.ReadInstanceHomeUsage(ctx, ws, ids[ws], module, q, grant, executor)
	}
	api.UserdataLimit = func(ctx context.Context, call httpapi.ServiceUserdataLimitCall) (httpapi.ServiceUserdataUsage, error) {
		if ids[call.WorkspacePath] != call.WorkspaceID {
			return httpapi.ServiceUserdataUsage{}, runner.ErrUserdataLimitUnavailable
		}
		limits := runner.NewUserdataLimits(call.WorkspacePath, call.WorkspaceID, executor)
		var usage runner.UserdataUsage
		var err error
		if call.Apply && call.Kind == "quota" {
			usage, err = limits.SetQuota(ctx, call.Enabled)
			if writer != nil {
				outcome := "applied"
				if err != nil {
					outcome = "refused"
				}
				_, _ = writer.AppendContext(context.WithoutCancel(ctx), audit.Event{Type: "service.userdata.quota.apply", Actor: "service:" + call.ClientID, WorkspaceID: call.WorkspaceID, Outcome: outcome,
					Details: map[string]any{"declared_actor": call.Actor, "enabled": call.Enabled}})
			}
		} else if call.Apply {
			usage, err = limits.SetLimit(ctx, call.Kind, call.Anchor, call.LimitBytes)
			outcome := "applied"
			if err != nil {
				outcome = "refused"
			}
			if writer != nil {
				_, _ = writer.AppendContext(context.WithoutCancel(ctx), audit.Event{Type: "service.userdata.limit.apply", Actor: "service:" + call.ClientID, WorkspaceID: call.WorkspaceID, Outcome: outcome,
					Details: map[string]any{"declared_actor": call.Actor, "kind": call.Kind, "anchor": call.Anchor, "limit_bytes": call.LimitBytes}})
			}
		} else {
			usage, err = limits.Usage(ctx, call.Kind, call.Anchor)
		}
		switch {
		case errors.Is(err, runner.ErrUserdataLimitUnsupported):
			err = httpapi.ErrServiceUserdataUnsupported
		case errors.Is(err, runner.ErrUserdataLimitBelowUsage):
			err = httpapi.ErrServiceUserdataBelowUsage
		}
		return httpapi.ServiceUserdataUsage{Kind: usage.Kind, Anchor: usage.Anchor, ConfiguredBytes: usage.ConfiguredBytes, Supported: usage.Supported, Btrfs: usage.Btrfs, QuotaEnabled: usage.QuotaEnabled, Rescanning: usage.Rescanning, UsageKnown: usage.UsageKnown,
			UsedBytes: usage.UsedBytes, HasLimit: usage.HasLimit, EnforcedBytes: usage.EnforcedBytes}, err
	}
}
