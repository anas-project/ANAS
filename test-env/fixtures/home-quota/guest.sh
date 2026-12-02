#!/bin/bash
# TEST_CASES: FILEACCESS-T-035
# Runs only inside the disposable full-chain VM started by run.py. It has
# outbound NAT for building the samba_fs image and no host share or bridge.
set -euo pipefail
export PATH=/usr/local/bin:/usr/local/sbin:/usr/bin:/usr/sbin:/bin:/sbin
export LC_ALL=C.UTF-8 DEBIAN_FRONTEND=noninteractive
test "$(id -u)" = 0
test "$(uname -m)" = x86_64
[[ "$(cat /var/lib/cloud/data/instance-id)" == anas-home-quota-* ]]
test ! -e /fixture
test ! -e /run/docker.sock
cd /inputs
sha256sum -c --strict --quiet checksums.sha256
mkdir -p /fixture/docker /fixture/logs /run/anas-fileaccess-install
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' >/run/anas-fileaccess-install/marker
docker_pid=""
finish() {
  code=$?
  trap - EXIT TERM INT
  systemctl stop anas-hostd.socket 'anas-hostd@*.service' 2>/dev/null || true
  if test -n "$docker_pid"; then kill "$docker_pid" 2>/dev/null || true; wait "$docker_pid" 2>/dev/null || true; fi
  umount /fixture/cifs/Home /fixture/cifs/Share 2>/dev/null || true
  umount /fixture/ws 2>/dev/null || true
  umount /fixture/plain 2>/dev/null || true
  printf 'ANAS_HOME_QUOTA_FULL_CHAIN_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

echo STAGE=packages
sed -i 's|http://deb.debian.org|https://mirrors.tuna.tsinghua.edu.cn|g' /etc/apt/sources.list.d/*.sources /etc/apt/sources.list 2>/dev/null || true
apt-get update -qq >/fixture/logs/apt.log 2>&1
apt-get install -y -qq btrfs-progs cifs-utils e2fsprogs >>/fixture/logs/apt.log 2>&1
# The server-side copy check mounts the member's shares with the kernel SMB client.
modprobe cifs || { echo "kernel SMB client (cifs) unavailable" >&2; exit 1; }

echo STAGE=docker
mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
mkdir -p /usr/local/lib/docker/cli-plugins
install -m 0755 /inputs/docker-compose /usr/local/lib/docker/cli-plugins/docker-compose
# The static Docker bundle has no buildx; the samba_fs build needs named
# build contexts. The driver ships one pinned release with its published
# checksum list; check the binary against it before installing.
test "$(sha256sum /inputs/buildx/buildx-v0.25.0.linux-amd64 | cut -d' ' -f1)" = "$(grep ' \*\?buildx-v0.25.0.linux-amd64$' /inputs/buildx/checksums.txt | cut -d' ' -f1)"
install -m 0755 /inputs/buildx/buildx-v0.25.0.linux-amd64 /usr/local/lib/docker/cli-plugins/docker-buildx
export DOCKER_HOST=unix:///run/docker.sock DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client
mkdir -m 0700 "$DOCKER_CONFIG"
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker --pidfile=/run/anas-docker.pid \
  --host=unix:///run/docker.sock --storage-driver=overlay2 >/fixture/logs/docker.log 2>&1 &
docker_pid=$!
for _ in $(seq 1 40); do docker info >/dev/null 2>&1 && break; sleep 1; done
test "$(docker info --format '{{.DockerRootDir}}')" = /fixture/docker

echo STAGE=images
docker load -i /inputs/samba-amd64.tgz >/dev/null
docker tag "$(cat /inputs/samba-image-id)" anas-fixture/samba:fixed
if test -s /inputs/samba-fs-release.tar; then
  # A previous run of the same image sources built and saved this image.
  docker load -i /inputs/samba-fs-release.tar >/dev/null
else
docker buildx build --load --progress=plain \
  --build-context shared=/inputs/src \
  --build-arg GO_MODULE_PROXY=https://goproxy.cn,direct \
  --build-arg APT_MIRROR_URL=https://mirrors.tuna.tsinghua.edu.cn/ubuntu \
  -t anas-fixture/samba-fs-release:amd64 /inputs/src/modules/samba_fs/samba_fs >/fixture/logs/build.log 2>&1 \
  || { tail -n 60 /fixture/logs/build.log; exit 1; }
docker save -o /fixture/logs/samba-fs-release.tar anas-fixture/samba-fs-release:amd64
fi
docker image inspect --format 'SAMBA_FS_IMAGE={{.Id}}' anas-fixture/samba-fs-release:amd64

echo STAGE=workspace
truncate -s 6G /fixture/ws.img
mkfs.btrfs -q /fixture/ws.img
mkdir -m 0755 /fixture/ws
mount -o loop /fixture/ws.img /fixture/ws
chmod 0755 /fixture/ws
btrfs subvolume create /fixture/ws/data >/dev/null
btrfs subvolume create /fixture/ws/userdata >/dev/null
chmod 0755 /fixture/ws/data /fixture/ws/userdata
# A second, ext4 filesystem for the non-Btrfs checks; the test creates the
# workspace on it the way `anas init` does.
truncate -s 2G /fixture/plain.img
mkfs.ext4 -q -F /fixture/plain.img
mkdir -m 0755 /fixture/plain
mount -o loop /fixture/plain.img /fixture/plain
chmod 0755 /fixture/plain

echo STAGE=test
chmod 0755 /inputs/bin/*
systemd-run --unit=anas-home-quota-chain --wait --pipe --collect --service-type=exec \
  --setenv=ANAS_HOME_QUOTA_FULL_CHAIN=1 --setenv=DOCKER_HOST=unix:///run/docker.sock \
  --setenv=DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client \
  --setenv=PATH=/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin \
  /inputs/bin/runner.test -test.v -test.count=1 -test.run='^TestHomeQuotaInstalledFullChain$' -test.timeout=2400s
