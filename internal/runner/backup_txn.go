// TEST_CASES: MAILMOD-T-083
package runner

// Stopping services for a backup, and the guarantee that they come back.
//
// An ordinary backup failure restores the services it stopped. It is the one failure
// mode this feature is not allowed to have: everything else a failed backup can
// do is recoverable by running it again, whereas a workspace left stopped is an
// outage that lasts until a human notices.
//
// Two mechanisms, because one is not enough. Within a single run the restart is
// deferred, so any error path goes back through it. But the process can also be
// killed between the stop and the restart, and no amount of deferring survives
// SIGKILL — so the intent is written to .anas/state/transactions/ *before* the
// first container goes down, and the next command to take the exclusive lock
// finds it and finishes the job.
//
// Only what was running comes back. Starting everything would be a plausible
// approximation and a wrong one: an operator who had deliberately stopped one
// module would find a backup had started it for them.
// A declared stop Hook is different: an unconfirmed cleanup cannot authorize
// restarting the cleaner. Its write-ahead marker blocks automatic recovery and
// preserves evidence rather than falsely applying the ordinary restart rule.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

const containerTransactionKind = "backup_containers"

const (
	containerTransactionStopped        = "stopped"
	containerTransactionRestored       = "restored"
	containerTransactionCleanupPending = "cleanup_pending"
)

// containerTransaction is the record that outlives the process.
type containerTransaction struct {
	APIVersion   string `yaml:"api_version"`
	ID           string `yaml:"id"`
	Kind         string `yaml:"kind"`
	StartedAt    string `yaml:"started_at"`
	Workspace    string `yaml:"workspace"`
	DeploymentID string `yaml:"deployment_id"`
	// Modules is what was running when the transaction opened, in start order.
	Modules []string `yaml:"modules"`
	State   string   `yaml:"state"`
	// Written BEFORE a declared stop Hook runs. A crash or uncertain cleanup
	// must not authorize automatic start, even when the old process exited.
	CleanupPending string `yaml:"cleanup_pending,omitempty"`
}

func (txn *containerTransaction) setCleanupPending(base, module string) error {
	previous, previousState := txn.CleanupPending, txn.State
	txn.CleanupPending, txn.State = module, containerTransactionCleanupPending
	if module == "" {
		txn.State = containerTransactionStopped
	}
	if err := writeContainerTransaction(base, txn); err != nil {
		txn.CleanupPending, txn.State = previous, previousState
		return err
	}
	return nil
}

func transactionsDir(base string) string { return filepath.Join(base, "state", "transactions") }

func transactionPath(base, id string) string {
	return filepath.Join(transactionsDir(base), id+".yml")
}

// runningModules asks compose which of a deployment's modules currently have
// containers. It is the only honest way to answer "what was running": the
// runtime state files record what anas last intended, not what Docker is
// actually doing after a reboot or a manual `docker stop`.
func runningModules(a *app, modulesRoot string) []string {
	running, _ := checkedRunningModules(a, modulesRoot)
	return running
}

// A stop barrier must not interpret a failed runtime query as no writers.
// Plans keep their best-effort inventory, while execution fails closed.
func checkedRunningModules(a *app, modulesRoot string) ([]string, error) {
	running := []string{}
	var failures []error
	names, err := backupReleaseModules(a, modulesRoot)
	if err != nil {
		return nil, fmt.Errorf("read backup release modules: %w", err)
	}
	for _, name := range names {
		if a.reg[name].RuntimeType == "builtin" {
			continue
		}
		dir := filepath.Join(modulesRoot, name)
		out, err := backupComposeObservation(a, dir, name, "ps", "-q")
		if err != nil {
			failures = append(failures, fmt.Errorf("query running containers for %s: %w", name, err))
			continue
		}
		if strings.TrimSpace(out) != "" {
			running = append(running, name)
		}
	}
	return running, errors.Join(failures...)
}

func backupReleaseModules(a *app, modulesRoot string) ([]string, error) {
	names, err := a.releaseModulesChecked(modulesRoot)
	if err != nil {
		return nil, err
	}
	for _, name := range a.order {
		module, ok := a.reg[name]
		if !ok {
			return nil, fmt.Errorf("missing release module %s", name)
		}
		if module.RuntimeType == "compose" && !slices.Contains(names, name) {
			return nil, fmt.Errorf("missing Compose artifact for %s", name)
		}
	}
	return names, nil
}

