#!/usr/bin/env bash
set -euo pipefail
umask 077

socket=${ANAS_TEST_DOCKER_SOCKET:-/run/anas-app-docker.sock}
prefix=${ANAS_TEST_CONTAINER_PREFIX:-anas_app_}
entry_ip=${ANAS_TEST_ENTRY_IP:-10.251.0.2}
entry_port=${ANAS_TEST_ENTRY_PORT:-9000}
domain=${ANAS_TEST_DOMAIN:-nas.test}
expected_user_oidc=8.10.1
case "${ANAS_UPGRADE_PHASE:-}" in
  upgraded|reapplied) expected_user_oidc=8.11.0 ;;
esac
probe_dir=$(mktemp -d)
cleanup_probe() {
  rm -f -- "$probe_dir/probe" "$probe_dir/download" "$probe_dir/cookies" \
    "$probe_dir/login.html" "$probe_dir/password" "$probe_dir/form"
  rmdir -- "$probe_dir"
}
trap cleanup_probe EXIT

docker_cmd() {
  docker -H "unix://$socket" "$@"
}

container() {
  printf '%s%s' "$prefix" "$1"
}

section() {
  printf '\n== %s ==\n' "$1"
}

https_code() {
  local host=$1
  local path=${2:-/}
  curl -skS --connect-timeout 10 --max-time 60 --output /dev/null --write-out '%{http_code}' \
    --resolve "$host:$entry_port:$entry_ip" "https://$host:$entry_port$path"
}

https_get() {
  local host=$1
  local path=${2:-/}
  curl -skS --connect-timeout 10 --max-time 60 \
    --resolve "$host:$entry_port:$entry_ip" "https://$host:$entry_port$path"
}

nextcloud_dav() {
  local basic_auth
  basic_auth=$(printf '%s:%s' "$nextcloud_admin" "$nextcloud_password" | base64 | tr -d '\n')
  printf 'Authorization: Basic %s\n' "$basic_auth" | curl -skS --fail \
    --connect-timeout 10 --max-time 60 --resolve "nc.$domain:$entry_port:$entry_ip" --header @- "$@"
}

occ() {
  docker_cmd exec "$(container nextcloud)" runuser -u www-data -- php /var/www/html/occ "$@"
}

