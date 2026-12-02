#!/bin/bash
# TEST_CASES: GPD-T-030
# Build original release Dockerfiles only inside a new, explicitly marked VM.
# No physical-host daemon, socket, directory, registry credentials or cache.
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
python3 - <<'PY'
from pathlib import Path
import hashlib,json
root=Path('/inputs/source')
for name,digest in json.loads(Path('/inputs/source-sha256.json').read_text()).items():
    path=root/name
    if not path.resolve().is_relative_to(root) or path.is_symlink() or hashlib.sha256(path.read_bytes()).hexdigest()!=digest:
        raise SystemExit('source bundle mismatch')
PY
mkdir -p /run/anas-fileaccess-install /fixture/docker /fixture/logs /fixture/artifacts
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' >/run/anas-fileaccess-install/marker
docker_pid=""; builder_pid=""; resolver_pid=""
finish() {
  code=$?
  trap - EXIT TERM INT
  for pid in "$builder_pid" "$docker_pid" "$resolver_pid"; do
    if test -n "$pid"; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  done
  printf 'ANAS_GOPEED_RELEASE_EXIT=%s\n' "$code"
  sync
  exit "$code"
}
trap finish EXIT
trap 'exit 143' TERM
trap 'exit 130' INT

# The pinned generic cloud image omits nftables. Bootstrap only the signed
# Debian package in this new guest, before running any third-party build step.
# This neither installs a tool on nans nor uses its apt/Docker configuration.
if ! command -v nft >/dev/null 2>&1; then
  apt-get -o APT::Update::Error-Mode=any update
  apt-get install -y --no-install-recommends nftables
fi
dpkg-query -W -f='${Package} ${Version}\n' nftables libnftables1 libnftnl11 libmnl0 \
  >/fixture/logs/build-firewall-packages.txt

# Only this disposable kernel is changed. Keep the owner-held SSH connection
# and the user-mode DNS forwarder; builders cannot contact private LAN/host
# addresses or arbitrary non-HTTP services. Runtime tests use another VM.
nft -f - <<'NFT'
table inet anas_release_build {
  chain output {
    type filter hook output priority 0; policy drop;
    oifname "lo" accept
    ip daddr 10.0.2.2 tcp sport 22 accept
    ct state established,related accept
    ip daddr 10.0.2.3 udp dport 53 accept
    ip daddr 10.0.2.3 tcp dport 53 accept
    udp sport 68 udp dport 67 accept
    ip daddr { 0.0.0.0/8, 10.0.0.0/8, 100.64.0.0/10, 127.0.0.0/8, 169.254.0.0/16, 172.16.0.0/12, 192.0.0.0/24, 192.0.2.0/24, 192.168.0.0/16, 198.18.0.0/15, 198.51.100.0/24, 203.0.113.0/24, 224.0.0.0/4, 240.0.0.0/4 } drop
    ip6 daddr { ::/96, ::ffff:0:0/96, 64:ff9b:1::/48, 100::/64, 2001:db8::/32, fc00::/7, fe80::/10, ff00::/8 } drop
    tcp dport { 80, 443 } accept
  }
}
NFT
nft list table inet anas_release_build >/fixture/logs/build-egress-policy.txt
python3 /inputs/release-build-dns.py >/fixture/logs/build-dns.log 2>&1 &
resolver_pid=$!
rm /etc/resolv.conf
printf 'nameserver 127.0.0.1\noptions timeout:3 attempts:2\n' >/etc/resolv.conf
python3 - <<'PY'
from pathlib import Path
import ipaddress,json,re,socket,time
# nss-resolve can still ask systemd-resolved and bypass resolv.conf. Select
# only local hosts and the just-created loopback resolver in this guest.
path=Path('/etc/nsswitch.conf')
before=path.read_text()
after,count=re.subn(r'^hosts:.*$', 'hosts: files dns', before, flags=re.M)
if count!=1:
    raise SystemExit('ambiguous guest hosts resolver')
Path('/fixture/logs/build-nsswitch-before.txt').write_text(before)
path.write_text(after)
for attempt in range(10):
    try:
        addresses={r[4][0] for r in socket.getaddrinfo('registry-1.docker.io',443,type=socket.SOCK_STREAM)}
        Path('/fixture/logs/build-dns-check.json').write_text(json.dumps({'registry_addresses':sorted(addresses)})+'\n')
        if not addresses or any(not ipaddress.ip_address(a).is_global for a in addresses):
            raise RuntimeError('non-public registry resolution')
        print('PUBLIC_BUILD_DNS_VERIFIED',flush=True)
        break
    except OSError:
        if attempt==9:
            raise
        time.sleep(0.2)
PY