// A missing frozen environment must not silently select another project.
func backupModuleEnvironment(a *app, dir, name string) (map[string]string, error) {
	env, err := parseEnvFile(filepath.Join(dir, ".env"))
	if err != nil {
		return nil, fmt.Errorf("backup for %s requires its frozen environment", name)
	}
	return a.composeTemporaryEnvironment(name, a.relocateDeploymentEnv(env), true)
}

// Bound each daemon observation and preserve the frozen Compose endpoint.
// Do not log container details or Compose diagnostic data.
func backupComposeObservation(a *app, dir, name string, args ...string) (string, error) {
	env, err := backupModuleEnvironment(a, dir, name)
	if err != nil {
		return "", err
	}
	project, err := composeProjectName(name, env)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.subprocessContext(), 15*time.Second)
	defer cancel()
	return a.compose.OutputFileContext(ctx, dir, project, a.releaseComposeFile(name), a.commandEnvironment(env), true, args...)
}

func backupStopCompose(a *app, dir, name string) error {
	env, err := backupModuleEnvironment(a, dir, name)
	if err != nil {
		return err
	}
	project, err := composeProjectName(name, env)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(a.subprocessContext(), 150*time.Second)
	defer cancel()
	if err := a.ensureComposeProjectOwnerBounded(ctx, project); err != nil {
		return err
	}
	var output io.Writer = os.Stderr
	if a.suppressSensitiveOutput || a.restrictedProcessEnvironment {
		output = io.Discard
	}
	if err := a.compose.RunFileContext(ctx, dir, project, a.releaseComposeFile(name), a.commandEnvironment(env), output, output, "stop"); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	return ctx.Err()
}

// A successful Compose stop is not proof that every writer has stopped.
// Inspect all declared/orphan containers, including non-running states, and
// accept only states which cannot write or resume without a new start.
func confirmBackupModulesStopped(a *app, modulesRoot string, expected []string) error {
	names, err := backupReleaseModules(a, modulesRoot)
	if err != nil {
		return fmt.Errorf("read backup release modules after stop: %w", err)
	}
	if !slices.Equal(names, expected) {
		return errors.New("backup release modules changed during stop")
	}
	for _, name := range names {
		dir := filepath.Join(modulesRoot, name)
		// Compose stop may return before its next ps observes the daemon's final
		// state. Real DMS installation observed running followed by exited 200ms
		// later. Recheck a bounded number of times; never accept an active writer.
		for attempt := 0; attempt < 3; attempt++ {
			out, err := backupComposeObservation(a, dir, name, "ps", "--all", "--format", "json")
			if err != nil {
				return fmt.Errorf("confirm stopped containers for %s: %w", name, err)
			}
			body := strings.TrimSpace(out)
			if strings.HasPrefix(body, "[") && !json.Valid([]byte(body)) {
				return fmt.Errorf("parse stopped container status for %s: invalid JSON", name)
			}
			records, err := parseComposePSRecords([]byte(body))
			if err != nil {
				return fmt.Errorf("parse stopped container status for %s: %w", name, err)
			}
			pending := false
			for _, record := range records {
				if strings.TrimSpace(record.Service) == "" {
					return fmt.Errorf("containers for %s are not confirmed stopped", name)
				}
				switch record.State {
				case "exited", "created":
				case "running", "restarting", "stopping", "removing":
					pending = true
				default:
					return fmt.Errorf("containers for %s are not confirmed stopped", name)
				}
			}
			if !pending {
				break
			}
			if attempt == 2 {
				return fmt.Errorf("containers for %s are not confirmed stopped", name)
			}
			timer := time.NewTimer(250 * time.Millisecond)
			select {
			case <-a.subprocessContext().Done():
				timer.Stop()
				return fmt.Errorf("confirm stopped containers for %s: %w", name, a.subprocessContext().Err())
			case <-timer.C:
			}
		}
	}

	return nil
}

// beginContainerTransaction records the intent and then stops the modules. The
// order matters: the record has to be on disk before the first container goes
// down, or a crash in between leaves services stopped with nothing to say so.
func beginContainerTransaction(base string, a *app, modulesRoot, deploymentID string) (*containerTransaction, error) {
	names, err := backupReleaseModules(a, modulesRoot)
	if err != nil {
		return nil, fmt.Errorf("read backup release modules: %w", err)
	}
	modules, err := checkedRunningModules(a, modulesRoot)
	if err != nil {
		return nil, err
	}
	id, err := newDeploymentID()
	if err != nil {
		return nil, err
	}
	txn := &containerTransaction{
		APIVersion: activeStateVersion, ID: id, Kind: containerTransactionKind,
		StartedAt: nowUTC(), Workspace: workspaceOf(base), DeploymentID: deploymentID,
		Modules: modules, State: containerTransactionStopped,
	}
	if err := writeContainerTransaction(base, txn); err != nil {
		return nil, err
	}
	markCleanup := func(name string) error {
		return txn.setCleanupPending(base, name)
	}
	if err := stopModulesWithCleanupMarker(a, modulesRoot, modules, markCleanup); err != nil {
		// The transaction stays on disk. Some modules may already be down, and
		// the compensating start is what puts them back.
		return txn, err
	}
	if err := confirmBackupModulesStopped(a, modulesRoot, names); err != nil {
		return txn, err
	}
	return txn, nil
}

