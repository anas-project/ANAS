package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/anas-project/ANAS/internal/privatefiles"
)

func userVolumeFixture(t *testing.T) (string, string) {
	t.Helper()
	fakeBtrfs(t)
	workspace, _ := newSnapshotWorkspace(t)
	userRoot := userDataDir(workspace)
	if err := os.MkdirAll(userRoot, 0700); err != nil {
		t.Fatal(err)
	}
	anchor := "00000000-0000-4000-8000-000000000001"
	id, err := privatefiles.Propose(userRoot, anchor)
	if err != nil {
		t.Fatal(err)
	}
	g := privatefiles.Grant{OwnerAnchor: anchor, StorageID: id, Directory: "downloads", Service: "engine", Access: "write", Target: "/downloads"}
	d := &privatefiles.Declaration{Schema: privatefiles.Schema, Grants: []privatefiles.Grant{g}}
	if err := privatefiles.Apply(t.Context(), userRoot, "files", d, true); err != nil {
		t.Fatal(err)
	}
	path, err := privatefiles.Resolve(userRoot, "files", g)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "file.bin"), []byte("before"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := privatefiles.RecordVolume(t.Context(), userRoot, "files", g, 0); err != nil {
		t.Fatal(err)
	}
	// A canceled consumer's retained directory must still be captured.
	if err := privatefiles.Reconcile(t.Context(), userRoot, "files", &privatefiles.Declaration{Schema: privatefiles.Schema, Grants: []privatefiles.Grant{}}); err != nil {
		t.Fatal(err)
	}
	command := btrfsCommand
	btrfsCommand = func(args ...string) error {
		if err := command(args...); err != nil {
			return err
		}
		if len(args) >= 5 && args[0] == "subvolume" && args[1] == "snapshot" && args[2] == "-r" && args[3] == userRoot {
			records, err := registeredSnapshotVolumes(userRoot)
			if err != nil {
				return err
			}
			for _, v := range records {
				placeholder := filepath.Join(args[4], v.relativePath())
				if err := os.RemoveAll(placeholder); err != nil {
					return err
				}
				if err := os.Mkdir(placeholder, 0700); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return workspace, path
}
func TestManagedUserVolumeCaptureFreezesRetiredFilesBeforeResume(t *testing.T) {
	workspace, path := userVolumeFixture(t)
	resumed := false
	meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true, afterCapture: func() error {
		resumed = true
		return os.WriteFile(filepath.Join(path, "file.bin"), []byte("after"), 0640)
	}})
	if err != nil || !resumed || meta.APIVersion != snapshotVolumesAPIVersion || len(meta.UserVolumes) != 1 {
		t.Fatal("managed capture failed", meta, err)
	}
	root := snapshotRoot(workspace, meta.ID)
	v := meta.UserVolumes[0]
	payload, err := os.ReadFile(filepath.Join(userVolumePath(root, v.ID), "file.bin"))
	if err != nil || string(payload) != "before" {
		t.Fatal("capture followed resumed writer", string(payload), err)
	}
	if err := verifyCapturedUserVolumes(t.Context(), root, meta.UserVolumes); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSnapshotAt(root); err != nil {
		t.Fatal("new snapshot reader rejected capture", err)
	}
	if err := os.WriteFile(filepath.Join(userVolumePath(root, v.ID), "file.bin"), []byte("corrupt"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := verifyCapturedUserVolumes(t.Context(), root, meta.UserVolumes); err == nil {
		t.Fatal("content corruption accepted")
	}
}
func TestManagedUserVolumeCopyAndSnapshotTransfers(t *testing.T) {
	for _, mode := range []string{backupModeCopy, backupModeSnapshot} {
		t.Run(mode, func(t *testing.T) {
			workspace, _ := userVolumeFixture(t)
			meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true})
			if err != nil {
				t.Fatal(err)
			}
			dest := t.TempDir()
			out, err := createBackup(workspace, &backupPlan{Mode: mode, Dest: dest, existingSnapshot: meta}, backupOptions{})
			if err != nil {
				t.Fatal(err)
			}
			m, err := loadBackupManifest(dest, out.BackupID)
			if err != nil || m.APIVersion != backupVolumesAPIVersion {
				t.Fatal(m, err)
			}
			root := backupRoot(dest, m.BackupID)
			if err := verifyBackupUserVolumes(root, *m); err != nil {
				t.Fatal(err)
			}
			if err := verifyMaterializedUserVolumes(root, m); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(t.TempDir(), "userdata")
			if err := restoreUserVolumes(root, filepath.Dir(target), target, m.UserVolumes); err != nil {
				t.Fatal(err)
			}
			value, err := os.ReadFile(filepath.Join(target, m.UserVolumes[0].relativePath(), "file.bin"))
			if err != nil || string(value) != "before" {
				t.Fatal("restored payload wrong", string(value), err)
			}
			if err := removeBackupTree(root); err != nil {
				t.Fatal("managed cleanup failed", err)
			}
		})
	}
}
func TestManagedUserVolumeFormatAndOwnershipRejectTampering(t *testing.T) {
	workspace, _ := userVolumeFixture(t)
	meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true})
	if err != nil {
		t.Fatal(err)
	}
	original := meta.UserVolumes[0]
	for _, mutate := range []func(*snapshotUserVolume){func(v *snapshotUserVolume) { v.ID = "../outside" }, func(v *snapshotUserVolume) { v.Directory = "../outside" }, func(v *snapshotUserVolume) { v.OwnerAnchor = "00000000-0000-4000-8000-000000000002" }, func(v *snapshotUserVolume) { v.QuotaBytes = 1 }, func(v *snapshotUserVolume) { v.Digest = "bad" }} {
		changed := original
		mutate(&changed)
		if verifyCapturedUserVolumes(context.Background(), snapshotRoot(workspace, meta.ID), []snapshotUserVolume{changed}) == nil {
			t.Fatal("tampered capture accepted", changed)
		}
	}
	legacy := *meta
	legacy.APIVersion = snapshotAPIVersion
	if validateSnapshotVolumeVersion(legacy) == nil {
		t.Fatal("legacy version silently accepted child data")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := userVolumeTreeDigest(canceled, userVolumePath(snapshotRoot(workspace, meta.ID), original.ID)); err == nil {
		t.Fatal("digest ignored cancellation")
	}
}

