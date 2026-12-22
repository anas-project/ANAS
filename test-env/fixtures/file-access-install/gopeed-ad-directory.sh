#!/bin/bash
# TEST_CASES: GPD-T-011, GPD-T-037
# Runs only inside the owner-created offline VM's fresh fixture containers.
set -euo pipefail
test "${ANAS_GOPEED_AD_FIXTURE:-}" = offline-ad-v1
test "$(cat /run/fixture-marker)" = ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1
export ANAS_SAMBA_IDENTITY_FIXTURE=offline-disposable-v1
# Resume only the exact directory created by this disposable guest.
if test -f /fixture-input/resume-enabled; then
  case "${1:-}" in
    dc) if test -s /var/lib/samba/private/sam.ldb; then exec samba --foreground --no-process-group; fi ;;
    member)
      test -s /var/lib/samba/private/secrets.tdb
      if test "${ANAS_GOPEED_PUBLIC_TARGETS:-}" = 1; then
        # Keep the original domain membership, share configuration and ACLs.
        test -s /etc/samba/smb.conf
        test -f /userdata/.anas-public-fixture-ready
        test -d /userdata/CollectiveDownloads
        winbindd --foreground --no-process-group &
        winbind_pid=$!
        trap 'kill "$winbind_pid" "${smb_pid:-$winbind_pid}" 2>/dev/null || true; wait || true' EXIT
        for _ in {1..40}; do
          if wbinfo --check-secret >/dev/null 2>&1; then break; fi
          sleep 1
        done
        wbinfo --check-secret
        smbd --foreground --no-process-group --debug-stdout -d 3 &
        smb_pid=$!
        wait -n "$winbind_pid" "$smb_pid"
        exit 1
      fi
      exec winbindd --foreground --no-process-group
      ;;
  esac
fi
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
