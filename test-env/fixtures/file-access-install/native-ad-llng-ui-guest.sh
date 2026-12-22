#!/bin/bash
# TEST_CASES: GPD-T-011, GPD-T-012, GPD-T-016, GPD-T-017, GPD-T-028, GPD-T-037, GPD-T-039, GPD-T-040
# Only inside a fresh checksum-verified native KVM guest. The outer owner
# checks physical-host baselines and destroys this guest and its private disk.
set -euo pipefail
test_budget=1660s
test_name=TestGopeedInstalledADLLNGUI
extra_environment=()
storage_driver=vfs
case "${#}:${1:-}" in
  1:--hermes-accounts|1:--hermes-reboot|1:--hermes|1:--public-release|1:--public-home|1:--public-rename|1:--public-copy|1:--public-owner)
    test_name=TestGopeedInstalledPublicRelease
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_RELEASE_STACK=1 --setenv=ANAS_GOPEED_PUBLIC_TARGETS=1 --setenv=ANAS_GOPEED_PUBLIC_RELEASE_IMAGE=1)
    if test "$1" = --hermes-reboot; then extra_environment+=(--setenv=ANAS_RELEASE_HERMES=1 --setenv=ANAS_RELEASE_POLICY=1 --setenv=ANAS_RELEASE_REBOOT=1); fi
    if test "$1" = --hermes-accounts; then extra_environment+=(--setenv=ANAS_RELEASE_COPY=1 --setenv=ANAS_RELEASE_HERMES=1 --setenv=ANAS_HERMES_ACCOUNTS=1); fi
    if test "$1" = --hermes; then extra_environment+=(--setenv=ANAS_RELEASE_COPY=1 --setenv=ANAS_RELEASE_HERMES=1); fi
    if test "$1" = --public-owner; then extra_environment+=(--setenv=ANAS_RELEASE_OWNER_UI=1); fi
    if test "$1" = --public-home; then extra_environment+=(--setenv=ANAS_RELEASE_COPY=1 --setenv=ANAS_RELEASE_HOME=1); fi
    if test "$1" = --public-rename; then test_budget=2200s; extra_environment+=(--setenv=ANAS_RELEASE_COPY=1 --setenv=ANAS_RELEASE_RENAME=1); fi
    if test "$1" = --public-copy; then extra_environment+=(--setenv=ANAS_RELEASE_COPY=1); fi
    storage_driver=overlay2
    ;;
  1:--public-targets)
    test_name=TestGopeedInstalledPublicTargets
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_RELEASE_STACK=1 --setenv=ANAS_GOPEED_PUBLIC_TARGETS=1)
    storage_driver=overlay2
    ;;
  1:--release-stack|1:--release-reboot|1:--release-policy|1:--release-join|1:--release-role-change|1:--release-stream|1:--release-seed|1:--release-dual-upload|1:--release-bt-rate|1:--release-mixed-rate|1:--release-copy)
    test_name=TestGopeedInstalledReleaseStack
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_RELEASE_STACK=1)
    case "$1" in
      --release-reboot) extra_environment+=(--setenv=ANAS_RELEASE_POLICY=1 --setenv=ANAS_RELEASE_REBOOT=1) ;;
      --release-policy) extra_environment+=(--setenv=ANAS_RELEASE_POLICY=1) ;;
      --release-role-change) extra_environment+=(--setenv=ANAS_RELEASE_ROLE_CHANGE=1) ;;
      --release-join) extra_environment+=(--setenv=ANAS_RELEASE_JOIN=1) ;;
      --release-stream) extra_environment+=(--setenv=ANAS_RELEASE_STREAM=1) ;;
      --release-mixed-rate) extra_environment+=(--setenv=ANAS_RELEASE_SEED=1 --setenv=ANAS_RELEASE_BT_RATE=1 --setenv=ANAS_RELEASE_MIXED_RATE=1) ;;
      --release-bt-rate) extra_environment+=(--setenv=ANAS_RELEASE_SEED=1 --setenv=ANAS_RELEASE_BT_RATE=1) ;;
      --release-dual-upload) extra_environment+=(--setenv=ANAS_RELEASE_SEED=1 --setenv=ANAS_RELEASE_DUAL_UPLOAD=1) ;;
      --release-seed) extra_environment+=(--setenv=ANAS_RELEASE_SEED=1) ;;
      --release-copy) extra_environment+=(--setenv=ANAS_RELEASE_COPY=1) ;;
    esac
    storage_driver=overlay2
    ;;
  1:--formal-origin)
    test_name=TestGopeedInstalledFormalOrigin
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_FORMAL_ORIGIN=1)
    storage_driver=overlay2
    ;;
  1:--selective|1:--selective-power)
    test_name=TestGopeedInstalledSelectiveApply
    extra_environment=(--setenv=ANAS_GOPEED_APPLY_PUBLISH=1 --setenv=ANAS_GOPEED_FORMAL_HOOK=1 --setenv=ANAS_GOPEED_SELECTIVE=1)
    if test "$1" = --selective-power; then
      extra_environment+=(--setenv=ANAS_GOPEED_POWER=1)
      test -s /inputs/release/built-images.json
      test -x /inputs/upgrade/bin/docker
      test -s /inputs/upgrade/reboot.sh
    fi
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
  llng/AnasOIDC.pm llng/AnasDirectory.pm llng/directory-watch.pl; do
  test -s "/inputs/$required" || { echo 'required isolated identity input is missing' >&2; exit 1; }
