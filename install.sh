#!/usr/bin/env sh
set -eu

github_release_root_default="https://github.com/anas-project/ANAS/releases"
cnb_release_root_default="https://cnb.cool/anas.dev/ANAS/-/releases"

usage() {
  cat <<'EOF'
Install, upgrade, or uninstall ANAS Core on Linux.

Usage:
  install.sh [--source github|cn] [--install-dir DIR] [--no-service]
  install.sh --uninstall [--install-dir DIR] [--purge] [--no-service]

Environment:
  ANAS_INSTALL_SOURCE       github (default) or cn
  ANAS_INSTALL_DIR          binary destination (default: /usr/local/bin)
  ANAS_INSTALL_SERVICE      auto (default), 1, or 0
  ANAS_SOURCE_CONFIG        source preference file (default: $XDG_CONFIG_HOME/anas/source)
  ANAS_HELPER_DIR           privileged helper directory (default: /usr/local/lib/anas)
  ANAS_SERVICE_CONFIG       daemon configuration (default: /etc/anas/anasd.yml)
  ANAS_SYSTEMD_UNIT         systemd unit (default: /etc/systemd/system/anasd.service)
  ANAS_HOSTD_CONFIG         host action installation policy (default: /etc/anas/hostd.json)
  ANAS_HOSTD_SOCKET_UNIT    host action socket unit (default: /etc/systemd/system/anas-hostd.socket)
  ANAS_HOSTD_SERVICE_UNIT   host action service template (default: /etc/systemd/system/anas-hostd@.service)
  ANAS_SYSTEMCTL            systemctl executable (default: systemctl)
  ANAS_SETCAP               setcap executable (default: setcap)
  ANAS_MANAGEMENT_PORT      initial management port (default: 8080)
  ANAS_CONSOLE_STORE        initial console state directory (default: /var/lib/anas/console)
  ANAS_RUNTIME_SERVICE_USER existing dedicated non-root account; runtime host actions only
  ANAS_WEB_SETUP            1 or 0: allow first-time setup from the web console (default: keep, else 1)
EOF
}

fail() {
  printf 'anas installer: %s\n' "$*" >&2
  exit 1
}

# Releases before 2026-09-30 shipped a non-root control relay; Incus now
# listens on the control bridge gateway itself. Upgrades and uninstalls remove
# the relay unit and binary those releases left behind.
remove_legacy_relay() {
  if [ -e "$relay_service_unit" ]; then
    command -v "$systemctl_command" >/dev/null 2>&1 || fail "$systemctl_command is required to remove the retired control relay"
    run_as_root "$systemctl_command" disable --now "$relay_service_name" >/dev/null
    run_as_root rm -f "$relay_service_unit"
  fi
  if [ -e "$relay_target" ]; then run_as_root rm -f "$relay_target"; fi
}

run_as_root() {
  if [ "$(id -u)" -eq 0 ]; then
    "$@"
  else
    command -v sudo >/dev/null 2>&1 || fail "root access is required and sudo is unavailable"
    sudo "$@"
  fi
}

