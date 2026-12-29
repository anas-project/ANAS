#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fixture="$(mktemp -d)"
fixture="$(cd "$fixture" && pwd -P)"
trap 'rm -rf "$fixture"' EXIT

release_root="$fixture/releases"
legacy_release_root="$fixture/releases-legacy"
mkdir -p "$release_root" "$legacy_release_root" "$fixture/package/anas_linux_amd64" "$fixture/package/anas_linux_arm64" "$fixture/bin"
release_commit=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
for arch in amd64 arm64; do
  binary="$fixture/package/anas_linux_${arch}/anas"
  printf '#!/usr/bin/env sh\nprintf "anas 0.1.0 (commit fixture-%s, built fixture)\\n"\n' "$arch" >"$binary"
  chmod 0755 "$binary"
  printf '#!/usr/bin/env sh\nexit 0\n' >"$fixture/package/anas_linux_${arch}/anasd"
  chmod 0755 "$fixture/package/anas_linux_${arch}/anasd"
  printf '#!/usr/bin/env sh\n[ "${1:-}" = --version ] && { printf '"'"'{"version":"0.1.0","commit":"%s"}\\n'"'"'; exit 0; }\nexit 0\n' "$release_commit" >"$fixture/package/anas_linux_${arch}/anas-hostd"
  chmod 0755 "$fixture/package/anas_linux_${arch}/anas-hostd"
  cp "$repo_root/packaging/systemd/anasd.service" "$fixture/package/anas_linux_${arch}/anasd.service"
  cp "$repo_root/packaging/anasd/anasd.yml" "$fixture/package/anas_linux_${arch}/anasd.yml"
  cp "$repo_root/packaging/systemd/anas-hostd.socket" "$fixture/package/anas_linux_${arch}/anas-hostd.socket"
  cp "$repo_root/packaging/systemd/anas-hostd@.service" "$fixture/package/anas_linux_${arch}/anas-hostd@.service"
  printf '{\n  "api_version": "anas.release/v1",\n  "version": "0.1.0",\n  "commit": "%s",\n  "build_date": "2026-09-19T00:00:00Z",\n  "os": "linux",\n  "architecture": "%s"\n}\n' "$release_commit" "$arch" >"$fixture/package/anas_linux_${arch}/release.json"
  tar -C "$fixture/package" -czf "$release_root/anas_linux_${arch}.tar.gz" "anas_linux_${arch}"
done
(
  cd "$release_root"
  sha256sum anas_linux_*.tar.gz >SHA256SUMS
)

# A service install requires anas-helper (HOSTACT-R-017). The CLI-only
# fixtures above leave it out, so that no --no-service run reaches for sudo.
service_release_root="$fixture/releases-service"
mkdir -p "$service_release_root" "$fixture/package-service"
cp -R "$fixture/package/anas_linux_amd64" "$fixture/package-service/"
printf '#!/usr/bin/env sh\nexit 0\n' >"$fixture/package-service/anas_linux_amd64/anas-helper"
chmod 0755 "$fixture/package-service/anas_linux_amd64/anas-helper"
tar -C "$fixture/package-service" -czf "$service_release_root/anas_linux_amd64.tar.gz" anas_linux_amd64
(
  cd "$service_release_root"
  sha256sum anas_linux_amd64.tar.gz >SHA256SUMS
)

mkdir -p "$fixture/package/anas_0.1.0_linux_amd64"
cp "$fixture/package/anas_linux_amd64/anas" "$fixture/package/anas_0.1.0_linux_amd64/anas"
tar -C "$fixture/package" -czf "$legacy_release_root/anas_0.1.0_linux_amd64.tar.gz" "anas_0.1.0_linux_amd64"
(
  cd "$legacy_release_root"
  sha256sum anas_0.1.0_linux_amd64.tar.gz >SHA256SUMS
)

cat >"$fixture/bin/uname" <<'EOF'
#!/usr/bin/env sh
case "$1" in
  -s) printf 'Linux\n' ;;
  -m) printf '%s\n' "$ANAS_INSTALL_FIXTURE_ARCH" ;;
  *) exit 2 ;;
