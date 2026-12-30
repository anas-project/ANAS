# Using anas

*[中文版本](/guide/usage)*

This is the task-oriented guide: how to set a deployment up, run it, change it,
and get it back when something goes wrong. For the exact JSON and exit codes
each command produces, see the [CLI JSON contracts](/reference/contracts/).

---

## 1. The workspace

Everything one deployment owns lives in a single directory:

```text
<workspace>/
  config.yml          normalized desired state managed by the CLI; do not edit
  config.lock.yml     resolved module versions, bindings, and snapshot policy
  data/               service data
  userdata/           user files; deployment rollback never changes them
  snapshots/          point-in-time copies
  .anas/              runtime state (0700; nothing in here is edited by hand)
```

**Nothing outside this directory is needed to restore the deployment.** That is
the reason for the layout, and it is why `data/` has no configurable location:
a configurable one would make self-containment conditional on nobody having
moved it. If the data belongs on a larger disk, put the whole workspace there.

Self-contained is not the same as "tar it". **Use `anas backup`** (§7) rather
than copying the directory:

- `snapshots/` duplicates `data/`. On Btrfs the copies are extent-shared and
  nearly free on disk, but `cp` and `tar` read files and write them out, so
  five snapshots of a 1.3 GB dataset materialise as roughly 6.5 GB of archive —
  for data that is already there once.
- `.anas/` is mostly rebuildable. On a live deployment measured at 402 MB, the
  part that cannot be reconstructed is **52 KB** (`state/` and
  `secrets.yml`); the active artifact adds 42 MB, and the remaining
  ~360 MB is historical deployments and build caches.
- A copy taken while services are running is crash-consistent at best.
  `anas backup` stops them for the moment the snapshot is taken.

`anas backup` already knows which of those to include. The single-directory
property is what makes that possible — it is not an instruction to archive the
directory by hand.

### How commands find the workspace

In order: the `-w` flag, then `$ANAS_WORKSPACE`, then the current directory —
but only when that directory already contains `.anas/`.

No command creates a workspace implicitly. A mistyped `cd` must not silently
grow a second parallel deployment, so `anas init` is the only thing that makes
one.

**`rollback`, `snapshot restore` and `backup restore` accept only `-w`.** They
are the operations that replace things, and an environment variable left in a
shell profile is the easiest way to point one at the wrong deployment.

---

## 2. First run

After sign-in, Overview lists items that need attention in the current workspace. Follow the cards to modules, deployments, jobs, backups or certificates. If the status is unknown, refresh and check the relevant service. On phones, open the menu at the top left to switch pages.

On the deployment page, generate a new plan and review the changes if your confirmation expires or the plan changes. If you lose the connection after submitting a deployment, check the original job on the Jobs page first. To inspect the impact of a rollback, select a target in deployment history. The preview follows your latest selection and does not perform a rollback.

### First-time setup in the console

When the console (anasd) was installed with `install.sh`, the first workspace can be created in the
browser without a terminal. Run `sudo anas console token` on the server to create a one-time token,
open the management port and enter it. While there is no workspace, the overview shows
**First-time setup**.

The wizard shows three steps for checking the server, creating the workspace and finishing setup. On phones, use the top bar to change language or theme and the menu to open console navigation. For fixable checks, you can review a repair plan without installing software.

1. **Check the server**: first choose the owner, the ordinary login account that will own the
   workspace directory and run `anas` commands in a terminal (by default the user who ran `sudo`
   during installation). The checks are those of `anas doctor`, plus whether that account is in the
   `docker` group. Missing Docker, Docker Compose v2 or btrfs-progs, and an owner outside the
   `docker` group, are listed under **Needs fixing**: choose where Docker comes from (distribution
   packages or docker-ce) and whether to download from the Tsinghua TUNA mirror, then plan the
   fixes. The plan lists the packages, files and commands (including `usermod -aG docker USER`;
   docker group members are effectively root); nothing runs until you confirm, the page shows the
   current step and the server's output, and the server is checked again afterwards. After joining
   the docker group the owner has to log in to the server again before it applies in a terminal.
