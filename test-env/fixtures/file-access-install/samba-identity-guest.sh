#!/bin/bash
# TEST_CASES: FILEACCESS-T-025, FILEACCESS-T-026, FILEACCESS-T-027
# This script is copied into an offline, disposable VM and runs only in its
# freshly created fixture containers. No host endpoint, domain or user is read.
set -euo pipefail
test "${ANAS_SAMBA_IDENTITY_FIXTURE:-}" = "offline-disposable-v1"
test -f /fixture-input/people.py
test "$(cat /run/fixture-marker)" = ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1
case "${1:-}" in
  dc)
    test ! -e /var/lib/samba/private/sam.ldb
    rm -f /etc/samba/smb.conf
    mkdir -p /var/lib/samba/private/tls /var/log/samba
    openssl req -x509 -newkey rsa:2048 -nodes -keyout /var/lib/samba/private/tls/ca.key \
      -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign,cRLSign" \
      -out /fixture-trust/ca.crt -days 2 -subj '/CN=ANAS disposable file fixture CA' >/dev/null 2>&1
    openssl req -newkey rsa:2048 -nodes -keyout /var/lib/samba/private/tls/server.key \
      -out /var/lib/samba/private/tls/server.csr -subj '/CN=dc.fileaccess.test' >/dev/null 2>&1
    printf 'subjectAltName=DNS:dc.fileaccess.test\nextendedKeyUsage=serverAuth\n' > /var/lib/samba/private/tls/extensions
    openssl x509 -req -in /var/lib/samba/private/tls/server.csr -CA /fixture-trust/ca.crt \
      -CAkey /var/lib/samba/private/tls/ca.key -CAcreateserial -days 2 \
      -extfile /var/lib/samba/private/tls/extensions -out /var/lib/samba/private/tls/server.crt >/dev/null 2>&1
    # This public, fixture-only password never reaches a production service.
    samba-tool domain provision --realm=FILEACCESS.TEST --domain=FACCESS --server-role=dc \
      --dns-backend=SAMBA_INTERNAL --host-name=dc --host-ip=172.28.201.10 \
      --adminpass='Only-Disposable-Fixture-2026!' --use-rfc2307
    sed -i '/\[global\]/a\
        tls enabled = yes\
        tls keyfile = /var/lib/samba/private/tls/server.key\
        tls certfile = /var/lib/samba/private/tls/server.crt\
        tls cafile = /fixture-trust/ca.crt\
        ldap server require strong auth = yes' /etc/samba/smb.conf
    SAMBA_DC_BASE_DN='DC=fileaccess,DC=test' SAMBA_DC_DOMAIN_ACTION=provision \
      bash /fixture-input/install-identity-schema.sh
    python3 /fixture-input/people.py
    exec samba --foreground --no-process-group
    ;;
  member)
    test ! -e /var/lib/samba/private/secrets.tdb
    cp /fixture-input/with-contenv /usr/bin/with-contenv
    cp /fixture-input/nsswitch.conf /etc/nsswitch.conf
    chmod 0755 /usr/bin/with-contenv
    cp /fixture-trust/ca.crt /usr/local/share/ca-certificates/file-fixture.crt
    update-ca-certificates >/dev/null
    export GLOBAL_RECYCLE='' SAMBA_DC_REALM=FILEACCESS.TEST SAMBA_DC_WORKGROUP=FACCESS
    export SAMBA_FS_ADMIN_USERS='' SAMBA_FS_INTERFACES=eth0 SAMBA_FS_LOG_LEVEL=1
    export SAMBA_FS_NETBIOS_NAME=FS SAMBA_FS_SHARE_VALID_USERS='"@FACCESS+Domain Users"'
    export SAMBA_FS_SHARE_WRITE_LIST='' SAMBA_FS_USE_DEFAULT_DOMAIN=Yes SHARE_DIR_NAME=Share SHARE_GUEST_READ_ONLY=No
    envsubst < /fixture-input/smb.conf.envsubst > /etc/samba/smb.conf
    printf '[libdefaults]\n default_realm = FILEACCESS.TEST\n dns_lookup_realm = false\n dns_lookup_kdc = true\n' > /etc/krb5.conf
    mkdir -p /var/lib/samba/private /var/log/samba /userdata/Home /userdata/Share
    chmod 0711 /userdata/Home
    cat > /run/join.auth <<'AUTH'
username = Administrator
password = Only-Disposable-Fixture-2026!
domain = FACCESS
AUTH
    chmod 0600 /run/join.auth
    net ads join -S dc.fileaccess.test -A /run/join.auth --no-dns-updates
    rm /run/join.auth
    winbindd --foreground --no-process-group &
    winbind_pid=$!
    trap 'kill "$winbind_pid" "${smb_pid:-$winbind_pid}" 2>/dev/null || true; wait || true' EXIT
    for attempt in $(seq 1 50); do
      if wbinfo --check-secret >/dev/null 2>&1; then break; fi
      sleep 1
    done
    wbinfo --check-secret
    chgrp 'FACCESS+Domain Users' /userdata/Home
    smbd --foreground --no-process-group --debug-stdout -d 3 &
    smb_pid=$!
    touch /run/identity-fixture-ready
    wait -n "$winbind_pid" "$smb_pid"
    ;;
  *) exit 2 ;;
esac
