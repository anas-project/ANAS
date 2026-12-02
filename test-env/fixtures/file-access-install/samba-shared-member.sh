#!/bin/bash
# TEST_CASES: FILEACCESS-T-032
# The lean cached Samba test image omits acl; the production Dockerfile already
# installs it. Extract the checksum-verified cached package only in this new
# disposable member, never on the physical host or in an existing container.
set -euo pipefail
test "${ANAS_SAMBA_IDENTITY_FIXTURE:-}" = offline-disposable-v1
test "${ANAS_FILEACCESS_SHARED_MEMBER:-}" = 1
test "$(cat /run/fixture-marker)" = ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1
test ! -e /var/lib/samba/private/secrets.tdb
test -s /fixture-input/acl-amd64.deb
dpkg-deb -x /fixture-input/acl-amd64.deb /
command -v setfacl
exec /bin/bash /fixture-input/run.sh member
