package runner

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// Like btrfsSubvolumeCheck, this seam lets bookkeeping fixtures copy ordinary
// directories. Production always verifies the real source before claiming it.
var snapshotUserDataCoverageCheck = validateSnapshotUserDataCoverage

func validateSnapshotUserDataCoverage(ctx context.Context, root string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := checkBtrfsSubvolume(root); err != nil {
		return err
	}
	volumes, err := snapshotVolumes(ctx, root)
	if err != nil {
		return err
	}
	return checkSnapshotUserDataCoverageWithVolumes(ctx, root, readMounts(), volumes)
}

// Parent snapshots exclude nested subvolumes and mounted content. Detect them
// without privileged tree-search ioctls: on this verified Btrfs source, every
// descendant directory with inode 256 is a separate subvolume. Links remain
// links in a snapshot, so a link outside the captured tree cannot prove backup
// coverage either. This guard intentionally does not capture or migrate data.
func checkSnapshotUserDataCoverage(ctx context.Context, root string, mounts []mountEntry) error {
	return checkSnapshotUserDataCoverageWithVolumes(ctx, root, mounts, nil)
}

func checkSnapshotUserDataCoverageWithVolumes(ctx context.Context, root string, mounts []mountEntry, volumes []snapshotUserVolume) error {
	// Linux callers can use a symlink in an ancestor (and macOS fixtures use
	// /var -> /private/var). Compare resolved links against the same real root.
	var err error
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, volume := range volumes {
		allowed[filepath.Join(root, volume.relativePath())] = false
	}
	covered := false
	for _, mount := range mounts {
		point := filepath.Clean(mount.MountPoint)
		if pathWithin(root, point) {
			covered = true
		}
		if point != root && pathWithin(point, root) {
			return fmt.Errorf("userdata contains a mount %s which its parent snapshot does not capture", point)
		}
	}
	if !covered {
		return fmt.Errorf("cannot qualify userdata snapshot mount coverage")
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			resolved, err := filepath.EvalSymlinks(path)
			if err != nil || !pathWithin(resolved, root) {
				return fmt.Errorf("userdata symlink %s is invalid or escapes its snapshot tree", path)
			}
		}
		if path != root && entry.IsDir() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			stat, ok := info.Sys().(*syscall.Stat_t)
			if !ok {
				return fmt.Errorf("cannot qualify userdata directory %s", path)
			}
			if stat.Ino == btrfsSubvolumeRootInode {
				if _, known := allowed[path]; known {
					allowed[path] = true
					return nil
				}
				return fmt.Errorf("userdata contains a nested Btrfs subvolume %s which its parent snapshot does not capture", path)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, seen := range allowed {
		if !seen {
			return fmt.Errorf("registered user volume missing or not a subvolume")
		}
	}
	return nil
}
