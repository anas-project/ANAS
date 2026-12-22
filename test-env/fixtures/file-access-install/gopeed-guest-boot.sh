#!/bin/bash
# TEST_CASES: GPD-T-032, GPD-T-037
# Only inside the disposable QEMU guest. The outer owner requests reboot.
set -euo pipefail
umask 077
grep -qw anas_fileaccess_fixture=1 /proc/cmdline
test "$(id -u)" = 0
test -s /fixture/logs/boot-before.json
test -d /fixture/docker
test -s /etc/anas/hostd.json
test -f /inputs/guest-boot.sh
if test "$1" = arm; then
  test "$(cat /run/anas-fileaccess-install/marker)" = ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1
  test ! -e /etc/systemd/system/gopeed-fixture-boot.service
  touch /inputs/ad/resume-enabled
  cat >/etc/systemd/system/gopeed-fixture-boot.service <<'UNIT'
[Unit]
Description=Verify the isolated Gopeed release after guest boot
ConditionKernelCommandLine=anas_fileaccess_fixture=1
After=network.target
[Service]
Type=oneshot
TimeoutStartSec=300
ExecStart=/bin/bash /inputs/guest-boot.sh verify
[Install]
WantedBy=multi-user.target
UNIT
  systemctl enable gopeed-fixture-boot.service
  sync
  exit 0
fi
test "$1" = verify
test ! -e /fixture/logs/second-boot.log
exec >/fixture/logs/second-boot.log 2>&1
trap 'echo "GUEST_BOOT_EXIT=$?"' EXIT
! grep -qF "$(cat /proc/sys/kernel/random/boot_id)" /fixture/logs/boot-before.json || exit 2
mkdir -p /run/anas-fileaccess-install
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' >/run/anas-fileaccess-install/marker
echo 1 >/proc/sys/net/ipv4/ip_forward
systemctl start anas-hostd.socket
systemd-run --unit=fixture-docker --service-type=exec /usr/local/bin/dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker --pidfile=/run/anas-docker.pid --host=unix:///run/docker.sock --group=1000 --storage-driver=overlay2 --iptables=false --ip6tables=false --ip-forward=false
for _ in {1..40}; do docker info >/dev/null 2>&1 && break; sleep 1; done
test "$(docker info --format '{{.DockerRootDir}}')" = /fixture/docker
# Only the independent directory and file Provider lack restart policies.
docker start anas-gopeed-ad-dc
for _ in {1..45}; do docker exec anas-gopeed-ad-dc python3 -c 'import socket;socket.create_connection(("127.0.0.1",636),1).close()' 2>/dev/null && break; sleep 1; done
docker start admission_sample_files-files-1
for _ in {1..40}; do docker exec admission_sample_files-files-1 wbinfo --check-secret 2>/dev/null && break; sleep 1; done
docker exec admission_sample_files-files-1 wbinfo --check-secret
docker ps -a --format '{{.Names}} {{.Status}}'
systemd-run --unit=fixture-anasd --service-type=exec --setenv=HOME=/fixture/http-console --setenv=DOCKER_HOST=unix:///run/docker.sock /inputs/bin/anasd --config /etc/anas/anasd.yml
if test -s /inputs/release/dash.id; then export ANAS_RELEASE_HERMES=1 ANAS_GOPEED_PUBLIC_RELEASE_IMAGE=1; fi
export ANAS_RELEASE_AFTER_BOOT=1 ANAS_GOPEED_FORMAL_HOOK=1 ANAS_GOPEED_RELEASE_STACK=1
/inputs/bin/runner-docker.test -test.v -test.run='^TestGopeedAfterGuestBoot$' -test.timeout=180s