esac
EOF
cat >"$fixture/bin/curl" <<'EOF'
#!/usr/bin/env sh
set -eu
output=
url=
write_format=
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o)
      output="$2"
      shift 2
      ;;
    -w)
      write_format="$2"
      shift 2
      ;;
    --proto|--retry)
      shift 2
      ;;
    --tlsv1.2|-fsSL)
      shift
      ;;
    *)
      url="$1"
      shift
      ;;
  esac
done
[ -n "$write_format" ] && {
  case "$ANAS_INSTALL_SOURCE:$url" in
    github:https://github.com/anas-project/ANAS/releases/latest) ;;
    cn:https://cnb.cool/anas.dev/ANAS/-/releases/latest) ;;
    *) echo "unexpected latest release URL: $url" >&2; exit 1 ;;
  esac
  printf 'https://fixture.invalid/releases/tag/v0.1.0'
  exit 0
}
[ -n "$output" ] && [ -n "$url" ]
cp "$ANAS_INSTALL_FIXTURE_RELEASE/${url##*/}" "$output"
EOF
chmod 0755 "$fixture/bin/uname" "$fixture/bin/curl"

run_install() {
  local source="$1" machine="$2" expected_source="$3" release="$4" label="$5"
  local target="$fixture/install-${label}-${machine}"
  local preference="$fixture/config-${label}-${machine}/source"
  local temp_root="$fixture/tmp ${label} ${machine}"
  mkdir -p "$target" "$temp_root"
  PATH="$fixture/bin:$PATH" \
    TMPDIR="$temp_root" \
    ANAS_INSTALL_FIXTURE_ARCH="$machine" \
    ANAS_INSTALL_FIXTURE_RELEASE="$release" \
    ANAS_INSTALL_SOURCE="$source" \
    ANAS_INSTALL_DIR="$target" \
    ANAS_INSTALL_SERVICE=0 \
    ANAS_SOURCE_CONFIG="$preference" \
    sh "$repo_root/install.sh" >/dev/null
  [[ -x "$target/anas" ]]
  if [[ "$label" != github-legacy ]]; then
    [[ -x "$target/anasd" ]]
  fi
  [[ "$(cat "$preference")" == "$expected_source" ]]
}

run_install github x86_64 official "$release_root" github
run_install cn aarch64 official-cn "$release_root" cn
run_install github x86_64 official "$legacy_release_root" github-legacy

bad_release_root="$fixture/releases-bad-version"
mkdir -p "$bad_release_root" "$fixture/package-bad/anas_linux_amd64"
printf '#!/usr/bin/env sh\nprintf "anas 9.9.9 (commit wrong, built wrong)\\n"\n' >"$fixture/package-bad/anas_linux_amd64/anas"
chmod 0755 "$fixture/package-bad/anas_linux_amd64/anas"
tar -C "$fixture/package-bad" -czf "$bad_release_root/anas_linux_amd64.tar.gz" anas_linux_amd64
(
  cd "$bad_release_root"
  sha256sum anas_linux_amd64.tar.gz >SHA256SUMS
)
bad_target="$fixture/install-bad-version"
bad_preference="$fixture/config-bad-version/source"
mkdir -p "$bad_target" "$(dirname "$bad_preference")"
printf 'existing installation\n' >"$bad_target/anas"
printf 'existing-source\n' >"$bad_preference"
if PATH="$fixture/bin:$PATH" \
  ANAS_INSTALL_FIXTURE_ARCH=x86_64 \
  ANAS_INSTALL_FIXTURE_RELEASE="$bad_release_root" \
  ANAS_INSTALL_SOURCE=github \
  ANAS_INSTALL_DIR="$bad_target" \
  ANAS_SOURCE_CONFIG="$bad_preference" \
  sh "$repo_root/install.sh" >/dev/null 2>&1; then
  echo "installer accepted a binary whose version disagrees with the release tag" >&2
  exit 1
fi

