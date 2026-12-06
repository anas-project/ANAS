#!/bin/bash

set -euo pipefail

# A container restart retains its writable /run directory. Never let an old
# ready marker expose a partially rebuilt client registry.
rm -f /run/llng-configured /var/lib/lemonldap-ng/conf/.anas-ready
mkdir -p /var/lib/anas-dirwatch
chown 33:33 /var/lib/anas-dirwatch
chmod 0700 /var/lib/anas-dirwatch

# The upstream FCGI server defaults to seven Perl workers. Small NAS hosts can
# use fewer; keep the native worker control rather than adding another server.
case "${LLNG_WORKERS:-2}" in
  [1-9]|[12][0-9]|3[0-2]) export NPROC="${LLNG_WORKERS:-2}" ;;
  *) echo 'LLNG_WORKERS must be between 1 and 32' >&2; exit 1 ;;
esac

# These paths are inherited Docker VOLUME declarations. Compose supplies fresh
# tmpfs mounts so they are explicit, non-persistent runtime state instead of
# anonymous Docker volumes. LLNG's authoritative configuration is mounted
# separately at /var/lib/lemonldap-ng/conf and sessions are stored in the DB.
/usr/local/bin/anas-llng-restore-runtime

# Sealed Hook files are root-readable. Publish only this non-secret stylesheet
# for Nginx; account policies are projected into native LLNG configuration by
# the root configurator and consumed there by both unprivileged processes.
install -m 0644 /opt/anas/portal-palette.css \
  /usr/share/lemonldap-ng/portal/htdocs/static/anas/palette.css

