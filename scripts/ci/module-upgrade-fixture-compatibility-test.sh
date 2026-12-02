#!/usr/bin/env bash
# Exercise endpoint selection with disposable Git releases and a CLI that
# rejects modules absent from its exact source tree. No Docker is used.
set -euo pipefail

script_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
work_dir=$(mktemp -d "${TMPDIR:-/tmp}/anas-fixture-gate-test.XXXXXX")
trap 'rm -rf -- "$work_dir"' EXIT
repo=$work_dir/repo
mkdir -p "$repo/modules/demo" "$repo/test-env" "$work_dir/bin"
printf 'name: demo\n' >"$repo/modules/demo/module.yml"
git -C "$repo" init -q
git -C "$repo" -c user.name='Fixture Test' -c user.email='fixture@example.invalid' add .
git -C "$repo" -c user.name='Fixture Test' -c user.email='fixture@example.invalid' commit -qm base
base=$(git -C "$repo" rev-parse HEAD)
mkdir -p "$repo/modules/fresh"
printf 'name: fresh\n' >"$repo/modules/fresh/module.yml"

cat >"$work_dir/anas" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1" == init ]]
workspace=$2
shift 2
config= module_root=
while [[ $# -gt 0 ]]; do
  case "$1" in
    -c) config=$2; shift 2 ;;
    --module-root) module_root=$2; shift 2 ;;
    *) shift ;;
  esac
done
while IFS= read -r module; do
  [[ -f "$module_root/$module/module.yml" ]] || exit 31
done <"${config%.*}.selected"
printf '%s\n' "${workspace##*/}" >>"$ANAS_FIXTURE_TEST_TRACE"
printf '{}\n'
SH
chmod +x "$work_dir/anas"
cat >"$work_dir/bin/go" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
case "$1" in
  build)
    shift
    while [[ $# -gt 0 ]]; do
      if [[ "$1" == -o ]]; then cp "$ANAS_FIXTURE_TEST_BIN" "$2"; exit; fi
      shift
    done
    exit 91
    ;;
  run)
    # The real catalog validator has its own Go tests; this shell regression
    # requires exact-base validation and tests failure after partial stdout.
    [[ "$*" == *" --base-ref $ANAS_FIXTURE_TEST_BASE --scope modules --print-module-configs" ]]
    cat "$ANAS_FIXTURE_TEST_CONFIGS"
    [[ "${ANAS_FIXTURE_VALIDATION_FAIL:-0}" != 1 ]] || exit 73
    ;;
  *) exit 92 ;;
esac
SH
chmod +x "$work_dir/bin/go"
export PATH="$work_dir/bin:$PATH"
export ANAS_FIXTURE_TEST_BIN="$work_dir/anas"
export ANAS_FIXTURE_TEST_TRACE="$work_dir/trace"
export ANAS_FIXTURE_TEST_CONFIGS="$repo/test-env/configs.list"
export ANAS_FIXTURE_TEST_BASE="$base"
printf 'test-env/fixture.yml\n' >"$ANAS_FIXTURE_TEST_CONFIGS"
printf 'modules: {}\n' >"$repo/test-env/fixture.yml"

run_gate() {
  : >"$ANAS_FIXTURE_TEST_TRACE"
  (cd "$repo" && bash "$script_dir/module-upgrade-fixture-compatibility.sh" "$base") >"$work_dir/result" 2>&1
}

printf 'demo\n' >"$repo/test-env/fixture.targets"
printf 'demo\n' >"$repo/test-env/fixture.selected"
run_gate
[[ $(wc -l <"$ANAS_FIXTURE_TEST_TRACE" | tr -d ' ') == 2 ]]
grep -qx 'old-fixture' "$ANAS_FIXTURE_TEST_TRACE"
grep -qx 'new-fixture' "$ANAS_FIXTURE_TEST_TRACE"

# A first-release target may depend on existing modules. Its new init still
# verifies the complete config, and its absent old endpoint is never a pass.
printf 'fresh\n' >"$repo/test-env/fixture.targets"
printf 'demo\nfresh\n' >"$repo/test-env/fixture.selected"
run_gate
[[ $(wc -l <"$ANAS_FIXTURE_TEST_TRACE" | tr -d ' ') == 1 ]]
grep -qx 'new-fixture' "$ANAS_FIXTURE_TEST_TRACE"
grep -q 'not_applicable endpoint=old .* reason=no_prior_release_targets' "$work_dir/result"

# An existing target forbids skipping the old endpoint of a mixed suite.
printf 'demo\nfresh\n' >"$repo/test-env/fixture.targets"
if run_gate; then echo 'mixed suite bypassed the old CLI refusal' >&2; exit 1; fi
[[ ! -s "$ANAS_FIXTURE_TEST_TRACE" ]]

# Even valid-looking partial stdout must not hide catalog validation failure.
printf 'fresh\n' >"$repo/test-env/fixture.targets"
export ANAS_FIXTURE_VALIDATION_FAIL=1
if run_gate; then echo 'partial catalog failure was accepted' >&2; exit 1; fi
[[ ! -s "$ANAS_FIXTURE_TEST_TRACE" ]]
unset ANAS_FIXTURE_VALIDATION_FAIL

# First-release status never waives a failing new endpoint.
printf 'fresh\nmissing\n' >"$repo/test-env/fixture.selected"
if run_gate; then echo 'new endpoint refusal was accepted' >&2; exit 1; fi
[[ ! -s "$ANAS_FIXTURE_TEST_TRACE" ]]

printf '%s\n' 'module_upgrade_fixture_gate_tests=pass cases=5 docker=unused'