# A current archive installs, upgrades, and uninstalls the daemon, service
# configuration, systemd unit, and selected management port. A fake systemctl
# makes this contract test deterministic and unprivileged; the server e2e runs
# the same flow against real systemd as root.
cat >"$fixture/bin/id" <<'EOF'
#!/usr/bin/env sh
case "${1:-}:${2:-}" in
  -u:) printf '0\n' ;;
  -u:anas-runtime-fixture|-u:12345) printf '12345\n' ;;
  -g:anas-runtime-fixture|-g:12345) printf '12346\n' ;;
  -u:root) printf '0\n' ;;
  -u:nan) printf '1000\n' ;;
  -g:root) printf '0\n' ;;
  *) exit 2 ;;
esac
EOF
cat >"$fixture/bin/chown" <<'EOF'
#!/usr/bin/env sh
exit 0
EOF
cat >"$fixture/bin/systemctl" <<'EOF'
#!/usr/bin/env sh
printf '%s\n' "$*" >>"$ANAS_INSTALL_SYSTEMCTL_LOG"
if [ "$1" = list-units ] && [ -n "${ANAS_FIXTURE_ACTIVE_HOST_ACTION:-}" ]; then
  printf '%s loaded active running fixture\n' "$ANAS_FIXTURE_ACTIVE_HOST_ACTION"
fi
if [ "$1" = stop ] && [ "${ANAS_FIXTURE_STOP_FAILURE:-}" = "$2" ]; then exit 2; fi
EOF
cat >"$fixture/bin/setcap" <<'EOF'
#!/usr/bin/env sh
printf 'setcap %s\n' "$*" >>"${ANAS_INSTALL_SYSTEMCTL_LOG:-/dev/null}"
EOF
cat >"$fixture/bin/groupadd" <<'EOF'
#!/usr/bin/env sh
printf 'groupadd %s\n' "$*" >>"${ANAS_INSTALL_SYSTEMCTL_LOG:-/dev/null}"
EOF
chmod 0755 "$fixture/bin/id" "$fixture/bin/chown" "$fixture/bin/systemctl" "$fixture/bin/setcap" "$fixture/bin/groupadd"

# A service install that would end up without anasd, anas-helper, anas-hostd or
# the means to grant the helper its capability is refused before any installed
# file is replaced.
refuse_service_install() {
  local label="$1" release="$2" setcap="$3" reason="$4"
  local root="$fixture/refused-$label"
  mkdir -p "$root/bin"
  printf 'keep-existing\n' >"$root/bin/anas"
  if PATH="$fixture/bin:$PATH" \
    ANAS_INSTALL_FIXTURE_ARCH=x86_64 \
    ANAS_INSTALL_FIXTURE_RELEASE="$release" \
    ANAS_INSTALL_SOURCE=github \
    ANAS_INSTALL_DIR="$root/bin" \
    ANAS_INSTALL_SERVICE=1 \
    ANAS_SERVICE_CONFIG="$root/anasd.yml" \
    ANAS_SYSTEMD_UNIT="$root/anasd.service" \
    ANAS_HOSTD_CONFIG="$root/hostd.json" \
    ANAS_HOSTD_SOCKET_UNIT="$root/anas-hostd.socket" \
    ANAS_HOSTD_SERVICE_UNIT="$root/anas-hostd@.service" \
    ANAS_RELAY_SERVICE_UNIT="$root/anas-incus-control-relay.service" \
    ANAS_SYSTEMCTL=systemctl \
    ANAS_SETCAP="$setcap" \
    ANAS_INSTALL_SYSTEMCTL_LOG="$root/systemctl.log" \
    ANAS_CONSOLE_STORE="$root/console" \
    ANAS_HELPER_DIR="$root/helper" \
    ANAS_SOURCE_CONFIG="$root/source" \
    sh "$repo_root/install.sh" >/dev/null 2>&1; then
    echo "installer accepted $reason" >&2
    exit 1
  fi
  grep -qx 'keep-existing' "$root/bin/anas"
  [[ ! -e "$root/bin/anasd" && ! -e "$root/anasd.yml" && ! -e "$root/helper" && ! -e "$root/systemctl.log" ]]
}
refuse_service_install incomplete "$legacy_release_root" setcap "an incomplete service archive"
refuse_service_install no-helper "$release_root" setcap "a service archive without anas-helper"
refuse_service_install no-setcap "$service_release_root" "$fixture/missing-setcap" "a service install without setcap"