func TestManagedUserVolumeLiveCopyUsesSeparatePayloadAndPreservesZeroQuota(t *testing.T) {
	workspace, _ := userVolumeFixture(t)
	t.Setenv("PATH", t.TempDir()) // exercise the established no-rsync fallback
	dest := t.TempDir()
	out, err := createBackup(workspace, &backupPlan{Mode: backupModeCopy, Dest: dest}, backupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadBackupManifest(dest, out.BackupID)
	if err != nil {
		t.Fatal(err)
	}
	root := backupRoot(dest, out.BackupID)
	if err := verifyMaterializedUserVolumes(root, m); err != nil {
		t.Fatal(err)
	}
	placeholder := filepath.Join(snapshotUserDataPath(root), m.UserVolumes[0].relativePath())
	entries, err := os.ReadDir(placeholder)
	if err != nil || len(entries) != 0 {
		t.Fatal("live copy duplicated volume into parent", entries, err)
	}
	if _, err := os.ReadFile(filepath.Join(userVolumePath(root, m.UserVolumes[0].ID), "file.bin")); err != nil {
		t.Fatal(err)
	}
}

func TestManagedUserVolumeExcludedSnapshotBackupHasNoPrivatePayload(t *testing.T) {
	for _, mode := range []string{backupModeCopy, backupModeSnapshot} {
		t.Run(mode, func(t *testing.T) {
			workspace, _ := userVolumeFixture(t)
			meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true})
			if err != nil {
				t.Fatal(err)
			}
			dest := t.TempDir()
			out, err := createBackup(workspace, &backupPlan{Mode: mode, Dest: dest, existingSnapshot: meta}, backupOptions{skipUserData: true})
			if err != nil {
				t.Fatal(err)
			}
			m, err := loadBackupManifest(dest, out.BackupID)
			if err != nil || len(m.UserVolumes) != 0 || m.APIVersion != backupAPIVersion {
				t.Fatal(m, err)
			}
			root := backupRoot(dest, out.BackupID)
			if exists(snapshotUserDataPath(root)) || exists(userVolumesPath(root)) {
				t.Fatal("excluded private files were carried")
			}
			saved, err := loadSnapshotAt(root)
			if err != nil || saved.capturedTree(snapshotTreeUserData) || len(saved.UserVolumes) != 0 {
				t.Fatal("excluded source metadata claims private content", saved, err)
			}
			original, err := loadSnapshotAt(snapshotRoot(workspace, meta.ID))
			if err != nil || len(original.UserVolumes) != 1 {
				t.Fatal("excluding backup mutated source snapshot", original, err)
			}
		})
	}
}

