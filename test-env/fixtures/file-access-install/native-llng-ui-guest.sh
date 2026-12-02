#!/bin/bash
# TEST_CASES: GPD-T-010
# Only inside a fresh checksum-verified native KVM guest. The outer owner
# checks physical-host baselines and destroys this guest and its private disk.
set -euo pipefail
export PATH=/usr/local/bin:/usr/local/sbin:/usr/bin:/usr/sbin:/bin:/sbin
export LC_ALL=C.UTF-8
test "$(id -u)" = 0
test "$(uname -m)" = x86_64
test "$(cat /proc/1/comm)" = systemd
grep -qw anas_fileaccess_fixture=1 /proc/cmdline
[[ "$(cat /var/lib/cloud/data/instance-id)" == anas-fa-native-* ]]
test ! -e /fixture
test ! -e /run/docker.sock
test ! -e /etc/anas
test ! -e /etc/systemd/system/anas-hostd.socket
cd /inputs
sha256sum -c --strict checksums.sha256

mkdir -p /run/anas-fileaccess-install /fixture/docker /fixture/logs
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' > /run/anas-fileaccess-install/marker
docker_pid=""
finish() {
  local code=$?
  trap - EXIT TERM INT
  # Only these guest-local, uniquely owned services are in this fixture.
  systemctl stop anas-hostd.socket 'anas-hostd@*.service' 2>/dev/null || true
  if test -n "$docker_pid"; then
    kill "$docker_pid" 2>/dev/null || true
    wait "$docker_pid" 2>/dev/null || true
  fi
  printf 'ANAS_NATIVE_IAM_UI_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap 'exit 143' TERM
trap 'exit 130' INT
trap finish EXIT

for module in ifb sch_htb sch_ingress cls_matchall cls_flower act_mirred act_skbedit act_gact; do
  modprobe "$module"
done
mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
mkdir -p /usr/local/lib/docker/cli-plugins
install -m 0755 /inputs/docker-compose /usr/local/lib/docker/cli-plugins/docker-compose
chmod 0755 /inputs/bin/*
export DOCKER_HOST=unix:///run/docker.sock
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker \
  --pidfile=/run/anas-docker.pid --host=unix:///run/docker.sock --group=1000 \
  --storage-driver=vfs --iptables=false --ip6tables=false --ip-forward=false \
  > /fixture/logs/docker.log 2>&1 &
docker_pid=$!
for _ in $(seq 1 40); do
  docker info >/dev/null 2>&1 && break
  sleep 1
done
if ! docker info >/dev/null 2>&1; then
  tail -n 60 /fixture/logs/docker.log
  exit 1
fi
test "$(docker info --format '{{.DockerRootDir}}')" = /fixture/docker
docker version --format '{{.Server.Version}}'
docker compose version
systemctl --version | head -n 1
/inputs/bin/runner-docker.test -test.v -test.run=^TestManagedRootReadsOnlyRegisteredControllerState$ -test.timeout=30s
systemd-run --unit=anas-gopeed-iam-ui-fixture --wait --pipe --collect \
  --service-type=exec --setenv=ANAS_GOPEED_HTTP_GATEWAY=1 --setenv=ANAS_GOPEED_MULTI=1 --setenv=ANAS_GOPEED_LLNG_UI=1 \
  --setenv=PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin \
  /inputs/bin/runner-docker.test -test.v \
  -test.run='^TestGopeedInstalledLLNGOfficialUI$' -test.timeout=620s
