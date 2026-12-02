//go:build linux

package runner

import (
	"context"
	"github.com/anas-project/ANAS/internal/privatefiles"
	"github.com/anas-project/ANAS/internal/runtimequota"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Opt-in fixture on a fresh image, prepared in a private mount namespace. No
// Docker, block device selection, quota enable or production path is used here.
func TestUserDataSnapshotCoverageNativeBtrfs(t *testing.T) {
	base := os.Getenv("ANAS_BTRFS_COVERAGE_FIXTURE")
	if base == "" {
		t.Skip("private Btrfs image fixture not provided")
	}
	if os.Geteuid() != 0 || !regexp.MustCompile(`^/tmp/anas-gopeed-btrfs-[A-Za-z0-9]{6}$`).MatchString(base) {
		t.Fatal("invalid isolated fixture")
	}
	marker, err := os.ReadFile(filepath.Join(base, "fixture"))
	if err != nil || string(marker) != "anas private btrfs fixture v1\n" {
		t.Fatal("missing private fixture marker")
	}
	workspace := filepath.Join(base, "mnt", "coverage")
	if err := os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	btrfs := func(args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, "/usr/bin/btrfs", args...)
		command.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("fixture btrfs: %v %s", err, out)
		}
	}
	btrfs("subvolume", "create", dataDir(workspace))
	btrfs("subvolume", "create", userDataDir(workspace))
	seedSnapshotWorkspaceAt(t, workspace)
	file := filepath.Join(userDataDir(workspace), "ordinary.txt")
	if err := os.WriteFile(file, []byte("user data retained\n"), 0600); err != nil {
		t.Fatal(err)
	}
	meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true, ctx: t.Context()})
	if err != nil || !meta.capturedTree(snapshotTreeUserData) {
		t.Fatal("ordinary user data failed coverage", meta, err)
	}
	if err := os.WriteFile(file, []byte("changed later\n"), 0600); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(snapshotUserDataPath(snapshotRoot(workspace, meta.ID)), "ordinary.txt"))
	if err != nil || string(saved) != "user data retained\n" {
		t.Fatal("native read-only snapshot content wrong", string(saved), err)
	}
	nested := filepath.Join(userDataDir(workspace), "downloads")
	btrfs("subvolume", "create", nested)
	if err := os.WriteFile(filepath.Join(nested, "private.bin"), []byte("must not disappear"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true, ctx: t.Context()})
	failure, ok := err.(*CLIError)
	if !ok || failure.Code != "userdata_snapshot_coverage_incomplete" || !strings.Contains(failure.Message, "nested Btrfs") {
		t.Fatal("nested subvolume produced an incomplete snapshot", err)
	}
	all, err := listSnapshots(workspace)
	if err != nil || len(all) != 1 {
		t.Fatal("failed coverage published a snapshot", all, err)
	}
	excluded, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, ctx: t.Context()})
	if err != nil || excluded.capturedTree(snapshotTreeUserData) {
		t.Fatal("deployment-only snapshots changed", excluded, err)
	}
	t.Log("real parent snapshots preserve ordinary files; nested download subvolumes are rejected before capture; excluded userdata remains supported")
}

