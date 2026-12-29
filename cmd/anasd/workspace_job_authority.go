package main

import (
	"context"
	"strings"

	"github.com/anas-project/ANAS/internal/consoleauth"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/jobexecutor"
)

type workspaceJobAuthority interface {
	CheckJobOwner(context.Context, string, string, string) error
	CurrentBootstrapTransaction(context.Context, consoleauth.ConsoleState) (string, error)
}

// Revalidate the durable actor rather than retaining an HTTP request/session.
// Called under jobs.lock: only independent auth/state reads are allowed.
// Transaction-scoped bootstrap/enrollment applies keep their original narrow
// authority; they never acquire the permissions of the later full owner.
func workspaceJobAuthorizer(authority workspaceJobAuthority, current func(context.Context) (consoleauth.ConsoleState, error), issuer, group string) func(context.Context, consolejobs.Job) error {
	return func(ctx context.Context, job consolejobs.Job) error {
		if ctx == nil || ctx.Err() != nil || authority == nil || current == nil {
			return consoleauth.ErrSessionUnauthorized
		}
		state, err := current(ctx)
		if err != nil {
			return consoleauth.ErrSessionUnauthorized
		}
		// A terminal command was authorized by the kernel-reported peer when it
		// was queued, and runs only while that terminal is still connected.
		if job.Kind == jobexecutor.KindTerminalCommand {
			if job.Action == nil && strings.HasPrefix(job.CreatedBy, "local:") {
				return ctx.Err()
			}
			return consoleauth.ErrSessionUnauthorized
		}
		kind, transaction, scoped := consolejobs.ParseTransactionPrincipal(job.CreatedBy)
		if !scoped {
			return authority.CheckJobOwner(ctx, job.CreatedBy, issuer, group)
		}
		expected := consoleauth.StateBootstrap
		if kind == consolejobs.PrincipalEnrollment {
			expected = consoleauth.StateEnrollment
		}
		// Besides its confirmed apply, a bootstrap transaction may refresh the
		// Module lock: choosing Modules in first run changes the lock-bound
		// selection, and apply refuses a stale lock (CONSOLEUX-R-066). The
		// job only resolves and installs the configured Module packages.
		lockRefresh := kind == consolejobs.PrincipalBootstrap && job.Kind == jobexecutor.KindModuleUpdate && job.Action == nil
		confirmedApply := job.Kind == jobexecutor.KindDeploymentApply && job.Action == nil && job.Mutating &&
			job.Request[consolejobs.ConfirmationTransactionRequestKey] == transaction &&
			job.Request[consolejobs.ConfirmationIdentitySourceRequestKey] == string(kind) &&
			job.Request[consolejobs.ConfirmationActionRequestKey] == jobexecutor.KindDeploymentApply
		if state != expected || !(lockRefresh || confirmedApply) {
			return consoleauth.ErrSessionUnauthorized
		}
		active, err := authority.CurrentBootstrapTransaction(ctx, expected)
		if err != nil || active != transaction {
			return consoleauth.ErrSessionUnauthorized
		}
		after, err := current(ctx)
		if err != nil || after != expected {
			return consoleauth.ErrSessionUnauthorized
		}
		return ctx.Err()
	}
}

// bootstrapSessionKeeper extends the one-time-token session whose transaction
// owns a running job. Other sessions keep their normal idle timeout.
func bootstrapSessionKeeper(auth interface {
	ExtendBootstrapSession(context.Context, string) error
}) func(context.Context, consolejobs.Job) error {
	return func(ctx context.Context, job consolejobs.Job) error {
		kind, transaction, scoped := consolejobs.ParseTransactionPrincipal(job.CreatedBy)
		if !scoped || kind != consolejobs.PrincipalBootstrap {
			return nil
		}
		return auth.ExtendBootstrapSession(ctx, transaction)
	}
}