done

# With a complete release bundle, verify and extract the pinned images
# below instead of requiring pre-extracted LLNG files.
release_inputs=false
case "$test_name" in
  TestGopeedInstalledPublicRelease) release_inputs=true ;;
  TestGopeedInstalledSelectiveApply|TestGopeedInstalledBTSeeding|TestGopeedInstalledReleaseStack)
    if test -s /inputs/release/built-images.json; then release_inputs=true; fi
    ;;
esac
if ! "$release_inputs"; then
  test -s /inputs/llng/Lemonldap/NG/Portal/Issuer/OpenIDConnect.pm
  test -s /inputs/llng/Lemonldap/NG/Portal/Auth/AD.pm
fi
case "$test_name" in
  TestGopeedInstalledPublicRelease|TestGopeedInstalledPublicTargets)
    test -s /inputs/ad/acl-amd64.deb || { echo 'public share ACL tools are missing' >&2; exit 1; }
    test -s /inputs/ad/fix_perm.sh || { echo 'public share permission script is missing' >&2; exit 1; }
    ;;
esac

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
  unshare --mount --propagation private -- sh -ec 'mount -t tmpfs -o size=64m tmpfs /fixture; ANAS_FILEACCESS_APP_TEST_ROOT=/fixture /inputs/bin/hostaction.test -test.v -test.run="^TestRuntimeRegisteredEngine$" -test.timeout=45s'
  /inputs/bin/hostaction.test -test.v -test.run='^TestRuntime(ScopeDistinguishesSealedArtifactAndMutableState|SealedReadRetainsObjectAndOwnerGuards|LimitsAcceptsGeneratedDeploymentIdentity|DeploymentIdentityRejectsPathsAndMalformedValues|FenceMatchesInstancePolicy)$' -test.timeout=45s
fi
if test "$test_name" = TestGopeedInstalledLimitsRecovery; then
  # Fast native production regression before the expensive AD/UI setup. It
  # uses a new netns inside this guest, not the physical host's interfaces.
  test -s /inputs/bin/runtime-limits.test
  chmod 0755 /inputs/bin/runtime-limits.test
  ANAS_INITIAL_NETNS="$(readlink /proc/self/ns/net)" ANAS_RUNTIME_NETWORK_RECOVERY=1 \
    unshare --net -- /inputs/bin/runtime-limits.test -test.v \
      -test.run='^TestRuntime(NetworkPoolRecoveryNative|StoppedClassesNative)$' -test.timeout=75s
