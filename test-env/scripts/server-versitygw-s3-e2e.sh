#!/usr/bin/env bash
# TEST_CASES: S3-T-001
set -Eeuo pipefail
umask 077
script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
source "$script_dir/server-require-isolated-docker.sh"
: "${ANAS_TEST_CLI:?ANAS_TEST_CLI is required}"
: "${ANAS_TEST_S3_CLIENT:?ANAS_TEST_S3_CLIENT is required}"
: "${ANAS_TEST_MODULE_ROOT:?ANAS_TEST_MODULE_ROOT is required}"
: "${ANAS_TEST_WORKSPACE:?ANAS_TEST_WORKSPACE is required}"
: "${ANAS_TEST_IMAGE_ID:?ANAS_TEST_IMAGE_ID is required}"
: "${ANAS_TEST_ENTRY_IP:?ANAS_TEST_ENTRY_IP is required}"
: "${ANAS_TEST_HOST_LAN_IP:?ANAS_TEST_HOST_LAN_IP is required}"
: "${ANAS_TEST_HOST_LAN_BRIDGE_IP:?ANAS_TEST_HOST_LAN_BRIDGE_IP is required}"
: "${ANAS_TEST_HTTPS_PORT:?ANAS_TEST_HTTPS_PORT is required}"
exec python3 "$script_dir/server-versitygw-s3-e2e.py" \
  --anas "$ANAS_TEST_CLI" --sdk "$ANAS_TEST_S3_CLIENT" \
  --modules "$ANAS_TEST_MODULE_ROOT" --workspace "$ANAS_TEST_WORKSPACE" \
  --image-id "$ANAS_TEST_IMAGE_ID" --host-ip "$ANAS_TEST_ENTRY_IP" \
  --host-lan-ip "$ANAS_TEST_HOST_LAN_IP" \
  --host-lan-bridge-ip "$ANAS_TEST_HOST_LAN_BRIDGE_IP" \
  --port "$ANAS_TEST_HTTPS_PORT" "$@"
