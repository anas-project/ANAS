#!/usr/bin/env bash
# Seed for the modules-mail suite: the generic persistent-file markers (which
# include the user portal's data root) plus one message in a real mailbox.
set -euo pipefail

here=$(dirname -- "$0")
"$here/server-upgrade-seed-markers.sh"
. "$here/server-upgrade-mail.sh"

deadline=$((SECONDS + ${ANAS_UPGRADE_READY_TIMEOUT_SECONDS:-1200}))
while true; do
  login=$(upgrade_sql "$upgrade_mail_database" \
    "SELECT protocol_login FROM mail.mailbox WHERE state = 'active' ORDER BY protocol_login LIMIT 1")
  [[ -z "$login" ]] || break
  (( SECONDS < deadline )) || { echo "Mail created no active mailbox from the directory" >&2; exit 1; }
  sleep 2
done
[[ "$login" =~ ^mbx_[a-f0-9]{32}$ ]] || { echo "Mail returned an invalid mailbox login" >&2; exit 1; }

user=$login@mailboxes.anas.invalid
marker="anas-upgrade-mail-$(date -u +%Y%m%dT%H%M%SZ)-$$"
printf 'From: upgrade@nas.test\r\nTo: upgrade@nas.test\r\nSubject: %s\r\nMessage-ID: <%s@nas.test>\r\n\r\nbody %s\r\n' \
  "$marker" "$marker" "$marker" | upgrade_doveadm save -u "$user" -m INBOX
[[ "$(upgrade_mail_count "$user" "$marker")" == 1 ]] || { echo "seeded message is not readable" >&2; exit 1; }
printf '%s\t%s\n' "$login" "$marker" >"$upgrade_mail_file"
chmod 0600 "$upgrade_mail_file"
printf 'upgrade_mail_seed=pass messages=1\n'
