#!/usr/bin/env bash
# Exercise the modules-mail seed and verify against fake docker and curl.
# REQUIREMENTS: UPGRADE-R-016, UPGRADE-R-017
set -euo pipefail

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/anas-upgrade-mail-test.XXXXXX")
cleanup() {
  case "$work_dir" in
    "${TMPDIR:-/tmp}"/anas-upgrade-mail-test.*|/tmp/anas-upgrade-mail-test.*) rm -rf -- "$work_dir" ;;
    *) echo "refusing to remove unexpected path: $work_dir" >&2 ;;
  esac
}
trap cleanup EXIT HUP INT TERM

mkdir -p "$work_dir/scripts" "$work_dir/bin" "$work_dir/workspace/.anas/state" \
  "$work_dir/workspace/.anas/deployments/dep/modules/traefik"
cp "$script_dir"/server-upgrade-{mail,seed-mail,verify-mail,postgres-sql,export-runtime}.sh "$work_dir/scripts/"
# The generic marker helpers need the isolated daemon and have their own tests.
for helper in seed-markers verify-markers; do
  printf '#!/bin/sh\nexit 0\n' >"$work_dir/scripts/server-upgrade-$helper.sh"
  chmod +x "$work_dir/scripts/server-upgrade-$helper.sh"
done
printf 'active_deployment: dep\n' >"$work_dir/workspace/.anas/state/active.yml"
printf 'CONTAINER_PREFIX=t_\nHOST_IP=192.0.2.1\n' >"$work_dir/workspace/.anas/deployments/dep/modules/traefik/.env"

cat >"$work_dir/bin/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
case "$1 $*" in
  ps\ *) echo t_postgres ;;
  inspect\ *) printf 'TZ=UTC\nMAIL_DB_NAME=mail_db\n' ;;
  *t_postgres*'SELECT protocol_login'*) echo mbx_0123456789abcdef0123456789abcdef ;;
  *t_postgres*'SELECT state'*) echo "${FAKE_MAILBOX_STATE:-active}" ;;
  *t_mail_dms*' save '*) cat >"$FAKE_DIR/message" ;;
  *t_mail_dms*' fetch '*)
    # doveadm separates results with a form feed and repeats per stored copy.
    for ((i = 0; i < ${FAKE_COPIES:-1}; i++)); do printf 'text:\n'; cat "$FAKE_DIR/message"; printf '\f\n'; done ;;
  *) echo "unexpected docker call: $*" >&2; exit 9 ;;
esac
EOF
cat >"$work_dir/bin/curl" <<'EOF'
#!/usr/bin/env bash
case "${!#}" in
  */health) printf '200 ' ;;
  */login) printf '303 https://%s:9000/oauth2/authorize?client_id=x' "${FAKE_ISSUER:-auth.nas.test}" ;;
esac
EOF
chmod +x "$work_dir/bin/docker" "$work_dir/bin/curl"
export PATH="$work_dir/bin:$PATH" FAKE_DIR=$work_dir DOCKER_HOST=unix:///fake.sock \
  ANAS_UPGRADE_WORKSPACE=$work_dir/workspace ANAS_UPGRADE_PHASE=upgraded

"$work_dir/scripts/server-upgrade-seed-mail.sh" >/dev/null
"$work_dir/scripts/server-upgrade-verify-mail.sh" >/dev/null
rejects() {
  if env "$1" "$work_dir/scripts/server-upgrade-verify-mail.sh" >/dev/null 2>"$work_dir/error"; then
    echo "mail verification accepted $1" >&2
    exit 1
  fi
  grep -Fq "$2" "$work_dir/error"
}
rejects FAKE_COPIES=0 'message count is 0'
rejects FAKE_COPIES=2 'message count is 2'
rejects FAKE_MAILBOX_STATE=retained 'no longer active'
rejects FAKE_ISSUER=other.test 'does not start OIDC'
sed -i.bak 's/^body .*/body changed/' "$work_dir/message"
rejects FAKE_COPIES=1 'message count is 0'
printf '%s\n' 'upgrade_mail_suite_test=pass object=message identity=mailbox oidc=mail,portal'
