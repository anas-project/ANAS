#!/usr/bin/env bash
# Verify for the modules-postgres suite (snapshot-restore round trip). Each
# phase checks the exact rows it expects, then records its own row:
#   upgraded          seed                 (+ upgraded)
#   rollback-refused  seed upgraded        (refused rollback changed nothing)
#   rolled-back       seed                 (restored from the pre-upgrade snapshot)
#   reapplied         rolled-back seed     (+ reapplied)
set -euo pipefail

here=$(dirname -- "$0")
"$here/server-upgrade-verify-markers.sh"
. "$here/server-upgrade-postgres-sql.sh"

phase=${ANAS_UPGRADE_PHASE:?ANAS_UPGRADE_PHASE is required}
case "$phase" in
  upgraded) expected=seed; record=true ;;
  rollback-refused) expected='seed upgraded'; record=false ;;
  rolled-back) expected=seed; record=true ;;
  reapplied) expected='rolled-back seed'; record=true ;;
  *) echo "unknown SQL verify phase: $phase" >&2; exit 1 ;;
esac
marker=$(cat "$upgrade_sql_marker_file")
[[ "$marker" =~ ^anas-upgrade-sql-[0-9TZ]+-[0-9]+$ ]] || { echo "SQL marker inventory is invalid" >&2; exit 1; }

[[ "$(upgrade_sql anas_upgrade_e2e "SELECT marker FROM upgrade_rows WHERE phase = 'seed'")" == "$marker" ]] ||
  { echo "seeded SQL row changed or is missing" >&2; exit 1; }
actual=$(upgrade_sql anas_upgrade_e2e "SELECT string_agg(phase, ' ' ORDER BY phase) FROM upgrade_rows")
[[ "$actual" == "$expected" ]] || { echo "SQL rows after $phase: got '$actual', want '$expected'" >&2; exit 1; }
if [[ "$record" == true ]]; then
  upgrade_sql anas_upgrade_e2e "INSERT INTO upgrade_rows VALUES ('$phase', '$marker')" >/dev/null
fi
printf 'upgrade_sql_verify=pass phase=%s rows=%s server_version=%s\n' \
  "$phase" "${actual// /,}" "$(upgrade_sql postgres 'SHOW server_version')"
