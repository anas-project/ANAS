#!/usr/bin/env bash
# TEST_CASES: LLNG-READY-T-014
set -euo pipefail
root=$(cd -- "$(dirname -- "$0")/../.." && pwd)
mesh_test_dir=$(mktemp -d "${TMPDIR:-/tmp}/anas-mesh-oidc-unit.XXXXXXXX")
trap 'rm -rf -- "$mesh_test_dir"' EXIT
npm install --prefix "$mesh_test_dir" --cache "$mesh_test_dir/cache" \
  --registry=https://registry.npmjs.org --no-save --no-package-lock \
  --no-audit --no-fund jose@6.2.4
NODE_PATH="$mesh_test_dir/node_modules" node --test \
  "$root/modules/meshcentral/meshcentral/oidc-verifier.test.js" \
  "$root/modules/meshcentral/meshcentral/oidc-session.test.js"
cd "$root/modules/meshcentral/hook"
go test ./...