validate_service_path() {
  label="$1"
  value="$2"
  case "$value" in
    /*) ;;
    *) fail "$label must be an absolute path" ;;
  esac
  case "$value" in
    *[!A-Za-z0-9_./@-]*) fail "$label contains characters unsupported by the systemd installer" ;;
  esac
}

# No account creation, supplementary group changes, or recursive state chown.
# Existing v4 enrollment is preserved on upgrade. Unknown enrollment is never
# silently replaced with the default root policy.
file_identity() {
  stat -c '%u:%g:%a:%h' "$1" 2>/dev/null || stat -f '%u:%g:%Lp:%l' "$1"
}

validate_runtime_identity() {
  runtime_uid=0
  runtime_gid=0
  policy_mode=0600
  old_runtime_uid=
  old_runtime_gid=
  old_setup_enabled=
  old_setup_owner=
  if [ -e "$hostd_config" ] || [ -L "$hostd_config" ]; then
    [ -f "$hostd_config" ] && [ ! -L "$hostd_config" ] || fail "host policy must be a regular file"
    old_policy="$(run_as_root cat "$hostd_config")"
    # Strictly recognize only installer-produced canonical policies. hostd
    # independently decodes and pins these files before accepting any action.
    old_v3="$(printf '%s' "$old_policy" | sed -n 's/^\({"schema":"anas.host-action-installation\/v3","release":{"version":"[0-9A-Za-z.+-]*","commit":"[0-9a-f]\{40\}"}\(,"setup":{"enabled":[a-z]*\(,"owner_uid":[1-9][0-9]*\)\{0,1\}\(,"cli":"[A-Za-z0-9_.\/@-]*"\)\{0,1\}}\)\{0,1\}}\)$/\1/p')"
    old_setup_enabled="$(printf '%s' "$old_v3" | sed -n 's/.*,"setup":{"enabled":\([a-z]*\).*/\1/p')"
    old_setup_owner="$(printf '%s' "$old_v3" | sed -n 's/.*,"setup":{"enabled":true,"owner_uid":\([0-9]*\).*/\1/p')"
    if [ -z "$old_v3" ]; then
      old_peer="$(printf '%s' "$old_policy" | sed -n 's/^{"schema":"anas.host-action-installation\/v4","release":{"version":"[0-9A-Za-z.+-]*","commit":"[0-9a-f]\{40\}"},"runtime_peer":{"uid":\([1-9][0-9]*\),"gid":\([1-9][0-9]*\)}}$/\1:\2/p')"
      [ -n "$old_peer" ] || fail "unrecognized host policy; installation unchanged"
      old_runtime_uid="${old_peer%:*}"
      old_runtime_gid="${old_peer#*:}"
      [ "${#old_runtime_uid}" -le 10 ] && [ "${#old_runtime_gid}" -le 10 ] &&
        [ "$old_runtime_uid" -lt 4294967295 ] && [ "$old_runtime_gid" -lt 4294967295 ] || fail "invalid enrolled identity"
      [ "$(run_as_root stat -c '%u:%g:%a:%h' "$hostd_config")" = "0:$old_runtime_gid:640:1" ] || fail "untrusted runtime host policy"
      # Check every ancestor: an unprivileged account must not replace policy.
      policy_parent="$(dirname "$hostd_config")"
      while :; do
        [ -d "$policy_parent" ] && [ ! -L "$policy_parent" ] || fail "untrusted host policy ancestor"
        parent_stat="$(file_identity "$policy_parent")"
        parent_uid="${parent_stat%%:*}"
        parent_mode="${parent_stat#*:*:}"; parent_mode="${parent_mode%:*}"
        [ "$parent_uid" = 0 ] && [ "$((0$parent_mode & 0022))" -eq 0 ] || fail "writable host policy ancestor"
        [ "$policy_parent" != / ] || break
        policy_parent="$(dirname "$policy_parent")"
      done
      runtime_uid="$old_runtime_uid"
      runtime_gid="$old_runtime_gid"
    fi
  fi
  if [ -n "${ANAS_RUNTIME_SERVICE_USER:-}" ]; then
    case "$ANAS_RUNTIME_SERVICE_USER" in -*|*[!A-Za-z0-9_-]*|'') fail "invalid runtime service account" ;; esac
    runtime_uid="$(id -u "$ANAS_RUNTIME_SERVICE_USER")" || fail "runtime service account does not exist"
    runtime_gid="$(id -g "$ANAS_RUNTIME_SERVICE_USER")" || fail "runtime service account has no primary group"
  fi
  if [ "$runtime_uid" != 0 ]; then
    case "$runtime_uid:$runtime_gid" in *[!0-9:]*|:*) fail "invalid runtime identity" ;; esac
    [ "${#runtime_uid}" -le 10 ] && [ "${#runtime_gid}" -le 10 ] &&
      [ "$runtime_uid" -gt 0 ] && [ "$runtime_uid" -lt 4294967295 ] &&
      [ "$runtime_gid" -gt 0 ] && [ "$runtime_gid" -lt 4294967295 ] || fail "runtime account must be non-root"
    [ "$(id -u "$runtime_uid")" = "$runtime_uid" ] && [ "$(id -g "$runtime_uid")" = "$runtime_gid" ] || fail "enrolled account or primary group changed"
    [ -z "$old_runtime_uid" ] || { [ "$runtime_uid:$runtime_gid" = "$old_runtime_uid:$old_runtime_gid" ] || fail "runtime account changes require offline migration"; }
    policy_mode=0640
    # Preserve an existing configuration only if its state path is the one we
    # have checked. Do not rewrite an administrator's YAML or guess its owner.
    if [ -e "$service_config" ]; then
      [ ! -L "$service_config" ] || fail "service configuration must not be a symlink"
      configured_store="$(sed -n 's/^console_store: \([A-Za-z0-9_./@-]*\)$/\1/p' "$service_config")"
      [ "$configured_store" = "$console_store" ] || fail "set ANAS_CONSOLE_STORE to the existing configuration path"
    fi
    state_parent="$console_store"
    while [ "$state_parent" != / ]; do
      [ ! -L "$state_parent" ] || fail "console state path must not contain symlinks"
      state_parent="$(dirname "$state_parent")"
    done
    if [ -e "$console_store" ]; then
      [ -d "$console_store" ] || fail "console state must be a directory"
      state_stat="$(file_identity "$console_store")"
      state_owner="${state_stat%:*:*}"
      if [ "$state_owner" != "$runtime_uid:$runtime_gid" ] && [ -n "$(run_as_root find "$console_store" -mindepth 1 -maxdepth 1 -print -quit)" ]; then
        fail "nonempty console state belongs to another identity; offline migration required"
      fi
    fi
  elif [ -n "${ANAS_RUNTIME_SERVICE_USER:-}" ]; then
    fail "runtime service account must be non-root"
  fi
}

