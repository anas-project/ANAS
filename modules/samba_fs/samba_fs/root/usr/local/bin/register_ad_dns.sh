#!/usr/bin/env bash
set +x
set -euo pipefail
umask 077
ulimit -c 0

for name in SAMBA_DC_ADMIN_NAME SAMBA_DC_ADMIN_PASSWORD SAMBA_DC_DC_DOMAIN SAMBA_DC_DNS_SERVER SAMBA_DC_DOMAIN SAMBA_FS_HOSTNAME; do
  eval 'present=${'"$name"'+x}'
  if [[ "$present" != x || -z "${!name}" ]]; then
    echo "missing required environment variable: $name" >&2
    exit 1
  fi
done

target_ip=${1:?usage: register_ad_dns.sh TARGET_IP}
if [[ ! "$target_ip" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]]; then
  echo "invalid Samba FS IPv4 address" >&2
  exit 1
fi
IFS=. read -r octet1 octet2 octet3 octet4 <<< "$target_ip"
for octet in "$octet1" "$octet2" "$octet3" "$octet4"; do
  if ((10#$octet > 255)); then
    echo "invalid Samba FS IPv4 address" >&2
    exit 1
  fi
done

record_name=$(printf '%s' "$SAMBA_FS_HOSTNAME" | tr '[:upper:]' '[:lower:]')
if [[ ! "$record_name" =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?$ ]]; then
  echo "invalid Samba FS DNS record name" >&2
  exit 1
fi

work_dir=$(mktemp -d "${XDG_RUNTIME_DIR:-/run}/anas-samba-fs-dns.XXXXXXXX")
ccache_path="$work_dir/credential-cache"
export KRB5CCNAME="FILE:$ccache_path"
cleanup() {
  kdestroy >/dev/null 2>&1 || true
  rm -rf -- "$work_dir"
}
trap cleanup EXIT

# Capture untrusted tool output privately, then report only a fixed stage,
# numeric exit status and allowlisted category. Neither argv, credentials,
# arbitrary remote messages nor Kerberos cache paths become diagnostics.
failure_category() {
  local status=$1
  # samba-tool reports its own command errors as 255, which is not a signal.
  if ((status > 128 && status < 255)); then printf 'process_signal'; return; fi
  if ((status == 126 || status == 127)); then printf 'executable_unavailable'; return; fi
  if grep -Eq 'WERR_ACCESS_DENIED|NT_STATUS_ACCESS_DENIED|KDC_ERR|NT_STATUS_LOGON_FAILURE' "$work_dir/stderr"; then
    printf 'authentication_or_authorization'
  elif grep -Eq 'NT_STATUS_CONNECTION|NT_STATUS_IO_TIMEOUT|Connection refused|timed out' "$work_dir/stderr"; then
    printf 'connection_failure'
  elif grep -Fq 'Traceback (most recent call last)' "$work_dir/stderr"; then
    printf 'python_exception'
  elif grep -Fq 'WERR_DNS_ERROR_NAME_DOES_NOT_EXIST' "$work_dir/stderr"; then
    printf 'record_absent'
  else
    printf 'command_failed'
  fi
}

report_failure() {
  printf 'AD DNS registration failed: stage=%s exit=%s category=%s\n' \
    "$1" "$2" "$(failure_category "$2")" >&2
}

capture() {
  local stage=$1 status
  shift
  if { "$@" >"$work_dir/stdout"; } 2>"$work_dir/stderr"; then
    return 0
  else
    status=$?
  fi
  report_failure "$stage" "$status"
  return "$status"
}

printf '%s\n' "$SAMBA_DC_ADMIN_PASSWORD" | capture kerberos-ticket kinit "$SAMBA_DC_ADMIN_NAME"

query_addresses() {
  local stage=$1 status
  if { samba-tool dns query \
    "$SAMBA_DC_DC_DOMAIN" "$SAMBA_DC_DOMAIN" "$record_name" A \
    --use-kerberos=required >"$work_dir/stdout"; } 2>"$work_dir/stderr"; then
    awk '/^[[:space:]]*A: / { print $2 }' "$work_dir/stdout"
    return 0
  else
    status=$?
  fi
  # An absent record is the only failed initial query that permits creation.
  # Authentication/transport/runtime errors must not trigger blind DNS writes.
  if [[ "$stage" == rpc-query-before ]] && ((status == 1 || status == 255)) &&
     [[ "$(failure_category "$status")" == record_absent ]]; then
    return 0
  fi
  report_failure "$stage" "$status"
  return "$status"
}

addresses=$(query_addresses rpc-query-before)
desired_present=false
while IFS= read -r address; do
  [[ -n "$address" ]] || continue
  if [[ "$address" == "$target_ip" ]]; then
    desired_present=true
    continue
  fi
  capture rpc-delete samba-tool dns delete \
    "$SAMBA_DC_DC_DOMAIN" "$SAMBA_DC_DOMAIN" "$record_name" A "$address" \
    --use-kerberos=required
done <<< "$addresses"

if [[ "$desired_present" != true ]]; then
  capture rpc-add samba-tool dns add \
    "$SAMBA_DC_DC_DOMAIN" "$SAMBA_DC_DOMAIN" "$record_name" A "$target_ip" \
    --use-kerberos=required
fi

addresses=$(query_addresses rpc-query-after)
if [[ "$addresses" != "$target_ip" ]]; then
  echo "AD DNS A record did not converge to the Samba FS address" >&2
  exit 1
fi

fqdn="$record_name.$SAMBA_DC_DOMAIN"
capture dns-readback python3 /usr/local/libexec/anas-samba-dns-readback.py \
  "$fqdn" "$SAMBA_DC_DNS_SERVER" "$target_ip"
resolved=$(cat "$work_dir/stdout")
if [[ "$resolved" != "$target_ip" ]]; then
  echo "AD DNS resolver did not return the Samba FS address" >&2
  exit 1
fi

echo "Registered $fqdn at $target_ip"
