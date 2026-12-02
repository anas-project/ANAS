#!/bin/bash
# TEST_CASES: GPD-T-030
# A second, network-restricted VM verifies exact exports from the build VM.
set -euo pipefail
export PATH=/usr/local/bin:/usr/local/sbin:/usr/bin:/usr/sbin:/bin:/sbin
export LC_ALL=C.UTF-8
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
mkdir -p /fixture/docker /fixture/logs /fixture/artifacts /run/anas-fileaccess-install
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' >/run/anas-fileaccess-install/marker
docker_pid=""
finish() {
  code=$?
  trap - EXIT TERM INT
  if test -n "$docker_pid"; then kill "$docker_pid" 2>/dev/null || true; wait "$docker_pid" 2>/dev/null || true; fi
  printf 'ANAS_GOPEED_RELEASE_CHECK_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
export DOCKER_HOST=unix:///run/docker.sock
export DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client
mkdir -m 0700 "$DOCKER_CONFIG"
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker \
  --pidfile=/run/anas-docker.pid --host=unix:///run/docker.sock \
  --storage-driver=overlay2 --iptables=false --ip6tables=false --ip-forward=false \
  >/fixture/logs/docker.log 2>&1 &
docker_pid=$!
for _ in $(seq 1 40); do docker info >/dev/null 2>&1 && break; sleep 1; done
test "$(docker info --format '{{.DockerRootDir}}')" = /fixture/docker
python3 - <<'PY'
from pathlib import Path
import hashlib,json,subprocess
proof=json.loads(Path('/inputs/built-images.json').read_text())
if not proof.get('passed'):
    raise SystemExit('complete built-image evidence required')
for name in ['traefik','llng','gopeed']:
    path=Path('/inputs')/(name+'.tar')
    with path.open('rb') as f:digest=hashlib.file_digest(f,'sha256').hexdigest()
    if digest!=proof['images'][name]['archive_sha256']:
        raise SystemExit('built image archive identity mismatch')
    subprocess.run(['docker','load','-i',str(path)],check=True,timeout=180)
    expected=proof['images'][name]['image_id']
    raw=subprocess.check_output(['docker','image','inspect',expected],timeout=20)
    if json.loads(raw)[0]['Id']!=expected:
        raise SystemExit('loaded image identity mismatch')
    (Path('/fixture/artifacts')/(name+'-inspect.json')).write_bytes(raw)
    (Path('/fixture/artifacts')/(name+'.tar')).symlink_to(path)
    print('RELEASE_IMAGE_LOADED='+name,flush=True)
PY
python3 /inputs/verify-gopeed-release.py
python3 /inputs/verify-release-proxy.py
python3 /inputs/verify-release-engine.py