func TestManagedUserVolumeStreamIntegrityRejectsTampering(t *testing.T) {
	workspace, _ := userVolumeFixture(t)
	meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Mkdir(userVolumesPath(root), 0700); err != nil {
		t.Fatal(err)
	}
	v := meta.UserVolumes[0]
	path := userVolumeStreamPath(root, v.ID)
	if err := os.WriteFile(path, []byte("synthetic kernel stream bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	v.TransferDigest, err = userVolumeFileDigest(path)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	v.TransferBytes = info.Size()
	m := backupManifest{APIVersion: backupVolumesAPIVersion, Mode: backupModeSendFile, Channels: []string{backupChannelUserData, "user-volumes"}, UserVolumes: []snapshotUserVolume{v}}
	if err := verifyBackupUserVolumes(root, m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("synthetic kernel stream ByteS"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyBackupUserVolumes(root, m); err == nil {
		t.Fatal("changed stream accepted")
	}
	if err := validateBackupVolumeVersion(backupManifest{APIVersion: backupAPIVersion, UserVolumes: m.UserVolumes}); err == nil {
		t.Fatal("legacy reader path would discard volumes")
	}
}

func TestManagedUserVolumeExcludedSendMetadataUsesSafeOverride(t *testing.T) {
	workspace, _ := userVolumeFixture(t)
	meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true})
	if err != nil {
		t.Fatal(err)
	}
	source := snapshotBackupSource(workspace, meta)
	if err := excludeBackupUserData(source); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	req := transferRequest{source: source, workspace: workspace, destRoot: root, mode: backupModeSendFile}
	if err := writeMetadataTar(req); err != nil {
		t.Fatal(err)
	}
	extracted := t.TempDir()
	if err := extractTar(backupMetaTarPath(root), extracted); err != nil {
		t.Fatal(err)
	}
	saved, err := loadSnapshotAt(extracted)
	if err != nil || saved.capturedTree(snapshotTreeUserData) || len(saved.UserVolumes) != 0 {
		t.Fatal("send archive used unfiltered source metadata", saved, err)
	}
}

func TestManagedUserVolumeRestoreRebuildsSendStubButRejectsExistingContent(t *testing.T) {
	for _, mode := range []string{"missing stub", "nonempty stub"} {
		t.Run(mode, func(t *testing.T) {
			workspace, _ := userVolumeFixture(t)
			meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true})
			if err != nil {
				t.Fatal(err)
			}
			root := snapshotRoot(workspace, meta.ID)
			v := meta.UserVolumes[0]
			stub := filepath.Join(snapshotUserDataPath(root), v.relativePath())
			if mode == "missing stub" {
				if err := os.Remove(stub); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(filepath.Join(stub, "unexpected.bin"), []byte("preserve"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			target := filepath.Join(t.TempDir(), "userdata")
			err = restoreUserVolumes(root, filepath.Dir(target), target, meta.UserVolumes)
			if (err == nil) != (mode == "missing stub") {
				t.Fatal("wrong placeholder verdict", err)
			}
			if mode == "nonempty stub" && exists(target) {
				t.Fatal("nonempty parent content became published user data")
			}
		})
	}
}

func TestManagedUserVolumeCannotBeOmittedByDowngradingMetadata(t *testing.T) {
	workspace, _ := userVolumeFixture(t)
	meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true})
	if err != nil {
		t.Fatal(err)
	}
	downgraded := *meta
	downgraded.APIVersion = snapshotAPIVersion
	downgraded.UserVolumes = nil
	if problems := verifySnapshot(workspace, downgraded); len(problems) == 0 {
		t.Fatal("snapshot silently discarded registered volume")
	}
	root := snapshotRoot(workspace, meta.ID)
	if err := verifyBackupUserVolumes(root, backupManifest{APIVersion: backupAPIVersion, Mode: backupModeCopy}); err == nil {
		t.Fatal("backup silently discarded registered volume")
	}
}

func TestManagedUserVolumeDigestPreservesNonUTF8NamesAndLinkTargets(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux byte filenames require a supporting filesystem; covered by native Btrfs fixture")
	}
	root := t.TempDir()
	first := filepath.Join(root, string([]byte{'f', 0xff}))
	second := filepath.Join(root, string([]byte{'f', 0xfe}))
	if err := os.WriteFile(first, []byte("same content"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := userVolumeTreeDigest(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(first, second); err != nil {
		t.Fatal(err)
	}
	after, err := userVolumeTreeDigest(t.Context(), root)
	if err != nil || after == before {
		t.Fatal("distinct byte filenames have identical checksum", err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(string([]byte{'t', 0xff}), link); err != nil {
		t.Fatal(err)
	}
	before, err = userVolumeTreeDigest(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(string([]byte{'t', 0xfe}), link); err != nil {
		t.Fatal(err)
	}
	after, err = userVolumeTreeDigest(t.Context(), root)
	if err != nil || after == before {
		t.Fatal("distinct byte link targets have identical checksum", err)
	}
}

func TestManagedUserVolumeCaptureCancellationIsNotAFailedJob(t *testing.T) {
	workspace, _ := userVolumeFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	_, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual, includeUserData: true, ctx: ctx, afterCapture: func() error { cancel(); return nil }})
	if !errors.Is(err, context.Canceled) {
		t.Fatal("capture lost cancellation", err)
	}
	all, err := listSnapshots(workspace)
	if err != nil || len(all) != 0 {
		t.Fatal("canceled capture published metadata", all, err)
	}
}
