# Troubleshooting

Collect evidence before changing persistent state:

```bash
anas status -w /srv/anas
anas deployments list -w /srv/anas
docker compose version
docker ps --format 'table {{.Names}}\t{{.Status}}'
```

Then inspect command stderr, container health, and container logs. Do not edit `.anas/state`, frozen deployments, or generated secrets by hand.

| Symptom | Check first |
| --- | --- |
| Module bundle not found | `ANAS_MODULE_ROOT`, installation layout, `--module-root` |
| Precondition failure before apply | configuration, lock file, permissions, storage |
| Container start failure | frozen Compose config, images, container logs |
| HTTPS unavailable | DNS, Traefik router, certificate, ports, firewall |
| Login or directory failure | time sync, Samba/IAM health, protocol binding |
| Data failure after upgrade | stop writes; choose deployment rollback or snapshot restore |

Use `anas rollback` for a bad artifact or configuration. Use `anas snapshot restore` when persistent data has already changed.

## Retrying a failed first deployment

Fix the cause and deploy again. Nothing in `data/`, `userdata/` or `.anas/` has to be deleted. The failed
attempt stays in `anas deployments list`. If it failed while starting, the data it wrote is kept and reused.

With Mail selected, setup is still refused in these cases, and ANAS never deletes the files:

- The files were not written by an earlier first deployment that included Mail, for example because that
  deployment did not include Mail or the files existed before it.
- The first deployment was interrupted while starting, such as by a power loss, so it left data but no failure record.

Clear the files yourself once you are sure they are not needed, or stop writes and migrate from a verified snapshot.

A deployment that includes PostgreSQL is also retried on the data it wrote, as long as the provider is unchanged, the
major version is the same, and the release is no older than in any failed attempt. When `postgres_restore_required`
appears, nothing was started and no data was changed; the job details say what could not be matched:

- If the workspace has been deployed successfully before, first restore a snapshot or backup that contains the database.
- If no deployment ever succeeded, there is no snapshot to restore. Update the PostgreSQL Module to a release no older
  than the failed one and retry. If the first deployment was interrupted without leaving a failure record, or the origin
  of the data is unknown, use a new, empty workspace.

## A setting change is refused because of the PostgreSQL snapshot

A change to PostgreSQL's deployed configuration makes the deployment stop all applications, take a data snapshot and
then start them again. Changing only the global time zone, or only adding, removing, upgrading or configuring
`oauth2_proxy`, does not. The deployment plan says so beforehand, with
[a few exceptions](../guide/service-lifecycle.md#protecting-on-demand-instances-during-updates). Both errors below occur before anything is stopped, and
the job details give the reason:

- `postgres_recovery_coverage_incomplete`: a snapshot cannot fully capture `data/`. Move external mounts, nested Btrfs
  subvolumes and symlinks that are broken or point outside out of it, then retry.
- `postgres_recovery_point_required`: snapshots are not enabled, or `data/` is not a Btrfs subvolume. After an earlier
  change failed partway, it also means that the snapshot taken for it is missing or incomplete; applications may then
  already be stopped, and matching data must be restored first.

## Command-line deployment fails with Gopeed selected

Only a non-root workspace owner can deploy Gopeed. When `anas config set`, `apply`, `start`, `restart` or `rollback`
runs as root, including through anasd, it switches to the owner of the workspace directory. Related errors:

- `owner_unavailable`: follow the message. If the workspace belongs to root, use one owned by an ordinary account. If
  the owner cannot use Docker, run `sudo usermod -aG docker <user>`.
- The operation requires `-y`: these deployments cannot ask midway. `anas config set` has no `-y`; store the value with
  `anas config set --defer` and then run `anas apply -y`. Without a data snapshot, `-y` accepts that the current data
  cannot be recovered.
- `this Module must be prepared by the non-root workspace owner`: commands such as `anas render` and `anas build` still
  prepare Modules as root. Use `anas apply` (with `--build` if images must be built) or the console. Older versions only
  show `invalid Gopeed Hook configuration or binding`; update ANAS and retry.

## A credential check fails although the container started

A reason such as `<module> hook credential_probe failed for credential <credential>` means the check command ANAS
runs inside the container failed. The password is not necessarily wrong. ANAS does not record the command output, so
that no secret leaks; check Docker's own log first:

```bash
sudo journalctl -u docker --since '1 hour ago' | grep 'Error running exec'
```

If the check script is reported as `no such file or directory`, the host usually holds an old image under the same
tag, for example one built locally with a release version. Docker does not download a tag it already has. Compare the
local digest with the registry:

```bash
docker images --digests | grep <image>
docker buildx imagetools inspect <image>:<tag>
```

If they differ, run `docker pull <image>:<tag>` and deploy again. The data directory does not have to be deleted.

## Compensation still blocks jobs after cancellation

A `compensation_checked` event with `result=failed` means recovery after cancellation is incomplete.
The job becomes canceled but retains `NeedsCompensationCheck`, blocking subsequent mutations. The event
contains no raw subprocess error. Check daemon logs and pending transactions, fix Docker or filesystem
access, and retry through the existing compensation recovery flow; clearing the marker alone is not recovery.
For activation failures, inspect `error.detail.primary` before the individual `recovery` outcomes.
