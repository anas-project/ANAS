#!/bin/bash
# TEST_CASES: TEMP-T-021
set -o pipefail

. /usr/local/bin/nextcloud-download.sh

occ() {
  runuser -u www-data -- php /var/www/html/occ "$@"
}

rm -f /run/nextcloud-tasks.ready

php /usr/local/bin/anas-nextcloud-upload-fix.php /var/www/html || exit 1

if [ "$NEXTCLOUD_RM_SKELETON_FILES" == "true" ]; then 
  rm -rf /var/www/html/core/skeleton/*
  mkdir -p /var/www/html/core/skeleton/Documents
  mkdir -p /var/www/html/core/skeleton/Photos
fi

user_app_path='/var/www/html/custom_apps'
retry_occ() {
  local attempt
  for attempt in 1 2 3 4 5; do
    if "$@"; then
      return 0
    fi
    echo "Command failed (attempt $attempt/5): $*"
    sleep 5
  done
  return 1
}

install_app_once() {
  local app_name="$1"
  local output status github_url archive download_url

  output=$(occ app:install "$app_name" 2>&1)
  status=$?
  printf '%s\n' "$output"
  if [ "$status" -eq 0 ]; then
    return 0
  fi

  if [ "$CHINESE_SPEEDUP" != "true" ]; then
    return "$status"
  fi
  github_url=$(printf '%s\n' "$output" | \
    sed -n 's#.*\(https://github\.com/[^ ]*\.tar\.gz\).*#\1#p' | head -n 1)
  if [ -z "$github_url" ]; then
    return "$status"
  fi

  if [ -z "${GITHUB_DOWNLOAD_PROXY_PREFIX:-}" ]; then
    return "$status"
  fi
  archive=$(mktemp)
  download_url=$(nextcloud_download_url "$github_url")
  echo "Direct GitHub download failed; retrying $app_name from $download_url"
  if ! curl -fsSL --retry 3 --connect-timeout 15 --max-time 300 \
    "$download_url" -o "$archive"; then
    rm -f "$archive"
    return "$status"
  fi
  if ! tar -xzf "$archive" -C "$user_app_path"; then
    rm -f "$archive"
    return "$status"
  fi
  rm -f "$archive"
  [ -d "$user_app_path/$app_name" ]
}

# The fixed releases are the signed App Store archives. The checksums also
# apply when an installation uses a configured download mirror.
pinned_app_release() {
  case "$1" in
    richdocuments) printf '%s\n' '11.1.0 113507ed80870aa1d7cf7a4ab3c6d11aa9d4d1788eab0fb0e12f60cfca12da4f' ;;
    spreed) printf '%s\n' '24.0.3 61f39b997c2c0005cebd308dce3b2143d93578b86f0f411010cddb2ad31d1f93' ;;
    previewgenerator) printf '%s\n' '5.14.0 8a9e20a883f67224f8e73947afb476d9809bd7991ac0cd92d7fafcedbe65ca87' ;;
    notify_push) printf '%s\n' '1.3.5 8f23bd4c355cff1527a54c30dc668e635239c7eae8900c6de4526d32bab54806' ;;
    memories) printf '%s\n' '8.1.0 490d603dd7c8085a8d04933474939f28827f135b4105c0503a345d6ff98a6f4e' ;;
    user_oidc) printf '%s\n' '8.11.0 887920504c2f0e0d055abd66225ee7b66d756f50fe5a3739779d6b2ce108633f' ;;
  esac
}

restore_memories_places_source() {
  local places_file backup proxy_prefix
  places_file="$user_app_path/memories/lib/Service/Places.php"
  backup="/var/www/html/.anas-backups/memories-Places.php"
  [ -f "$places_file" ] || return 0
  if [ -f "$backup" ]; then
    cp -p "$backup" "$places_file"
    return
  fi
  proxy_prefix="${GITHUB_DOWNLOAD_PROXY_PREFIX:-}"
  if [ -n "$proxy_prefix" ]; then
    sed -i \
      -e "s#${proxy_prefix%/}/github.com/pulsejet/memories-assets/#https://github.com/pulsejet/memories-assets/#" \
      -e "s#${proxy_prefix}https://github.com/pulsejet/memories-assets/#https://github.com/pulsejet/memories-assets/#" \
      "$places_file"
  fi
}

memories_places_archive='/var/www/html/.anas-cache/planet_coarse_boundaries.zip'
memories_places_sha256='b443fc32dfdd26dd27b3c2def96da865841b6210473e3360da191f725f14dc55'

validate_memories_places_archive() {
  printf '%s  %s\n' "$memories_places_sha256" "$memories_places_archive" | \
    sha256sum -c - >/dev/null || return 1
  php -r '
    $zip = new ZipArchive();
    $status = $zip->open($argv[1]);
    if ($status !== true) {
      exit(1);
    }
    $valid = $zip->locateName("planet_coarse_boundaries.txt") !== false;
    $zip->close();
    exit($valid ? 0 : 1);
  ' "$memories_places_archive"
}

prepare_memories_places_archive() {
  local attempt download_url

  if [ -s "$memories_places_archive" ] && validate_memories_places_archive; then
    echo "Using cached Memories places archive"
    return 0
  fi

  mkdir -p "$(dirname "$memories_places_archive")"
  download_url=$(nextcloud_download_url 'https://github.com/pulsejet/memories-assets/releases/download/geo-0.0.4/planet_coarse_boundaries.zip')

  for attempt in 1 2 3 4 5; do
    echo "Downloading Memories places archive from $download_url (attempt $attempt/5)"
    if curl -fL --retry 5 --retry-delay 2 --retry-all-errors \
      --connect-timeout 20 --max-time 3600 -C - \
      "$download_url" -o "$memories_places_archive"; then
      if validate_memories_places_archive; then
        return 0
      fi
      echo "Downloaded Memories places archive is invalid"
      rm -f "$memories_places_archive"
    fi
    sleep 5
  done
  return 1
}

valid_app_archive() {
  local archive=$1 checksum=$2
  [ -s "$archive" ] || return 1
  if [ -n "$checksum" ]; then
    printf '%s  %s\n' "$checksum" "$archive" | sha256sum -c - >/dev/null
  else
    tar -tzf "$archive" >/dev/null 2>&1
  fi
}

install_app_from_store_mirror() {
  local app_name="$1"
  local version version_pin checksum appstore_cache appstore_request_url release release_version download_url archive
  read -r version_pin checksum <<< "$(pinned_app_release "$app_name")"
  if [ -n "$version_pin" ] && [ -z "${NEXTCLOUD_APPSTORE_URL:-}" ]; then
    release_version=$version_pin
    if [ "$app_name" = memories ]; then
      download_url="https://github.com/pulsejet/memories/releases/download/v$version_pin/memories.tar.gz"
    else
      download_url="https://github.com/nextcloud-releases/$app_name/releases/download/v$version_pin/$app_name-v$version_pin.tar.gz"
    fi
  else
    version=$(occ status --output=json | jq -er '.versionstring') || return 1
    appstore_cache="/tmp/nextcloud-appstore-$version.json"
    if ! jq -e 'type == "array"' "$appstore_cache" >/dev/null 2>&1; then
      appstore_request_url=$(nextcloud_appstore_platform_url "$version")
      echo "Fetching Nextcloud app metadata from $appstore_request_url"
      curl -fsSL --compressed --retry 3 --connect-timeout 15 --max-time 120 \
        "$appstore_request_url" -o "$appstore_cache.part" &&
        jq -e 'type == "array"' "$appstore_cache.part" >/dev/null &&
        mv -f "$appstore_cache.part" "$appstore_cache" || return 1
    fi
    release=$(jq -ec --arg app "$app_name" --arg pin "$version_pin" '
      map(select(.id == $app))[0].releases
      | map(select(.version | test("-") | not))
      | if $pin == "" then
          sort_by(.version | split(".") | map(tonumber)) | last
        else
          map(select(.version == $pin)) | last
        end
    ' "$appstore_cache") || return 1
    release_version=$(printf '%s' "$release" | jq -er '.version') || return 1
    download_url=$(printf '%s' "$release" | jq -er '.download') || return 1
  fi

  download_url=$(nextcloud_download_url "$download_url")
  mkdir -p /var/www/html/.anas-cache/apps || return 1
  archive="/var/www/html/.anas-cache/apps/$app_name-$release_version.tar.gz"
  echo "Installing $app_name from $download_url"
  if ! valid_app_archive "$archive" "$checksum"; then
    curl -fL --retry 5 --retry-delay 2 --retry-all-errors --connect-timeout 20 --max-time 3600 \
      "$download_url" -o "$archive.part" || return 1
    valid_app_archive "$archive.part" "$checksum" && mv -f "$archive.part" "$archive" || return 1
  fi
  if ! tar -xzf "$archive" -C "$user_app_path"; then
    return 1
  fi
  if [ -d "$user_app_path/$app_name" ]; then
    echo "Installed $app_name $release_version from the configured app source"
    return 0
  fi
  return 1
}

retry_install_app() {
  local app_name="$1"
  local attempt
  for attempt in 1 2 3 4 5; do
    if install_app_from_store_mirror "$app_name"; then
      return 0
    fi
    if [ -z "$(pinned_app_release "$app_name")" ] && install_app_once "$app_name"; then
      return 0
    fi
    echo "App install failed (attempt $attempt/5): $app_name"
    sleep 5
  done
  return 1
}

install_and_enable_app() { # $1 app name
  local installed_now=0 version_pin installed_version
  read -r version_pin _ <<< "$(pinned_app_release "$1")"
  if [ -d "$user_app_path/$1" ] && [ -n "$version_pin" ]; then
    installed_version=$(awk -F'[<>]' '/<version>/{print $3; exit}' "$user_app_path/$1/appinfo/info.xml")
    if [ "$installed_version" != "$version_pin" ]; then
      echo "Replacing $1 $installed_version with pinned compatible version $version_pin"
      occ app:disable "$1" || true
      rm -rf "$user_app_path/$1"
    fi
  fi
  if ! [ -d "$user_app_path/$1" ]; then
    retry_install_app "$1" || {
      echo "Unable to install required Nextcloud app: $1"
      exit 1
    }
    installed_now=1
  fi
  if [ "$SKIP_UPDATE" != 1 ] && [ "$installed_now" -eq 0 ] && [ -z "$version_pin" ]; then
    retry_occ occ app:update "$1" || {
      echo "Unable to update required Nextcloud app: $1"
      exit 1
    }
  fi
  if [ "$(occ config:app:get $1 enabled)" != "yes" ]; then
    retry_occ occ app:enable "$1" || {
      echo "Unable to enable required Nextcloud app: $1"
      exit 1
    }
    if [ "$(occ config:app:get $1 enabled)" != "yes" ]; then\
      echo -e "Error\n$1 app enable failed"
      exit 1
    fi
  fi
  if [ "$1" = "memories" ]; then
    restore_memories_places_source
  fi
  if ! occ integrity:check-app "$1" >/dev/null; then
    echo "Integrity check failed for required Nextcloud app: $1"
    exit 1
  fi
}

setup_memories_places() {
  local places_file backup marker progress_marker log_file

  marker="/var/www/html/.anas-state/memories-places.ready"
  progress_marker="/var/www/html/.anas-state/memories-places.in-progress"
  log_file="/var/www/html/.anas-state/memories-places.log"
  if [ -f "$marker" ]; then
    echo "Memories places data is already initialized"
    return 0
  fi
  if [ -f "$progress_marker" ] && pgrep -f 'occ memories:places-setup' >/dev/null; then
    echo "Memories places data import is already running"
    return 0
  fi
  rm -f "$progress_marker"

  if ! prepare_memories_places_archive; then
    echo "Unable to download a valid Memories places archive"
    return 1
  fi

  places_file="$user_app_path/memories/lib/Service/Places.php"
  backup="/var/www/html/.anas-backups/memories-Places.php"
  mkdir -p "$(dirname "$backup")"
  restore_memories_places_source
  cp -p "$places_file" "$backup"
  sed -i \
    "s#^const PLANET_URL = .*#const PLANET_URL = 'file://${memories_places_archive}';#" \
    "$places_file"
  mkdir -p "$(dirname "$marker")"
  touch "$progress_marker"
  (
    status=1
    for attempt in 1 2 3 4 5; do
      occ memories:places-setup --force \
        --transaction-size "${NEXTCLOUD_MEMORIES_PLACES_TRANSACTION_SIZE:-10000}" && {
          status=0
          break
        }
      status=$?
      echo "Memories places setup failed (attempt $attempt/5)"
      sleep 5
    done
    cp -p "$backup" "$places_file"
    if ! occ integrity:check-app memories >/dev/null; then
      echo "Integrity check failed after Memories places setup"
      status=1
    fi
    if [ "$status" -eq 0 ]; then
      touch "$marker"
    fi
    rm -f "$progress_marker"
    exit "$status"
  ) >>"$log_file" 2>&1 &
  echo "Memories places data import started in background"
  return 0
}

disable_app() { # $1 app name
  if [ -d "$user_app_path/$1" ]; then
    occ app:disable $1
  fi
}

import_occ() { # $1 json string
  echo "occ config:import $1"
  echo "$1" | occ config:import
}

echo "Config setting"

config_system='{}'
# Defaults never force a signed-in user's preference. When no user preference
# exists, Nextcloud still considers the browser before these fallback values.
echo "Set https $NEXTCLOUD_DOMAIN_FULL"
config_system=$(cat <<EOF
{
  "system": {
    "default_phone_region": "$NEXTCLOUD_PHONE_REGION",
    "default_language": "$NEXTCLOUD_LANGUAGE",
    "default_locale": "$NEXTCLOUD_LOCALE",
    "overwriteprotocol": "https",
    "trusted_domains": [
      "$NEXTCLOUD_DOMAIN_PORT"
    ],
    "overwrite.cli.url": "$NEXTCLOUD_DOMAIN_FULL",
    "overwritehost": "$NEXTCLOUD_DOMAIN_PORT",
    "allow_local_remote_servers": true,
    "log_rotate_size": 10485760
  }
}
EOF
)

# Set log level
occ log:manage --level $NEXTCLOUD_LOG_LEVEL

import_occ "$config_system" || exit 1

# Apply the official trash-bin settings with their native Nextcloud types.
# A failed write must prevent startup from being marked ready.
occ config:system:set files.trash.delete --type=boolean --value="$NEXTCLOUD_FILES_TRASH_DELETE" || exit 1
occ config:system:set trashbin_retention_obligation --type=string --value="$NEXTCLOUD_TRASHBIN_RETENTION_OBLIGATION" || exit 1

# cron
echo "Set occ background:cron"
occ background:cron

# Samba AD is authoritative for directory-account passwords. Nextcloud's
# password_policy app otherwise adds unrelated defaults (common-password and
# HIBP checks) and models complexity differently from AD's category rule.
# Preserve the existing policy for share passwords in its own v34 context
# before making the account context a faithful, non-conflicting AD preflight.
password_policy_value() {
  occ config:app:get password_policy "$1" 2>/dev/null || printf '%s\n' "$2"
}

password_contexts=$(password_policy_value passwordContexts '["account"]')
case "$password_contexts" in
  *sharing*) ;;
  *)
    occ config:app:set password_policy minLength_sharing \
      --no-interaction --type=integer --value="$(password_policy_value minLength 10)"
    occ config:app:set password_policy enforceNonCommonPassword_sharing \
      --no-interaction --type=boolean --value="$(password_policy_value enforceNonCommonPassword true)"
    occ config:app:set password_policy enforceHaveIBeenPwned_sharing \
      --no-interaction --type=boolean --value="$(password_policy_value enforceHaveIBeenPwned true)"
    occ config:app:set password_policy enforceNumericCharacters_sharing \
      --no-interaction --type=boolean --value="$(password_policy_value enforceNumericCharacters false)"
    occ config:app:set password_policy enforceSpecialCharacters_sharing \
      --no-interaction --type=boolean --value="$(password_policy_value enforceSpecialCharacters false)"
    occ config:app:set password_policy enforceUpperLowerCase_sharing \
      --no-interaction --type=boolean --value="$(password_policy_value enforceUpperLowerCase false)"
    occ config:app:set password_policy passwordContexts \
      --no-interaction --type=array --value='["account","sharing"]'
    ;;
esac

occ config:app:set password_policy minLength \
  --no-interaction --type=integer --value="$SAMBA_DC_USER_MIN_PASS_LENGTH"
for password_policy_key in \
  enforceNonCommonPassword \
  enforceHaveIBeenPwned \
  enforceNumericCharacters \
  enforceSpecialCharacters \
  enforceUpperLowerCase
do
  occ config:app:set password_policy "$password_policy_key" \
    --no-interaction --type=boolean --value=false
done
occ config:app:set password_policy historySize --no-interaction --type=integer --value=0
occ config:app:set password_policy expiration --no-interaction --type=integer --value=0
occ config:app:set password_policy maximumLoginAttempts --no-interaction --type=integer --value=0

# trusted_proxies
traefik_proxy_ip=''
for attempt in $(seq 1 30); do
  traefik_proxy_ip=$(getent ahostsv4 "$TRAEFIK_HOSTNAME" | awk 'NR == 1 { print $1 }' || true)
  if [ -n "$traefik_proxy_ip" ]; then
    break
  fi
  sleep 1
done
if [ -z "$traefik_proxy_ip" ]; then
  echo "Unable to resolve Traefik container: $TRAEFIK_HOSTNAME" >&2
  exit 1
fi
occ config:system:delete trusted_proxies >/dev/null 2>&1 || true
trusted_proxy_index=0
occ config:system:set trusted_proxies "$trusted_proxy_index" --value="$traefik_proxy_ip"
trusted_proxy_index=$((trusted_proxy_index + 1))
if [ -n "${TRAEFIK_FORWARDED_HEADERS_TRUSTED_IPS:-}" ]; then
  IFS=',' read -ra trusted_upstream_proxies <<<"$TRAEFIK_FORWARDED_HEADERS_TRUSTED_IPS"
  for trusted_upstream_proxy in "${trusted_upstream_proxies[@]}"; do
    trusted_upstream_proxy=$(printf '%s' "$trusted_upstream_proxy" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
    [ -n "$trusted_upstream_proxy" ] || continue
    occ config:system:set trusted_proxies "$trusted_proxy_index" --value="$trusted_upstream_proxy"
    trusted_proxy_index=$((trusted_proxy_index + 1))
  done
fi
occ config:system:set forwarded_for_headers 0 --value="HTTP_X_FORWARDED_FOR"

# install apps
# user_app_path='/var/www/userapps'
# install_app() { # $1 filename, $2 app name
  # tar -xzf /root/$1 -C $user_app_path/$2
#   occ app:install $2
# }
# install_app "ldap_write_support-1.8.0.tar.gz" "ldap_write_support"

# collectives notes memories deck tasks ncdownloader news maps passwords forms groupfolders calendar impersonate polls tables bookmarks 
# files_markdown camerarawpreviews files_pdfviewer previewgenerator files_lock files_retention quota_warning files_texteditor 
# files_accesscontrol
# files_automatedtagging flow_notifications drawio workflow_script unsplash approval
# Mastodon Jira OpenProject Mattermost Jitsi 
echo "Install apps"

echo "Install collabora office"
if [ -n "$COLLABORA_DOMAIN_FULL" ]; then
  app_name='richdocuments'
  install_and_enable_app $app_name
  traefik_ipv4=$(getent ahostsv4 "$TRAEFIK_HOSTNAME" | awk 'NR == 1 { print $1 }')
  # Collabora reaches the public Nextcloud URL through Traefik. Docker hairpin
  # routing can make that request appear from the bridge gateway instead of the
  # Collabora container IP, so allow the shared Traefik subnet.
  collabora_wopi_allowlist=$(php -r '
    $target = ip2long($argv[1]);
    foreach (net_get_interfaces() as $interface) {
      foreach (($interface["unicast"] ?? []) as $address) {
        if (($address["family"] ?? null) !== 2) {
          continue;
        }
        $mask = ip2long($address["netmask"]);
        if (($target & $mask) === (ip2long($address["address"]) & $mask)) {
          echo long2ip($target & $mask) . "/" . substr_count(decbin($mask & 0xffffffff), "1");
          exit;
        }
      }
    }
  ' "$traefik_ipv4")
  if [ -z "$collabora_wopi_allowlist" ]; then
    echo "Unable to determine the Traefik network for the WOPI allowlist" >&2
    exit 1
  fi
  # TODO: ipv6
  richdocuments_config=$(jq -n \
    --arg url "$COLLABORA_DOMAIN_FULL" \
    --arg allowlist "$collabora_wopi_allowlist" \
    '{apps:{richdocuments:{doc_format:"ooxml",public_wopi_url:$url,wopi_url:$url,wopi_allowlist:$allowlist}}}')
  import_occ "$richdocuments_config"
  # Collabora depends on Nextcloud readiness, so activation cannot block this
  # task. The bounded worker checks discovery with the existing CA trust and
  # retries the official command after Collabora's proxy route is available.
  /usr/local/bin/anas-office-activate.sh /run/nextcloud-office.ready 900 &
else
  disable_app 'richdocuments'
fi

echo "Install talk"
if [ "$NEXTCLOUD_TALK_ENABLED" == "true" ]; then
  app_name='spreed'
  install_and_enable_app $app_name
  occ config:app:set spreed stun_servers --value "[]"
  occ talk:stun:add "$TURN_DOMAIN_PORT"
  occ config:app:set spreed turn_servers --value "[]"
  occ talk:turn:add "turn" "$TURN_DOMAIN_PORT" "udp,tcp" --secret="$TURN_SECRET"
  occ config:app:set spreed signaling_servers --value "{}"
  occ talk:signaling:add "$NEXTCLOUD_TALK_SIGNALING_DOMAIN_FULL" "$TALK_SIGNALING_SECRET" --verify
else
  disable_app 'spreed'
fi

echo "Install Preview Generator"
install_and_enable_app "previewgenerator"

# Imaginary
echo "Install Imaginary & set preview & Setup redis"

config_imaginary=$(cat <<EOF
{
  "system": {
    "preview_max_x": 2048,
    "preview_max_y": 2048,
    "preview_imaginary_url": "http://$NEXTCLOUD_IMAGINARY_HOSTNAME:9000",
    "preview_imaginary_key": "$NEXTCLOUD_IMAGINARY_SECRET",
    "enable_previews": true,
    "filelocking.enabled": true,
    "redis": {
      "host": "$NEXTCLOUD_REDIS_HOSTNAME",
      "port": "$NEXTCLOUD_REDIS_PORT"
    }
  },
  "apps": {
    "preview": {
      "jpeg_quality": "60"
    }
  }
}
EOF
)

config_imaginary_provides=$(echo '
{
  "system": {
    "enabledPreviewProviders": [
      "OC\\Preview\\Imaginary",
      "OC\\Preview\\Image",
      "OC\\Preview\\MarkDown",
      "OC\\Preview\\MP3",
      "OC\\Preview\\TXT",
      "OC\\Preview\\OpenDocument",
      "OC\\Preview\\Movie",
      "OC\\Preview\\Krita",
      "OC\\Preview\\Epub",
      "OC\\Preview\\MKV",
      "OC\\Preview\\MP4",
      "OC\\Preview\\AVI"
    ],
    "memcache.locking": "\\OC\\Memcache\\Redis"
  }
}
'
)

config_imaginary=$(echo "$config_imaginary" "$config_imaginary_provides" | jq -s '.[0] * .[1]')
import_occ "$config_imaginary"

echo "Install notify_push"
app_name='notify_push'
install_and_enable_app $app_name
notify_push_ip=''
for attempt in $(seq 1 30); do
  notify_push_ip=$(getent ahostsv4 "$NEXTCLOUD_PUSH_HOSTNAME" | awk 'NR == 1 { print $1 }' || true)
  if [ -n "$notify_push_ip" ]; then
    break
  fi
  sleep 1
done
if [ -z "$notify_push_ip" ]; then
  echo "Unable to resolve notify_push container: $NEXTCLOUD_PUSH_HOSTNAME" >&2
  exit 1
fi
occ config:system:set trusted_proxies "$trusted_proxy_index" --value="$notify_push_ip"
trusted_proxy_index=$((trusted_proxy_index + 1))
occ config:system:set trusted_proxies "$trusted_proxy_index" --value="127.0.0.1"
trusted_proxy_index=$((trusted_proxy_index + 1))
occ config:system:set trusted_proxies "$trusted_proxy_index" --value="::1"
occ config:app:set notify_push base_endpoint --value="$NEXTCLOUD_DOMAIN_FULL/push"

echo "Set LDAP"

occ app:enable user_ldap
LDAP_CONFIG_NAME="s01"

if ! occ ldap:show-config "$LDAP_CONFIG_NAME" >/dev/null 2>&1; then
  occ ldap:create-empty-config
fi

if ! occ ldap:show-config "$LDAP_CONFIG_NAME" >/dev/null 2>&1; then
  echo "Unable to create LDAP configuration $LDAP_CONFIG_NAME" >&2
  exit 1
fi

set_ldap_config() {
  occ ldap:set-config "$LDAP_CONFIG_NAME" "$1" "$2"
}

IFS=',' read -ra attrs_array <<< "$SAMBA_DC_USER_LOGIN_ATTRS,$SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE"
attrs=""
for attr in "${attrs_array[@]}"; do
  [ -z "${attr//[[:space:]]/}" ] && continue
  [ -n "$attrs" ] && attrs="${attrs}"$'\n'
  attrs="${attrs}${attr}"
done

set_ldap_config ldapPort "$SAMBA_DC_LDAPS_PORT"
set_ldap_config ldapAgentName "$SAMBA_DC_PASSWORD_BIND_DN"
set_ldap_config ldapBase "$SAMBA_DC_BASE_DN"
set_ldap_config ldapBaseGroups "$SAMBA_DC_BASE_GROUPS_ROLE_DN"
set_ldap_config ldapBaseUsers "$SAMBA_DC_BASE_USERS_DN"
set_ldap_config ldapGroupFilter "$SAMBA_DC_GROUP_CLASS_FILTER"
set_ldap_config ldapGroupFilterObjectclass "$SAMBA_DC_GROUP_CLASS_NAME"
set_ldap_config ldapGroupDisplayName "$SAMBA_DC_GROUP_DISPLAY_NAME"
set_ldap_config ldapGroupMemberAssocAttr "$SAMBA_DC_GROUP_MEMBER_ATTR"
set_ldap_config ldapHost "$SAMBA_DC_LDAPS_SERVER_URL"
set_ldap_config ldapLoginFilter "$NEXTCLOUD_USER_LOGIN_FILTER"
set_ldap_config ldapUserFilter "$NEXTCLOUD_USER_FILTER"
set_ldap_config ldapExpertUsernameAttr "$SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE"
set_ldap_config ldapUserFilterObjectclass "$SAMBA_DC_USER_CLASS_NAME"
set_ldap_config ldapUserDisplayName "$SAMBA_DC_USER_DISPLAY_NAME"
set_ldap_config ldapAttributesForUserSearch "$attrs"
set_ldap_config ldapEmailAttribute "$SAMBA_DC_USER_EMAIL"
set_ldap_config ldapNestedGroups 1
set_ldap_config ldapUserFilterMode 1
set_ldap_config ldapGroupFilterMode 1
set_ldap_config ldapLoginFilterMode 1
set_ldap_config ldapExpertUUIDGroupAttr "$SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE"
set_ldap_config ldapExpertUUIDUserAttr "$SAMBA_DC_IDENTITY_ANCHOR_ATTRIBUTE"
set_ldap_config turnOnPasswordChange 1

if [ -n "$NEXTCLOUD_DEFAULT_QUOTA" ]; then
  set_ldap_config ldapQuotaDefault "$NEXTCLOUD_DEFAULT_QUOTA"
fi

if ! printf '%s' "$SAMBA_DC_PASSWORD_BIND_PASSWORD" | runuser -u www-data -- \
  php /usr/local/bin/anas-nextcloud-ldap-password.php "$LDAP_CONFIG_NAME" >/dev/null 2>&1; then
  echo "Unable to configure managed LDAP credential" >&2
  exit 1
fi
set_ldap_config ldapConfigurationActive 1

echo "occ ldap:test-config s01"
occ ldap:test-config s01

# Keep application administration tied to the Samba AD Admins role.  LDAP
# group promotion is dynamic: adding or removing a directory member changes
# Nextcloud administration without maintaining a second local group mapping.
echo "occ ldap:promote-group --yes $SAMBA_DC_ADMIN_GROUP_NAME"
occ ldap:promote-group --yes "$SAMBA_DC_ADMIN_GROUP_NAME"

# Password changes are handled by Nextcloud's LDAP backend through the
# narrowly delegated svc_password account. Broader LDAP writes and domain
# user creation remain disabled.
occ app:disable ldap_write_support >/dev/null 2>&1 || true

echo "Install memories"
if [ "$NEXTCLOUD_MEMORIES_ENABLED" == "true" ]; then
  app_name='memories'
  install_and_enable_app $app_name
  config_memories=$(cat <<EOF
{
  "system": {
    "preview_max_memory": 4096,
    "preview_max_filesize_image": -1
  }
}
EOF
)
  import_occ "$config_memories"
  if [ "${NEXTCLOUD_MEMORIES_PLACES_ENABLED:-true}" = "true" ]; then
    if ! setup_memories_places; then
      echo "Unable to initialize required Memories places data"
      exit 1
    fi
  fi
fi

case "$NEXTCLOUD_IAM_PROTOCOL" in
  oidc)
    echo "Install OpenID Connect authentication"
    # SAML is no longer supported; disable the app a former SAML deployment
    # left enabled so OIDC is the only SSO login path.
    if [ -d "$user_app_path/user_saml" ]; then
      occ app:disable user_saml || true
    fi
    install_and_enable_app user_oidc
    # Copy only our own extension. The signed upstream user_oidc stays intact.
    if ! su -s /bin/sh www-data -c 'rm -rf /var/www/html/custom_apps/anas_oidc_logout && cp -R /opt/anas/nextcloud-apps/anas_oidc_logout /var/www/html/custom_apps/' ||
       ! occ app:enable anas_oidc_logout; then
      echo "Unable to install or enable the managed OIDC logout app" >&2
      exit 1
    fi
    if ! occ integrity:check-app user_oidc; then
      echo "OIDC application integrity check failed"
      exit 1
    fi
    occ config:system:set user_oidc auto_provision --type=boolean --value=false
    occ config:system:set user_oidc use_pkce --type=boolean --value=true
    occ user_oidc:provider anas \
      --clientid="$NEXTCLOUD_OIDC_CLIENT_ID" \
      --clientsecret-env=NEXTCLOUD_OIDC_CLIENT_SECRET \
      --discoveryuri="$NEXTCLOUD_OIDC_DISCOVERY_URL" \
      --scope="$NEXTCLOUD_OIDC_SCOPES" \
      --unique-uid=0 \
      --mapping-uid=sub \
      --mapping-display-name=name \
      --mapping-email=email \
      --mapping-groups=groups \
      --postlogouturi="${NEXTCLOUD_OIDC_POST_LOGOUT_URI:-$NEXTCLOUD_DOMAIN_FULL}" \
      --send-id-token-hint=1 \
      --group-provisioning=0
    # With a single provider, make OIDC the normal login path. The managed
    # break-glass administrator remains available through /login?direct=1.
    occ config:app:set --type=string --value=0 user_oidc allow_multiple_user_backends
    ;;
  *)
    echo "Unsupported Nextcloud IAM protocol: $NEXTCLOUD_IAM_PROTOCOL" >&2
    exit 1
    ;;
esac

echo "Nextcloud tasks execute completed"
touch /run/nextcloud-tasks.ready
