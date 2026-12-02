#!/usr/bin/env bash
set -euo pipefail
repo_root=$(cd "$(dirname "$0")/../../../.." && pwd)
case "${1:-}" in
  --isolated-server) . "$repo_root/test-env/scripts/server-require-isolated-docker.sh"; shift ;;
  --local-task-fixture) shift ;;
  *) echo 'explicit isolated-server or local-task-fixture execution required' >&2; exit 2 ;;
esac
image=${1:?tested LLNG image required}
wrapper_mount=()
wrapper_entry=/usr/local/bin/anas-llng-configure-stdin
wrapper_command=()
case "${2:-}" in
  '') ;;
  --source-wrapper)
    wrapper_mount=(--volume "$repo_root/modules/llng/llng/configure-stdin.pl:/usr/local/bin/anas-llng-configure-stdin:ro")
    wrapper_entry=/usr/bin/perl
    wrapper_command=(/usr/local/bin/anas-llng-configure-stdin) ;;
  *) echo 'unknown wrapper test option' >&2; exit 2 ;;
esac
fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT
cp "$repo_root/modules/llng/llng/tests/configure-stdin-fixture.pl" "$fixture/native.pl"
chmod 0644 "$fixture/native.pl"
mkdir -p "$fixture/lib/Lemonldap/NG/Common"
# The native fixture uses the same saveConf entry point. Its documented
# non-positive failure result must not become a successful configuration step.
cat >"$fixture/lib/Lemonldap/NG/Common/Conf.pm" <<'PERL'
package Lemonldap::NG::Common::Conf;
sub saveConf {
    return undef if $ENV{ANAS_LLNG_SAVE_RESULT} eq 'undef';
    return 0 + $ENV{ANAS_LLNG_SAVE_RESULT};
}
1;
PERL
virtual=$'virtual-llng-secret\nwith-quotes"'
values=(oidcRPMetaDataOptions/fixture oidcRPMetaDataOptionsClientSecret "$virtual" oidcRPMetaDataOptions/fixture oidcRPMetaDataOptionsLogoutUrl '')
launch() {
  local fail=$1 save_result=$2; shift 2
  docker run --rm -i --network none --read-only --entrypoint "$wrapper_entry" \
    -e "ANAS_LLNG_CLI_FIXTURE_FAIL=$fail" -e "ANAS_LLNG_SAVE_RESULT=$save_result" -e PERL5LIB=/fixture-lib \
    -v "$fixture/lib:/fixture-lib:ro" -v "$fixture/native.pl:/usr/share/lemonldap-ng/bin/lemonldap-ng-cli:ro" \
    "${wrapper_mount[@]}" "$image" "${wrapper_command[@]}" "$@"
}
printf '%s\0' "${values[@]}" | launch '' 1 addKey >"$fixture/success.log" 2>&1
if printf '%s\0' "${values[@]}" | launch 1 1 addKey >"$fixture/native-error.log" 2>&1; then
  echo 'native LLNG failure was ignored' >&2; exit 1
fi
if printf '%s' "$virtual" | launch '' 1 addKey >"$fixture/framing.log" 2>&1; then
  echo 'incomplete LLNG input was accepted' >&2; exit 1
fi
for save_result in 0 -1 undef; do
  if printf '%s\0' "${values[@]}" | launch '' "$save_result" addKey >"$fixture/save-$save_result.log" 2>&1; then
    echo "native LLNG persistence failure was ignored: $save_result" >&2; exit 1
  fi
done
if grep -q virtual-llng-secret "$fixture/success.log" "$fixture/native-error.log" "$fixture/framing.log" "$fixture"/save-*.log; then
  echo 'LLNG launcher exposed an input value' >&2; exit 1
fi
# The same oracle must reject the old process-argument transport.
if docker run --rm --network none --read-only --entrypoint /usr/bin/perl \
  -v "$fixture/native.pl:/usr/share/lemonldap-ng/bin/lemonldap-ng-cli:ro" "$image" \
  /usr/share/lemonldap-ng/bin/lemonldap-ng-cli --user=www-data --group=www-data -yes 1 -force 1 addKey "${values[@]}" >"$fixture/counterexample.log" 2>&1; then
  echo 'OS argv counterexample did not fail' >&2; exit 1
fi
grep -q 'fixture value in OS argv' "$fixture/counterexample.log"
echo 'PASS: native arguments preserve newlines/empty values; OS argv/output exclude values; exceptions, persistence failures and framing rejected; old transport counterexample fails'
