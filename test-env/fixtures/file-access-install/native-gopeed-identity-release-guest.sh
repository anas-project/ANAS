#!/bin/bash
# TEST_CASES: GPD-T-031
# Actual release identity stack, only inside a new restricted native guest.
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
  printf 'ANAS_GOPEED_IDENTITY_RELEASE_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
mkdir -p /usr/local/lib/docker/cli-plugins
install -m 0755 /inputs/docker-compose /usr/local/lib/docker/cli-plugins/docker-compose
chmod 0755 /inputs/hooks/*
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
pg=json.loads(Path('/inputs/postgres-built.json').read_text())
if not proof.get('passed') or not pg.get('passed'):
    raise SystemExit('exact completed build artifacts required')
images={**proof['images'],**pg['images']}
for name in ['traefik','llng','gopeed','postgres']:
    path=Path('/inputs')/(name+'.tar')
    with path.open('rb') as f:digest=hashlib.file_digest(f,'sha256').hexdigest()
    if digest!=images[name]['archive_sha256']:
        raise SystemExit('release archive changed')
    subprocess.run(['docker','load','-i',str(path)],check=True,timeout=180)
    raw=subprocess.check_output(['docker','image','inspect',images[name]['image_id']],timeout=20)
    if json.loads(raw)[0]['Id']!=images[name]['image_id']:
        raise SystemExit('release image identity mismatch')
    print('RELEASE_IDENTITY_IMAGE_LOADED='+name,flush=True)
PY
docker load -i /inputs/samba-amd64.tgz
python3 /inputs/verify-release-identity.py