wait_for_stack() {
  local attempt name state health ready
  for attempt in $(seq 1 180); do
    ready=true
    for name in "$@"; do
      if ! docker_cmd inspect "$name" >/dev/null 2>&1; then
        ready=false
        continue
      fi
      state=$(docker_cmd inspect --format '{{.State.Status}}' "$name")
      health=$(docker_cmd inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$name")
      if [ "$state" != running ] || [ "$health" = starting ] || [ "$health" = unhealthy ]; then
        ready=false
      fi
    done
    if [ "$ready" = true ]; then
      return 0
    fi
    sleep 10
  done
  docker_cmd ps -a
  return 1
}

expected=(
  "$(container traefik)"
  "$(container samba_dc)"
  "$(container postgres)"
  "$(container llng)"
  "$(container nextcloud)"
  "$(container nextcloud_cron)"
  "$(container nextcloud_push)"
  "$(container nextcloud_imaginary)"
  "$(container nextcloud_talk)"
  "$(container collabora)"
  "$(container meshcentral)"
  "$(container netbird_dashboard)"
  "$(container netbird_signal)"
  "$(container netbird_relay)"
  "$(container netbird_management)"
  "$(container lam)"
  "$(container eturnal)"
)

section "wait for application stack"
wait_for_stack "${expected[@]}"

section "container stability"
for name in "${expected[@]}"; do
  state=$(docker_cmd inspect --format '{{.State.Status}}' "$name")
  health=$(docker_cmd inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$name")
  restarts=$(docker_cmd inspect --format '{{.RestartCount}}' "$name")
  printf '%s state=%s health=%s restarts=%s\n' "$name" "$state" "$health" "$restarts"
  test "$state" = running
  test "$health" != unhealthy
  test "$restarts" -eq 0
done

section "service versions"
docker_cmd exec "$(container llng)" dpkg-query -W -f='llng=${Version}\n' lemonldap-ng
docker_cmd exec "$(container lam)" dpkg-query -W -f='lam=${Version}\n' ldap-account-manager
docker_cmd exec "$(container meshcentral)" node -e "console.log('meshcentral=' + require('/opt/meshcentral/meshcentral/package.json').version)"
docker_cmd inspect --format 'netbird_management={{.Config.Image}}' "$(container netbird_management)"
docker_cmd exec "$(container postgres)" postgres --version

section "nextcloud core and apps"
status_json=$(occ status --output=json)
printf '%s\n' "$status_json" | jq .
printf '%s\n' "$status_json" | jq -e '.installed == true and .maintenance == false and .versionstring == "34.0.2"' >/dev/null
apps_json=$(occ app:list --output=json)
printf '%s\n' "$apps_json" | jq '{enabled: [.enabled | keys[]]}'
printf '%s\n' "$apps_json" | jq -e --arg expected_user_oidc "$expected_user_oidc" '
  .enabled.richdocuments == "11.1.0" and
  .enabled.spreed == "24.0.3" and
  .enabled.previewgenerator == "5.14.0" and
  .enabled.notify_push == "1.3.5" and
  .enabled.memories == "8.1.0" and
  .enabled.user_oidc == $expected_user_oidc
' >/dev/null
for app in richdocuments spreed previewgenerator notify_push memories user_oidc user_ldap; do
  printf '%s\n' "$apps_json" | jq -e --arg app "$app" '.enabled[$app] != null' >/dev/null
  occ integrity:check-app "$app"
done
occ ldap:test-config s01
nextcloud_admin=$(docker_cmd exec "$(container nextcloud)" printenv NEXTCLOUD_ADMIN_USER)
[[ "$nextcloud_admin" =~ ^[A-Za-z0-9_.@-]+$ && "$nextcloud_admin" != -* ]]
occ user:info "$nextcloud_admin" >/dev/null
occ group:list admin | grep admin >/dev/null
occ config:system:get preview_imaginary_url | grep -F "$(container nextcloud_imaginary):9000" >/dev/null
test -n "$(occ config:system:get preview_imaginary_key)"
occ config:system:get redis host | grep -F "$(container nextcloud_redis)" >/dev/null
occ config:system:get memcache.locking | grep -F '\OC\Memcache\Redis' >/dev/null
occ config:app:get notify_push base_endpoint | grep -F "https://nc.$domain:$entry_port/push" >/dev/null
occ notify_push:self-test
occ talk:signaling:list
occ talk:turn:list
occ talk:stun:list
docker_cmd exec "$(container nextcloud)" test -f /run/nextcloud-tasks.ready
docker_cmd exec "$(container nextcloud)" test -f /var/www/html/.anas-state/memories-places.ready
docker_cmd exec "$(container postgres)" sh -ceu 'PGPASSWORD="$POSTGRES_PASSWORD" psql -X -h 127.0.0.1 -U "$POSTGRES_USER" -d nextcloud -Atc "select count(*) from oc_memories_planet"' | sed 's/^/memories_planet_rows=/'

section "nextcloud web and WebDAV"
test "$(https_code "nc.$domain" /status.php)" = 200
oidc_redirect=$(curl -skS --connect-timeout 10 --max-time 60 --output /dev/null \
  --write-out '%{http_code} %{redirect_url}' --resolve "nc.$domain:$entry_port:$entry_ip" \
  "https://nc.$domain:$entry_port/apps/user_oidc/login/1")
read -r oidc_status oidc_location <<<"$oidc_redirect"
[[ "$oidc_status" == 302 || "$oidc_status" == 303 ]]
[[ "$oidc_location" == "https://auth.$domain:$entry_port/oauth2/authorize?"* ]]
test "$(https_code "nc.$domain" /talk/api/v1/welcome)" = 200
probe_file="$probe_dir/probe"
download_file="$probe_dir/download"
printf 'anas-nextcloud-34-regression\n' >"$probe_file"
nextcloud_password=$(docker_cmd exec "$(container nextcloud)" sh -ec 'cat -- "$NEXTCLOUD_ADMIN_PASSWORD_FILE"')
test -n "$nextcloud_password"
dav_url="https://nc.$domain:$entry_port/remote.php/dav/files/$nextcloud_admin/anas-regression.txt"
nextcloud_dav -T "$probe_file" "$dav_url"
nextcloud_dav "$dav_url" -o "$download_file"
cmp "$probe_file" "$download_file"
nextcloud_dav -X PROPFIND -H 'Depth: 0' "$dav_url" | grep -F anas-regression.txt >/dev/null
unset nextcloud_password
rm -f "$probe_file" "$download_file"

section "office and application integrations"
test "$(https_code "collabora.$domain" /hosting/discovery)" = 200
occ config:app:get richdocuments wopi_url | grep -F "https://collabora.$domain:$entry_port" >/dev/null
occ config:app:get richdocuments public_wopi_url | grep -F "https://collabora.$domain:$entry_port" >/dev/null
occ richdocuments:activate-config
test "$(https_code "lam.$domain" /)" = 200
https_get "lam.$domain" / | grep -F 'LDAP Account Manager' >/dev/null
docker_cmd exec "$(container lam)" php -r '$c=json_decode(file_get_contents("/var/lib/ldap-account-manager/config/lam.conf"), true, 512, JSON_THROW_ON_ERROR); if (($c["ServerURL"] ?? "") === "") exit(1); echo "lam_profile=ok\n";'
docker_cmd exec "$(container lam)" php -r '$c=ldap_connect(getenv("SAMBA_DC_LDAPS_SERVER_URL")); ldap_set_option($c, LDAP_OPT_PROTOCOL_VERSION, 3); if (!ldap_bind($c, getenv("SAMBA_DC_LDAP_BIND_DN"), getenv("SAMBA_DC_LDAP_BIND_PASSWORD"))) exit(1); echo "lam_ldaps_bind=ok\n";'
meshcentral_redirect=$(curl -skS --connect-timeout 10 --max-time 60 --output /dev/null \
  --write-out '%{http_code} %{redirect_url}' --resolve "meshcentral.$domain:$entry_port:$entry_ip" \
  "https://meshcentral.$domain:$entry_port/")
read -r meshcentral_status meshcentral_location <<<"$meshcentral_redirect"
case "$meshcentral_status" in
  200) ;;
  302) [[ "$meshcentral_location" == "https://meshcentral.$domain:$entry_port/auth-oidc" ]] ;;
  *) exit 1 ;;
