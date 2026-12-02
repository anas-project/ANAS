#!/usr/bin/env bash
# Explicit root-only test fixture; never installed or exposed by hostd.
set -eu
umask 077
[ "$#" -eq 2 ] || exit 2
source_binary=$1
expected_sha=$2
[[ "$source_binary" =~ ^/tmp/anas-gopeed-btrfs-upload-[A-Za-z0-9]{6}/runner[.]test[.]gz$ ]] || exit 2
[ -f "$source_binary" ] && [ ! -L "$source_binary" ]
case "$expected_sha" in *[!0-9a-f]*) exit 1;; esac
[ "${#expected_sha}" -eq 64 ]
[ "$(id -u)" -eq 0 ]
[ -d /sys/module/loop ]
for program in unshare mount mkfs.btrfs btrfs timeout sha256sum truncate; do command -v "$program" >/dev/null; done
available_kb=$(df -Pk /tmp | awk 'NR==2 {print $4}')
[ "$available_kb" -gt 1048576 ]
task_dir=$(mktemp -d /tmp/anas-gopeed-btrfs-XXXXXX)
printf "fixture_dir=%s\n" "$task_dir"
trap 'rm -rf --one-file-system -- "$task_dir"' EXIT
(ulimit -f 262144; gzip -dc -- "$source_binary" > "$task_dir/runner.test")
actual_sha=$(sha256sum "$task_dir/runner.test" | awk '{print $1}')
[ "$actual_sha" = "$expected_sha" ]
chmod 0700 "$task_dir/runner.test"
printf 'anas private btrfs fixture v1\n' > "$task_dir/fixture"
mkdir "$task_dir/mnt"
truncate -s 512M "$task_dir/image"
[ -f "$task_dir/image" ] && [ ! -L "$task_dir/image" ]
# mkfs receives ONLY the fresh regular file in our root-private directory.
mkfs.btrfs -q "$task_dir/image"
timeout --signal=TERM --kill-after=5s 120s unshare --mount --propagation private bash -s -- "$task_dir" <<'PRIVATE_NS'
set -eu
task_dir=$1
mount -t btrfs -o loop,nodiscard "$task_dir/image" "$task_dir/mnt"
trap 'umount -- "$task_dir/mnt"' EXIT
# This is the NEW image filesystem, never /data or an existing filesystem.
btrfs quota enable "$task_dir/mnt"
btrfs quota rescan -w "$task_dir/mnt"
initial_netns=$(readlink /proc/self/ns/net)
TMPDIR="$task_dir/mnt" ANAS_BTRFS_COVERAGE_FIXTURE="$task_dir" ANAS_HOST_RUNTIME_NATIVE_DIR="$task_dir/mnt" ANAS_HOST_RUNTIME_INITIAL_NETNS="$initial_netns" unshare --net "$task_dir/runner.test" -test.v -test.run "^(TestUserDataSnapshotCoverageNativeBtrfs|TestManagedUserVolumeNativeBackupRestore|TestManagedUserVolumeDigestPreservesNonUTF8NamesAndLinkTargets|TestHostRuntimeLimitsNativePrivateBtrfs)$"
PRIVATE_NS
