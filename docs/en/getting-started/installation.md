# Installation and requirements

## Host requirements

ANAS targets Linux hosts. Running services requires Docker Engine and Docker Compose v2. Btrfs is recommended for the workspace; other filesystems work, but cannot provide the Btrfs-backed local snapshot capability.

You also need:

- host permissions to create the workspace, data directories, and container networks;
- network access to the selected module images and package sources;
- durable storage for all services;
- control of DNS and the necessary DNS API credentials when using domains and HTTPS.

## One-line Core installation

The installer currently supports Linux only and detects `x86_64`/`amd64` and
`aarch64`/`arm64`. It downloads the matching static binary, verifies it against the Release
`SHA256SUMS`, then runs the downloaded CLI and requires its reported version to match the Release tag
before replacing an existing installation or writing source preferences. It installs
`/usr/local/bin/anas` and `/usr/local/bin/anasd`. The default installation also creates the root-owned
`/etc/anas/anasd.yml` (`0600`), installs `anasd.service`, and starts it. Consequently, service
installation explicitly invokes `sudo` even when the binary directory itself is writable; the
service configuration, unit, and root daemon identity require that boundary.

Install from GitHub and keep GitHub/GHCR as the default distribution source:

```bash
curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/anas-project/ANAS/master/install.sh | sh
```

Install from the CN source, backed by CNB, and keep it as the default distribution source:

```bash
curl --proto '=https' --tlsv1.2 -fsSL https://cnb.cool/anas.dev/ANAS/-/git/raw/master/install.sh | sh -s -- --source cn
```

CNB Release attachments are byte-for-byte mirrors of the GitHub Release and are SHA-256 verified;
they are not rebuilt on CNB. The installer resolves the current stable tag through the public
`/-/releases/latest` redirect.

The installer records the choice in `${XDG_CONFIG_HOME:-$HOME/.config}/anas/source`. A CNB install
stores `official-cn`. A later `anas init`, or `anas config import` whose external file omits
`module_source`, persists:

```yaml
module_source: official-cn
global:
  chinese_speedup: true
```

Modules then come from CNB, Compose receives
`ANAS_IMAGE_REGISTRY=docker.cnb.cool/anas.dev/anas`, and runtime downloads use the mainland-China
mirrors. Once a workspace is initialized, its own `config.yml` retains the source, so moving the
workspace or changing the installer preference cannot silently change an existing deployment. An
explicit `module_source` in the external configuration always wins.

The initial service configuration uses `lan`, management port `8080`, `/var/lib/anas/console`, and an
empty workspace registry. Set `ANAS_MANAGEMENT_PORT` during the first installation to select another
port. Running the same installer upgrades the CLI, daemon, and unit without replacing an existing
service configuration. If the console already has its local administrator, sign in as usual after an
upgrade; no one-time token is needed.

After installation, create the first workspace in one of two ways:

