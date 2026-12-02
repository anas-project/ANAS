package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func validateBackupVolumeVersion(m backupManifest) error {
	switch m.APIVersion {
	case backupAPIVersion:
		if len(m.UserVolumes) > 0 {
			return fmt.Errorf("legacy backup cannot carry managed volumes")
		}
	case backupVolumesAPIVersion:
		if len(m.UserVolumes) == 0 || !contains(m.Channels, "user-volumes") || !contains(m.Channels, backupChannelUserData) {
			return fmt.Errorf("managed volume backup coverage missing")
		}
	default:
		return fmt.Errorf("unsupported backup version")
	}
	if err := validateSnapshotVolumes(m.UserVolumes, true); err != nil {
		return err
	}
	for _, v := range m.UserVolumes {
		if m.Mode == backupModeSendFile {
			if !snapshotVolumeDigest.MatchString(v.TransferDigest) || v.TransferBytes < 1 {
				return fmt.Errorf("managed volume stream integrity missing")
			}
		} else if v.TransferDigest != "" || v.TransferBytes != 0 {
			return fmt.Errorf("unexpected managed volume stream metadata")
		}
	}
	return nil
}
func userVolumeFileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func transferUserVolumes(req transferRequest, result *transferResult) error {
	if len(req.source.userVolumes) == 0 {
		return nil
	}
	if req.source.userDataPath == "" {
		return fmt.Errorf("managed volume parent missing")
	}
	if req.source.root != "" {
		if err := verifyCapturedUserVolumes(context.Background(), req.source.root, req.source.userVolumes); err != nil {
			return err
		}
	} else if req.mode != backupModeCopy {
		return fmt.Errorf("live managed volumes require stopped copy transfer")
	}
	if err := os.Mkdir(userVolumesPath(req.destRoot), 0700); err != nil {
		return err
	}
	volumes := append([]snapshotUserVolume{}, req.source.userVolumes...)
	for i := range volumes {
		v := &volumes[i]
		source := userVolumePath(req.source.root, v.ID)
		if req.source.root == "" {
			source = filepath.Join(req.source.userDataPath, v.relativePath())
		}
		target := userVolumePath(req.destRoot, v.ID)
		switch req.mode {
		case backupModeSnapshot:
			if err := runBtrfs("subvolume", "snapshot", "-r", source, target); err != nil {
				return err
			}
			result.bytes += treeSize(target)
		case backupModeSend:
			child := req
			child.destRoot = userVolumesPath(req.destRoot)
			if err := sendSubvolumeInto(child, source, ""); err != nil {
				return err
			}
			result.bytes += treeSize(target)
		case backupModeSendFile:
			size, err := sendSubvolumeToFile(req, source, "", userVolumeStreamPath(req.destRoot, v.ID))
			if err != nil {
				return err
			}
			digest, err := userVolumeFileDigest(userVolumeStreamPath(req.destRoot, v.ID))
			if err != nil {
				return err
			}
			v.TransferBytes = size
			v.TransferDigest = digest
			result.bytes += size
		case backupModeCopy:
			if err := copyDirectory(source, target); err != nil {
				return err
			}
			result.bytes += treeSize(target)
		default:
			return fmt.Errorf("unsupported managed volume transfer")
		}
	}
	if req.mode != backupModeSendFile {
		if err := verifyCapturedUserVolumes(context.Background(), req.destRoot, volumes); err != nil {
			return err
		}
	}
	result.userVolumes = volumes
	result.channels = append(result.channels, "user-volumes")
	return nil
}
func verifyBackupUserVolumes(root string, m backupManifest) error {
	if err := validateBackupVolumeVersion(m); err != nil {
		return err
	}
	if len(m.UserVolumes) == 0 {
		if records, err := registeredSnapshotVolumes(snapshotUserDataPath(root)); err != nil || len(records) > 0 {
			return fmt.Errorf("backup omits registered user-volume coverage")
		}
		if exists(userVolumesPath(root)) {
			return fmt.Errorf("unlisted managed volume payload")
		}
		return nil
	}
	if m.Mode != backupModeSendFile {
		return verifyCapturedUserVolumes(context.Background(), root, m.UserVolumes)
	}
	entries, err := os.ReadDir(userVolumesPath(root))
	if err != nil || len(entries) != len(m.UserVolumes) {
		return fmt.Errorf("managed volume stream inventory mismatch")
	}
	expected := map[string]bool{}
	for _, v := range m.UserVolumes {
		name := v.ID + ".stream"
		expected[name] = true
		path := userVolumeStreamPath(root, v.ID)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() != v.TransferBytes {
			return fmt.Errorf("managed volume stream missing or truncated")
		}
		digest, err := userVolumeFileDigest(path)
		if err != nil || digest != v.TransferDigest {
			return fmt.Errorf("managed volume stream checksum mismatch")
		}
	}
	for _, e := range entries {
		if !expected[e.Name()] {
			return fmt.Errorf("unlisted managed volume stream")
		}
	}
	return nil
}
func materializeUserVolumeStreams(root, staging string, m *backupManifest) error {
	if len(m.UserVolumes) == 0 {
		return nil
	}
	if err := verifyBackupUserVolumes(root, *m); err != nil {
		return err
	}
	if err := os.Mkdir(userVolumesPath(staging), 0700); err != nil {
		return err
	}
	for _, v := range m.UserVolumes {
		file, err := os.Open(userVolumeStreamPath(root, v.ID))
		if err != nil {
			return err
		}
		err = runBtrfsWithStdin(file, "receive", userVolumesPath(staging))
		file.Close()
		if err != nil {
			return err
		}
	}
	return verifyCapturedUserVolumes(context.Background(), staging, m.UserVolumes)
}
func verifyMaterializedUserVolumes(root string, m *backupManifest) error {
	meta, err := loadSnapshotAt(root)
	if err != nil {
		return err
	}
	if len(meta.UserVolumes) != len(m.UserVolumes) {
		return fmt.Errorf("backup and snapshot managed volume coverage differ")
	}
	for i, v := range m.UserVolumes {
		v.TransferDigest = ""
		v.TransferBytes = 0
		if meta.UserVolumes[i] != v {
			return fmt.Errorf("backup managed volume identity or policy differs from snapshot")
		}
	}
	if len(m.UserVolumes) == 0 {
		if exists(userVolumesPath(root)) {
			return fmt.Errorf("unlisted materialized managed volumes")
		}
		if records, err := registeredSnapshotVolumes(snapshotUserDataPath(root)); err != nil || len(records) > 0 {
			return fmt.Errorf("snapshot metadata omits registered user-volume coverage")
		}
		return nil
	}
	return verifyCapturedUserVolumes(context.Background(), root, meta.UserVolumes)
}