service_target="$fixture/service/bin"
service_config="$fixture/service/etc/anasd.yml"
service_unit="$fixture/service/systemd/anasd-fixture.service"
hostd_config="$fixture/service/etc/hostd.json"
hostd_socket_unit="$fixture/service/systemd/anas-hostd-fixture.socket"
hostd_service_unit="$fixture/service/systemd/anas-hostd-fixture@.service"
relay_service_unit="$fixture/service/systemd/anas-incus-control-relay-fixture.service"
console_store="$fixture/service/state/console"
service_preference="$fixture/service/source"
systemctl_log="$fixture/service/systemctl.log"
mkdir -p "$fixture/service/systemd" "$fixture/service/helper"
# A host installed before 2026-09-30 still has the retired control relay.
printf '[Service]\nExecStart=/bin/true\n' >"$relay_service_unit"
printf '#!/usr/bin/env sh\nexit 0\n' >"$fixture/service/helper/anas-incus-control-relay"
service_install() {
  PATH="$fixture/bin:$PATH" \
    ANAS_INSTALL_FIXTURE_ARCH=x86_64 \
    ANAS_INSTALL_FIXTURE_RELEASE="$service_release_root" \
    ANAS_INSTALL_SOURCE=github \
    ANAS_INSTALL_DIR="$service_target" \
    ANAS_INSTALL_SERVICE=1 \
    ANAS_SERVICE_CONFIG="$service_config" \
    ANAS_SYSTEMD_UNIT="$service_unit" \
    ANAS_HOSTD_CONFIG="$hostd_config" \
    ANAS_HOSTD_SOCKET_UNIT="$hostd_socket_unit" \
    ANAS_HOSTD_SERVICE_UNIT="$hostd_service_unit" \
    ANAS_RELAY_SERVICE_UNIT="$relay_service_unit" \
    ANAS_SYSTEMCTL=systemctl \
    ANAS_INSTALL_SYSTEMCTL_LOG="$systemctl_log" \
    ANAS_MANAGEMENT_PORT=7788 \
    ANAS_CONSOLE_STORE="$console_store" \
    ANAS_HELPER_DIR="$fixture/service/helper" \
    ANAS_SOURCE_CONFIG="$service_preference" \
    SUDO_USER="${FIXTURE_SUDO_USER:-}" \
    sh "$repo_root/install.sh" "$@" >"$fixture/service/install.log"
}
FIXTURE_SUDO_USER=nan service_install
grep -Fqx 'Next: open http://<this host>:7788/ and sign in with the one-time token from: sudo anas console token' "$fixture/service/install.log"
[[ -x "$service_target/anas" && -x "$service_target/anasd" && -x "$fixture/service/helper/anas-helper" && -x "$fixture/service/helper/anas-hostd" ]]
[[ ! -e "$relay_service_unit" && ! -e "$fixture/service/helper/anas-incus-control-relay" ]]
grep -qx 'disable --now anas-incus-control-relay-fixture.service' "$systemctl_log"
grep -Fqx "setcap cap_net_admin+ep $fixture/service/helper/anas-helper" "$systemctl_log"
grep -q '^anas:' /etc/group 2>/dev/null || grep -qx 'groupadd --system anas' "$systemctl_log"
[[ "$(stat -c '%a' "$service_config" 2>/dev/null || stat -f '%Lp' "$service_config")" == 600 ]]
[[ "$(stat -c '%a' "$hostd_config" 2>/dev/null || stat -f '%Lp' "$hostd_config")" == 600 ]]
grep -qx 'port: 7788' "$service_config"
grep -Fqx "console_store: $console_store" "$service_config"
grep -Fqx "ExecStart=$service_target/anasd --config $service_config" "$service_unit"
grep -Fqx "ReadWritePaths=-/var/lib/anas -$console_store -/srv/anas -/srv/anas-backups" "$service_unit"
grep -Fqx "CacheDirectory=anas" "$service_unit"
grep -Fqx "Environment=ANAS_MODULE_CACHE=/var/cache/anas/modules" "$service_unit"
# Reboot recovery is installed without restarting Docker.
grep -Fqx "ExecStartPost=-$fixture/service/helper/anas-helper restore-macvlan" "$fixture/service/systemd/docker.service.d/anas-macvlan.conf"
if grep -Eq '^[[:space:]]*(User|Group|AmbientCapabilities)=' "$service_unit"; then
  echo "anasd requires the system manager default identity without ambient capabilities" >&2
  exit 1
