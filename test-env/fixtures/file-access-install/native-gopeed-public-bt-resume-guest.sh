#!/bin/bash
# TEST_CASES: GPD-T-038
# Only in a new owner-marked VM. Docker and all writes are guest-local.
set -euo pipefail
export PATH=/usr/local/bin:/usr/local/sbin:/usr/bin:/usr/sbin:/bin:/sbin LC_ALL=C.UTF-8
test "$#" = 0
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
docker_pid=""
finish() {
  code=$?
  trap - EXIT TERM INT
  if test -n "$docker_pid"; then kill "$docker_pid" 2>/dev/null || true; wait "$docker_pid" 2>/dev/null || true; fi
  printf 'ANAS_NATIVE_PUBLIC_BT_RESUME_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

/inputs/bin/samba-shared.test -test.v -test.run='^TestPublicBTResumeProofAndMetadata$' -test.timeout=30s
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
export ANAS_FILEACCESS_SHARED_TEST=1 ANAS_GOPEED_PUBLIC_ENGINE_PATCH=1 ANAS_GOPEED_PUBLIC_BT_RESUME=1
/inputs/bin/samba-shared.test -test.v -test.run='^TestGopeedInstalledPublicBTResume$' -test.timeout=900s
