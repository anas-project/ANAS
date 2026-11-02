#!/usr/bin/env bash
# TEST_CASES: BOOK-T-007
set -euo pipefail
: "${BOOKKEEPING_LIVE_CONFIG:?Set BOOKKEEPING_LIVE_CONFIG to the private isolated Dex/PostgreSQL fixture}"
cd "$(dirname "$0")/../.."
exec go test ./modules/bookkeeping/service -run '^TestLiveIAMAndOwnership$' -count=1 -v
