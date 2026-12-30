# Service lifecycle

## Deploy

`apply` is the normal deployment entry point. Every successful apply creates a new immutable deployment before switching the active state:

```bash
anas module update -w /srv/anas  # first deployment or an intentional Module release update
anas apply -w /srv/anas
anas status -w /srv/anas
```

`module update` resolves remote Modules, capability bindings, and host policy into the lock. Ordinary
`apply` uses that lock and never upgrades a Module. Only source development with a local Module
override normally adds `--build --update-lock`.

After activating a deployment, ANAS checks the container state of each Module once. If a container is restarting,
unhealthy, or has exited after repeated restarts, the console job and the CLI show a warning naming the Module and
container. The deployment still succeeds and is not rolled back. Containers that are still starting do not cause a
warning, and a failed check does not affect the deployment. For the state at any later time, see the overview or
`anas status`.

## Protecting on-demand instances during updates

In a workspace with PostgreSQL, the plan says beforehand when applying must stop all Modules and create a recovery point; the provider then has `postgres_maintenance` in `module_plans`. The plan can only say that this may happen, and applying may turn out not to need it, when one of these Modules is added, removed, upgraded or has a changed setting: a Module that PostgreSQL depends on (currently Traefik and lego), a Module that can supply other variables to PostgreSQL (currently no official Module), or a dependency of the latter. Changing only the global time zone, `ANAS_FORWARD_AUTH_MIDDLEWARE` or `POSTGRES_ADMINER_URL` needs no recovery point, but containers whose configuration is affected, including PostgreSQL, are still recreated. `ANAS_FORWARD_AUTH_MIDDLEWARE` is the name of the sign-in protection supplied by `oauth2_proxy` and is used only for access to Adminer, so adding, removing or upgrading `oauth2_proxy` does not trigger maintenance. `POSTGRES_ADMINER_URL` is the console's link to Adminer and contains the Traefik port: when only that port changes, the plan still says maintenance may happen, but applying does not trigger it. In three cases applying is maintenance although the plan does not say so: automatically detected host network values changed; `anas apply --build` rebuilds images together with a change of any of these three values; or any of them changes while the deployed PostgreSQL package does not match its recorded digest.

A Module declaring managed on-demand instances exposes `managed_update_mode=explicit_stop_before_changed_module`, its current registered instance scope and a predecessor digest in deployment `module_plans`. This is a conditional notice: if the final candidate changes or removes that Module, the administrator must explicitly stop its registered instances first. The plan itself does not establish that processes have exited.

Before automatic snapshots, stop Hooks or container teardown, apply reads actual container identity, configuration hash, state and PID. Running, paused, restarting or unconfirmed instances block the update instead of being stopped automatically. Neither `--allow-risky` nor requesting a snapshot bypasses this condition. An entirely unchanged Module is not stopped for another Module's update, but a whole-deployment quiescent snapshot requires all managed writers to have been explicitly stopped. Configuration and confirmation retain their existing entry points; changing the current deployment or configuration requires a new plan.

This protection is not automatic fine-grained per-user policy updating. Passing the stopped-instance prerequisite only permits the existing deployment flow to continue; it does not establish successful publication, limit preparation or recovery. It never wakes on-demand instances by itself.

## Normal operation

```bash
anas start -w /srv/anas
anas stop -w /srv/anas
anas restart -w /srv/anas
anas deployments list -w /srv/anas
anas deployments inspect <id> -w /srv/anas
```

For named modules, the runner expands prerequisites or dependants and processes the complete chain in dependency-safe order.

A Module stopped by name, including the dependants stopped with it, stays stopped: `apply`, rollback, and recovery
from a failed deployment do not start it. `apply` still generates its new artifact and lists the skipped Modules in the
job and the CLI; the next start uses the new configuration. After `start` or `restart`, the Module is handled normally
again. Starting an application also starts the Modules it depends on, and restarting a Module also restarts the Modules
that depend on it, including stopped ones; the confirmation dialog lists the full scope. Note the following:

- If a new or still running Module depends on a stopped Module, `apply` is refused with `module_dependency_stopped`
  before any container changes. Start the required Module first. The same applies when PostgreSQL is stopped and the
  change needs database maintenance.
