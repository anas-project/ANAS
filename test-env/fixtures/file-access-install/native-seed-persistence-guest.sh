#!/bin/bash
# TEST_CASES: GPD-T-018
# Focused real-engine test in a NEW 1GiB native VM, not full AD/UI acceptance.
set -euo pipefail
export PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin
export LC_ALL=C.UTF-8
test "$(id -u)" = 0
test "$(uname -m)" = x86_64
test "$(cat /proc/1/comm)" = systemd
grep -qw anas_fileaccess_fixture=1 /proc/cmdline
[[ "$(cat /var/lib/cloud/data/instance-id)" == anas-fa-native-* ]]
test ! -e /fixture
test ! -e /run/docker.sock
test "$#" = 0
cd /inputs
sha256sum -c --strict checksums.sha256
for name in bin/runner-docker.test bin/gopeed docker-28.5.1.linux-amd64.tar.gz; do test -s "$name"; done
mkdir -p /run/anas-fileaccess-install /fixture/docker /fixture/logs
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' >/run/anas-fileaccess-install/marker
docker_pid=""
finish() {
  code=$?
  trap - EXIT TERM INT
  if test -n "$docker_pid"; then kill "$docker_pid" 2>/dev/null || true; wait "$docker_pid" 2>/dev/null || true; fi
  printf 'ANAS_NATIVE_SEED_PERSISTENCE_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
chmod 0755 /inputs/bin/*
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker --pidfile=/run/anas-docker.pid \
  --host=unix:///run/docker.sock --storage-driver=overlay2 --iptables=false --ip6tables=false --ip-forward=false \
  >/fixture/logs/docker.log 2>&1 &
docker_pid=$!
for _ in $(seq 1 40); do docker info >/dev/null 2>&1 && break; sleep 1; done
test "$(docker info --format '{{.DockerRootDir}}')" = /fixture/docker
test "$(docker info --format '{{.Driver}}')" = overlay2
systemd-run --unit=anas-seed-persistence-fixture --wait --pipe --collect --service-type=exec \
  --setenv=ANAS_GOPEED_SEED_PERSISTENCE=1 --setenv=PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin \
  /inputs/bin/runner-docker.test -test.v -test.run='^TestGopeedInstalledSeedPersistence$' -test.timeout=240s
