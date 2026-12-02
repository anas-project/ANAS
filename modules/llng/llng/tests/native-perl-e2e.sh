#!/usr/bin/env bash
# TEST_CASES: LLNG-READY-T-009
set -euo pipefail
repo_root=$(cd "$(dirname "$0")/../../../.." && pwd)
case "${1:-}" in
  --isolated-server) . "$repo_root/test-env/scripts/server-require-isolated-docker.sh"; shift ;;
  --local-task-fixture) shift ;;
  *) echo 'explicit isolated-server or local-task-fixture execution required' >&2; exit 2 ;;
esac
image=${1:?tested LLNG candidate required}
args=(run --rm --network none --read-only --tmpfs /tmp:mode=1777,size=64m
  -v "$repo_root/modules/llng/llng/tests:/tests:ro")
entry=/usr/bin/perl
command=(/usr/bin/prove -v -I/opt/anas -I/usr/share/perl5)
if [ -n "${ANAS_TEST_QEMU_AARCH64_PATH:-}" ]; then
  [[ "$ANAS_TEST_QEMU_AARCH64_PATH" = /* && -x "$ANAS_TEST_QEMU_AARCH64_PATH" ]]
  args+=(--platform linux/arm64 -v "$ANAS_TEST_QEMU_AARCH64_PATH:/qemu-aarch64:ro")
  entry=/qemu-aarch64
  command=(/usr/bin/perl "${command[@]}")
fi
runtime_check=(-e 'use Lemonldap::NG::Portal::Plugins::AnasOIDC; use Anas::LLNG::PolicyRecipients; print "Runtime code readable by UID33\n";')
if [ "$entry" = /qemu-aarch64 ]; then runtime_check=(/usr/bin/perl "${runtime_check[@]}"); fi
docker "${args[@]}" --user 33:33 --entrypoint "$entry" "$image" "${runtime_check[@]}"
for source in "$repo_root"/modules/llng/llng/tests/*.t; do command+=("/tests/$(basename "$source")"); done
docker "${args[@]}" --entrypoint "$entry" "$image" "${command[@]}"