fi
grep -qx 'ProtectSystem=strict' "$service_unit"
grep -qx 'RuntimeDirectory=anas/confirmations' "$service_unit"
grep -qx 'RuntimeDirectory=anas/cli' "$service_unit"
grep -qx 'RuntimeDirectoryPreserve=yes' "$service_unit"
grep -qx 'ReadWritePaths=/etc /usr /var /run /tmp -/boot -/opt' "$hostd_service_unit"
grep -qx 'NoNewPrivileges=true' "$hostd_service_unit"
grep -Fqx "ExecStart=$fixture/service/helper/anas-hostd --serve" "$hostd_service_unit"
grep -qx 'SocketUser=root' "$hostd_socket_unit"
grep -qx 'SocketGroup=root' "$hostd_socket_unit"
grep -qx 'SocketMode=0600' "$hostd_socket_unit"
# First-time web setup is on by default; the sudo user is the default owner
# and a fresh configuration without workspaces gets host actions.
setup_policy_prefix='{"schema":"anas.host-action-installation/v3","release":{"version":"0.1.0","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}'
grep -Fqx "$setup_policy_prefix"',"setup":{"enabled":true,"owner_uid":1000,"cli":"'"$service_target/anas"'"}}' "$hostd_config"
grep -qx 'host_actions: true' "$service_config"
# An upgrade without a sudo user keeps the recorded owner; switching setup
# off is kept by later upgrades that do not choose again.
service_install
grep -Fqx "$setup_policy_prefix"',"setup":{"enabled":true,"owner_uid":1000,"cli":"'"$service_target/anas"'"}}' "$hostd_config"
ANAS_WEB_SETUP=0 service_install
grep -Fqx "$setup_policy_prefix"',"setup":{"enabled":false}}' "$hostd_config"
service_install
grep -Fqx "$setup_policy_prefix"',"setup":{"enabled":false}}' "$hostd_config"
[[ "$(grep -c '^host_actions:' "$service_config")" == 1 ]]
ANAS_WEB_SETUP=1 service_install
touch "$console_store/preserve-me"

# Upgrade must replace binaries/unit but preserve the administrator's config.
printf '# preserve-running-version\n' >>"$service_target/anas"
export ANAS_FIXTURE_ACTIVE_HOST_ACTION=anas-hostd-fixture@1.service
if service_install 2>/dev/null; then echo 'upgrade overwrote an active host invocation' >&2; exit 1; fi
if service_install --uninstall 2>/dev/null; then echo 'uninstall stopped an active host invocation' >&2; exit 1; fi
grep -qx '# preserve-running-version' "$service_target/anas"
[[ -e "$service_unit" && -e "$hostd_service_unit" && -e "$hostd_config" ]]
unset ANAS_FIXTURE_ACTIVE_HOST_ACTION
export ANAS_FIXTURE_STOP_FAILURE=anas-hostd-fixture.socket
if service_install 2>/dev/null; then echo 'upgrade ignored a failed socket stop' >&2; exit 1; fi
grep -qx '# preserve-running-version' "$service_target/anas"
unset ANAS_FIXTURE_STOP_FAILURE
sed -i.bak 's/^port: 7788$/port: 7789/' "$service_config"
rm -f "$service_config.bak"
# The closing message follows the configured port and the console state.
printf '{\n  "api_version": "anas.console-state/v1",\n  "state": "enrollment"\n}\n' >"$console_store/capability-state.json"
service_install
grep -qx 'port: 7789' "$service_config"
grep -Fq 'Next: open http://<this host>:7789/' "$fixture/service/install.log"
printf '{\n  "api_version": "anas.console-state/v1",\n  "state": "full"\n}\n' >"$console_store/capability-state.json"
service_install
grep -Fqx 'The console was upgraded and is already set up. Sign in as usual at its existing address.' "$fixture/service/install.log"
if grep -q 'console token' "$fixture/service/install.log"; then echo 'upgrade of a set-up console suggested a token' >&2; exit 1; fi
printf '{"Workspace":{"ID":"main"},"Domain":"home.example.test"}\n' >"$console_store/gopeed-bootstrap.json"
service_install
grep -Fqx 'The console was upgraded and is already set up. Sign in as usual at https://anas.home.example.test:7789/' "$fixture/service/install.log"
rm "$console_store/capability-state.json" "$console_store/gopeed-bootstrap.json"
grep -qx 'daemon-reload' "$systemctl_log"
grep -qx 'enable anas-hostd-fixture.socket' "$systemctl_log"
grep -qx 'restart anas-hostd-fixture.socket' "$systemctl_log"
grep -qx 'enable anasd-fixture.service' "$systemctl_log"
grep -qx 'restart anasd-fixture.service' "$systemctl_log"