fi
if test "$test_name" = TestGopeedInstalledSelectiveApply || { test "$test_name" = TestGopeedInstalledPublicRelease && test -f /inputs/module-removal; }; then
  test -s /inputs/bin/runtime-limits.test
  chmod 0755 /inputs/bin/runtime-limits.test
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
if test "$test_name" = TestGopeedInstalledReleaseStack || test "$test_name" = TestGopeedInstalledPublicTargets || "$release_inputs"; then
  python3 /inputs/load-release-stack.py
  if test "$1" = --hermes-accounts || test "$1" = --hermes || test "$1" = --hermes-reboot; then
    cd /inputs/release
    docker load -i dashboard.tar
    docker load -i gateway.tar
    docker tag "$(cat dash.id)" ghcr.io/anas-project/anas-hermes-dashboard:0.1.0-r1
    docker tag "$(cat gateway.id)" ghcr.io/anas-project/anas-hermes:0.1.0-r1
    cd /inputs
  fi
fi
if test "$test_name" = TestGopeedInstalledPublicTargets; then
  python3 /inputs/prepare-public-runtime-image.py
fi
if "$release_inputs"; then
  # Use the original image files for the initial browser fixture as well.
  llng=$(python3 -c 'import json;print(json.load(open("/inputs/release/built-images.json"))["images"]["llng"]["image_id"])')
  test "$(docker image inspect -f '{{.Id}}' ghcr.io/anas-project/anas-llng:2.23.4-r20)" = "$llng"
  python3 /inputs/verify-public-release-image.py
  python3 /inputs/verify-release-engine.py
  for bin in gopeed anas-gopeed file-access-guard engine-guard file-access-prepare; do
   install -m0755 /fixture/public-release-extraction/$bin /inputs/bin/$bin
  done
  cid=$(docker create --network none "$llng")
  for name in Issuer/OpenIDConnect.pm Auth/AD.pm; do
   path=Lemonldap/NG/Portal/$name
   mkdir -p "/inputs/llng/$(dirname "$path")"
   docker cp "$cid:/usr/share/perl5/$path" "/inputs/llng/$path"
   test -s "/inputs/llng/$path"
  done
  docker rm "$cid"
  python3 - <<'PY'
from pathlib import Path
import json
proof = json.loads(Path('/fixture/artifacts/engine-runtime-result.json').read_text())
expected = json.loads(Path('/inputs/release/built-images.json').read_text())['images']['gopeed']['image_id']
if not proof.get('passed') or proof.get('image_id') != expected or not proof.get('normal_exit'):
    raise SystemExit('original release engine/UI check failed')
for name in ('official-ui-manifest.json', 'release/ui-manifest.json'):
    Path('/inputs', name).write_text(json.dumps({'image_id': expected, 'files': proof['official_ui_sha256']}))
Path('/fixture/public-release-ui.json').write_text(json.dumps({'image_id': expected, 'files': proof['official_ui_sha256']})+'\n')
PY
fi
/inputs/bin/backup.test -test.v -test.run="^TestBackup(VolumeIndexRejectsAlteration|CopyVolumeDigestScope|TreeBoundaries)$" -test.timeout=60s
/inputs/bin/preparation.test -test.run="^TestDirectoryPreparationSerializesHomeAndConsumerAndCancelsLockWait$" -test.count=30 -test.timeout=45s
/inputs/bin/preparation.test -test.v -test.run="^(TestDirectoryPreparation|TestSharedInheritedStage|TestReconcileHome)" -test.timeout=80s
systemctl --version | head -n 1
/inputs/bin/runner-docker.test -test.v -test.run='^(TestManagedRootReadsOnlyRegisteredControllerState|TestGopeedDirectoryCursorEncoding)$' -test.timeout=30s
systemd-run --unit=anas-gopeed-iam-ui-fixture --wait --pipe --collect \
  --service-type=exec --setenv=ANAS_GOPEED_HTTP_GATEWAY=1 --setenv=ANAS_GOPEED_MULTI=1 --setenv=ANAS_GOPEED_LLNG_UI=1 --setenv=ANAS_GOPEED_AD=1 \
  "${extra_environment[@]}" \
  --setenv=PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin \
  /inputs/bin/runner-docker.test -test.v \
  -test.run="^${test_name}$" -test.timeout="$test_budget"