// finishContainerTransaction starts back exactly what was stopped and then
// clears the record. It is safe to call twice.
func finishContainerTransaction(base string, a *app, modulesRoot string, txn *containerTransaction) error {
	if txn == nil {
		return nil
	}
	if txn.CleanupPending != "" || txn.State == containerTransactionCleanupPending {
		return fmt.Errorf("backup cleanup for module %s remains unconfirmed; automatic restart is blocked", txn.CleanupPending)
	}
	if err := startModules(a, modulesRoot, txn.Modules); err != nil {
		return err
	}
	return os.Remove(transactionPath(base, txn.ID))
}

func stopModules(a *app, modulesRoot string, modules []string) error {
	return stopModulesWithCleanupMarker(a, modulesRoot, modules, nil)
}

func stopModulesWithCleanupMarker(a *app, modulesRoot string, modules []string, mark func(string) error) error {
	var failures []string
	// Reverse order: a module's dependencies outlive it.
	for i := len(modules) - 1; i >= 0; i-- {
		name := modules[i]
		guarded := hookSupportsPhase(a.reg[name].Hook, "before_stop")
		if guarded && mark != nil {
			if err := mark(name); err != nil {
				return err
			}
		}
		if err := a.beforeStopModule(modulesRoot, name); err != nil {
			failures = append(failures, fmt.Sprintf("before stopping %s: %v", name, err))
			return fmt.Errorf("stop containers: %s", strings.Join(failures, "; "))
		}
		dir := filepath.Join(modulesRoot, name)
		if err := backupStopCompose(a, dir, name); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", name, err))
		}
		if guarded && mark != nil {
			if err := mark(""); err != nil {
				return err
			}
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("stop containers: %s", strings.Join(failures, "; "))
	}
	return nil
}

// startModules brings back the recorded modules. `compose start` rather than `up`
// on purpose: the containers still exist, they were only stopped, and `up`
// would recreate them against whatever the compose file says now — which during
// a restore is not necessarily what they were.
func startModules(a *app, modulesRoot string, modules []string) error {
	if a != nil && a.base != "" {
		active, err := loadActiveState(a.base)
		if err != nil {
			return err
		}
		pending, err := postgresMaintenancePending(a.base, active.ActiveDeployment)
		if err != nil {
			return err
		}
		if pending != "" {
			return postgresMaintenanceBlocked(pending)
		}
	}
	var failures []string
	for _, name := range modules {
		dir := filepath.Join(modulesRoot, name)
		_, postgres := a.reg[name].providedContract("relational_database", "postgres")
		if _, err := a.temporaryComposeEnvironment(name); err != nil {
			failures = append(failures, fmt.Sprintf("%s temporary lease: %v", name, err))
			if postgres {
				return fmt.Errorf("start containers: %s", strings.Join(failures, "; "))
			}
			continue
		}
		args := []string{"start"}
		if declaration, err := readManagedInstances(a.reg[name], dir); err != nil {
			failures = append(failures, fmt.Sprintf("%s managed instances: %v", name, err))
			continue
		} else if u := a.reg[name].UserInstance; u != nil && (u.Guard != nil || u.OIDC != nil) {
			args = append(args, u.Controller)
		} else if declaration != nil {
			services, err := a.services(a.reg[name], dir, a.moduleEnv(dir))
			if err != nil {
				failures = append(failures, fmt.Sprintf("%s services: %v", name, err))
				continue
			}
			ordinary, _, err := managedServiceSelection(services, declaration)
			if err != nil || len(ordinary) == 0 {
				failures = append(failures, fmt.Sprintf("%s managed instance selection failed", name))
				continue
			}
			args = append(args, ordinary...)
		}
		if err := a.runCompose(dir, name, a.releaseComposeFile(name), a.moduleEnv(dir), args...); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", name, err))
			if postgres {
				return fmt.Errorf("start containers: %s", strings.Join(failures, "; "))
			}
			continue
		}
		if err := a.verifyModuleTemporaryStorage(name); err != nil {
			failures = append(failures, fmt.Sprintf("%s temporary mounts: %v", name, err))
			if postgres {
				return fmt.Errorf("start containers: %s", strings.Join(failures, "; "))
			}
			continue
		}
		if postgres {
			// compose start returns before TCP/password readiness. A retained
			// Provider still owns its databases even without active requests;
			// qualify it before resuming any downstream consumer. Compensation
			// cannot authorize upgrades or replay other Modules' start Hooks.
			readonly := *a
			readonly.postgresMaintenance = nil
			if err := readonly.runAfterStartOf(modulesRoot, []string{name}); err != nil {
				return fmt.Errorf("PostgreSQL provider %s readiness after backup pause: %w", name, err)
			}
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("start containers: %s", strings.Join(failures, "; "))
	}
	return nil
}

