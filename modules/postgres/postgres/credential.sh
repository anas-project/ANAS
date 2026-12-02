#!/bin/sh
set -eu

case "${1:-}" in probe|reconcile) ;; *) exit 2 ;; esac
: "${POSTGRES_USER:?missing PostgreSQL administrator}"
desired=$(cat)
[ -n "$desired" ] || exit 2
export PGHOST=127.0.0.1 PGPORT=5432 PGUSER="$POSTGRES_USER" PGDATABASE=postgres PGCONNECT_TIMEOUT=5 PGPASSFILE=/dev/null
matches() {
    PGPASSWORD="$desired" psql -X -w --set=ON_ERROR_STOP=1 -At -c 'SELECT 1' >/dev/null 2>&1
}
if matches; then
    echo match
    exit 0
fi
if [ "$1" = probe ]; then
    # Keep the readiness handshake on the same five-second budget as psql.
    # Repeating one-second handshakes can all time out on an otherwise ready
    # server under emulation or load. The caller owns startup retries and has
    # a twenty-second command deadline, so do not multiply the wait here.
    if ! pg_isready -q -t 5; then echo unavailable; exit 0; fi
    if matches; then echo match; else echo mismatch; fi
    exit 0
fi

# A ready barrier normally finds the boot-time SCRAM projection already applied.
# Reconcile also supports a running instance whose original boot credential is
# still valid. Failure is handed to the existing rotation transaction rollback.
export ANAS_POSTGRES_DESIRED_PASSWORD="$desired"
PGPASSWORD="$POSTGRES_PASSWORD" psql -X -w --set=ON_ERROR_STOP=1 >/dev/null 2>&1 <<'SQL'
\getenv desired_password ANAS_POSTGRES_DESIRED_PASSWORD
\getenv admin_user POSTGRES_USER
SET log_statement = 'none';
SET log_min_error_statement = 'panic';
SET password_encryption = 'scram-sha-256';
SELECT format('ALTER ROLE %I PASSWORD %L', :'admin_user', :'desired_password') \gexec
SQL
matches || exit 1
echo reconciled