- `anas stop` without names stops the whole deployment. The next `apply` starts its Modules again, except those stopped by name.
- Removing a Module from the configuration and applying clears its stop record. Restoring a data snapshot or backup,
  or rotating managed credentials that affect the Module, also clears it.

A Module declaring `before_stop` runs its original deployment's cleanup Hook before containers or networks
are removed. Forgejo uses it to stop the original Actions controller and wait for workload and registration
cleanup while the API and compute connection remain available. The cleanup Hook receives only the old private
deployment projection, not the candidate deployment's newer Secret Store credentials. Unconfirmed cleanup blocks dependency removal
and cannot be bypassed by an automatic apply-recovery restart. Backups retain a pending-cleanup transaction
and suspend automatic recovery in this case; inspect the failed module and residual resources rather than
deleting the marker or rewriting state to turn a failed operation into a successful one.
Backup cleanup begins only after both the journal data and its published directory entry have been synced.
A storage sync failure blocks further execution rather than treating an undurable record as recovery authority.

In the full administration console, each row of the Modules list offers `start`, `stop`, and `restart`, and the
Module lifecycle section below the list selects several Modules at once. The browser requests a server preview, and
the confirmation dialog displays the complete ordered chain expanded by the Runner from the active deployment. A
durable job is created only after that exact chain is confirmed. An empty selection in that section means the
whole active deployment. If the deployment, digest, or dependency graph changes before confirmation, the
server rejects the stale preview. Runtime and health shown by the console come from a live Compose probe rather
than deployment state files.

A running lifecycle job accepts cancellation only during a server-declared safe stage. Cancellation terminates
the whole external process group and runs a compensation check after the terminal job state. A job that has
already entered an unsafe stage rejects cancellation instead of pretending that execution stopped.

## Module management

The full administration console’s Modules list and Module detail page (`#/w/<workspace>/modules/<module>`) combine four kinds of Module state: selection in desired configuration, the
installed release in the immutable Module view, the release and entry points frozen in the active deployment,
and live Compose runtime, health, and container counts. Entry points are public HTTP(S) addresses frozen while
the deployment is materialized; the page does not re-derive them from current configuration or expose host paths.
“Open” in a list row opens the Module's web interface in a new tab. The detail page lists every entry point with
its host name; “Emergency sign-in” is for when single sign-on is unavailable. Only Modules that declare
`management.surfaces` have these links. The optional Adminer database pages are not among them; open those from
the user portal. The detail page shows dependencies by Module name, each linking to its own
detail page, and “Container status” lists recent starts and exits per container rather than application logs.

Enable and disable are available in each list row and on the detail page. After confirmation they use the strong
configuration ETag and update desired configuration only; they never apply implicitly. A Module deployed only as a
dependency cannot be enabled or disabled on its own. A stale action is rejected if configuration changes before its durable job executes. **Update selected Modules** first lists the
Modules it covers and asks for confirmation. Catalog update and lock-based sync are also durable, idempotent, per-workspace serialized jobs. Generate a plan and explicitly
confirm apply after an update to change the runtime. The corresponding CLI workflow remains available:

```bash
anas module list -w /srv/anas
anas module update -w /srv/anas
anas module sync -w /srv/anas
```

Generating a deployment plan in the console needs no password. The local administrator password is requested only after
you confirm applying, and again for every submission; a wrong or canceled password keeps the plan so you can retry. A
plan confirmation is valid for 15 minutes; generate a new plan if it expires or the plan changes. When signed in through
the identity service you enter no password, but must have authenticated there within five minutes before applying.

### Per-user instances

Open the application in the portal to access your instance. On first access, Core checks application membership and personal file permissions. If setup fails, opening the application again retries with the same instance ID. Open the instance link in the application details to check status, start or stop the instance, or choose an allowed policy. A manual stop lasts until you next visit or start the instance, even with the always-on policy.

Workspace owners can expand per-user instances on the Modules page in the management console. If the workspace configuration is unavailable, the independent instance list still checks owner access and reports its own errors. Stopping preserves data. Disabling also blocks setup and startup. Re-enabling still requires authorization. To restrict an instance to the application default, stop it first. The restriction clears the previous choice. After you lift it, the user can choose again. If a status or action result is unknown, refresh and check the instance and its permissions before taking further action.