// compensateContainerTransactions finishes any stop that a previous run did not
// undo. It is called while holding the exclusive lock, which is what makes it
// safe: a backup holds that same lock for its whole duration, so a transaction
// visible here can never belong to one still in progress.
//
// CLI callers keep best-effort recovery, while daemon callers must propagate
// failures so they cannot clear a durable compensation marker prematurely.
func compensateContainerTransactions(base string) {
	_ = compensateContainerTransactionsWithOptions(base, runtimeRecoveryOptions{})
}

func compensateContainerTransactionsWithOptions(base string, opts runtimeRecoveryOptions) error {
	entries, err := os.ReadDir(transactionsDir(base))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read container recovery transactions: %w", err)
	}
	var failures []error
	for _, entry := range entries {
		if opts.ctx != nil && opts.ctx.Err() != nil {
			return errors.Join(append(failures, opts.ctx.Err())...)
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yml") {
			continue
		}
		path := filepath.Join(transactionsDir(base), entry.Name())
		var txn containerTransaction
		if err := readYAML(path, &txn); err != nil {
			failures = append(failures, fmt.Errorf("read recovery transaction: %w", err))
			continue
		}
		if txn.Kind != containerTransactionKind || (txn.State != containerTransactionStopped && txn.State != containerTransactionCleanupPending) {
			continue
		}
		if txn.CleanupPending != "" || txn.State == containerTransactionCleanupPending {
			failures = append(failures, fmt.Errorf("backup cleanup for module %s remains unconfirmed; transaction retained", txn.CleanupPending))
			containerRecoveryWarning(opts.events, "container_cleanup_unconfirmed",
				"backup cleanup remains unconfirmed; automatic restart was not attempted and its transaction was retained")
			continue
		}
		if len(txn.Modules) != 0 {
			containerRecoveryWarning(opts.events, "container_recovery_started",
				"a backup stopped %d module(s) and did not start them again; starting them now", len(txn.Modules))
			if err := resumeStoppedModulesWithOptions(base, &txn, opts); err != nil {
				failures = append(failures, err)
				containerRecoveryWarning(opts.events, "container_recovery_failed", "could not restart interrupted modules")
				continue
			}
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			failures = append(failures, fmt.Errorf("complete recovery transaction: %w", err))
		}
	}
	return errors.Join(failures...)
}

func resumeStoppedModules(base string, txn *containerTransaction) error {
	return resumeStoppedModulesWithOptions(base, txn, runtimeRecoveryOptions{})
}

func resumeStoppedModulesWithOptions(base string, txn *containerTransaction, opts runtimeRecoveryOptions) error {
	ctx := opts.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	cli, err := detectComposeForExecution(ctx, opts.restrictedProcessEnvironment)
	if err != nil {
		return err
	}
	id := txn.DeploymentID
	if id == "" {
		active, err := loadActiveState(base)
		if err != nil {
			return err
		}
		id = active.ActiveDeployment
	}
	if id == "" {
		return fmt.Errorf("no deployment to start")
	}
	a, modulesRoot, _, err := loadDeploymentApp(base, id, cli)
	if err != nil {
		return err
	}
	a.commandContext, a.events = ctx, opts.events
	a.restrictedProcessEnvironment = opts.restrictedProcessEnvironment
	return startModules(a, modulesRoot, txn.Modules)
}

func containerRecoveryWarning(events application.EventSink, code, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	if events != nil {
		events.Warning(application.WarningEvent{Code: code, Message: message})
		return
	}
	fmt.Fprintf(os.Stderr, "warning: %s\n", message)
}