service_install --uninstall
[[ ! -e "$fixture/service/systemd/docker.service.d/anas-macvlan.conf" ]]
[[ ! -e "$service_target/anas" && ! -e "$service_target/anasd" && ! -e "$service_unit" && ! -e "$hostd_socket_unit" && ! -e "$hostd_service_unit" && ! -e "$relay_service_unit" && ! -e "$hostd_config" && ! -e "$fixture/service/helper/anas-helper" && ! -e "$fixture/service/helper/anas-hostd" && ! -e "$fixture/service/helper/anas-incus-control-relay" ]]
[[ -e "$service_config" && -e "$console_store/preserve-me" ]]
grep -qx 'disable --now anasd-fixture.service' "$systemctl_log"
grep -qx 'disable --now anas-hostd-fixture.socket' "$systemctl_log"
grep -Fqx 'stop anas-hostd-fixture@*.service' "$systemctl_log"
service_install --uninstall --purge
[[ ! -e "$service_config" && -e "$console_store/preserve-me" ]]
grep -qx 'existing installation' "$bad_target/anas"
grep -qx 'existing-source' "$bad_preference"

# Non-root enrollment renders only a fixed UID/GID runtime profile. Existing
# root data is not recursively reassigned; rejection precedes binary writes.
export ANAS_RUNTIME_SERVICE_USER=anas-runtime-fixture
printf '# preserve-before-enrollment\n' >"$service_target/anas"
if service_install 2>/dev/null; then echo 'nonempty root state migrated implicitly' >&2; exit 1; fi
grep -qx '# preserve-before-enrollment' "$service_target/anas"
rm "$console_store/preserve-me"
# Model privileged ownership metadata without requiring root in this shell
# contract test. Actual SO_PEERCRED and path checks have a Linux native fixture.
real_stat="$(command -v stat)"
export ANAS_FIXTURE_STAT="$real_stat" ANAS_FIXTURE_STATE="$console_store" ANAS_FIXTURE_POLICY="$hostd_config" ANAS_FIXTURE_OWNED="$fixture/runtime-owned"
cat >"$fixture/bin/stat" <<'EOF'
#!/usr/bin/env sh
if [ "${1:-}" = -c ] && [ "${2:-}" = '%u:%g:%a:%h' ]; then
  if [ "$3" = "$ANAS_FIXTURE_POLICY" ]; then printf '0:12346:640:1\n'
  elif [ "$3" = "$ANAS_FIXTURE_STATE" ]; then
    if [ -e "$ANAS_FIXTURE_OWNED" ]; then printf '12345:12346:700:2\n'; else printf '0:0:700:2\n'; fi
  else printf '0:0:755:2\n'; fi
