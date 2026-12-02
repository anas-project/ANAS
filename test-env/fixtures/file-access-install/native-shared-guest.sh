#!/bin/bash
# TEST_CASES: FILEACCESS-T-031, FILEACCESS-T-032
# Only the new marked native VM; the physical host owns cleanup and baselines.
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
mkdir -p /run/anas-fileaccess-install /fixture/docker /fixture/logs
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' >/run/anas-fileaccess-install/marker
chmod 0755 /inputs/bin/*
docker_pid=""
finish() {
  code=$?
  trap - EXIT TERM INT
  if test -n "$docker_pid"; then kill "$docker_pid" 2>/dev/null || true; wait "$docker_pid" 2>/dev/null || true; fi
  printf 'ANAS_NATIVE_SHARED_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT
export ANAS_FILEACCESS_SHARED_TEST=1
/inputs/bin/samba-shared.test -test.v -test.run='^(TestSharedKernel|TestSharedPreparation)' -test.timeout=120s
mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker --pidfile=/run/anas-docker.pid \
  --host=unix:///run/docker.sock --storage-driver=overlay2 --iptables=false --ip6tables=false --ip-forward=false \
  >/fixture/logs/docker.log 2>&1 &
docker_pid=$!
for _ in $(seq 1 40); do docker --host unix:///run/docker.sock info >/dev/null 2>&1 && break; sleep 1; done
test "$(docker --host unix:///run/docker.sock info --format '{{.DockerRootDir}}')" = /fixture/docker
test "$(docker --host unix:///run/docker.sock info --format '{{.Driver}}')" = overlay2
docker --host unix:///run/docker.sock load </inputs/samba-amd64.tgz
/inputs/bin/samba-shared.test -test.v -test.run='^TestSambaInstalledSharedMatrix$' -test.timeout=600s