2. **Create the workspace**: choose the directory. The page lists the
   server's disks and free space, and applies the terminal's rules: system directories are refused,
   a non-empty directory shows its content and needs **Use this directory anyway**, and a directory
   outside Btrfs lists the features that will be missing and needs to be accepted. After you confirm
   the plan, the console creates the directory for the owner, runs `anas init` as the owner, then
   registers it in `/etc/anas/anasd.yml` and grants write access, with the same result as
   `anas init` plus `anas console register` in a terminal.
3. **Finish**: the console restarts once to load the workspace and the page reloads. A new workspace
   has no Module definitions yet; the first visit to the Modules page downloads them from the Module
   source, showing progress and activity, and then you choose Modules and continue with
   configuration and deployment.

Setup is available only while no workspace is registered; later workspaces are created in a
terminal. With `ANAS_WEB_SETUP=0` at installation, a console running as a non-root account, or a
service configuration without `host_actions`, the page shows the terminal steps and why. Every step
is recorded as a job in the audit log. To undo: remove software with `sudo apt remove` and the docker group membership with `sudo gpasswd -d USER docker`; to remove the
workspace registration, delete it from `/etc/anas/anasd.yml`, run `sudo anas console register` for a
remaining workspace (or delete `/etc/systemd/system/anasd.service.d/50-anas-workspaces.conf`), and
restart anasd.

### Guided setup

Typing plain `anas init` (no path, no other arguments) in a terminal, as your usual non-root user,
starts a guided setup:

1. **Check the host**: the same checks as `anas doctor` — system, Docker, Docker Compose v2,
   whether the current user can use Docker, btrfs-progs and anasd. When installable software is
   missing it offers to install it: Docker from the distribution's packages or from Docker's
   docker-ce repository, optionally downloaded from the TUNA mirror in mainland China. It lists
   every package, file and command first and runs them only after you confirm.
2. **Choose the directory**: `/srv/anas` by default. A directory that is already a workspace or
   already contains `config.yml` must be replaced by another. A non-empty directory is listed and
   you are asked for another one unless you explicitly choose to use it anyway. A missing
   directory is created after you agree; when its parent belongs to root (such as `/srv`), sudo
   creates just that directory and hands it to you, which may ask for your password. Everything
   inside the workspace is created by you.
3. **Filesystem**: on Btrfs it says what is available. Off Btrfs it lists what will not be
   (snapshots and data restore, automatic pre-upgrade snapshots, incremental backups, per-user
   Home disk usage limits) and continues only if you confirm; otherwise you choose another
   directory.
4. **Configuration**: give the path of an existing external configuration to import, or leave it
   empty for a skeleton; optionally write `ANAS_WORKSPACE` into your shell profile.
5. **Register with the console**: when anasd is installed it offers to register the workspace,
   running `anas console register` through sudo (below).

A path, `-y`, `--json` or a non-terminal stdin skips the guide and keeps the scriptable behaviour
described below.

### Checking the host: `anas doctor`

```bash
anas doctor                                    # check only
anas doctor --install                          # install missing software, join the docker group (Debian, Ubuntu)
anas doctor --install --docker-source docker-ce --chinese-speedup
```

On Debian 13, the setup wizard and `anas doctor --install` explicitly install `docker-cli` alongside the distribution’s Docker Engine so that checks and Compose can run.

Each result is ok, note, warning (needs attention) or error (required software missing).
Automatic installation supports Debian and Ubuntu; elsewhere doctor only checks and says what to
install. `--docker-source` is `distro` (default: `docker.io` and the Compose v2 package, updated
with the system) or `docker-ce` (Docker's repository; ANAS ships and verifies Docker's signing key
and writes `/etc/apt/sources.list.d/docker.sources`). `--chinese-speedup` downloads from
`https://mirrors.tuna.tsinghua.edu.cn`: distribution packages are read through a separate apt
configuration under `/etc/anas/apt-mirror/`, leaving the host's apt sources unchanged, and a
docker-ce source points at TUNA too.