esac
docker_cmd exec "$(container meshcentral)" node -e "require('ldapauth-fork'); require('mysql2'); require('openid-client'); require('passport'); console.log('meshcentral_dependencies=ok')"
docker_cmd exec "$(container meshcentral)" node -e "JSON.parse(require('fs').readFileSync('/run/anas/config.json')); console.log('meshcentral_config=ok')"

section "llng SSO"
discovery=$(https_get "auth.$domain" /.well-known/openid-configuration)
printf '%s\n' "$discovery" | jq -e --arg issuer "https://auth.$domain:$entry_port/" '.issuer == $issuer' >/dev/null
test "$(https_code "auth.$domain" /saml/metadata)" = 200
manager_code=$(https_code "auth-manager.$domain" /)
case "$manager_code" in 200|302) ;; *) exit 1 ;; esac
docker_cmd exec "$(container llng)" jq -e --arg nextcloud_url "https://nc.$domain:$entry_port" '
  .oidcRPMetaDataOptions.netbird and .oidcRPMetaDataOptions.nextcloud and
  any(.applicationList | .. | objects;
    .type == "application" and (.options.uri == $nextcloud_url or .options.uri == ($nextcloud_url + "/")))
' /var/lib/lemonldap-ng/conf/lmConf-1.json >/dev/null
cookie_file="$probe_dir/cookies"
login_page="$probe_dir/login.html"
touch "$cookie_file"
curl -skS --resolve "auth.$domain:$entry_port:$entry_ip" -c "$cookie_file" -b "$cookie_file" \
  "https://auth.$domain:$entry_port/" -o "$login_page"