mkdir /inputs/docker-tools /fixture/buildkit-bin
tar -xzf /inputs/docker-28.5.1.linux-amd64.tar.gz -C /inputs/docker-tools
install -m 0755 /inputs/docker-tools/bin/* /usr/local/bin/
printf '%s  %s\n' 85aa27c480fc9159705d21a3e66abe305f8dc708b8aeecd1e87bbc5c3de98642 /inputs/buildkit-v0.25.1.linux-amd64.tar.gz | sha256sum -c --strict -
tar -xzf /inputs/buildkit-v0.25.1.linux-amd64.tar.gz -C /fixture/buildkit-bin
export PATH=/fixture/buildkit-bin/bin:$PATH
export DOCKER_HOST=unix:///run/docker.sock
export DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client
mkdir -m 0700 "$DOCKER_CONFIG"
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker \
  --pidfile=/run/anas-docker.pid --host=unix:///run/docker.sock \
  --storage-driver=overlay2 --iptables=false --ip6tables=false --ip-forward=false \
  >/fixture/logs/docker.log 2>&1 &
docker_pid=$!
for _ in $(seq 1 40); do docker info >/dev/null 2>&1 && break; sleep 1; done
test "$(docker info --format '{{.DockerRootDir}}')" = /fixture/docker
test "$(docker info --format '{{.Driver}}')" = overlay2
cat >/fixture/buildkit.toml <<'CONFIG'
[dns]
  nameservers = ["127.0.0.1"]
[worker.oci]
  enabled = true
  snapshotter = "overlayfs"
  max-parallelism = 2
[worker.containerd]
  enabled = false
CONFIG
buildkitd --root /fixture/buildkit --addr unix:///run/anas-release-buildkit.sock \
  --config /fixture/buildkit.toml --oci-worker-net host \
  --allow-insecure-entitlement network.host >/fixture/logs/buildkit.log 2>&1 &
builder_pid=$!
for _ in $(seq 1 40); do
  if buildctl --addr unix:///run/anas-release-buildkit.sock debug workers >/dev/null 2>&1; then break; fi
  sleep 1
done
buildctl --addr unix:///run/anas-release-buildkit.sock debug workers

# Sequential builds keep a finite memory/CPU budget. The Dockerfiles are the
# original bytes, not rewritten stages, imported rootfs or prebuilt programs.
release_registry_retryable() {
  test "$2" -lt 3 && grep -E '^error: failed to solve: failed to fetch anonymous token: Get "https://ghcr\.io/token\?.*unexpected EOF$' "$1" >/dev/null
}
for module in traefik llng gopeed; do
  case "$module" in
    traefik) context=modules/traefik/traefik; dockerfile=Dockerfile; image=ghcr.io/anas-project/anas-traefik:3.7.10-r8 ;;
    llng) context=modules/llng/llng; dockerfile=Dockerfile; image=ghcr.io/anas-project/anas-llng:2.23.4-r13 ;;
    gopeed) context=modules/gopeed; dockerfile=service/Dockerfile; image=ghcr.io/anas-project/anas-gopeed:0.1.0-r1 ;;
  esac
  printf 'RELEASE_BUILD_START=%s\n' "$module"
  build_command=(buildctl --addr unix:///run/anas-release-buildkit.sock build \
    --frontend dockerfile.v0 --local "context=/inputs/source/$context" \
    --local "dockerfile=/inputs/source/$context" --opt "filename=$dockerfile" \
    --local shared=/inputs/source --opt context:shared=local:shared \
    --opt platform=linux/amd64 --opt force-network-mode=host --allow network.host \
    --metadata-file "/fixture/artifacts/$module-build-metadata.json" \
    --output "type=docker,name=$image,dest=/fixture/artifacts/$module.tar")
  built=false
  for attempt in 1 2 3; do
    attempt_log="/fixture/logs/$module-build-attempt-$attempt.log"
    if "${build_command[@]}" 2>&1 | tee "$attempt_log"; then
      cp "$attempt_log" "/fixture/logs/$module-build.log"
      built=true
      break
    fi
    cp "$attempt_log" "/fixture/logs/$module-build.log"
    # Retry only the observed anonymous registry transport failure. Reuse
    # verified BuildKit content in this same disposable VM; keep every failed
    # attempt and the original outer build deadline. Compile/test failures,
    # certificate failures and other errors never qualify for this retry.
    if ! release_registry_retryable "$attempt_log" "$attempt"; then
      exit 1
    fi
    printf 'RELEASE_REGISTRY_RETRY module=%s attempt=%s reason=anonymous-token-eof\n' "$module" "$attempt"
    sleep 2
  done
  test "$built" = true
  docker load -i "/fixture/artifacts/$module.tar"
  test "$(docker image inspect --format '{{.Architecture}}' "$image")" = amd64
  docker image inspect "$image" >"/fixture/artifacts/$module-inspect.json"
  printf 'RELEASE_BUILD_PASSED=%s\n' "$module"
done
python3 /inputs/verify-gopeed-release.py
