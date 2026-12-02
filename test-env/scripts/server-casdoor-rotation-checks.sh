# Both grep and cmp return 1 for the expected negative result. With errexit,
# a standalone "! grep" or "! cmp" also lets an unexpected match continue.
expect_no_match() {
  local status=0
  "$@" || status=$?
  if [ "$status" -ne 1 ]; then
    printf 'Expected %s to return 1, got %s\n' "$1" "$status" >&2
    return 1
  fi
}