python3 - "$login_page" >"$probe_dir/form" <<'PY'
from html.parser import HTMLParser
from pathlib import Path
from sys import argv
from urllib.parse import urlencode

class LoginForms(HTMLParser):
    def __init__(self):
        super().__init__()
        self.forms = []
        self.active = None

    def handle_starttag(self, tag, attributes):
        attrs = dict(attributes)
        if tag == "form":
            self.active = (set(), {})
            self.forms.append(self.active)
        elif tag == "input" and self.active is not None and attrs.get("name"):
            names, hidden = self.active
            names.add(attrs["name"])
            if attrs.get("type") == "hidden":
                hidden[attrs["name"]] = attrs.get("value", "")

    def handle_endtag(self, tag):
        if tag == "form":
            self.active = None

page = LoginForms()
page.feed(Path(argv[1]).read_text(encoding="utf-8"))
forms = [hidden for names, hidden in page.forms if {"user", "password"} <= names]
if len(forms) != 1 or not forms[0].get("token"):
    raise SystemExit("LLNG login form or anti-CSRF token missing")
print(urlencode(forms[0]), end="")
PY
directory_admin=$(docker_cmd exec "$(container samba_dc)" printenv SAMBA_DC_ADMIN_NAME)
test -n "$directory_admin"
docker_cmd exec "$(container samba_dc)" sh -ec 'test -n "$SAMBA_DC_ADMIN_PASSWORD"; printf "%s" "$SAMBA_DC_ADMIN_PASSWORD"' >"$probe_dir/password"
curl -skS --resolve "auth.$domain:$entry_port:$entry_ip" -c "$cookie_file" -b "$cookie_file" \
  -H 'Accept: application/json' --data-binary "@$probe_dir/form" \
  --data-urlencode "user=$directory_admin" --data-urlencode "password@$probe_dir/password" \
  "https://auth.$domain:$entry_port/" -o "$login_page"
rm -f -- "$probe_dir/password" "$probe_dir/form"
awk -F '\t' '$6 == "lemonldap" && $7 != "" { found = 1 } END { exit !found }' "$cookie_file"
curl -skS --resolve "auth.$domain:$entry_port:$entry_ip" -c "$cookie_file" -b "$cookie_file" \
  "https://auth.$domain:$entry_port/" | grep -Ei 'logout|menu|applications' >/dev/null
curl -fskS --resolve "auth.$domain:$entry_port:$entry_ip" -c "$cookie_file" -b "$cookie_file" \
  "https://auth.$domain:$entry_port/?logout=1" -o /dev/null
rm -f "$cookie_file" "$login_page"

section "netbird"
test "$(https_code "netbird.$domain" /)" = 200
api_code=$(https_code "netbird.$domain" /api/health)
case "$api_code" in 200|401|403|404) ;; *) exit 1 ;; esac
signal_ws_code=$(https_code "netbird.$domain" /ws-proxy/signal)
management_ws_code=$(https_code "netbird.$domain" /ws-proxy/management)
relay_code=$(https_code "netbird.$domain" /relay)
printf 'api=%s signal_ws=%s management_ws=%s relay=%s\n' "$api_code" "$signal_ws_code" "$management_ws_code" "$relay_code"
key_bytes=$(docker_cmd exec "$(container netbird_management)" sh -lc \
  'jq -r .DataStoreEncryptionKey /etc/netbird/management.json | base64 -d | wc -c')
test "$key_bytes" -eq 32
docker_cmd exec "$(container netbird_management)" jq -e \
  '.StoreConfig.Engine == "sqlite" and .Relay.Secret != "" and .TURNConfig.TimeBasedCredentials == true and .HttpConfig.Address == "0.0.0.0:33073"' \
  /etc/netbird/management.json >/dev/null

printf '\nall application upgrade probes passed\n'