# Stop admission before changing a single executable or installation policy.
# A running host operation must drain normally; an upgrade must not kill apt or
# overwrite a binary while its frozen invocation is still being supervised.
quiesce_host_actions() {
  [ "$install_service" -eq 1 ] || return 0
  if [ -e "$hostd_socket_unit" ] || [ -e "$hostd_service_unit" ]; then
    command -v "$systemctl_command" >/dev/null 2>&1 || fail "$systemctl_command is required to inspect host actions"
    active_host_units="$(run_as_root "$systemctl_command" list-units --no-legend --no-pager --state=activating,active,deactivating "$hostd_instance_pattern")" || fail "could not inspect active host actions; installation unchanged"
    [ -z "$active_host_units" ] || fail "a host action is still active; installation unchanged"
    socket_was_active=false
    if run_as_root "$systemctl_command" is-active --quiet "$hostd_socket_name"; then
      socket_was_active=true
    else
      socket_state=$?
      case "$socket_state" in 3|4) ;; *) fail "could not inspect the host action socket" ;; esac
    fi
    run_as_root "$systemctl_command" stop "$hostd_socket_name" >/dev/null
    active_host_units="$(run_as_root "$systemctl_command" list-units --no-legend --no-pager --state=activating,active,deactivating "$hostd_instance_pattern")" || fail "could not confirm host action drain; binaries unchanged"
    if [ -n "$active_host_units" ]; then
      if [ "$socket_was_active" = true ]; then run_as_root "$systemctl_command" start "$hostd_socket_name" >/dev/null; fi
      fail "a host action started during upgrade admission; binaries unchanged"
    fi
    if [ -e "$systemd_unit" ]; then run_as_root "$systemctl_command" stop "$service_name" >/dev/null; fi
    run_as_root "$systemctl_command" stop "$hostd_instance_pattern" >/dev/null
  elif [ -e "$systemd_unit" ]; then
    run_as_root "$systemctl_command" stop "$service_name" >/dev/null
  fi
}

