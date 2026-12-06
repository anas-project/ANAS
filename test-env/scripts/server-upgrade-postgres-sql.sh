#!/usr/bin/env bash
# Sourced by the modules-postgres seed and verify. upgrade_sql <db> <sql> runs
# one statement in the suite's single PostgreSQL container over TCP with the
# service's own password, the same path its healthcheck and consumers use.

: "${ANAS_UPGRADE_WORKSPACE:?ANAS_UPGRADE_WORKSPACE is required}"
. "$(dirname -- "${BASH_SOURCE[0]}")/server-upgrade-export-runtime.sh"
upgrade_sql_marker_file=$ANAS_UPGRADE_WORKSPACE/.anas/upgrade-e2e-sql-marker
upgrade_sql_container=$(docker ps --format '{{.Names}}' | awk -v p="$ANAS_TEST_CONTAINER_PREFIX" 'index($0, p) == 1 && /postgres$/')
[[ -n "$upgrade_sql_container" && "$upgrade_sql_container" != *$'\n'* ]] || {
  echo "expected exactly one running PostgreSQL container with prefix $ANAS_TEST_CONTAINER_PREFIX" >&2
  exit 1
}

upgrade_sql() {
  docker exec "$upgrade_sql_container" sh -ceu \
    'PGPASSWORD=$POSTGRES_PASSWORD exec psql -X -q -h 127.0.0.1 -U "$POSTGRES_USER" -d "$1" -v ON_ERROR_STOP=1 -tAc "$2"' sh "$1" "$2"
}