- **In the console**: create a one-time token with `sudo anas console token`, open the management
  port in a browser and enter the token. The console walks you through checking the server,
  installing missing software, and creating and registering the workspace; see
  [First-time setup in the console](../guide/usage.md#first-time-setup-in-the-console).
- **In a terminal**: run `anas init`; see [Guided setup](../guide/usage.md#guided-setup).

Console setup is on by default. Set `ANAS_WEB_SETUP=0` during installation to switch it off; later
upgrades keep that choice until `ANAS_WEB_SETUP=1` turns it back on. The installer records the user
who ran `sudo` as the default workspace owner; a direct root installation has none, and the owner is
chosen in the console. While the service configuration is still the packaged one (no workspace and no
`host_actions` line), the installer adds `host_actions: true`, because console setup runs through the
host action channel. A console running as a non-root account (`ANAS_RUNTIME_SERVICE_USER`) cannot run
setup.

To avoid `sudo`, install into a writable directory already present in `PATH`. A custom install
directory installs the binaries without creating a systemd service by default:

```bash
curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/anas-project/ANAS/master/install.sh | sh -s -- --install-dir "$HOME/.local/bin"
```

The default service installation always installs both privileged parts: `anas-helper`, which holds
only `CAP_NET_ADMIN` and sets up the host LAN bridge, and the host-action service `anas-hostd`.
Features that depend on either one cannot work without it, so when the release archive lacks either
binary or the host has no `setcap`, a service installation stops before changing any file and the
installed version stays as it was. A normal upgrade that passes these checks still replaces binaries
and units and keeps only the service configuration. A custom install directory or `--no-service` does not install `anas-hostd`; features that
need it report which part is missing when they are used.

The script requires `curl`, `tar`, `install`, and either `sha256sum` or `shasum`; default service
installation also requires `systemctl` and `setcap` (`libcap2-bin` on Debian/Ubuntu). Automation can set `ANAS_INSTALL_SOURCE=github|cn`,
`ANAS_INSTALL_DIR`, and `ANAS_MANAGEMENT_PORT`; the CLI also accepts a temporary
`ANAS_DEFAULT_SOURCE=official|official-cn` override.

Uninstalling stops and disables the service and removes the Core binaries and unit while preserving
workspaces, console state, and service configuration:

```bash
curl --proto '=https' --tlsv1.2 -fsSL https://raw.githubusercontent.com/anas-project/ANAS/master/install.sh | sh -s -- --uninstall
```

Add `--purge` to remove `/etc/anas/anasd.yml` and the current user's source preference. Even purge
does not remove workspaces or control-plane state under `/var/lib/anas`.

## Host-action channel development status

The development release and installer include same-release `anas-hostd`, fixed socket/service units,
and root-owned installation policy. Incus serves the control connection directly on the control bridge
gateway, so there is no separate relay; upgrades remove the relay unit and binary older releases left.
By default, `anasd` remains root/root with its existing TLS and state-file permissions; no ownership migration or
Docker-group membership is required. `host_actions` defaults to false.
Plan/confirmation/execution entries are implemented, but real Linux/systemd/Incus installation, upgrade
and removal have not passed native acceptance. This is not a production-enablement runbook. See the
[host-action design](/architecture/host-action-channel).

Upgrade or removal refuses to overwrite programs while a host action is active rather than interrupting
a package operation. Approval consumption survives daemon restarts within the same boot; workspace and
control-state retention are unchanged. The control-network `gw_priority` declaration requires Compose
**2.33.1 or newer** and keeps the consumer's business network as its default gateway.

The development source also wires a limited non-root profile. Set
`ANAS_RUNTIME_SERVICE_USER` during installation to select an existing dedicated
non-root account. It can only invoke runtime limits for registered workspaces it
owns and query its own runtime results; Incus actions remain root-only. The
installer neither creates accounts nor adds Docker groups. The v4 policy and
service configuration are root:primary-group 0640, the socket is root:primary-group
0660, and kernel authentication matches both UID and primary GID. Upgrades retain
enrollment when the variable is omitted and refuse identity changes or implicit
recursive migration of nonempty state. Existing `console_store` must match the
installer setting; state migration requires offline preparation. Service installs
also use system `id`, `stat` and `find`, with no new service or third-party
dependency. Installed upgrade acceptance and complete Gopeed startup enforcement
remain pending; this profile is not an accepted download service.

## Select a Module source

```yaml
module_source: official       # GHCR primary, CNB fallback
# module_source: cn           # CNB primary, GHCR fallback
```

`cn` normalizes to `official-cn`. Unless explicitly disabled, it also persists
`global.chinese_speedup: true`, keeping Module, runtime-image, and runtime-download traffic on the
mainland China distribution path. Set `global.chinese_speedup: false` to opt out of those runtime
defaults while keeping CNB as the Module source.

Import the external configuration as part of first initialization:

```bash
anas init /srv/anas --config ./anas.yml
```

The default is persisted in the newly generated `/srv/anas/config.yml` and renders as
`CHINESE_SPEEDUP=true`; the external `anas.yml` remains unchanged. Use
`anas config import ./anas.yml -w /srv/anas` for the same normalization in an existing workspace.

The CLI reads the OCI catalog and standard repository tag list, then installs an exact release into
the user content-addressed cache. `config.lock.yml` records the OCI manifest, unpacked-content, and
installed-tree digests, so ordinary sync/apply never follows a moved tag.

## Module installation and cache

Core releases contain the CLI, the daemon with its embedded management UI, the narrow helper, a
service-configuration example, and a systemd unit, but no Module bundle. During first initialization, ANAS bootstraps Module packages
from the configured source when no local bundles are available, then resolves the deployment lock:

```bash
anas init /srv/anas --config ./anas.yml
anas module update -w /srv/anas
```

Discovery and explicit prefetch commands are:

```bash
anas module list --source cn
anas module versions nextcloud --source cn
anas module install nextcloud@34.0.2-r4 --source cn
```

On recovery or a new host, `anas module sync -w /srv/anas` restores missing packages strictly from
the existing lock without upgrading. The default cache is `~/.cache/anas/modules/`; override it with
`ANAS_MODULE_CACHE`. Basic private-registry credentials are read from Docker `config.json`, while
public GHCR/CNB access follows the standard Bearer challenge.

`--module-root` and `ANAS_MODULE_ROOT` remain the highest-priority local-development overrides. A
source checkout can continue to use its adjacent `modules/` and `contracts/` trees directly.

Running from source requires the Go toolchain declared by the repository:

```bash
go run ./cmd/anas --help
```

## Verify dependencies

```bash
docker version
docker compose version
anas --help
anas version
```

## Record the management-console entries

`anasd` in `lan` mode binds every IPv4/IPv6 interface. Initial setup is intentionally reachable over plaintext HTTP from another device on the network; this bootstrap window **has no confidentiality and does not resist an active attacker**. Administrators own host firewall and interface isolation. If that boundary is unacceptable, use `loopback` with `ssh -L`, or first generate temporary TLS on the NAS with `sudo anas console tls --self-signed`.

As soon as the service configuration is installed and `anasd` starts, record both entry points:

```bash
sudo anas console status
```

- `Direct recovery (local owner)` is the IAM-independent recovery entry and belongs in the operations record.
- `Traefik / OIDC` is the normal management entry after the trusted proxy is enabled; it is omitted when unconfigured.

The proxy entry never publishes a local-account sign-in link. During an IAM outage, use the recorded direct address with the local administrator. See [`anasd` service configuration](../reference/anasd-service-configuration.md) for the complete fields and mTLS setup.

Then continue with the [first deployment](quick-start.md).
