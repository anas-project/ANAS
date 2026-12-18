#!/bin/bash
# TEST_CASES: GPD-T-011, GPD-T-012, GPD-T-016, GPD-T-017, GPD-T-028, GPD-T-037
# Only inside a fresh checksum-verified native KVM guest. The outer owner
# checks physical-host baselines and destroys this guest and its private disk.
set -euo pipefail
test_name=TestGopeedInstalledADLLNGUI
extra_environment=()
storage_driver=vfs
case "${#}:${1:-}" in
  1:--public-release)
    test_name=TestGopeedInstalledPublicRelease
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_RELEASE_STACK=1 --setenv=ANAS_GOPEED_PUBLIC_TARGETS=1 --setenv=ANAS_GOPEED_PUBLIC_RELEASE_IMAGE=1)
    storage_driver=overlay2
    ;;
  1:--public-targets)
    test_name=TestGopeedInstalledPublicTargets
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_RELEASE_STACK=1 --setenv=ANAS_GOPEED_PUBLIC_TARGETS=1)
    storage_driver=overlay2
    ;;
  1:--release-stack)
    test_name=TestGopeedInstalledReleaseStack
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_RELEASE_STACK=1)
    storage_driver=overlay2
    ;;
  1:--formal-origin)
    test_name=TestGopeedInstalledFormalOrigin
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_FORMAL_ORIGIN=1)
    storage_driver=overlay2
    ;;
  1:--selective)
    test_name=TestGopeedInstalledSelectiveApply
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_SELECTIVE=1)
    storage_driver=overlay2
    ;;
  0:) ;;
  1:--formal-hook)
    test_name=TestGopeedInstalledFormalHookPublish
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1)
    storage_driver=overlay2
    ;;
  1:--apply-publish)
    test_name=TestGopeedInstalledApplyPublish
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1)
    storage_driver=overlay2
    ;;
  1:--recovery)
    test_name=TestGopeedInstalledADRecovery
    extra_environment=(--setenv=ANAS_GOPEED_AD_RECOVERY=1)
    # This native ext4 guest supports copy-on-write. Keep the production
    # preparation deadlines unchanged instead of copying a complete large
    # UI image through vfs for every one-shot preparation container.
    storage_driver=overlay2
    ;;
  1:--bt-recovery)
    test_name=TestGopeedInstalledBTRecovery
    extra_environment=(--setenv=ANAS_GOPEED_AD_RECOVERY=1 --setenv=ANAS_GOPEED_BT_RECOVERY=1)
    storage_driver=overlay2
    ;;
  1:--bt-seeding)
    test_name=TestGopeedInstalledBTSeeding
    extra_environment=(--setenv=ANAS_GOPEED_BT_SEEDING=1)
    storage_driver=overlay2
    ;;
  1:--bandwidth)
    test_name=TestGopeedInstalledBandwidth
    extra_environment=(--setenv=ANAS_GOPEED_BANDWIDTH=1)
    storage_driver=overlay2
    ;;
  1:--limits-recovery)
    test_name=TestGopeedInstalledLimitsRecovery
    extra_environment=(--setenv=ANAS_GOPEED_LIMITS_RECOVERY=1)
    storage_driver=overlay2
    ;;
  1:--limits-policy)
    test_name=TestGopeedInstalledLimitsPolicy
    extra_environment=(--setenv=ANAS_GOPEED_LIMITS_POLICY=1 --setenv=ANAS_GOPEED_BANDWIDTH=1)
    storage_driver=overlay2
    ;;
  1:--apply-preflight)
    test_name=TestGopeedInstalledApplyPreflight
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PREFLIGHT=1)
    storage_driver=overlay2
    ;;
  *) echo 'only the fixed recovery scenarios are supported' >&2; exit 2 ;;
esac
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

# A checksum list proves only the listed objects. Reject an incomplete input
# directory before starting Docker or provisioning a disposable directory.
for required in anchor-worker/anchor_worker.py anchor-worker/event_journal.py anchor-worker/mail_policy.py \
  ad/configure.py ad/directory.sh ad/audit.py ad/change.py ad/with-contenv \
  llng/DirectoryWatch.pm llng/DirectoryRevoke.pm llng/DirectoryJournal.pm llng/PolicyRecipients.pm \
  llng/Lemonldap/NG/Portal/Issuer/OpenIDConnect.pm llng/Lemonldap/NG/Portal/Auth/AD.pm \
  llng/AnasOIDC.pm llng/AnasDirectory.pm llng/directory-watch.pl; do
  test -s "/inputs/$required" || { echo 'required isolated identity input is missing' >&2; exit 1; }