# Everything that touches the system lives in main(), and main runs only from
# the last line. A truncated `curl ... | sh` download is therefore inert.
main() {
  source_name="${ANAS_INSTALL_SOURCE:-github}"
  install_dir="${ANAS_INSTALL_DIR:-/usr/local/bin}"
  install_service="${ANAS_INSTALL_SERVICE:-auto}"
  uninstall=false
  purge=false

  while [ "$#" -gt 0 ]; do
    case "$1" in
      --source)
        [ "$#" -ge 2 ] || fail "--source requires github or cn"
        source_name="$2"
        shift 2
        ;;
      --install-dir)
        [ "$#" -ge 2 ] || fail "--install-dir requires a directory"
        install_dir="$2"
        shift 2
        ;;
      --no-service)
        install_service=0
        shift
        ;;
      --uninstall)
        uninstall=true
        shift
        ;;
      --purge)
        purge=true
        shift
        ;;
      -h|--help)
        usage
        exit 0
        ;;
      *) fail "unknown option: $1" ;;
    esac
  done

  [ "$uninstall" = true ] || [ "$purge" = false ] || fail "--purge requires --uninstall"
  case "$install_service" in
    auto)
      if [ "$install_dir" = /usr/local/bin ]; then install_service=1; else install_service=0; fi
      ;;
    0|1) ;;
    *) fail "ANAS_INSTALL_SERVICE must be auto, 1, or 0" ;;
  esac

  service_config="${ANAS_SERVICE_CONFIG:-/etc/anas/anasd.yml}"
  systemd_unit="${ANAS_SYSTEMD_UNIT:-/etc/systemd/system/anasd.service}"
  hostd_config="${ANAS_HOSTD_CONFIG:-/etc/anas/hostd.json}"
  hostd_socket_unit="${ANAS_HOSTD_SOCKET_UNIT:-/etc/systemd/system/anas-hostd.socket}"
  hostd_service_unit="${ANAS_HOSTD_SERVICE_UNIT:-/etc/systemd/system/anas-hostd@.service}"
  relay_service_unit="${ANAS_RELAY_SERVICE_UNIT:-/etc/systemd/system/anas-incus-control-relay.service}"
  systemctl_command="${ANAS_SYSTEMCTL:-systemctl}"
  setcap_command="${ANAS_SETCAP:-setcap}"
  management_port="${ANAS_MANAGEMENT_PORT:-8080}"
  console_store="${ANAS_CONSOLE_STORE:-/var/lib/anas/console}"
  helper_dir="${ANAS_HELPER_DIR:-/usr/local/lib/anas}"
  install_target="$install_dir/anas"
  daemon_target="$install_dir/anasd"
  helper_target="$helper_dir/anas-helper"
  hostd_target="$helper_dir/anas-hostd"
  relay_target="$helper_dir/anas-incus-control-relay"
  service_name="$(basename "$systemd_unit")"
  hostd_socket_name="$(basename "$hostd_socket_unit")"
  hostd_instance_pattern="${hostd_socket_name%.socket}@*.service"
  relay_service_name="$(basename "$relay_service_unit")"

  if [ -n "${ANAS_SOURCE_CONFIG:-}" ]; then
    source_config="$ANAS_SOURCE_CONFIG"
  else
    config_home="${XDG_CONFIG_HOME:-${HOME:?HOME is required}/.config}"
    source_config="$config_home/anas/source"
  fi

  if [ "$uninstall" = true ]; then
    os_name="$(uname -s)"
    [ "$os_name" = Linux ] || fail "only Linux is currently supported (detected $os_name)"
    quiesce_host_actions
    if [ "$install_service" -eq 1 ] && [ -e "$systemd_unit" ]; then
      command -v "$systemctl_command" >/dev/null 2>&1 || fail "$systemctl_command is required to remove the system service"
      run_as_root "$systemctl_command" disable --now "$service_name" >/dev/null
      run_as_root rm -f "$systemd_unit"
      run_as_root "$systemctl_command" daemon-reload
    fi
    if [ -e "$install_target" ] || [ -e "$daemon_target" ]; then
      run_as_root rm -f "$install_target" "$daemon_target"
    fi
    if [ "$install_service" -eq 1 ]; then
      if [ -e "$hostd_socket_unit" ] || [ -e "$hostd_service_unit" ]; then
        command -v "$systemctl_command" >/dev/null 2>&1 || fail "$systemctl_command is required to remove the host action service"
        run_as_root "$systemctl_command" disable --now "$hostd_socket_name" >/dev/null
        run_as_root "$systemctl_command" stop "$hostd_instance_pattern" >/dev/null
        run_as_root rm -f "$hostd_socket_unit" "$hostd_service_unit"
        run_as_root "$systemctl_command" daemon-reload
      fi
      docker_dropin="$(dirname "$systemd_unit")/docker.service.d/anas-macvlan.conf"
      if [ -e "$docker_dropin" ]; then
        run_as_root rm -f "$docker_dropin"
        run_as_root "$systemctl_command" daemon-reload
      fi
      remove_legacy_relay
      if [ -e "$hostd_config" ]; then run_as_root rm -f "$hostd_config"; fi
      if [ -e "$hostd_target" ]; then run_as_root rm -f "$hostd_target"; fi
      # Releases before 2026-09-30 created this job broker directory.
      if [ -d /run/anas-job-broker ]; then run_as_root rmdir /run/anas-job-broker 2>/dev/null || true; fi
    fi
    if [ -e "$helper_target" ]; then
      run_as_root rm -f "$helper_target"
    fi
    if [ "$purge" = true ]; then
      if [ -e "$service_config" ]; then run_as_root rm -f "$service_config"; fi
      rm -f "$source_config"
    fi
    printf 'Uninstalled ANAS Core. Workspace and console state data were preserved.\n'
    if [ "$purge" = false ] && [ -e "$service_config" ]; then
      printf 'Preserved service configuration %s (use --purge to remove it).\n' "$service_config"
    fi
    exit 0
  fi

  case "$source_name" in
    github) release_root="$github_release_root_default"; runtime_source="official" ;;
    cn) release_root="$cnb_release_root_default"; runtime_source="official-cn" ;;
    *) fail "unsupported source '$source_name' (expected github or cn)" ;;
  esac
  os_name="$(uname -s)"
  case "$os_name" in Linux) ;; *) fail "only Linux is currently supported (detected $os_name)" ;; esac
  machine="$(uname -m)"
  case "$machine" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) fail "unsupported Linux architecture '$machine' (supported: amd64, arm64)" ;;
  esac

  command -v curl >/dev/null 2>&1 || fail "curl is required"
  command -v tar >/dev/null 2>&1 || fail "tar is required"
  command -v install >/dev/null 2>&1 || fail "install is required"
  work_dir="$(mktemp -d 2>/dev/null || mktemp -d -t anas-install)"
  trap 'rm -rf "$work_dir"' EXIT HUP INT TERM
  checksums="$work_dir/SHA256SUMS"
  download() {
    output="$1"
    url="$2"
    curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o "$output" "$url"
  }

  latest_url="${release_root%/}/latest"
  latest_effective_url="$(curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o /dev/null -w '%{url_effective}' "$latest_url")"
  tag="${latest_effective_url##*/}"
  case "$latest_effective_url:$tag" in
    */releases/tag/v*:v[0-9]*.[0-9]*.[0-9]*) ;;
    *) fail "could not resolve the latest $source_name release tag from $latest_effective_url" ;;
  esac
  version="${tag#v}"
  download_root="${release_root%/}/download/$tag"
  printf 'Downloading ANAS %s for linux/%s from %s...\n' "$version" "$arch" "$source_name"
  download "$checksums" "$download_root/SHA256SUMS"

  asset=""
  expected=""
  for candidate in "anas_linux_${arch}.tar.gz" "anas_${version}_linux_${arch}.tar.gz"; do
    candidate_sum="$(awk -v file="$candidate" '$2 == file || $2 == "*" file { print $1; exit }' "$checksums")"
    if [ -n "$candidate_sum" ]; then asset="$candidate"; expected="$candidate_sum"; break; fi
  done
  [ -n "$asset" ] || fail "no linux/$arch archive is listed in SHA256SUMS for $tag"
  archive="$work_dir/$asset"
  download "$archive" "$download_root/$asset"
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$archive" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$archive" | awk '{print $1}')"
  else
    fail "sha256sum or shasum is required to verify the release"
  fi
  [ "$actual" = "$expected" ] || fail "checksum mismatch for $asset"

  mkdir -p "$work_dir/extract"
  archive_dir="${asset%.tar.gz}"
  tar -xzf "$archive" -C "$work_dir/extract" "$archive_dir/anas"
  for optional in anasd anas-helper anasd.service anasd.yml anas-hostd anas-hostd.socket anas-hostd@.service release.json; do
    tar -xzf "$archive" -C "$work_dir/extract" "$archive_dir/$optional" 2>/dev/null || true
  done
  binary="$work_dir/extract/$archive_dir/anas"
  daemon="$work_dir/extract/$archive_dir/anasd"
  helper="$work_dir/extract/$archive_dir/anas-helper"
  packaged_unit="$work_dir/extract/$archive_dir/anasd.service"
  packaged_config="$work_dir/extract/$archive_dir/anasd.yml"
  hostd="$work_dir/extract/$archive_dir/anas-hostd"
  packaged_hostd_socket="$work_dir/extract/$archive_dir/anas-hostd.socket"
  packaged_hostd_service="$work_dir/extract/$archive_dir/anas-hostd@.service"
  release_json="$work_dir/extract/$archive_dir/release.json"
  [ -f "$binary" ] || fail "release archive does not contain anas"
  reported_version_output="$("$binary" version)" || fail "downloaded anas binary could not report its version"
  reported_version="$(printf '%s\n' "$reported_version_output" | awk 'NR == 1 && $1 == "anas" { print $2 }')"
  [ "$reported_version" = "$version" ] || fail "release tag $tag contains anas ${reported_version:-<unknown>}"
  release_commit=""
  if [ -f "$release_json" ]; then
    release_version="$(sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' "$release_json" | head -n 1)"
    release_commit="$(sed -n 's/^[[:space:]]*"commit":[[:space:]]*"\([0-9a-f]\{40\}\)".*/\1/p' "$release_json" | head -n 1)"
    [ "$release_version" = "$version" ] || fail "release.json version does not match $tag"
    [ -n "$release_commit" ] || fail "release.json does not contain a full lowercase commit"
  fi

  # Validate every service input before replacing any installed file. Legacy
  # CLI-only archives remain usable with --no-service, while a service install
  # cannot fail halfway through because one packaged member was absent. A
  # service install always brings both privileged parts: without anas-helper or
  # anas-hostd some features cannot work (HOSTACT-R-017).
  if [ "$install_service" -eq 1 ]; then
    [ -f "$daemon" ] || fail "release archive does not contain anasd"
    [ -f "$helper" ] || fail "release archive does not contain anas-helper"
    [ -f "$hostd" ] || fail "release archive does not contain anas-hostd"
    [ -f "$packaged_unit" ] || fail "release archive does not contain anasd.service"
    [ -f "$packaged_config" ] || fail "release archive does not contain anasd.yml"
    [ -f "$packaged_hostd_socket" ] || fail "release archive does not contain anas-hostd.socket"
    [ -f "$packaged_hostd_service" ] || fail "release archive does not contain anas-hostd@.service"
    [ -f "$release_json" ] || fail "release archive does not contain release.json"
    validate_service_path "ANAS_INSTALL_DIR" "$install_dir"
    validate_service_path "ANAS_SERVICE_CONFIG" "$service_config"
    validate_service_path "ANAS_SYSTEMD_UNIT" "$systemd_unit"
    validate_service_path "ANAS_HOSTD_CONFIG" "$hostd_config"
    validate_service_path "ANAS_HOSTD_SOCKET_UNIT" "$hostd_socket_unit"
    validate_service_path "ANAS_HOSTD_SERVICE_UNIT" "$hostd_service_unit"
    validate_service_path "ANAS_RELAY_SERVICE_UNIT" "$relay_service_unit"
    validate_service_path "ANAS_CONSOLE_STORE" "$console_store"
    case "$management_port" in ''|*[!0-9]*) fail "ANAS_MANAGEMENT_PORT must be an integer between 1 and 65535" ;; esac
    [ "$management_port" -ge 1 ] && [ "$management_port" -le 65535 ] || fail "ANAS_MANAGEMENT_PORT must be between 1 and 65535"
    command -v "$systemctl_command" >/dev/null 2>&1 || fail "$systemctl_command is required unless --no-service is used"
    command -v "$setcap_command" >/dev/null 2>&1 || fail "$setcap_command is required to grant anas-helper CAP_NET_ADMIN (Debian/Ubuntu package libcap2-bin)"
    hostd_version_output="$("$hostd" --version)" || fail "downloaded anas-hostd could not report its version"
    hostd_version="$(printf '%s\n' "$hostd_version_output" | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')"
    hostd_commit="$(printf '%s\n' "$hostd_version_output" | sed -n 's/.*"commit":"\([0-9a-f]\{40\}\)".*/\1/p')"
    [ "$hostd_version" = "$version" ] || fail "release tag $tag contains anas-hostd ${hostd_version:-<unknown>}"
    [ "$hostd_commit" = "$release_commit" ] || fail "release archive contains mismatched anas-hostd commit"
    validate_runtime_identity
  fi

  quiesce_host_actions
  if [ ! -d "$install_dir" ]; then mkdir -p "$install_dir" 2>/dev/null || true; fi
  if [ -d "$install_dir" ] && [ -w "$install_dir" ]; then
    install -m 0755 "$binary" "$install_target"
    if [ -f "$daemon" ]; then install -m 0755 "$daemon" "$daemon_target"; fi
  else
    run_as_root install -d -m 0755 "$install_dir"
    run_as_root install -m 0755 "$binary" "$install_target"
    if [ -f "$daemon" ]; then run_as_root install -m 0755 "$daemon" "$daemon_target"; fi
  fi

  if [ -f "$helper" ]; then
    if [ "$(id -u)" -eq 0 ] || command -v sudo >/dev/null 2>&1; then
      run_as_root install -d -m 0755 "$helper_dir"
      run_as_root install -m 0755 "$helper" "$helper_target"
      if command -v "$setcap_command" >/dev/null 2>&1; then
        run_as_root "$setcap_command" cap_net_admin+ep "$helper_target"
        printf 'Installed %s with CAP_NET_ADMIN\n' "$helper_target"
      else
        printf 'Installed %s, but setcap is unavailable; host-LAN Modules need cap_net_admin+ep.\n' "$helper_target" >&2
      fi
    else
      printf 'Skipped anas-helper: root access is unavailable.\n' >&2
    fi
  fi

  if [ "$install_service" -eq 1 ]; then
    rendered_config="$work_dir/anasd.yml"
    awk -v port="$management_port" -v store="$console_store" '
      $1 == "port:" { print "port: " port; next }
      $1 == "console_store:" { print "console_store: " store; next }
      { print }
    ' "$packaged_config" >"$rendered_config"
    rendered_unit="$work_dir/anasd.service"
    awk -v binary="$daemon_target" -v config="$service_config" -v store="$console_store" -v uid="$runtime_uid" -v gid="$runtime_gid" '
      /^\[Service\]$/ && uid != 0 { print; print "User=" uid; print "Group=" gid; next }
      /^(User|Group)=/ { next }
      /^RuntimeDirectory/ && uid != 0 { next }
      /^ExecStart=/ { print "ExecStart=" binary " --config " config; next }
      # /var/lib/anas stays writable for documented siblings of the console
      # store, such as the service API token directory.
      /^ReadWritePaths=/ {
        extra = (store == "/var/lib/anas" || index(store, "/var/lib/anas/") == 1) ? "" : " -" store
        print "ReadWritePaths=-/var/lib/anas" extra " -/srv/anas -/srv/anas-backups"; next
      }
      { print }
    ' "$packaged_unit" >"$rendered_unit"
    rendered_hostd_socket="$work_dir/anas-hostd.socket"
    awk -v uid="$runtime_uid" -v gid="$runtime_gid" '
      /^SocketGroup=/ && uid != 0 { print "SocketGroup=" gid; next }
      /^SocketMode=/ && uid != 0 { print "SocketMode=0660"; next }
      { print }
    ' "$packaged_hostd_socket" >"$rendered_hostd_socket"
    rendered_hostd_service="$work_dir/anas-hostd@.service"
    awk -v binary="$hostd_target" '
      /^ExecStart=/ { print "ExecStart=" binary " --serve"; next }
      { print }
    ' "$packaged_hostd_service" >"$rendered_hostd_service"
    rendered_hostd_config="$work_dir/hostd.json"
    # First-time web setup (SETUP-R-002): on by default, an earlier choice is
    # kept, ANAS_WEB_SETUP overrides. The account that ran the installer is
    # offered as the default workspace owner; a direct root install has none.
    web_setup="${ANAS_WEB_SETUP:-}"
    case "$web_setup" in
      '') if [ "$old_setup_enabled" = false ]; then web_setup=0; else web_setup=1; fi ;;
      0|1) ;;
      *) fail "ANAS_WEB_SETUP must be 1 or 0" ;;
    esac
    setup_owner=
    if [ "$(id -u)" -ne 0 ]; then
      setup_owner="$(id -u)"
    elif [ -n "${SUDO_USER:-}" ] && [ "$SUDO_USER" != root ]; then
      setup_owner="$(id -u "$SUDO_USER" 2>/dev/null || true)"
    fi
    case "$setup_owner" in ''|*[!0-9]*) setup_owner= ;; esac
    if [ -n "$setup_owner" ] && { [ "$setup_owner" -lt 1000 ] || [ "$setup_owner" -gt 59999 ]; }; then setup_owner=; fi
    [ -n "$setup_owner" ] || setup_owner="$old_setup_owner"
    if [ "$web_setup" = 1 ]; then
      setup_policy=",\"setup\":{\"enabled\":true${setup_owner:+,\"owner_uid\":$setup_owner},\"cli\":\"$install_target\"}"
    else
      setup_policy=',"setup":{"enabled":false}'
    fi
    if [ "$runtime_uid" != 0 ]; then
      printf '{"schema":"anas.host-action-installation/v4","release":{"version":"%s","commit":"%s"},"runtime_peer":{"uid":%s,"gid":%s}}' \
        "$version" "$release_commit" "$runtime_uid" "$runtime_gid" >"$rendered_hostd_config"
    else
      printf '{"schema":"anas.host-action-installation/v3","release":{"version":"%s","commit":"%s"}%s}' \
        "$version" "$release_commit" "$setup_policy" >"$rendered_hostd_config"
    fi

    run_as_root install -d -m 0755 "$(dirname "$service_config")"
    run_as_root install -d -m 0755 "$(dirname "$systemd_unit")"
    run_as_root install -d -m 0755 "$(dirname "$hostd_config")"
    run_as_root install -d -m 0755 "$(dirname "$hostd_socket_unit")"
    run_as_root install -d -m 0755 "$(dirname "$hostd_service_unit")"
    run_as_root install -d -m 0755 "$helper_dir"
    run_as_root install -d -m 0700 "$console_store"
    if [ "$runtime_uid" != 0 ]; then run_as_root chown "$runtime_uid:$runtime_gid" "$console_store"; fi
    # Members of the anas group run terminal anas commands through a root
    # anasd's socket (docs/architecture/cli-via-anasd.md). The web setup and
    # `anas doctor --install` add the workspace owner, after asking.
    if [ "$runtime_uid" = 0 ] && ! grep -q '^anas:' /etc/group 2>/dev/null; then
      if command -v groupadd >/dev/null 2>&1; then
        run_as_root groupadd --system anas
      else
        printf 'Skipped the anas group: groupadd is unavailable, so only root can use the anasd terminal socket.\n' >&2
      fi
    fi
    run_as_root install -m 0755 "$hostd" "$hostd_target"
    # Web setup runs through host actions. Turn them on for a configuration
    # that is still the packaged one without workspaces; an operator's
    # configuration with workspaces or its own host_actions line is left alone.
    if [ "$web_setup" = 1 ] && [ "$runtime_uid" = 0 ]; then
      setup_config="$rendered_config"
      [ ! -e "$service_config" ] || setup_config="$service_config"
      setup_port="$(run_as_root sed -n 's/^port: \([0-9]*\)$/\1/p' "$setup_config")"
      if run_as_root grep -qx 'workspaces: \[\]' "$setup_config" && ! run_as_root grep -q '^host_actions:' "$setup_config" &&
        [ -n "$setup_port" ] && [ "$setup_port" -ge 1024 ]; then
        if [ "$setup_config" = "$rendered_config" ]; then
          printf 'host_actions: true\n' >>"$rendered_config"
        else
          run_as_root sh -c 'printf "host_actions: true\n" >>"$1"' sh "$service_config"
        fi
      fi
    fi
    if [ ! -e "$service_config" ]; then
      run_as_root install -m "$policy_mode" "$rendered_config" "$service_config"
    else
      run_as_root chown "0:$runtime_gid" "$service_config"
      run_as_root chmod "$policy_mode" "$service_config"
    fi
    run_as_root chown "0:$runtime_gid" "$service_config"
    run_as_root install -m "$policy_mode" "$rendered_hostd_config" "$hostd_config"
    run_as_root chown "0:$runtime_gid" "$hostd_config"
    run_as_root install -m 0644 "$rendered_unit" "$systemd_unit"
    run_as_root install -m 0644 "$rendered_hostd_socket" "$hostd_socket_unit"
    run_as_root install -m 0644 "$rendered_hostd_service" "$hostd_service_unit"
    # Docker persists networks/containers, but Linux macvlan links disappear on
    # reboot. Restore only ANAS' bridge after Docker has loaded its networks.
    # A recovery error is logged without preventing unrelated Docker services.
    docker_dropin_dir="$(dirname "$systemd_unit")/docker.service.d"
    rendered_docker_dropin="$work_dir/anas-macvlan.conf"
    printf '[Service]\nExecStartPost=-%s restore-macvlan\n' "$helper_target" >"$rendered_docker_dropin"
    run_as_root install -d -m 0755 "$docker_dropin_dir"
    run_as_root install -m 0644 "$rendered_docker_dropin" "$docker_dropin_dir/anas-macvlan.conf"
    remove_legacy_relay
    run_as_root "$systemctl_command" daemon-reload
    run_as_root "$systemctl_command" enable "$hostd_socket_name" >/dev/null
    run_as_root "$systemctl_command" restart "$hostd_socket_name"
    run_as_root "$systemctl_command" enable "$service_name" >/dev/null
    run_as_root "$systemctl_command" restart "$service_name"
    # An existing configuration is kept, so its port and store are the real ones.
    active_port="$(run_as_root sed -n 's/^port: \([0-9][0-9]*\)$/\1/p' "$service_config")"
    active_store="$(run_as_root sed -n 's/^console_store: \([A-Za-z0-9_./@-]*\)$/\1/p' "$service_config")"
    active_port="${active_port:-$management_port}"
    active_store="${active_store:-$console_store}"
    printf 'Installed and started %s on management port %s.\n' "$service_name" "$active_port"
    # State "full" means the local administrator exists; tokens are refused then.
    if run_as_root grep -q '"state": *"full"' "$active_store/capability-state.json" 2>/dev/null; then
      # The domain is in tls.lego or in the record saved by first-time setup.
      console_domain="$(run_as_root sed -n 's/^ *base_domain: \([A-Za-z0-9.-]*\)$/\1/p' "$service_config")"
      [ -n "$console_domain" ] || console_domain="$(run_as_root sed -n 's/.*"Domain":"\([A-Za-z0-9.-]*\)".*/\1/p' "$active_store/gopeed-bootstrap.json" 2>/dev/null || true)"
      if [ -n "$console_domain" ]; then
        printf 'The console was upgraded and is already set up. Sign in as usual at https://anas.%s:%s/\n' "$console_domain" "$active_port"
      else
        printf 'The console was upgraded and is already set up. Sign in as usual at its existing address.\n'
      fi
    else
      printf 'Next: open http://<this host>:%s/ and sign in with the one-time token from: sudo anas console token\n' "$active_port"
    fi
  elif [ -f "$daemon" ]; then
    printf 'Installed %s without a system service.\n' "$daemon_target"
  fi

  source_config_dir="$(dirname "$source_config")"
  mkdir -p "$source_config_dir"
  source_config_tmp="$source_config.tmp.$$"
  printf '%s\n' "$runtime_source" >"$source_config_tmp"
  chmod 0644 "$source_config_tmp"
  mv "$source_config_tmp" "$source_config"
  "$install_target" version
  printf 'Installed %s\n' "$install_target"
  printf 'Saved default source %s in %s\n' "$runtime_source" "$source_config"
  if [ "$runtime_source" = official-cn ]; then
    printf 'New workspaces will use CNB Modules, CNB runtime images, and mainland-China download mirrors.\n'
  fi
}

main "$@"
