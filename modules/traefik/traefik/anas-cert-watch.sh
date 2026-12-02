#!/bin/sh
# Publish a complete TLS pair into the watched file-provider configuration.
# Traefik watches that configuration directory, not the external /certs mount.
set -eu

mode=$1
config_dir=$2
cert=$3
key=$4
umask 077
work=$(mktemp -d)
sleeper=
cleanup() {
  [ -z "$sleeper" ] || kill "$sleeper" 2>/dev/null || :
  [ -z "$sleeper" ] || wait "$sleeper" 2>/dev/null || :
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 0' TERM INT
last_digest=

publish() {
  # Lego can replace the two source files separately. Validate a private
  # snapshot, then put its PEM contents in one atomic configuration update.
  # Invalid or incomplete updates leave the last usable configuration intact.
  cp "$cert" "$work/cert" 2>/dev/null || return 0
  cp "$key" "$work/key" 2>/dev/null || return 0
  digest=$(cat "$work/cert" "$work/key" | sha256sum) || return 1
  [ "$digest" != "$last_digest" ] || return 0
  openssl x509 -in "$work/cert" -noout -checkend 0 >/dev/null 2>&1 || return 0
  cert_pub=$(openssl x509 -in "$work/cert" -pubkey -noout 2>/dev/null) || return 0
  key_pub=$(openssl pkey -in "$work/key" -passin pass: -pubout 2>/dev/null) || return 0
  [ -n "$cert_pub" ] && [ "$cert_pub" = "$key_pub" ] || return 0

  {
    printf 'tls:\n  certificates:\n    - certFile: |\n'
    sed 's/^/        /' "$work/cert"
    printf '\n      keyFile: |\n'
    sed 's/^/        /' "$work/key"
    printf '\n      stores:\n        - default\n'
  } > "$config_dir/cert.yml.tmp" || return 1
  if cmp -s "$config_dir/cert.yml.tmp" "$config_dir/cert.yml"; then
    rm "$config_dir/cert.yml.tmp" || return 1
  else
    mv "$config_dir/cert.yml.tmp" "$config_dir/cert.yml" || return 1
    echo 'Published updated Traefik TLS certificate configuration'
  fi
  last_digest=$digest
}

case "$mode" in
  --once) publish ;;
  --watch)
    while :; do
      publish || echo 'Unable to publish Traefik TLS certificate configuration; retrying' >&2
      sleep 5 &
      sleeper=$!
      wait "$sleeper"
      sleeper=
    done
    ;;
  *) echo 'usage: anas-cert-watch.sh --once|--watch CONFIG_DIR CERT KEY' >&2; exit 2 ;;
esac