// Real qgroups, snapshots, both send transports and file copy. This fixture
// never starts Docker or selects an existing filesystem.
func TestManagedUserVolumeNativeBackupRestore(t *testing.T) {
	base := os.Getenv("ANAS_BTRFS_COVERAGE_FIXTURE")
	if base == "" {
		t.Skip("private Btrfs image fixture not provided")
	}
	if os.Geteuid() != 0 || !regexp.MustCompile(`^/tmp/anas-gopeed-btrfs-[A-Za-z0-9]{6}$`).MatchString(base) {
		t.Fatal("invalid fixture")
	}
	marker, err := os.ReadFile(filepath.Join(base, "fixture"))
	if err != nil || string(marker) != "anas private btrfs fixture v1\n" {
		t.Fatal("missing fixture marker")
	}
	btrfs := func(args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "/usr/bin/btrfs", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("fixture btrfs: %v %s", err, out)
		}
	}
	workspace := filepath.Join(base, "mnt", "managed")
	if err := os.Mkdir(workspace, 0700); err != nil {
		t.Fatal(err)
	}
	btrfs("subvolume", "create", dataDir(workspace))
	btrfs("subvolume", "create", userDataDir(workspace))
	seedSnapshotWorkspaceAt(t, workspace)
	anchor := "00000000-0000-4000-8000-000000000001"
	storage, err := privatefiles.Propose(userDataDir(workspace), anchor)
	if err != nil {
		t.Fatal(err)
	}
	grant := privatefiles.Grant{OwnerAnchor: anchor, StorageID: storage, Directory: "downloads", Service: "engine", Target: "/downloads", Access: "write"}
	if err := privatefiles.Apply(t.Context(), userDataDir(workspace), "files", &privatefiles.Declaration{Schema: privatefiles.Schema, Grants: []privatefiles.Grant{grant}}, true); err != nil {
		t.Fatal(err)
	}
	source, err := privatefiles.Resolve(userDataDir(workspace), "files", grant)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	btrfs("subvolume", "create", source)
	if err := os.Chmod(source, 0700); err != nil {
		t.Fatal(err)
	}
	const quota = 8 << 20
	btrfs("filesystem", "sync", source)
	dir, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	_, err = runtimequota.SetLimit(dir, quota)
	dir.Close()
	if err != nil {
		t.Fatal("private image qgroups not prepared", err)
	}
	if err := privatefiles.RecordVolume(t.Context(), userDataDir(workspace), "files", grant, quota); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "payload.bin"), []byte("original private file"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, string([]byte{'b', 0xff})), []byte("byte filename"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := privatefiles.Reconcile(t.Context(), userDataDir(workspace), "files", &privatefiles.Declaration{Schema: privatefiles.Schema, Grants: []privatefiles.Grant{}}); err != nil {
		t.Fatal(err)
	}
	meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true, ctx: t.Context(), afterCapture: func() error {
		return os.WriteFile(filepath.Join(source, "payload.bin"), []byte("later live data"), 0640)
	}})
	if err != nil {
		t.Fatal("native managed capture", err)
	}
	if problems := verifySnapshot(workspace, *meta); len(problems) > 0 {
		t.Fatal(problems)
	}
	for _, mode := range []string{backupModeSnapshot, backupModeSend, backupModeSendFile, backupModeCopy} {
		t.Run(mode, func(t *testing.T) {
			dest := filepath.Join(base, "mnt", "backup-"+mode)
			if err := os.Mkdir(dest, 0700); err != nil {
				t.Fatal(err)
			}
			out, err := createBackup(workspace, &backupPlan{Mode: mode, Dest: dest, existingSnapshot: meta}, backupOptions{})
			if err != nil {
				t.Fatal("native transfer", err)
			}
			m, err := loadBackupManifest(dest, out.BackupID)
			if err != nil {
				t.Fatal(err)
			}
			if problems := verifyBackup(dest, *m, map[string]bool{}); len(problems) > 0 {
				t.Fatal("native verify", problems)
			}
			target := filepath.Join(base, "mnt", "restore-"+mode)
			if err := os.Mkdir(target, 0700); err != nil {
				t.Fatal(err)
			}
			if err := ensureRuntimeLayout(stateDir(target)); err != nil {
				t.Fatal(err)
			}
			btrfs("subvolume", "create", dataDir(target))
			btrfs("subvolume", "create", userDataDir(target))
			if _, err := restoreBackup(target, dest, m, []backupManifest{*m}, false); err != nil {
				t.Fatal("native restore", err)
			}
			volume := m.UserVolumes[0]
			restored := filepath.Join(userDataDir(target), volume.relativePath())
			payload, err := os.ReadFile(filepath.Join(restored, "payload.bin"))
			if err != nil || string(payload) != "original private file" {
				t.Fatal("restored content followed live changes", string(payload), err)
			}
			bytesPayload, err := os.ReadFile(filepath.Join(restored, string([]byte{'b', 0xff})))
			if err != nil || string(bytesPayload) != "byte filename" {
				t.Fatal("byte filename not preserved", err)
			}
			file, err := os.Open(restored)
			if err != nil {
				t.Fatal(err)
			}
			usage, err := runtimequota.Inspect(file)
			file.Close()
			if err != nil || !usage.Enforced || !usage.HasLimit || usage.LimitBytes != quota {
				t.Fatal("restored hard quota absent", usage, err)
			}
			if _, err := privatefiles.Resolve(userDataDir(target), "files", grant); err == nil {
				t.Fatal("restore revived canceled consumer access")
			}
			if err := removeBackupTree(backupRoot(dest, m.BackupID)); err != nil {
				t.Fatal("native backup cleanup", err)
			}
		})
	}
	if !t.Failed() {
		t.Log("native four-mode backup/restore preserves retired ownership, frozen content and qgroup limits without restoring revoked grants")
	}
}