To permanently delete a provisioned instance, disable it and wait until it is stopped. Select **Delete instance**, check the application and owner, then enter the full instance ID shown on screen. This removes private state, settings, token and registration. Personal and shared downloads remain. Interrupted deletion keeps the instance disabled. Refresh and confirm again to finish. An authorized owner gets a new instance on their next visit.

## Roll back

A deployment rollback fixes a bad artifact or configuration. A snapshot restore fixes persistent data that has already changed:

```bash
anas rollback <deployment-id> -w /srv/anas
anas snapshot restore <snapshot-id> -w /srv/anas
```

The full-state console can roll back too. In the deployment history on the Deployment page, select **Preview rollback impact**
for a deployment that was in effect before. Review the impact in the dialog that opens, type the workspace name, select
**Roll back deployment**, then enter the local administrator password to submit. The password dialog shows the target
deployment and the one in effect. The preview needs no password. A wrong or canceled password
keeps the preview so you can retry; preview again if the active deployment or the impact changed. When signed in through the
identity service you enter no password, but must have authenticated there within five minutes before submitting. Rolling back
from the command line does not ask for the console password.

On the command line, replacement operations require an explicit `-w` to reduce the risk of targeting the wrong workspace. Read [backup and restore](backup-and-restore.md) first.

## Temporary storage and root changes

Modules explicitly declare disposable directories using `temporary_directories`. The default root is `<workspace>/tmp`; `global.temp_path` accepts an absolute path. Before startup, the Runner records leases, applies declared permissions, and verifies Docker bind mounts. Unknown capacity or filesystem identity blocks allocation and preserves existing contents.

When the resolved root changes, `plan.temp_switch` lists every stop and start and the session interruption. `apply` preflights the destination, stops all old Modules in reverse dependency order, then recreates and starts the target Modules in dependency order. It never copies temporary contents. Normal-stop, existing startup-chain, or mount failures preserve old trees and attempt recovery. Successful activation reclaims this workspace’s released directories; cleanup failure keeps the new deployment running with retry records.

Failed old-directory cleanup after a committed switch records `cleanup_deferred` and reports `temp_cleanup_pending`. Subsequent lifecycle operations, configuration applies, and root switches remain available. Old leases remain registered for explicit GC after the fault is resolved. An uncommitted switch, unconfirmed stop Hook, or failed target mount verification still blocks automatic recovery. Targeted startup checks temporary storage only for the selected Modules and their dependency scope; targeted restart checks that same scope before stopping services.

Completed, restored, and cleanup-deferred historical switches keep their resolved state. Compensation for a later deployment failure does not mark them as recovery failures again.

```bash
anas temp status -w /srv/anas
anas temp gc --dry-run -w /srv/anas --json
anas temp gc -w /srv/anas
```

GC requires explicit `-w`. Both running and stopped containers retain their bind directories, and failed Docker observations preserve them. Reconcile an interrupted switch with `apply` or `start`; GC never implicitly starts services. Runtime `temp_storage` reports unavailable storage or low capacity and overrides a successful health probe. Recovery refreshes status without restarting containers. Btrfs has no fixed inode pool, so inode capacity is not applicable.

The console’s “Refresh runtime status” queries the selected workspace again and clears the previous request error after recovery. Earlier responses cannot replace the current view after switching workspaces in the top bar.

A historical rollback to a different temporary root creates a new deployment from the frozen historical configuration, lock, and Module artifacts and follows the same switch process. It never restores temporary contents or rewrites historical artifacts.

Artifacts imported by restoring into another workspace or cloning provide diagnostic and configuration history, without authority over the source project. Run `anas apply` without `--deployment` first to generate local artifacts and new leases. Lifecycle commands, historical rollback, and their previews reject source artifacts until then. A deployment with managed temporary directories must retain a valid frozen `DATA_PATH` binding; a missing or invalid binding cannot establish authority. Same-workspace snapshot restores and valid local leases retain their existing authority.
