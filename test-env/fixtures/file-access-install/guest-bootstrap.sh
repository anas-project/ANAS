#!/bin/bash
# TEST_CASES: FILEACCESS-T-022, FILEACCESS-T-023, FILEACCESS-T-024, FILEACCESS-T-025, FILEACCESS-T-026, FILEACCESS-T-027, FILEACCESS-T-028, GPD-T-003
set -euo pipefail
test "$$" -eq 1
grep -qw 'anas_fileaccess_fixture=1' /proc/cmdline
exec > /dev/hvc0 2>&1
trap 'code=$?; echo ANAS_INSTALL_BOOTSTRAP_EXIT=$code; sync; python3 /inputs/poweroff.py' EXIT
export PATH=/usr/local/bin:/usr/local/sbin:/usr/bin:/usr/sbin:/bin:/sbin
printf 'ANAS_REAL_INSTALL_BEGIN\n'
uname -a
samba --version
ls -l /dev/vda
test -f /fixture/assets/samba-dc-rootfs.tgz
mkdir -p /sys/fs/cgroup
mount -t cgroup2 cgroup2 /sys/fs/cgroup
mount -t tmpfs -o mode=755 tmpfs /run
mkdir -p /run/anas-fileaccess-install /fixture/docker /usr/local/lib/docker/cli-plugins
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' > /run/anas-fileaccess-install/marker
if test -f /inputs/native-build.tar; then
  bash /inputs/build-native.sh > /fixture/native-build.log 2>&1 || { tail -n 100 /fixture/native-build.log; exit 1; }
  grep '^ANAS_NATIVE_' /fixture/native-build.log
fi
printf 'CONTROLLERS ';cat /sys/fs/cgroup/cgroup.controllers
mkdir -p /fixture/docker-bin
tar -xzf /assets/docker-28.5.1.tgz -C /fixture/docker-bin
cp /fixture/docker-bin/docker/* /usr/local/bin/
cp /assets/docker-compose /usr/local/lib/docker/cli-plugins/docker-compose
chmod 0755 /usr/local/lib/docker/cli-plugins/docker-compose
printf 'fixture:x:1000:1000:fixture:/fixture:/bin/bash\n' >> /etc/passwd
printf 'fixture:x:1000:root\n' >> /etc/group
export DOCKER_HOST=unix:///run/docker.sock
mkdir -p /fixture/logs
storage=vfs
if test -f /inputs/release-build.tar; then storage=overlay2; fi
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker --pidfile=/run/anas-docker.pid --host=unix:///run/docker.sock --group=1000 --storage-driver="$storage" --iptables=false --ip6tables=false --ip-forward=false > /fixture/logs/docker.log 2>&1 &
for i in $(seq 1 40);do docker info >/dev/null 2>&1 && break;sleep 1;done
if ! docker info >/dev/null 2>&1;then cat /fixture/logs/docker.log;exit 1;fi
docker version --format '{{.Server.Version}}';docker compose version
docker import /assets/samba-dc-rootfs.tgz anas-fixture/samba:fixed
printf 'DOCKER_IMPORT_COMPLETE\n'
docker run --rm --network none --entrypoint /usr/sbin/samba anas-fixture/samba:fixed --version
printf 'DOCKER_REAL_START_COMPLETE\n'
if test -f /inputs/release-build.tar; then
  bash /inputs/build-release.sh
fi

ANAS_FILEACCESS_DOCKER_TEST_ROOT=/fixture/runtime-tests /inputs/bin/fileaccess-docker.test -test.v -test.run '^TestDockerInstalled' -test.timeout 180s

ANAS_FILEACCESS_DOCKER_TEST_ROOT=/fixture/runtime-tests /inputs/bin/runner-docker.test -test.v -test.run '^TestFileAccessInstalledCoreComposeLifecycle$' -test.timeout 180s

if test -f /inputs/bin/gopeed; then
  ANAS_FILEACCESS_GOPEED_ENGINE=1 /inputs/bin/fileaccess-docker.test -test.v -test.run '^TestDockerInstalledPinnedGopeedHTTPAndRestart$' -test.timeout 180s
fi

if test -f /inputs/bin/samba-identity.test; then
  if test -f /inputs/release-build.tar; then
    # Each image has already passed its original-entrypoint installation test
    # immediately after building. Do not count a second skipped run as proof.
    :
  else
    ANAS_FILEACCESS_SAMBA_IDENTITY=1 /inputs/bin/samba-identity.test -test.v -test.run '^TestSambaInstalledIdentityAndSharedHomeEnsure$' -test.timeout 180s
  fi
fi

if test -f /inputs/bin/admission-init; then
  # The real hostd client requires a kernel-verified PID1 listener. A plain
  # background root server would not exercise that authentication boundary.
  exec /inputs/bin/admission-init
fi
