#!/bin/bash
# TEST_CASES: GPD-T-034, GPD-T-035, GPD-T-037
# Disposable VM only; current Hook/guard and pinned engine with reviewed patches.
set -euo pipefail
export PATH=/usr/local/bin:/usr/local/sbin:/usr/bin:/usr/sbin:/bin:/sbin LC_ALL=C.UTF-8
original_release=0
case "${#}:${1:-}" in
  0:) ;;
  1:--original-release) original_release=1 ;;
  *) echo 'only the original-release matrix selector is supported' >&2; exit 2 ;;
esac
test "$(id -u)" = 0
test "$(uname -m)" = x86_64
test "$(cat /proc/1/comm)" = systemd
grep -qw anas_fileaccess_fixture=1 /proc/cmdline
[[ "$(cat /var/lib/cloud/data/instance-id)" == anas-fa-native-* ]]
test ! -e /fixture
test ! -e /run/docker.sock
cd /inputs
sha256sum -c --strict checksums.sha256
mkdir -p /run/anas-fileaccess-install /fixture/docker /fixture/logs
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' >/run/anas-fileaccess-install/marker
chmod 0755 /inputs/bin/*
# Check the same upstream options as the engine, without root privileges.
for scenario in promotion denied-write; do
  setpriv --reuid=1000 --regid=1000 --clear-groups --no-new-privs \
    /inputs/bin/bt-permissions "$scenario"
done
setpriv --reuid=1000 --regid=1000 --clear-groups --no-new-privs \
  /inputs/bin/bt-storage.test -test.v -test.run='^TestANASBTNewPrivateCreation$' -test.timeout=30s
docker_pid=""
guard_root=""
finish() {
  code=$?
  trap - EXIT TERM INT
  if test -n "$docker_pid"; then kill "$docker_pid" 2>/dev/null || true; wait "$docker_pid" 2>/dev/null || true; fi
  if test -n "$guard_root"; then
    umount "$guard_root/shared" 2>/dev/null || true
    umount "$guard_root/downloads" 2>/dev/null || true
    rm -rf -- "$guard_root"
  fi
  printf 'ANAS_NATIVE_PUBLIC_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

# Separate disposable filesystems prove shared low water cannot be hidden by
# free personal space. No host disk is filled and no thresholds are weakened.
guard_root=$(mktemp -d /tmp/anas-gopeed-guard-XXXXXX)
printf 'anas guard fixture v1\n' >"$guard_root/fixture"
mkdir "$guard_root/downloads" "$guard_root/shared"
mount -t tmpfs -o size=16m,nodev,nosuid tmpfs "$guard_root/downloads"
mount -t tmpfs -o size=16m,nodev,nosuid tmpfs "$guard_root/shared"
ANAS_GUARD_NATIVE_DIR="$guard_root" ANAS_GUARD_SHARED_LOW_WATER=1 \
  /inputs/bin/runtimeguard.test -test.v -test.run='^TestGuardNativePrivatePIDNamespace$' -test.timeout=60s
umount "$guard_root/shared"; umount "$guard_root/downloads"; rm -rf -- "$guard_root"; guard_root=""

export ANAS_FILEACCESS_SHARED_TEST=1 ANAS_GOPEED_PUBLIC_ENGINE_PATCH=1
if test "$original_release" = 1; then
  export ANAS_GOPEED_ORIGINAL_RELEASE_MATRIX=1 ANAS_GOPEED_PUBLIC_ENGINE_PATCH=0
fi
/inputs/bin/samba-shared.test -test.v -test.run='^(TestSharedKernel|TestSharedPreparation)' -test.timeout=120s
mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
export DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client
mkdir -m 0700 "$DOCKER_CONFIG"
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker --pidfile=/run/anas-docker.pid \
  --host=unix:///run/docker.sock --storage-driver=overlay2 --iptables=false --ip6tables=false --ip-forward=false \
  >/fixture/logs/docker.log 2>&1 &
docker_pid=$!
for _ in $(seq 1 40); do docker --host unix:///run/docker.sock info >/dev/null 2>&1 && break; sleep 1; done
test "$(docker --host unix:///run/docker.sock info --format '{{.DockerRootDir}}')" = /fixture/docker
python3 - <<'PY'
from pathlib import Path
import hashlib,json,subprocess
proof=json.loads(Path('/inputs/gopeed-release.json').read_text())
with Path('/inputs/gopeed-release.tar').open('rb') as f:
    assert hashlib.file_digest(f,'sha256').hexdigest()==proof['archive_sha256']
subprocess.run(['docker','--host','unix:///run/docker.sock','load','-i','/inputs/gopeed-release.tar'],check=True,timeout=90)
actual=json.loads(subprocess.check_output(['docker','--host','unix:///run/docker.sock','image','inspect',proof['image_id']]))[0]
assert actual['Id']==proof['image_id'] and actual['Architecture']=='amd64'
print('GOPEED_SHARED_EXACT_RELEASE_LOADED=true')
PY
docker --host unix:///run/docker.sock load </inputs/samba-amd64.tgz
ANAS_GOPEED_SHARED_HOOK_TEST=1 ANAS_GOPEED_SHARED_BT_TEST=1 /inputs/bin/samba-shared.test -test.v -test.run='^TestGopeedInstalledHookSharedDownloads$' -test.timeout=600s
# Each parent creates a new exact test domain/member/root. No test files from
# the HTTP/Hook matrix can be mistaken for new BT download results.
mv /fixture/shared-matrix /fixture/shared-hook-evidence
ANAS_GOPEED_SHARED_BT_TEST=1 /inputs/bin/samba-shared.test -test.v -test.run='^TestGopeedInstalledSharedBTDownloads$' -test.timeout=600s