doctor checks whether the account that runs the command (the user behind `sudo`, when run through
it) is in the `docker` group. If not, that is a warning, and the `--install` plan includes
`usermod -aG docker USER`, listed with the other steps and run only after you confirm. Docker group
members are effectively root, which the plan says; the membership applies after logging in again.

With anasd running as root, `install.sh` creates an `anas` group, and doctor and the setup wizard also
check that the owner is in it (check `anas_access`); the fix plan includes `usermod -aG anas USER`. After setup, the console shows a banner with the command while the owner is still outside the group.
Members of the `anas` group can run any anas operation as root through anasd's terminal socket
(`/run/anas/cli/anasd.sock`), which the plan says as well. Terminal `anas` commands
are handed to anasd (see [Command line through anasd](/architecture/cli-via-anasd)): output, confirmation
prompts and exit codes are the same as a direct run. Commands that change the workspace show up in the
console job list as `terminal.command` and queue behind the console's changes; `status`, `deployments`,
`issues` and `plan` only read, so they run at once and leave no job or audit record. Files
created in the workspace therefore all belong to root, and the owner hits no permission errors later.
A workspace not registered with anasd still runs directly as the current user. `-c` and path arguments
must stay inside the workspace; `--root`, `--module-root` and `--cache-dir` need `sudo anas`. When anasd
does not answer, ordinary users' commands are refused and `sudo anas` runs them directly after a notice.
`anas console ping` checks the path: whether anasd answers, whether this account may use it, and which
workspaces are registered. To undo: `sudo gpasswd -d USER anas`.

### Registering with the console: `anas console register`

The console (anasd) shows only the workspaces registered in `/etc/anas/anasd.yml`. When `anas init` runs in a terminal (with or without a path, and without `-y` or `--json`) and anasd is installed, it offers to register before it exits; you can also run:

```bash
sudo anas console register /srv/anas           # the ID defaults to the directory name; use --id to choose
```

