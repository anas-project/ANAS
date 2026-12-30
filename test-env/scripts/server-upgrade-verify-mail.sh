#!/usr/bin/env bash
# Verify for the modules-mail suite: service health and file markers, the same
# mailbox identity in Mail's database, the seeded message exactly once, and an
# OIDC login start from both applications to the suite's LLNG issuer.
set -euo pipefail

here=$(dirname -- "$0")
"$here/server-upgrade-verify-markers.sh"
. "$here/server-upgrade-mail.sh"

IFS=$'\t' read -r login marker <"$upgrade_mail_file"
[[ "$login" =~ ^mbx_[a-f0-9]{32}$ && "$marker" =~ ^anas-upgrade-mail-[0-9TZ]+-[0-9]+$ ]] ||
  { echo "mail marker inventory is invalid" >&2; exit 1; }
state=$(upgrade_sql "$upgrade_mail_database" "SELECT state FROM mail.mailbox WHERE protocol_login = '$login'")
[[ "$state" == active ]] || { echo "seeded mailbox is no longer active: ${state:-missing}" >&2; exit 1; }
count=$(upgrade_mail_count "$login@mailboxes.anas.invalid" "$marker")
[[ "$count" == 1 ]] || { echo "seeded message count is $count, want 1" >&2; exit 1; }

domain=${ANAS_TEST_DOMAIN:-nas.test}
port=${ANAS_TEST_ENTRY_PORT:-9000}
# Traefik may publish a recreated container's route shortly after it is healthy.
request() {
  curl -skS --fail --noproxy '*' --connect-timeout 10 --max-time 60 --retry 20 --retry-delay 3 --retry-all-errors \
    --output /dev/null --write-out '%{http_code} %{redirect_url}' \
    --resolve "$1.$domain:$port:$ANAS_TEST_ENTRY_IP" "https://$1.$domain:$port$2"
}
[[ "$(request portal /health)" == '200 '* ]] || { echo "user portal health endpoint failed" >&2; exit 1; }
for host in mail portal; do
  read -r code location <<<"$(request "$host" /login)"
  [[ "$code" =~ ^30[23]$ && "$location" == "https://auth.$domain:$port/oauth2/authorize?"* ]] ||
    { echo "$host login does not start OIDC at the suite issuer (HTTP $code)" >&2; exit 1; }
done
printf 'upgrade_mail_verify=pass phase=%s messages=1 oidc=mail,portal\n' "${ANAS_UPGRADE_PHASE:-unknown}"
