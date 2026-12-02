#!/usr/bin/env bash
# TEST_CASES: LLNG-READY-T-010
set -euo pipefail
root=$(cd -- "$(dirname -- "$0")/../.." && pwd)
cd "$root/test-env/fixtures/casdoor-saml-consumer"
go test ./...
