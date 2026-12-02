#!/usr/bin/env bash
set -euo pipefail
repo_root=$(cd "$(dirname "$0")/../../.." && pwd)
case "${1:-}" in
  --isolated-server) . "$repo_root/test-env/scripts/server-require-isolated-docker.sh"; shift ;;
  --local-task-fixture) shift ;;
  *) echo 'explicit isolated-server or local-task-fixture execution required' >&2; exit 2 ;;
esac
image=${1:?tested Nextcloud candidate required}
fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT
cp "$repo_root/modules/nextcloud/tests/ldap-password-console-fixture.php" "$fixture/console.php"
chmod 0644 "$fixture/console.php"
launch() {
  docker run --rm -i --network none --read-only --user 33:33 --entrypoint php \
    -v "$fixture/console.php:/var/www/html/lib/base.php:ro" "$image" \
    /usr/local/bin/anas-nextcloud-ldap-password.php "$@"
}
printf '%s' virtual-ldap-password-not-a-credential | launch s01
if launch s01 </dev/null >"$fixture/empty.log" 2>&1; then
  echo 'empty LDAP password accepted' >&2; exit 1
fi
if printf '%s' virtual-ldap-password-not-a-credential | launch ../foreign >"$fixture/invalid.log" 2>&1; then
  echo 'invalid LDAP configuration accepted' >&2; exit 1
fi
if grep -q virtual-ldap-password-not-a-credential "$fixture/empty.log" "$fixture/invalid.log"; then
  echo 'LDAP launcher exposed a value' >&2; exit 1
fi
echo 'PASS: stdin reaches native console; OS argv excludes password; missing/invalid inputs rejected'
