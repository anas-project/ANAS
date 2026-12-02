#!/bin/bash
# TEST_CASES: FILEACCESS-T-028, FILEACCESS-T-029
# Run the repository Dockerfile, not a rewritten approximation. BuildKit,
# source contexts, signed APT metadata, packages and registry blobs come from
# an explicitly supplied bundle. This VM has no NIC or host directory mount.
set -euo pipefail
test "$(cat /run/anas-fileaccess-install/marker)" = ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1
grep -qw 'anas_fileaccess_fixture=1' /proc/cmdline
test "$(docker --host unix:///run/docker.sock info --format '{{.DockerRootDir}}')" = /fixture/docker
ip link set lo up
mkdir /fixture/release-input
tar -xf /inputs/release-build.tar -C /fixture/release-input
python3 /inputs/release-server.py --verify-inputs
mkdir -p /fixture/buildkit-bin
case "$(uname -m)" in
  aarch64) builder_arch=arm64 ;;
  x86_64) builder_arch=amd64 ;;
  *) echo 'Unsupported isolated builder architecture' >&2; exit 1 ;;
esac
tar -xzf "/fixture/release-input/assets/buildkit-v0.25.1.linux-$builder_arch.tar.gz" -C /fixture/buildkit-bin
export PATH=/fixture/buildkit-bin/bin:$PATH
if test "$builder_arch" = arm64; then
dpkg-deb -x /fixture/release-input/assets/qemu-user_10.2.1+ds-1ubuntu3_arm64.deb /fixture/qemu
mkdir -p /proc/sys/fs/binfmt_misc
mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc
# Only this disposable VM's kernel gains an emulator registration.
python3 - <<'PY'
from pathlib import Path
root=Path('/fixture/qemu')
fields=(root/'usr/share/qemu/binfmt.d/qemu-x86_64.conf').read_text().strip().split(':')
assert len(fields)==8 and fields[1]=='qemu-x86_64' and fields[2]=='M' and fields[-1]=='OPF'
assert fields[4].endswith(r'\x3e\x00') and len(bytes.fromhex(fields[4].replace(r'\x','')))==20
fields[1]='anas-fixture-amd64'
fields[-2]=str(root/fields[-2].removeprefix('/'))
assert Path(fields[-2]).is_file()
# Preserve the package's escaped ASCII registration. Writing binary NULs here
# would truncate the pattern and accidentally match native ARM64 programs.
Path('/proc/sys/fs/binfmt_misc/register').write_text(':'.join(fields)+'\n')
PY
fi
cat > /fixture/buildkit.toml <<'CONFIG'
[worker.oci]
  enabled = true
  snapshotter = "overlayfs"
  max-parallelism = 2
[worker.containerd]
  enabled = false
[registry."127.0.0.1:18082"]
  http = true
CONFIG
python3 /inputs/release-server.py > /fixture/release-mirror.log 2>&1 &
mirror_pid=$!
for _ in $(seq 1 30); do
  if python3 -c "import urllib.request; urllib.request.build_opener(urllib.request.ProxyHandler({})).open('http://127.0.0.1:18082/v2/',timeout=1).close()" >/dev/null 2>&1; then break; fi
  sleep 1
done
buildkitd --root /fixture/release-buildkit --addr unix:///run/release-buildkit.sock \
  --config /fixture/buildkit.toml --oci-worker-net host \
  --allow-insecure-entitlement network.host > /fixture/buildkit.log 2>&1 &
builder_pid=$!
cleanup() {
  kill "$builder_pid" "$mirror_pid" 2>/dev/null || true
  wait "$builder_pid" "$mirror_pid" 2>/dev/null || true
}
trap cleanup EXIT
for _ in $(seq 1 40); do
  if buildctl --addr unix:///run/release-buildkit.sock debug workers >/dev/null 2>&1; then break; fi
  sleep 1
