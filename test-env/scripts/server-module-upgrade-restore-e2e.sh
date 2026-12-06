#!/usr/bin/env bash
# Module upgrade round trip whose rollback is a cold snapshot restore. Used by
# suites whose target refuses `anas rollback` over upgraded data; arguments and
# environment are those of server-module-upgrade-e2e.sh.
set -euo pipefail
ANAS_UPGRADE_ROLLBACK=snapshot-restore exec "$(dirname -- "$0")/server-module-upgrade-e2e.sh" "$@"
