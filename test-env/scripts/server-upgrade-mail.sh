#!/usr/bin/env bash
# Sourced by the modules-mail seed and verify. The business object is one
# message stored by Dovecot in the first active mailbox that Mail created from
# the directory; its owner is read back from Mail's own database.

. "$(dirname -- "${BASH_SOURCE[0]}")/server-upgrade-postgres-sql.sh"
upgrade_mail_file=$ANAS_UPGRADE_WORKSPACE/.anas/upgrade-e2e-mail-message
upgrade_mail_database=$(docker inspect --format '{{range .Config.Env}}{{println .}}{{end}}' \
  "${ANAS_TEST_CONTAINER_PREFIX}mail" | sed -n 's/^MAIL_DB_NAME=//p')
[[ "$upgrade_mail_database" =~ ^[A-Za-z0-9_]+$ ]] || {
  echo "Mail database name is missing from the running service" >&2
  exit 1
}

upgrade_doveadm() {
  docker exec -i "${ANAS_TEST_CONTAINER_PREFIX}mail_dms" /usr/bin/doveadm "$@"
}

# Prints how many INBOX messages carry both the marker subject and its body.
upgrade_mail_count() {
  local user=$1 marker=$2 messages
  messages=$(upgrade_doveadm fetch -u "$user" text mailbox INBOX HEADER Subject "$marker") || return 1
  printf '%s\n' "$messages" | tr -d '\r' | awk -v body="body $marker" '$0 == body { count++ } END { print count + 0 }'
}
