#!/usr/bin/env bash
# TEST_CASES: BOOK-T-003
set -euo pipefail
: "${BOOKKEEPING_TEST_CONFIG:?Set BOOKKEEPING_TEST_CONFIG to a private disposable PostgreSQL test configuration}"
cd "$(dirname "$0")/../.."
exec go test ./modules/bookkeeping/ledger -run '^TestPostgres' -count=1 -v
