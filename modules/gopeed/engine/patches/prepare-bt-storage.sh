#!/bin/sh
# TEST_CASES: GPD-T-016
# Run only in the isolated pinned Gopeed build tree. Never mutate GOMODCACHE.
set -eu
module=github.com/anacrolix/torrent
version=v1.60.1-0.20251217073903-486bcbe758e0
patch_root=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
test "$(go list -m -f '{{.Path}}')" = github.com/GopeedLab/gopeed
test "$(go list -m -f '{{.Version}}' "$module")" = "$version"
test ! -e .anas-deps/torrent
go mod download "$module"
original=$(go list -m -f '{{.Dir}}' "$module")
test -n "$original"
(
  cd "$original"
  sha256sum -c - <<'HASHES'
d1a977171fcaa60eb6775bebb0816e32be6e8aa307848c70011c49bcdc74621c  storage/file-piece.go
73bb7ca487dd3ac84e2e7023941d260ae85a8486bdb47a42737f8c527e045ac5  storage/file-io-common.go
32f1aa6556a9d11d0cd8bd50e97eab35c02585b3b8db49dbeb64d9445346ea97  go.mod
a910b0e542925b9bceac7e6860660490895c50ae7638e4b59d83e975910bd0ed  storage/perms.go
HASHES
)
mkdir -p .anas-deps
cp -R "$original" .anas-deps/torrent
chmod -R u+w .anas-deps/torrent
(
  cd .anas-deps/torrent
  patch --dry-run --fuzz=0 -p1 < "$patch_root/0002-preserve-bt-file-permissions.patch"
  patch --fuzz=0 -p1 < "$patch_root/0002-preserve-bt-file-permissions.patch"
  patch --dry-run --fuzz=0 -p1 < "$patch_root/0006-inherit-public-creation-acl.patch"
  patch --fuzz=0 -p1 < "$patch_root/0006-inherit-public-creation-acl.patch"
)
go mod edit -replace "$module=./.anas-deps/torrent"
