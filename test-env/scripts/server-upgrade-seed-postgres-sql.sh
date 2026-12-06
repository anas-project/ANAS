#!/usr/bin/env bash
# Seed for the modules-postgres suite: the generic persistent-file markers plus
# a SQL row written over a password-authenticated TCP connection, so the round
# trip proves the database itself (not only its data directory) survived.
set -euo pipefail

here=$(dirname -- "$0")
"$here/server-upgrade-seed-markers.sh"
. "$here/server-upgrade-postgres-sql.sh"

marker="anas-upgrade-sql-$(date -u +%Y%m%dT%H%M%SZ)-$$"
upgrade_sql postgres "CREATE DATABASE anas_upgrade_e2e" >/dev/null
upgrade_sql anas_upgrade_e2e "CREATE TABLE upgrade_rows (phase text PRIMARY KEY, marker text NOT NULL)" >/dev/null
upgrade_sql anas_upgrade_e2e "INSERT INTO upgrade_rows VALUES ('seed', '$marker')" >/dev/null
printf '%s\n' "$marker" >"$upgrade_sql_marker_file"
chmod 0600 "$upgrade_sql_marker_file"
printf 'upgrade_sql_seed=pass server_version=%s\n' "$(upgrade_sql postgres 'SHOW server_version')"
