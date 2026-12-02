#!/usr/bin/env bash
# TEST_CASES: LLNG-READY-T-011
set -euo pipefail
repo_root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
cd "$repo_root"
go test ./modules/oauth2_proxy/hook
go -C modules/oauth2_proxy/oauth2_proxy test "$@" ./...
