#!/bin/bash
set -eu
# TEST_CASES: GPD-T-028
# Only the UID 1000 upgrade coordinator puts this shim on its PATH.
root=/fixture/core-file-install/workspace
[[ $(id -u) == 1000 && $(cat /run/anas-fileaccess-install/marker) == ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1 ]]
if [[ $PWD == "$root"/.anas/deployments/*/modules/gopeed && " $* " == *" up "* ]]; then
  [[ $(/usr/local/bin/docker info --format '{{.DockerRootDir}}') == /fixture/docker ]]
  [[ -z $(/usr/local/bin/docker ps -q --filter label=com.docker.compose.project=admission_gopeed) ]]
  # The external VM owner cuts power through the private QMP socket.
  # Never execute up if the owner fails to observe this boundary.
  set -C
  printf '%s\n' "$PWD" > "$root/power-cut-ready"
  sleep 95
  exit 1
fi
exec /usr/local/bin/docker "$@"