else exec "$ANAS_FIXTURE_STAT" "$@"; fi
EOF
cat >"$fixture/bin/chown" <<'EOF'
#!/usr/bin/env sh
printf 'chown %s\n' "$*" >>"$ANAS_INSTALL_SYSTEMCTL_LOG"
if [ "$1" = 12345:12346 ] && [ "$2" = "$ANAS_FIXTURE_STATE" ]; then touch "$ANAS_FIXTURE_OWNED"; fi
EOF
chmod 0755 "$fixture/bin/stat" "$fixture/bin/chown"
service_install
grep -qx 'User=12345' "$service_unit"
grep -qx 'Group=12346' "$service_unit"
if grep -q '^RuntimeDirectory' "$service_unit"; then echo 'non-root service inherited root confirmation directory' >&2; exit 1; fi
grep -qx 'SocketUser=root' "$hostd_socket_unit"
grep -qx 'SocketGroup=12346' "$hostd_socket_unit"
grep -qx 'SocketMode=0660' "$hostd_socket_unit"
grep -Fq '"runtime_peer":{"uid":12345,"gid":12346}' "$hostd_config"
[[ "$(stat -c '%a' "$hostd_config" 2>/dev/null || stat -f '%Lp' "$hostd_config")" == 640 ]]
[[ "$(stat -c '%a' "$service_config" 2>/dev/null || stat -f '%Lp' "$service_config")" == 640 ]]
touch "$console_store/runtime-preserve"
unset ANAS_RUNTIME_SERVICE_USER
service_install
grep -qx 'User=12345' "$service_unit"
[[ -e "$console_store/runtime-preserve" ]]
export ANAS_RUNTIME_SERVICE_USER=root
if service_install 2>/dev/null; then echo 'runtime identity reverted to root' >&2; exit 1; fi
unset ANAS_RUNTIME_SERVICE_USER
# Corrupt/unsupported enrollment cannot silently fall back to root.
printf '{"schema":"anas.host-action-installation/v99"}' >"$hostd_config"
printf '# preserve-unknown-policy\n' >"$service_target/anas"
if service_install 2>/dev/null; then echo 'unknown policy overwritten' >&2; exit 1; fi
grep -qx '# preserve-unknown-policy' "$service_target/anas"
rm "$fixture/bin/stat"

if PATH="$fixture/bin:$PATH" \
  ANAS_INSTALL_FIXTURE_ARCH=riscv64 \
  ANAS_INSTALL_FIXTURE_RELEASE="$release_root" \
  ANAS_INSTALL_DIR="$fixture/unsupported" \
  ANAS_SOURCE_CONFIG="$fixture/unsupported-source" \
  sh "$repo_root/install.sh" >/dev/null 2>&1; then
  echo "installer accepted an unsupported architecture" >&2
  exit 1
fi

# README.md documents `curl ... | sh`, so a dropped connection hands sh a prefix of
# this file. Every prefix must be inert: main() is invoked only from the last
# line, so no truncation may install a binary, write a source preference, or call
# setcap. Checking every cut point is what keeps a future top-level statement from
# quietly reintroducing the half-installed system.
truncation_root="$fixture/truncation"
mkdir -p "$truncation_root"
total_lines="$(wc -l <"$repo_root/install.sh")"
for (( cut = 1; cut < total_lines; cut++ )); do
  prefix="$truncation_root/install-$cut.sh"
  head -n "$cut" "$repo_root/install.sh" >"$prefix"
  target="$truncation_root/dir-$cut"
  preference="$truncation_root/config-$cut/source"
  mkdir -p "$target"
  PATH="$fixture/bin:$PATH" \
    ANAS_INSTALL_FIXTURE_ARCH=x86_64 \
    ANAS_INSTALL_FIXTURE_RELEASE="$release_root" \
    ANAS_INSTALL_SOURCE=github \
    ANAS_INSTALL_DIR="$target" \
    ANAS_SOURCE_CONFIG="$preference" \
    sh "$prefix" >/dev/null 2>&1 || true
  if [[ -n "$(ls -A "$target")" ]]; then
    echo "install.sh truncated after line $cut installed something into $target" >&2
    exit 1
  fi
  if [[ -e "$preference" ]]; then
    echo "install.sh truncated after line $cut wrote the source preference" >&2
    exit 1
  fi
done

# The guarantee above rests entirely on main being invoked from the final line.
if [[ "$(tail -n 1 "$repo_root/install.sh")" != 'main "$@"' ]]; then
  echo 'install.sh must end with: main "$@"' >&2
  exit 1
fi

sh -n "$repo_root/install.sh"
echo "ANAS installer tests passed"