func prepareLiveUserVolumes(source *backupSource) error {
	if source.userDataPath == "" {
		return nil
	}
	volumes, err := snapshotVolumes(context.Background(), source.userDataPath)
	if err != nil {
		return err
	}
	if len(volumes) == 0 {
		return nil
	}
	for i := range volumes {
		digest, err := userVolumeTreeDigest(context.Background(), filepath.Join(source.userDataPath, volumes[i].relativePath()))
		if err != nil {
			return err
		}
		volumes[i].Digest = digest
	}
	source.userVolumes = volumes
	source.synthesizedSnapshot.APIVersion = snapshotVolumesAPIVersion
	source.synthesizedSnapshot.UserVolumes = append([]snapshotUserVolume{}, volumes...)
	source.synthesizedSnapshot.Coverage = []snapshotCoverage{{Tree: snapshotTreeData, Path: source.dataPath, Captured: true}, {Tree: snapshotTreeUserData, Path: source.userDataPath, Captured: true}}
	return nil
}

// A live copy cannot use a parent snapshot to omit registered children. Create
// their empty placeholders and transfer the content through the same separate
// channels as Btrfs. The existing no-rsync fallback already has this mode/owner
// preservation limit; no extra dependency or duplicate full file copy is added.
func copyUserDataParent(source *backupSource, target string) error {
	if source.root != "" || len(source.userVolumes) == 0 {
		return copyDirectory(source.userDataPath, target)
	}
	if haveTool("rsync") {
		if err := os.MkdirAll(target, 0700); err != nil {
			return err
		}
		args := []string{"-aHAX", "--numeric-ids", "--delete"}
		for _, v := range source.userVolumes {
			args = append(args, "--exclude=/"+filepath.ToSlash(v.relativePath())+"/***")
		}
		args = append(args, strings.TrimSuffix(source.userDataPath, "/")+"/", strings.TrimSuffix(target, "/")+"/")
		if raw, err := exec.Command("rsync", args...).CombinedOutput(); err != nil {
			return describeCopyFailure(source.userDataPath, err, string(raw))
		}
		for _, v := range source.userVolumes {
			if err := os.MkdirAll(filepath.Join(target, v.relativePath()), 0700); err != nil {
				return err
			}
		}
		return nil
	}
	excluded := map[string]bool{}
	for _, v := range source.userVolumes {
		excluded[filepath.Join(source.userDataPath, v.relativePath())] = true
	}
	return filepath.WalkDir(source.userDataPath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source.userDataPath, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(target, rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if excluded[path] {
			if !info.IsDir() {
				return fmt.Errorf("managed volume parent is not a directory")
			}
			if err := os.MkdirAll(dest, 0700); err != nil {
				return err
			}
			return filepath.SkipDir
		}
		if info.IsDir() {
			return os.MkdirAll(dest, info.Mode().Perm())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, dest)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported user-file type")
		}
		return copyFileMode(path, dest, info.Mode().Perm())
	})
}

func excludeBackupUserData(source *backupSource) error {
	source.userDataPath = ""
	source.userVolumes = nil
	var meta *snapshotMeta
	if source.root != "" {
		var err error
		meta, err = loadSnapshotAt(source.root)
		if err != nil {
			return err
		}
	} else {
		meta = source.synthesizedSnapshot
	}
	if meta == nil {
		return fmt.Errorf("backup source metadata unavailable")
	}
	copy := *meta
	copy.Coverage = append([]snapshotCoverage{}, meta.Coverage...)
	copy.APIVersion = snapshotAPIVersion
	copy.UserVolumes = nil
	seen := false
	for i := range copy.Coverage {
		if copy.Coverage[i].Tree == snapshotTreeUserData {
			copy.Coverage[i].Captured = false
			copy.Coverage[i].Reason = coverageReasonExcluded
			seen = true
		}
	}
	if !seen {
		copy.Coverage = append(copy.Coverage, snapshotCoverage{Tree: snapshotTreeUserData, Captured: false, Reason: coverageReasonExcluded})
	}
	if source.root != "" {
		source.snapshotOverride = &copy
	} else {
		source.synthesizedSnapshot = &copy
	}
	return nil
}
