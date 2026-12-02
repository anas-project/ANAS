#!/bin/bash
# TEST_CASES: GPD-T-011
# Runs only inside the owner-created offline VM's fresh fixture containers.
set -euo pipefail
test "${ANAS_GOPEED_AD_FIXTURE:-}" = offline-ad-v1
test "$(cat /run/fixture-marker)" = ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1
export ANAS_SAMBA_IDENTITY_FIXTURE=offline-disposable-v1
case "${1:-}" in
  dc)
    test ! -e /var/lib/samba/private/sam.ldb
    # Reuse the reviewed DC setup; the small fixture copy enables real audit
    # before Samba starts and grants the two new personnel the test app group.
    python3 /fixture-input/configure.py dc
    exec /bin/bash /run/ad-dc-start.sh dc
    ;;
  member)
    test ! -e /var/lib/samba/private/secrets.tdb
    # Winbind is the file-identity authority in this test. SMB/native VFS was
    # tested separately and is not claimed by this IAM/UI combination.
    python3 /fixture-input/configure.py member
    exec /bin/bash /run/ad-member-start.sh member
    ;;
  *) exit 2 ;;
esac
