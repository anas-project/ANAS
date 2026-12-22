#!/bin/bash
# TEST_CASES: GPD-T-028
set -euo pipefail
[[ $(id -u) == 0 && $(cat /var/lib/cloud/data/instance-id) == anas-fa-native-* ]]
grep -qw anas_fileaccess_fixture=1 /proc/cmdline
test ! -e /run/docker.sock
test -s /fixture/power-owners.json
test -s /fixture/power-active.json
test -s /fixture/power-tasks.json
export PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin DOCKER_HOST=unix:///run/docker.sock
mkdir -p /run/anas-fileaccess-install
printf 'ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n' >/run/anas-fileaccess-install/marker
# Restore the original domain and machine account instead of attempting a second join.
touch /inputs/ad/resume-enabled
systemctl start anas-hostd.socket
dockerd --data-root=/fixture/docker --exec-root=/run/anas-docker --pidfile=/run/anas-docker.pid \
 --host="$DOCKER_HOST" --group=1000 --storage-driver=overlay2 --iptables=false --ip6tables=false --ip-forward=false \
 >/fixture/logs/docker-after.log 2>&1 &
for i in {1..90}; do docker info >/dev/null 2>&1 && break; sleep 1; done
[[ $(docker info --format '{{.DockerRootDir}}') == /fixture/docker ]]
export ANAS_GOPEED_POWER=1 ANAS_GOPEED_SELECTIVE=1 ANAS_GOPEED_FORMAL_HOOK=1 ANAS_POWER_REBOOT=1
export ANAS_GOPEED_AD=1 ANAS_GOPEED_APPLY_PUBLISH=1
w=/fixture/core-file-install/workspace
probe=(/inputs/bin/runner-docker.test -test.v -test.run='^TestGopeedPowerRecovery$' -test.timeout=420s)
# Restart fixture-only dependencies by their saved immutable IDs.
dc=$(awk '$2=="anas-gopeed-ad-dc"{print $1}' /fixture/power-peers)
[[ "$dc" =~ ^[a-f0-9]{64}$ && $(docker inspect --format '{{.Name}}' "$dc") == /anas-gopeed-ad-dc ]]
docker start "$dc" >/dev/null
for i in {1..45}; do
  docker exec "$dc" python3 -c 'import socket;socket.create_connection(("127.0.0.1",636),1).close()' 2>/dev/null && break
  sleep 1
done
while read -r cid name; do
  [[ "$cid" =~ ^[a-f0-9]{64}$ && $(docker inspect --format '{{.Name}}' "$cid") == "/$name" ]]
  if [[ $(docker inspect --format '{{.State.Running}}' "$cid") != true ]]; then docker start "$cid" >/dev/null; fi
done </fixture/power-peers
HOME=/fixture/http-console /inputs/bin/anasd --config /etc/anas/anasd.yml >/fixture/logs/anasd-reboot.log 2>&1 &
ANAS_POWER_EDGE=1 "${probe[@]}" >/fixture/logs/edge-reboot.log 2>&1 &
for i in {1..65}; do
  grep -q POWER_PRIOR_VERIFIED /fixture/logs/edge-reboot.log && docker exec admission_sample_files-files-1 wbinfo --check-secret >/dev/null 2>&1 && break
  sleep 1
done
grep POWER_PRIOR_VERIFIED /fixture/logs/edge-reboot.log
docker exec admission_sample_files-files-1 wbinfo --check-secret
cd "$w"
HOME="$w" setpriv --reuid=1000 --regid=1000 --clear-groups "${probe[@]}"
"${probe[@]}"
while read -r cid name; do
  [[ $(docker inspect --format '{{.Name}} {{.State.Running}}' "$cid") == "/$name true" ]]
done </fixture/power-peers
echo POWER_PEERS_VERIFIED
