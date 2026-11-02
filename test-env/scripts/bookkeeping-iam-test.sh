#!/usr/bin/env bash
# TEST_CASES: BOOK-T-004
set -euo pipefail
: "${BOOKKEEPING_LIVE_CONFIG:?Set BOOKKEEPING_LIVE_CONFIG to the private real-IAM fixture configuration}"
cd "$(dirname "$0")/../.."
exec go test ./modules/bookkeeping/service -run '^TestLiveIAMAndOwnership$' -count=1 -v
