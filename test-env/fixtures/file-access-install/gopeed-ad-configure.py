"""Derive only the two explicitly marked fresh-VM fixture entrypoints."""
# TEST_CASES: GPD-T-011
import os
import sys
from pathlib import Path

if os.environ.get("ANAS_GOPEED_AD_FIXTURE") != "offline-ad-v1":
    raise SystemExit("not the isolated fixture")
source = Path("/fixture-input/samba-identity-guest.sh").read_text()
if sys.argv[1:] == ["dc"]:
    before = "    exec samba --foreground --no-process-group"
    after = """    # Samba's strict native LDAP client requires a signed CRL as well as
    # the CA and exact server name. Supply one for this fresh test CA rather
    # than relaxing certificate verification for directory mutations.
    touch /run/fixture-ca.index
    printf '01\\n' > /run/fixture-ca.crlnumber
    cat > /run/fixture-ca.cnf <<'CA_CONFIG'
[ca]
default_ca = fixture_ca
[fixture_ca]
database = /run/fixture-ca.index
crlnumber = /run/fixture-ca.crlnumber
certificate = /fixture-trust/ca.crt
private_key = /var/lib/samba/private/tls/ca.key
default_md = sha256
default_crl_days = 2
CA_CONFIG
    openssl ca -gencrl -batch -config /run/fixture-ca.cnf -out /fixture-trust/ca.crl >/dev/null 2>&1
    openssl crl -in /fixture-trust/ca.crl -noout -verify -CAfile /fixture-trust/ca.crt >/dev/null 2>&1
    samba-tool group add 'Gopeed Users'
    samba-tool group addmembers 'Gopeed Users' alice,bob
    mkdir -p /var/log/samba-audit
    sed -i '/\\[global\\]/a\\        log level = 1 dsdb_json_audit:5@/var/log/samba-audit/dsdb.json' /etc/samba/smb.conf
    samba --foreground --no-process-group &
    dc_pid=$!
    python3 /fixture-input/audit.py &
    audit_pid=$!
    trap 'kill "$dc_pid" "$audit_pid" 2>/dev/null || true; wait || true' EXIT
    wait -n "$dc_pid" "$audit_pid"
"""
elif sys.argv[1:] == ["member"]:
    before = '''    smbd --foreground --no-process-group --debug-stdout -d 3 &
    smb_pid=$!
    touch /run/identity-fixture-ready
    wait -n "$winbind_pid" "$smb_pid"'''
    after = '''    touch /run/identity-fixture-ready
    wait "$winbind_pid"'''
    if os.environ.get("ANAS_GOPEED_PUBLIC_TARGETS") == "1":
        after = '''    # Only the explicitly selected new public-target guest.
    # The lean Samba fixture lacks acl; production already installs it.
    dpkg-deb -x /fixture-input/acl-amd64.deb /
    export SHARE_DIR_NAME=CollectiveDownloads SHARE_ACCESS_MODE=all_read_group_write SHARE_GUEST_READ_ONLY=No
    export SAMBA_DC_FS_SHARE_RW_GROUP_NAME='File Writers' SAMBA_DC_FS_ADMIN_GROUP_NAME='File Admins'
    export SAMBA_FS_SHARE_DOMAIN_USERS_ACL=r-x
    export SAMBA_FS_ADMIN_USERS='@"FACCESS+File Admins"'
    export SAMBA_FS_SHARE_VALID_USERS='nobody, @"FACCESS+Domain Users", @"FACCESS+File Writers", @"FACCESS+File Admins"'
    export SAMBA_FS_SHARE_WRITE_LIST='@"FACCESS+File Writers", @"FACCESS+File Admins"'
    mkdir -p "/userdata/$SHARE_DIR_NAME"
    if ! test -f /userdata/.anas-public-fixture-ready; then
      bash /fixture-input/fix_perm.sh
      touch /userdata/.anas-public-fixture-ready
    fi
    envsubst < /fixture-input/smb.conf.envsubst > /etc/samba/smb.conf
    smbd --foreground --no-process-group --debug-stdout -d 3 &
    smb_pid=$!
    touch /run/identity-fixture-ready
    wait -n "$winbind_pid" "$smb_pid"'''
else:
    raise SystemExit("unsupported fixture role")
if source.count(before) != 1:
    raise SystemExit("reviewed fixture entrypoint changed")
destination = Path("/run/ad-" + sys.argv[1] + "-start.sh")
with destination.open("x") as stream:
    stream.write(source.replace(before, after))
destination.chmod(0o700)