done
buildctl --addr unix:///run/release-buildkit.sock debug workers
architectures=(arm64 amd64)
if test "$builder_arch" = amd64; then architectures=(amd64); fi
if test -f /inputs/release-dns-probe; then architectures=(amd64); fi
for arch in "${architectures[@]}"; do
  image="anas-fixture/samba-fs-release:$arch"
  target=()
  if test -f /inputs/release-dns-probe; then
    image="anas-fixture/samba-fs-dns:$arch"
    target=(--opt target=samba_runtime)
  fi
  log="/fixture/release-$arch.log"
  if ! buildctl --addr unix:///run/release-buildkit.sock build \
    --frontend dockerfile.v0 "${target[@]}" --local context=/fixture/release-input/context \
    --local dockerfile=/fixture/release-input/context --local shared=/fixture/release-input/shared \
    --opt context:shared=local:shared --opt platform="linux/$arch" \
    --opt build-arg:DOCKER_HUB_REGISTRY=127.0.0.1:18082 \
    --opt build-arg:CHINESE_BUILD_SPEEDUP=true \
    --opt build-arg:APT_MIRROR_URL="http://127.0.0.1:18082/apt/$arch" \
    --opt build-arg:GO_MODULE_PROXY=http://127.0.0.1:18082/goproxy \
    --opt build-arg:SAMBA_SOURCE_URL=http://127.0.0.1:18082/samba_4.23.6+dfsg.orig.tar.xz \
    --opt force-network-mode=host --allow network.host \
    --output "type=docker,name=$image,dest=/fixture/release-$arch.tar" 2>&1 | tee "$log"; then
    tail -n 100 "$log"
    tail -n 30 /fixture/buildkit.log
    exit 1
  fi
  docker --host unix:///run/docker.sock load -i "/fixture/release-$arch.tar"
  test "$(docker --host unix:///run/docker.sock image inspect --format '{{.Architecture}}' "$image")" = "$arch"
  if test -f /inputs/release-dns-probe; then
    ANAS_FILEACCESS_SAMBA_DNS_PROBE=1 ANAS_FILEACCESS_SAMBA_IDENTITY=1 \
      /inputs/bin/samba-identity.test -test.v -test.run '^TestSambaInstalledDNSRegistration$' -test.timeout 180s
    continue
  fi
  docker --host unix:///run/docker.sock run --rm --network none --entrypoint /bin/bash "$image" -ec '
    for command in kinit kdestroy host net wbinfo samba-tool envsubst tini runsvdir ip setfacl; do command -v "$command" >/dev/null; done
    ! command -v gcc; test ! -e /native; test ! -e /build; test ! -e /out
    test "$(dpkg-query -W -f="\${Version}" samba)" = "2:4.23.6+dfsg-1ubuntu2.2"
    modules_dir=$(smbd -b | sed -n "s/^[[:space:]]*MODULESDIR: //p")
    test -f "$modules_dir/vfs/anas_home.so"
    smbd --version
    sha256sum "$modules_dir/vfs/anas_home.so" /usr/local/bin/anas-samba-file-access
  '
  docker --host unix:///run/docker.sock image inspect --format '{{json .}}' "$image" > "/fixture/release-$arch.inspect.json"
  printf 'ANAS_RELEASE_IMAGE_METADATA='
  python3 - "$arch" <<'PY'
import json,sys
from pathlib import Path
arch=sys.argv[1]
data=json.loads(Path('/fixture/release-'+arch+'.inspect.json').read_text())
print(json.dumps({'architecture':arch,'image_id':data['Id'],'size':data['Size'],'entrypoint':data['Config']['Entrypoint']}))
PY
  printf 'ANAS_RELEASE_IMAGE_VERIFIED=%s\n' "$arch"
  # Fail on a broken original entrypoint before paying for the other
  # architecture's emulated build. The test still requires both requested
  # architectures; this changes order, not the acceptance boundary.
  if test -f /inputs/bin/samba-identity.test; then
    ANAS_FILEACCESS_SAMBA_RELEASE_TEST=1 ANAS_FILEACCESS_SAMBA_IDENTITY=1 \
      /inputs/bin/samba-identity.test -test.v \
      -test.run "^TestSambaInstalledReleaseImages/$arch\$" -test.timeout 240s
  fi
done