# Configuration uses the separate loopback reload listener while workers start.
# Every portal request waits for complete rules, including a loopback proxy.
cat >/etc/nginx/anas-ready.conf <<'NGINX'
# OIDC URLs and Referer headers can contain authorization codes and ID tokens.
access_log /dev/stdout anas_iam;
# Nginx error entries embed the original request and cannot redact its query.
# Keep request status in the safe access log and native LLNG service errors.
error_log /dev/null;
# Override the upstream http-level error redirect to the portal itself.
error_page 503 =503 @anas_unavailable;
location @anas_unavailable { return 503; }
set $anas_configuring 1;
if (-f /run/llng-configured) { set $anas_configuring 0; }
if ($anas_configuring = 1) { return 503; }
NGINX
for site in /etc/nginx/sites-enabled/*; do
  [ -f "$site" ] || continue
  sed -i '/^[[:space:]]*server[[:space:]]*{/a\    include /etc/nginx/anas-ready.conf;' "$site"
done

# LLNG's Nginx is the application-side trust boundary. Resolve forwarded
# addresses recursively, but only through the exact Traefik peer and any
# upstream proxies already validated by the Traefik module hook.
real_ip_config=/etc/nginx/sites-enabled/00-anas-real-ip.conf
{
  printf '%s\n' \
    'real_ip_header X-Forwarded-For;' \
    'real_ip_recursive on;' \
    "set_real_ip_from ${TRAEFIK_HOSTNAME};"
  if [ -n "${TRAEFIK_FORWARDED_HEADERS_TRUSTED_IPS:-}" ]; then
    IFS=',' read -ra trusted_proxies <<<"$TRAEFIK_FORWARDED_HEADERS_TRUSTED_IPS"
    for proxy in "${trusted_proxies[@]}"; do
      proxy=$(printf '%s' "$proxy" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
      case "$proxy" in
        ''|*[!0-9A-Fa-f:./]*)
          echo "invalid trusted upstream proxy IP or CIDR: $proxy" >&2
          exit 1
          ;;
      esac
      printf 'set_real_ip_from %s;\n' "$proxy"
    done
  fi
} >"$real_ip_config"
cat >>"$real_ip_config" <<'NGINX'
log_format anas_iam '$remote_addr [$time_local] "$request_method $uri $server_protocol" $status $body_bytes_sent';
NGINX

# Keep configuration reload on loopback. The upstream image has no reload
# virtual host, so CLI saves otherwise hit the default vhost and workers can
# continue serving an earlier RP registry.
cat >/etc/nginx/sites-enabled/01-anas-reload.conf <<'NGINX'
server {
  listen 127.0.0.1:8089;
  server_name localhost;
  location = /reload {
    include /etc/nginx/fastcgi_params;
    fastcgi_pass unix:/var/run/llng-fastcgi-server/llng-fastcgi.sock;
    fastcgi_param LLTYPE reload;
  }
  location / { return 404; }
}
NGINX

for name in BASE_DOMAIN DB_HOST DB_PASSWORD DB_POST DB_USER LLNG_DB_NAME LLNG_DB_TYPE LLNG_DOMAIN LLNG_DOMAIN_FULL LLNG_LDAP_AUTH_FILTER LLNG_LDAP_MAIL_FILTER LLNG_MANAGER_DOMAIN LLNG_MANAGER_DOMAIN_FULL SAMBA_DC_ADMIN_GROUP_NAME SAMBA_DC_BASE_GROUPS_DN SAMBA_DC_BASE_GROUPS_ROLE_DN SAMBA_DC_BASE_USERS_DN SAMBA_DC_LDAPS_PORT SAMBA_DC_LDAPS_SERVER_URL SAMBA_DC_PASSWORD_BIND_DN SAMBA_DC_PASSWORD_BIND_PASSWORD SAMBA_DC_USER_CLASS_FILTER SAMBA_DC_USER_ENABLED_FILTER SAMBA_DC_USER_COMPLEX_PASS SAMBA_DC_USER_MIN_PASS_LENGTH SAMBA_DC_USER_PASSWORD_HISTORY SERVER_NAME TRAEFIK_DOMAIN_FULL; do
  if [ -z "${!name:-}" ]; then
    echo "missing required environment variable: $name" >&2
    exit 1
  fi
done

# Keep the first-login password instructions aligned with the Samba domain
# policy. The catalog lives in the image layer, so this is safely regenerated
# on every container start and never becomes persistent configuration drift.
/usr/local/bin/anas-llng-configure-password-guidance

# PORTALUX-R-033: the login page's change-password entry (theme.js) opens the
# portal's restricted recovery page; its address comes from configuration only.
portal_home=/usr/share/lemonldap-ng/portal/htdocs/static/anas/portal.json
if [ -n "${LLNG_PORTAL_HOME_URL:-}" ]; then
  jq -n --arg home "$LLNG_PORTAL_HOME_URL" '{home: $home}' >"$portal_home"
else
  rm -f "$portal_home"
fi

ca="/certs/${ANAS_TLS_INTERNAL_CA_NAME:-anas-internal-ca.crt}"
if [ -s "$ca" ]; then
  install -m 0644 "$ca" /usr/local/share/ca-certificates/anas-internal-ca.crt
  update-ca-certificates
fi

until nc -z "$DB_HOST" "$DB_POST"; do
  echo "Waiting for $DB_HOST:$DB_POST"
  sleep 2
done

if [ "$LLNG_DB_TYPE" = postgres ]; then
  # Load the SQL driver before FastCGI starts its request timeout. An alarm
  # during lazy require leaves DBD::Pg poisoned in a persistent worker's %INC.
  # The native entrypoint inherits this standard Perl startup option.
  export PERL5OPT="${PERL5OPT:+${PERL5OPT} }-MDBD::Pg"
  browseable_db_config=Apache::Session::Browseable::PgJSON
  db_config="DBI:Pg:database=${LLNG_DB_NAME};host=${DB_HOST};port=${DB_POST}"
  sed "s/{{LLNG_DB_NAME}}/${LLNG_DB_NAME}/g" /opt/anas/postgre_init.sql >/tmp/anas-llng-init.sql
  PGPASSWORD="$DB_PASSWORD" psql -v ON_ERROR_STOP=1 -h "$DB_HOST" -p "$DB_POST" -U "$DB_USER" -f /tmp/anas-llng-init.sql
elif [ "$LLNG_DB_TYPE" = mariadb ]; then
  browseable_db_config=Apache::Session::Browseable::MySQL
  db_config="DBI:mysql:database=${LLNG_DB_NAME};host=${DB_HOST};port=${DB_POST}"
  sed "s/{{LLNG_DB_NAME}}/${LLNG_DB_NAME}/g" /opt/anas/mysql_init.sql >/tmp/anas-llng-init.sql
  mysql -h "$DB_HOST" -P "$DB_POST" -u "$DB_USER" -p"$DB_PASSWORD" </tmp/anas-llng-init.sql
else
  echo "unsupported LLNG_DB_TYPE: $LLNG_DB_TYPE" >&2
  exit 1
fi
export browseable_db_config db_config

template_variables='${LLNG_MANAGER_DOMAIN_FULL} ${LLNG_MANAGER_DOMAIN} ${LLNG_DOMAIN} ${SAMBA_DC_ADMIN_GROUP_NAME} ${BASE_DOMAIN} ${LLNG_DOMAIN_FULL} ${SAMBA_DC_LDAPS_SERVER_URL} ${SAMBA_DC_LDAPS_PORT} ${SAMBA_DC_PASSWORD_BIND_DN} ${SAMBA_DC_PASSWORD_BIND_PASSWORD} ${SAMBA_DC_BASE_USERS_DN} ${SAMBA_DC_BASE_GROUPS_ROLE_DN} ${SAMBA_DC_BASE_GROUPS_DN} ${LLNG_LDAP_AUTH_FILTER} ${LLNG_LDAP_MAIL_FILTER} ${SERVER_NAME} ${TRAEFIK_DOMAIN_FULL} ${browseable_db_config} ${db_config} ${DB_USER} ${DB_PASSWORD}'
cp /opt/anas/lmConf.json /tmp/anas-lmConf.template
for name in LLNG_MANAGER_DOMAIN_FULL LLNG_MANAGER_DOMAIN LLNG_DOMAIN SAMBA_DC_ADMIN_GROUP_NAME BASE_DOMAIN LLNG_DOMAIN_FULL SAMBA_DC_LDAPS_SERVER_URL SAMBA_DC_LDAPS_PORT SAMBA_DC_PASSWORD_BIND_DN SAMBA_DC_PASSWORD_BIND_PASSWORD SAMBA_DC_BASE_USERS_DN SAMBA_DC_BASE_GROUPS_ROLE_DN SAMBA_DC_BASE_GROUPS_DN LLNG_LDAP_AUTH_FILTER LLNG_LDAP_MAIL_FILTER SERVER_NAME TRAEFIK_DOMAIN_FULL browseable_db_config db_config DB_USER DB_PASSWORD; do
  printf -v replacement '${%s}' "$name"
  sed -i "s/{{${name}}}/${replacement}/g" /tmp/anas-lmConf.template
done
envsubst "$template_variables" </tmp/anas-lmConf.template | jq -f /opt/anas/authentication.jq >/tmp/anas-lmConf.json
jq empty /tmp/anas-lmConf.json
perl -MYAML=Dump -MJSON=decode_json -0777 -ne 'print Dump(decode_json($_))' \
  /tmp/anas-lmConf.json >/tmp/llng_config_custom.yaml

/usr/local/bin/anas-configure-clients.sh &

exec /bin/sh /docker-entrypoint.sh
