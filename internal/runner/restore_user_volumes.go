package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/anas-project/ANAS/internal/runtimequota"
)

func preflightUserVolumeRestore(workspace string, volumes []snapshotUserVolume) error {
	if len(volumes) == 0 {
		return nil
	}
	if err := validateSnapshotVolumes(volumes, true); err != nil {
		return err
	}
	btrfs, err := filesystemIsBtrfs(workspace)
	if err != nil {
		return err
	}
	if !btrfs {
		for _, v := range volumes {
			if v.QuotaBytes > 0 {
				return fmt.Errorf("restoring positive user-volume quotas requires prepared Btrfs qgroups")
			}
		}
	}
	return nil
}

// Assemble in a sibling before replacing userdata. The existing data-restore
// guard remains active through failures; partial or mismatched ownership never
// becomes a running service. No quota enable, directory adoption or migration.
func restoreUserVolumes(sourceRoot, workspace, target string, volumes []snapshotUserVolume) error {
	if err := preflightUserVolumeRestore(workspace, volumes); err != nil {
		return err
	}
	if err := verifyCapturedUserVolumes(context.Background(), sourceRoot, volumes); err != nil {
		return err
	}
	stage := target + ".restoring-volumes"
	if _, err := os.Lstat(stage); !os.IsNotExist(err) {
		return fmt.Errorf("managed volume restore staging already exists")
	}
	if err := installBackupData(snapshotUserDataPath(sourceRoot), workspace, stage); err != nil {
		return err
	}
	if err := verifyVolumeRegistry(stage, volumes); err != nil {
		return err
	}
	btrfs, err := filesystemIsBtrfs(workspace)
	if err != nil {
		return err
	}
	// A nested subvolume can sit inside another captured one; restore parents
	// first so each placeholder exists before it is replaced.
	ordered := append([]snapshotUserVolume{}, volumes...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return strings.Count(ordered[i].relativePath(), string(filepath.Separator)) < strings.Count(ordered[j].relativePath(), string(filepath.Separator))
	})
	for _, v := range ordered {
		source := userVolumePath(sourceRoot, v.ID)
		dest := filepath.Join(stage, v.relativePath())
		// Local parent snapshots leave an empty stub; btrfs send omits it.
		// The recorded owner directory has just been validated. Only this exact
		// registered leaf may be absent or empty, never existing user content.
		if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("managed volume parent placeholder is not empty: %w", err)
		}
		if btrfs && btrfsSubvolumeShow(source) == nil && sameBtrfsFilesystem(filepath.Dir(source), workspace) {
			if err := runBtrfs("subvolume", "snapshot", source, dest); err != nil {
				return err
			}
		} else {
			if btrfs {
				if err := runBtrfs("subvolume", "create", dest); err != nil {
					return err
				}
			} else {
				if err := os.Mkdir(dest, 0700); err != nil {
					return err
				}
			}
			info, err := os.Lstat(source)
			if err != nil || !info.IsDir() {
				return fmt.Errorf("managed volume payload is not a directory")
			}
			if err := os.Chmod(dest, info.Mode().Perm()); err != nil {
				return err
			}
			if err := copyDirectory(source, dest); err != nil {
				return err
			}
		}
		digest, err := userVolumeTreeDigest(context.Background(), dest)
		if err != nil || digest != v.Digest {
			return fmt.Errorf("restored user volume content differs")
		}
		if v.Path != "" {
			// Home and shared-directory limits are kept in Core's limit
			// record, not here. The portal shows a recorded limit that the new
			// subvolume does not enforce, and an administrator saves it again.
			continue
		}
		dir, err := os.Open(dest)
		if err != nil {
			return err
		}
		_, quotaErr := runtimequota.SetLimit(dir, v.QuotaBytes)
		dir.Close()
		if quotaErr != nil {
			return fmt.Errorf("restored user volume quota could not be enforced: %w", quotaErr)
		}
	}
	if err := verifyVolumeRegistry(stage, volumes); err != nil {
		return err
	}
	aside := target + ".restoring-previous-volumes"
	if exists(aside) {
		return fmt.Errorf("previous managed user data remains at %s", aside)
	}
	hadTarget := exists(target)
	if hadTarget {
		if err := os.Rename(target, aside); err != nil {
			return err
		}
	}
	if err := os.Rename(stage, target); err != nil {
		if hadTarget {
			if rollbackErr := os.Rename(aside, target); rollbackErr != nil {
				return fmt.Errorf("commit managed user data: %v; previous data remains at %s: %v", err, aside, rollbackErr)
			}
		}
		return err
	}
	if hadTarget {
		if err := removeRetiredUserData(aside); err != nil {
			fmt.Fprintf(os.Stderr, "warning: restored user data is installed; previous data remains at %s: %v\n", aside, err)
		}
	}
	return nil
}
func removeRetiredUserData(root string) error {
	// Every nested subvolume (registered volumes, each Home, the Share) was
	// captured and restored separately, so the old copies go too. Validate the
	// entire old layout first; a mount inside it stops the cleanup.
	volumes, err := snapshotVolumes(context.Background(), root)
	if err != nil {
		return err
	}
	if btrfsSubvolumeShow(root) == nil {
		if err := validateSnapshotUserDataCoverage(context.Background(), root); err != nil {
			return err
		}
	}
	// Deepest first: a subvolume cannot be deleted while it holds another.
	sort.SliceStable(volumes, func(i, j int) bool {
		return strings.Count(volumes[i].relativePath(), string(filepath.Separator)) > strings.Count(volumes[j].relativePath(), string(filepath.Separator))
	})
	for _, v := range volumes {
		path := filepath.Join(root, v.relativePath())
		if btrfsSubvolumeShow(path) == nil {
			if err := runBtrfs("subvolume", "delete", path); err != nil {
				return err
			}
		}
	}
	if btrfsSubvolumeShow(root) == nil {
		return runBtrfs("subvolume", "delete", root)
	}
	return os.RemoveAll(root)
}
