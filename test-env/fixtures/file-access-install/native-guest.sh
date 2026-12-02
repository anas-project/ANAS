#!/bin/bash
# TEST_CASES: FILEACCESS-T-028
# Invoked only INSIDE a newly created native x86 KVM guest, never on its host.
# The owner verifies the cloud-image/input hashes, supplies a restricted SSH
# path, checks the physical-host baseline and destroys this guest afterwards.
set -euo pipefail
export PATH=/usr/local/bin:/usr/local/sbin:/usr/bin:/usr/sbin:/bin:/sbin
export LC_ALL=C.UTF-8
test "$(id -u)" = 0
test "$(uname -m)" = x86_64
grep -qw anas_fileaccess_fixture=1 /proc/cmdline
[[ "$(cat /var/lib/cloud/data/instance-id)" == anas-fa-native-* ]]
test ! -e /fixture
test ! -e /run/docker.sock
cd /inputs
sha256sum -c --strict checksums.sha256

mkdir -p /run/anas-fileaccess-install /fixture/docker /fixture/logs /inputs/bin
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' > /run/anas-fileaccess-install/marker
docker_pid=""
finish() {
  local code=$?
  trap - EXIT TERM INT
  if test -n "$docker_pid"; then
    kill "$docker_pid" 2>/dev/null || true
    wait "$docker_pid" 2>/dev/null || true
  fi
  printf 'ANAS_NATIVE_RELEASE_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
# A deadline must not emit EXIT=0 when Bash was terminated during a pipeline.
trap 'exit 143' TERM
trap 'exit 130' INT
trap finish EXIT

mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
export DOCKER_HOST=unix:///run/docker.sock
mkdir -p /run/anas-docker
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker \
  --pidfile=/run/anas-docker.pid --host=unix:///run/docker.sock \
  --storage-driver=vfs --iptables=false --ip6tables=false --ip-forward=false \
  > /fixture/logs/docker.log 2>&1 &
docker_pid=$!
for _ in $(seq 1 45); do
  docker info >/dev/null 2>&1 && break
  sleep 1
done
if ! docker info >/dev/null 2>&1; then
  tail -n 60 /fixture/logs/docker.log
  exit 1
fi
test "$(docker info --format '{{.DockerRootDir}}')" = /fixture/docker
docker version --format '{{.Server.Version}}'
docker load -i /inputs/samba-dc-amd64.docker.tar
docker run --rm --network none --entrypoint /usr/sbin/samba anas-fixture/samba:fixed --version
bash /inputs/build-release.sh