done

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
if test "$test_name" = TestGopeedInstalledApplyPublish || test "$test_name" = TestGopeedInstalledFormalHookPublish || test "$test_name" = TestGopeedInstalledSelectiveApply || test "$test_name" = TestGopeedInstalledFormalOrigin || test "$test_name" = TestGopeedInstalledReleaseStack || test "$test_name" = TestGopeedInstalledPublicTargets || test "$test_name" = TestGopeedInstalledPublicRelease; then
  test -s /inputs/bin/hostaction.test
  chmod 0755 /inputs/bin/hostaction.test
  /inputs/bin/hostaction.test -test.v -test.run='^TestRuntime(ScopeDistinguishesSealedArtifactAndMutableState|SealedReadRetainsObjectAndOwnerGuards|LimitsAcceptsGeneratedDeploymentIdentity|DeploymentIdentityRejectsPathsAndMalformedValues|FenceMatchesInstancePolicy)$' -test.timeout=45s
fi
if test "$test_name" = TestGopeedInstalledLimitsRecovery || test "$test_name" = TestGopeedInstalledSelectiveApply; then
  # Fast native production regression before the expensive AD/UI setup. It
  # uses a new netns inside this guest, not the physical host's interfaces.
  test -s /inputs/bin/runtime-limits.test
  chmod 0755 /inputs/bin/runtime-limits.test
  ANAS_INITIAL_NETNS="$(readlink /proc/self/ns/net)" ANAS_RUNTIME_NETWORK_RECOVERY=1 \
    unshare --net -- /inputs/bin/runtime-limits.test -test.v \
      -test.run='^TestRuntime(NetworkPoolRecoveryNative|StoppedClassesNative)$' -test.timeout=75s
fi
if test "$test_name" = TestGopeedInstalledSelectiveApply; then
  # Recheck actual TCP/UDP isolation after canonicalizing already-denied host
  # prefixes. This is a new guest-private netns, never a physical-host link.
  ANAS_INITIAL_NETNS="$(readlink /proc/self/ns/net)" ANAS_RUNTIME_ISOLATION_NATIVE=1 \
    unshare --net -- /inputs/bin/runtime-limits.test -test.v \
      -test.run='^TestRuntimeIsolationNativePrivateNamespace$' -test.timeout=45s
fi
mkdir /inputs/docker-tools
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
mkdir -p /usr/local/lib/docker/cli-plugins
install -m 0755 /inputs/docker-compose /usr/local/lib/docker/cli-plugins/docker-compose
chmod 0755 /inputs/bin/*
export DOCKER_HOST=unix:///run/docker.sock
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker \
  --pidfile=/run/anas-docker.pid --host=unix:///run/docker.sock --group=1000 \
  --storage-driver="$storage_driver" --iptables=false --ip6tables=false --ip-forward=false \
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
test "$(docker info --format '{{.Driver}}')" = "$storage_driver"
printf 'ISOLATED_DOCKER_STORAGE=%s\n' "$storage_driver"
docker version --format '{{.Server.Version}}'
docker compose version
if test "$test_name" = TestGopeedInstalledReleaseStack || test "$test_name" = TestGopeedInstalledPublicTargets || test "$test_name" = TestGopeedInstalledPublicRelease; then
  python3 /inputs/load-release-stack.py
fi
if test "$test_name" = TestGopeedInstalledPublicTargets; then
  python3 /inputs/prepare-public-runtime-image.py
fi
if test "$test_name" = TestGopeedInstalledPublicRelease; then
  python3 /inputs/verify-public-release-image.py
  python3 /inputs/verify-release-engine.py
  python3 - <<'PY'
from pathlib import Path
import json
proof = json.loads(Path('/fixture/artifacts/engine-runtime-result.json').read_text())
expected = json.loads(Path('/inputs/release/built-images.json').read_text())['images']['gopeed']['image_id']
if not proof.get('passed') or proof.get('image_id') != expected or not proof.get('normal_exit'):
    raise SystemExit('original release engine/UI check failed')
Path('/fixture/public-release-ui.json').write_text(json.dumps({'image_id': expected, 'files': proof['official_ui_sha256']})+'\n')
PY
fi
systemctl --version | head -n 1
/inputs/bin/runner-docker.test -test.v -test.run='^(TestManagedRootReadsOnlyRegisteredControllerState|TestGopeedDirectoryCursorEncoding)$' -test.timeout=30s
systemd-run --unit=anas-gopeed-iam-ui-fixture --wait --pipe --collect \
  --service-type=exec --setenv=ANAS_GOPEED_HTTP_GATEWAY=1 --setenv=ANAS_GOPEED_MULTI=1 --setenv=ANAS_GOPEED_LLNG_UI=1 --setenv=ANAS_GOPEED_AD=1 \
  "${extra_environment[@]}" \
  --setenv=PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin \
  /inputs/bin/runner-docker.test -test.v \
  -test.run="^${test_name}$" -test.timeout=1200s