It adds the workspace to `anasd.yml` (keeping the file's other content and permissions). When the
workspace is outside `/srv/anas` and `/srv/anas-backups`, it regenerates
`/etc/systemd/system/anasd.service.d/50-anas-workspaces.conf` from every workspace and backup
target in `anasd.yml`: the anasd service runs with `ProtectSystem=strict`, so only listed
directories are writable, and the installer can list only the default paths. Finally it restarts
anasd, which interrupts running console jobs (confirm, or pass `-y`). Registering the same
directory again changes nothing.

### Scripted use

Prepare an external configuration outside the workspace and import it during initialization:

```bash
anas init /srv/anas --config ./anas.yml
```

This creates the layout above and writes a normalized, managed `config.yml` without modifying the
source. Without `--config`, it writes a skeleton instead. For an existing workspace, use
`anas config import ./anas.yml -w /srv/anas`. On Btrfs it makes
`data/` and `userdata/` separate subvolumes. Ordinary snapshots include only
`data/`; backups include `userdata/` by default. Off Btrfs it says which
capabilities will be unavailable (snapshots, data restore, automatic
pre-upgrade snapshots, and per-user Home disk usage limits) and asks before
continuing.

When the external file selects `module_source: cn` and omits `global.chinese_speedup`, managed state
persists `module_source: official-cn` and `global.chinese_speedup: true`, which renders as
`CHINESE_SPEEDUP=true`. An explicit `false` is not overridden.

`init` prints an `export ANAS_WORKSPACE=…` line but does **not** write it
anywhere. To have it written to your shell profile, ask:

```bash
anas init /srv/anas --shell-init write     # idempotent, marked block
anas init /srv/anas --shell-init remove    # take it back out
```

It is opt-in because `ANAS_WORKSPACE` is machine-global: once it is in a
profile it wins from every directory, which reintroduces the "right command,
wrong deployment" mistake that directory-based resolution avoids. It also has
no effect on cron or systemd units.

### Where the module definitions come from

Production installations discover Modules from the OCI catalog selected by `module_source`.
`init --config` bootstraps current packages when no local definitions exist; then resolve the
configuration, dependency closure, and immutable lock with:

```bash
anas module update -w /srv/anas
```

The cache lives under `~/.cache/anas/modules/`. `.anas/module-view.json` points to a view assembled
by OCI/content digest, which plan, lock, render, apply, and config commands use automatically.
Deployments still freeze complete Modules, so start, rollback, and active-deployment recovery do not
depend on Registry or cache availability.

Source development can still override the Registry view:

```bash
export ANAS_MODULE_ROOT=/opt/anas/modules
```

The variable names the bundle directory itself, not its parent. Explicit `--module-root` and
`ANAS_MODULE_ROOT` take priority over the workspace Registry view.

Only some commands need them at all:

| Needs the modules | Does not |
| --- | --- |
| `module update` `plan` `lock` `render` `build` `apply` | `module list/versions/install` `status` `start` `stop` `restart` |
| `config set` `config explain` `config plan` | `deployments` `rollback` `snapshot *` `backup *` |

The split is **changing things versus running things**. A rendered deployment
carries everything it needs to start, which is why a workspace restored onto a
bare machine comes up with no modules anywhere in sight. Rendering a *new* one is
what needs the definitions.

On a new host with a remote lock but an empty cache, run `anas module sync -w /srv/anas`; it restores
only locked digests and never upgrades. `could not locate module bundle directory` now means neither
a local override nor a workspace view is available.

### Bring it up

Import external configuration during initialization, or update managed state with `config import` /
`config set`, then:

```bash
anas module update -w /srv/anas
anas apply -w /srv/anas
```

Without module names, `anas module update` updates modules selected directly in the configuration. If LLNG comes only from `identity.iam.provider`, its locked version stays in place. To update the login page too, explicitly include `modules.llng` in the imported configuration, preserve existing settings, and check version constraints before running the update and deployment steps above.

`module update` is the normal command that may change locked releases; it also freezes capability
bindings and host snapshot policy. Published deployments pull fixed images directly. Source builders
use a local Module override and add `--build --update-lock`.

### Mainland China mirrors

Selecting the CN Module source enables the runtime switch by default:

```yaml
module_source: cn
global:
  # chinese_speedup: true  # inserted when omitted; explicit false opts out
```

It selects the complete CNB runtime image set and mirrors Nextcloud App Store
and runtime GitHub downloads. Source builders additionally set:

```yaml
global:
  chinese_build_speedup: true
```

That switch controls Docker Hub, GHCR, APT, Alpine APK, npm, Go modules, and
build-time GitHub downloads. Changing it requires `anas apply --build`.
Every generated endpoint can still be overridden under `env`. See the
[mainland mirror and CNB distribution design](/developer/china-mainland-build-and-distribution)
for the endpoint table and production publishing model.

When invoking `go run ./cmd/anas` for the first time instead of using a
prebuilt binary, Go has to compile ANAS before ANAS can read its config. Set
`go env -w GOPROXY=https://goproxy.cn,direct` once on that host. Subsequent
module-hook builds inherit the proxy generated by the build switch.

---

## 3. Everyday operation

```bash
anas status                 # what is active, and whether it verified
anas start
anas stop
anas restart
anas deployments list
anas deployments inspect <id>
```

All of these take `-w`, or run from inside the workspace, and none of them needs
the module tree — they read the deployment that was already rendered.

---

## 4. Changing the configuration

Re-import an external YAML file or use the `config` commands; do not edit managed `config.yml`
directly. These commands read the workspace Module view; only source-development overrides need
`ANAS_MODULE_ROOT` (see §2):

```bash
anas config import ./anas.yml -w /srv/anas
anas config set global.timezone Europe/Berlin -w /srv/anas
anas config explain nextcloud.domain_prefix        # what changing it costs
anas config plan -w /srv/anas                      # what the pending edits would do
```

Then apply:

```bash
anas apply -w /srv/anas
```

Each apply produces a **new immutable deployment**; the previous one stays on
disk, which is what makes rollback possible.

Some settings cannot be applied by an ordinary restart because they change
state *inside* a service — a password that lives in the LDAP directory, a
database that has to be migrated. `apply` refuses those with exit 4 and names
the setting. `--allow-risky` proceeds once you have arranged the migration.

Removing a compute consumer (or switching off a capability such as its Actions)
makes `apply` revoke that lease's restricted certificate on Incus, close the
lease network and stop its running instances; the project and instance disks
stay. If the daemon is unreachable and revocation fails, the apply fails and the
previous deployment is restored. Use `--allow-risky` only once you know the
daemon is gone for good; the revocation is then recorded as unconfirmed.

A Module that declares port bindings (a host port forwarded unchanged to an Incus
instance) needs the host to have run `incus.configure`, whose two-step
confirmation approves the usable port range (default 30000-32767). An explicit
host port held by a host process or Docker fails the apply; conflicts, lost port
holds or altered rules that appear while running are recorded as runtime issues:

```bash
anas issues -w /srv/anas        # exits 1 while an error is open, suitable for cron
```

Port bindings carry no ANAS authentication, so the service inside the instance
must authenticate; HTTP publication goes through Traefik and can use ForwardAuth.

---

## 5. When something breaks

This is the one distinction worth learning properly.

| Situation | Command | What happens to data |
| --- | --- | --- |
| A config change broke the service; the data is fine | `anas rollback` | **untouched** |
| The data itself is wrong — a bad upgrade, a bad migration | `anas snapshot restore <id>` | **rewound** |

```bash
anas rollback -w /srv/anas              # back to the previous deployment
anas rollback <deployment-id> -w /srv/anas
```

`rollback` switches the artifact and **never touches data**. That matters
because the common case is "I broke the config" — answering it by rewinding
data would throw away everything written since the last apply.

Rewinding data is only ever `snapshot restore`, which puts config, lock,
secrets, state, artifact and data back to one point in time, together.

### Rollbacks that are refused

A rollback across a module version that rewrote the on-disk format cannot work:
the older code cannot read the newer data. `anas` refuses it outright, with no
`--allow-risky` override, and points at the snapshot to restore instead.

A version change where the module says nothing about its data format is treated
as unknown and blocked, overridable with `--allow-risky`.

---

## 6. Snapshots

A snapshot is **local, instant, and exists so a change can be undone**.
Requires Btrfs.

```bash
anas snapshot create --label "before the upgrade"
anas snapshot list
anas snapshot show <id>
anas snapshot path <id>          # print the read-only data path, to fish one file out
anas snapshot restore <id> -w /srv/anas
anas snapshot verify             # do the recorded snapshots still exist?
```

`verify` is worth running from cron. The usual way a backup fails is that
somebody deleted the underlying subvolume by hand and nothing noticed until the
day it was needed.

### Automatic snapshots

If `rollback.snapshot.backend` is omitted, `anas lock` checks the workspace. A
Btrfs workspace whose `data/` is a subvolume locks `backend: btrfs` and
`keep_auto: 5`; any other workspace locks `backend: none`. That decision stays
fixed until the next explicit lock update.

`apply` takes one by itself before a change that cannot be undone:

- a module upgrade that crosses a version the module declared as rewriting data
- a setting whose effect is `data_migrate` or `credential_rotate`

Routine applies do **not** snapshot. Doing so would fill the retention slots
with ordinary config edits and evict the one that mattered.

```bash
anas apply --snapshot        # force one anyway
anas apply --no-snapshot -y  # skip it; -y required, this discards the only way back
```

### Retention

The locked `keep_auto` default is 5. An explicit
`rollback.snapshot.keep_auto` overrides it on the next lock update. Manual and
pinned snapshots are neither counted nor collected.

```bash
anas snapshot pin <id>
anas snapshot prune --dry-run    # always look first
anas snapshot prune --keep 3
```

---

## 7. Backup and disaster recovery

A backup is **a snapshot sent somewhere else**, so it survives the disk.

Ask what this host can actually do before planning around it:

```bash
anas backup capabilities --to /mnt/backup
```

It reports each of the four modes and, for the ones that cannot run, an
enumerated reason — the remedy for "wrong filesystem" is not the remedy for
"cannot read the data".

| Mode | Needs | Notes |
| --- | --- | --- |
| `snapshot` | destination on the same Btrfs filesystem | fastest, but the copy is on the disk you are protecting against — never recommended |
| `send` | both sides Btrfs, **root** | supports incremental with `--parent` |
| `send-file` | source Btrfs, **root** | a stream file; restores only onto Btrfs |
| `copy` | destination writable, **all data readable** | works anywhere; the only mode off Btrfs |

```bash
anas backup plan --to /mnt/backup          # what it would do, without doing it
anas backup create --to /mnt/backup
anas backup list   --to /mnt/backup
anas backup verify --to /mnt/backup        # cron this too
```

Containers stop only while the snapshot is taken, then start again before the
transfer runs. Downtime is therefore set by how long a snapshot takes — seconds
— not by how much data there is. If a backup fails part way, the services are
started again; that compensation also survives the process being killed.

Several workspaces or hosts can back up to the same destination at once. When
`create` starts it cleans up only interrupted products proven abandoned, and never
touches a temporary directory someone else is still writing; hosts sharing a
destination need roughly synchronised clocks. The rules are in the
[backup contract](/en/reference/contracts/backup).

### Restoring onto a fresh machine

```bash
anas init /srv/anas                 # the workspace must exist first
anas backup restore --from /mnt/backup -w /srv/anas
```

Confirmation includes applying the restored configuration and starting services. Make the matching module packages and runtime images available on the target. For per-user applications, register the target workspace and dedicated controller grants before restoring. See [backup and restore](backup-and-restore.md).

---

## 8. What needs root, and why

`anas` runs as an ordinary user. The guided `anas init` and `anas doctor --install` call sudo
only after you confirm, and only to install software, create the workspace directory under a
root-owned parent and register it with anasd; they list what will run first. Beyond that, three
operations do not work without root, and it says so rather than escalating by itself:

| Operation | Why |
| --- | --- |
| Reclaiming a snapshot (`delete`, `prune`) | `btrfs subvolume delete` needs `CAP_SYS_ADMIN` unless the filesystem was mounted `user_subvol_rm_allowed` |
| `send` / `send-file` backups | `btrfs send` needs root |
| `copy` backups of a deployment that has run | containers write their data as root; an unprivileged reader cannot read it |

The root cause of the first and third is the same: **container data is
root-owned**, so reclaiming or reading a copy of it needs privilege whether or
not snapshots are involved.

The practical answer is a systemd timer running the scheduled operations as
root — they were going to be scheduled anyway:

```ini
# anas-prune.service / anas-backup.service, driven by matching .timer units
ExecStart=/usr/local/bin/anas snapshot prune -w /srv/anas -y
ExecStart=/usr/local/bin/anas backup create -w /srv/anas --to /mnt/backup -y
```

Mounting with `user_subvol_rm_allowed` also works, but it applies to the whole
filesystem and cannot be narrowed to one subvolume, so it is documented as an
option rather than a requirement.

---

## 9. Without Btrfs

Everything works except the snapshot-dependent parts:

- no `snapshot` commands, and no automatic pre-upgrade snapshot
- no `rollback` protection from data restore — `rollback` itself still works
- backups run in `copy` mode only, which needs privilege once services have run
- no disk usage limits for each user's Home or the shared directory

`anas init` says this at the point where you can still choose a different disk.

### Disk usage limits for each user's Home

On Btrfs, Samba FS makes each user's Home and the shared directory separate subvolumes, and an administrator sets a limit for each person (and the shared directory) in the portal. Usage limits start off; an administrator turns them on or off under "Disk usage limits" on the portal's Users page:

- On enables Btrfs quota accounting (`btrfs quota enable`). With a lot of existing data the first count takes a while; recorded limits take effect once it finishes.
- Off is `btrfs quota disable`: every limit stops at once and usage is no longer counted. Core keeps the recorded limits and they come back when limits are turned on again. Quota accounting applies to the whole filesystem and adds a little write overhead.

The portal reads and writes usage and limits through Core's service API. root has to set this up once on the host; until then the page only says storage usage is unavailable:

1. In `/etc/anas/anasd.yml`, turn on `host_actions`, register `runtime_file_access_root: <workspace>/userdata` for the workspace, and register the portal client with the `userdata.limits.read` and `userdata.limits.write` grants (resource `userdata` only) as described in [Service API](/en/architecture/service-api). Restart anasd.
2. Run `sudo /usr/local/lib/anas/anas-hostd --runtime-write-profile`, review the output, save it as a drop-in under `/etc/systemd/system/anas-hostd@.service.d/`, and run `systemctl daemon-reload`. Turning quotas on or off and writing a limit need write access to `<workspace>/userdata`, which the host action service does not have by default.
3. Set the portal's `service_api_url`, `service_api_workspace` and `service_api_credentials_dir`, then apply. The portal server must resolve anasd's name and verify its certificate with the deployment CA.

Once on:

- The portal's Account page shows a person's own usage and limit. Administrators change a person's limit on the user's detail page and the shared directory's limit on the user list. 0 means no limit; a limit cannot be below current usage.
- The kernel enforces the limit: writes through SMB or any module report the disk as full.
- Moving a file within one's own Home is instant; moving it to the shared directory crosses subvolumes, so Samba clones it and the usage counts against the shared directory.
- Snapshots and backups save each of these subvolumes separately. After a restore the limits must take effect again: the portal shows "The configured limit is not in effect", and an administrator saves it once more.

---

## 10. Scripting

Every command accepts `--json`:

- exactly one JSON document on stdout, parseable without filtering
- progress, warnings and logs on stderr as JSON Lines
- an exit code from a fixed table

| Code | Meaning |
| --- | --- |
| 0 | success |
| 1 | the work started and failed |
| 2 | the command line was wrong |
| 3 | a confirmation is required and cannot be obtained |
| 4 | the machine is not in a state where this can run |

`code` and `reason` fields are fixed enumerations. `message` is for humans —
do not parse it. Without `--json` the output is prose and is not a contract.

Non-interactive callers should pass `-y` where a confirmation would be
required; without it, and with no terminal, a command fails immediately at exit
3 rather than blocking on input nobody is there to give.

Full details are in the [CLI JSON contracts](/reference/contracts/).

---

## 11. Common messages

**`… is not a workspace: no .anas/ directory`** — you are outside a workspace.
Pass `-w`, or `cd` into one, or `anas init`.

**`could not locate module bundle directory`** — the command needs the module
definitions, but this workspace has no remote Module view. Run
`anas module sync -w WORKSPACE` when a remote lock already exists, or
`anas module update -w WORKSPACE` for first resolution or an intentional upgrade. For source
development, `ANAS_MODULE_ROOT` must name `modules` itself rather than its parent; see §2.

**`anas rollback requires an explicit -w`** — by design; see §1.

**`no backup mode can run against …`** — run `anas backup capabilities --to …`,
which names the reason for each mode.

**`left …/.tmp-… in place: it has no owner.yml`** — an interrupted product left
by a release that predates ownership records, or one such release writing it right
now. Once no backup is writing to that destination, remove it by hand; delete any
received subvolume inside with `btrfs subvolume delete` first.

**`… is no longer the directory this backup was writing`** (`backup_temp_lost`) —
the temporary directory was taken away during the transfer: by an older release's
`create`, by a cleanup on another host after 30 minutes without a heartbeat, or by
hand. Nothing was published; run it again, and check the clocks of the hosts
sharing the destination if it keeps happening.

**`cannot delete Btrfs subvolume …: needs CAP_SYS_ADMIN`** — snapshot
reclamation; see §8.

**`crosses data-breaking version …`** — the rollback you asked for cannot work;
restore a snapshot instead. See §5.
