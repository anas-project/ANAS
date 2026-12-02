//go:build linux

package privatefiles

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
)

// PrepareHostVolume converts only an authorized EMPTY ordinary leaf. Ownership
// and recovery intent are durable before removing that empty directory. A crash
// leaves a preparing record that rejects starts/backups and can only resume the
// same registered grant. No existing file is moved or deleted, no quota-on or
// rescan is performed. The lifecycle caller holds its existing workspace lock.
func PrepareHostVolume(ctx context.Context, userRoot, module string, g Grant, uid uint32, quota int64, check func() error) error {
	if ctx == nil || quota <= 0 || check == nil || check() != nil {
		return ErrUnavailable
	}
	parent, policy, err := openHostGrant(userRoot, module, g, uid, true)
	if err != nil {
		return err
	}
	defer parent.Close()
	if err := runtimequota.CheckBackend(parent); err != nil {
		return err
	}
	valid := func() error {
		if ctx.Err() != nil || check() != nil {
			return ErrUnavailable
		}
		current, got, err := openHostGrant(userRoot, module, g, uid, true)
		if err != nil {
			return err
		}
		defer current.Close()
		a, e := parent.Stat()
		b, f := current.Stat()
		if e != nil || f != nil || !os.SameFile(a, b) || got.Module != "" && got.Module != module {
			return ErrUnavailable
		}
		return nil
	}
	// A ready volume is never reconstructed from its name or replaced.
	if policy.Module != "" && !policy.Preparing {
		return nil
	}
	if !policy.Preparing {
		leaf, _, err := OpenHostVolume(userRoot, module, g, uid)
		if err != nil {
			return err
		}
		var st unix.Stat_t
		names, e := leaf.Readdirnames(1)
		leaf.Close()
		if len(names) != 0 || e != io.EOF || unix.Fstatat(int(parent.Fd()), g.Directory, &st, unix.AT_SYMLINK_NOFOLLOW) != nil || st.Ino == 256 {
			return ErrUnavailable
		}
		if valid() != nil || writeHostVolumePolicy(ctx, userRoot, module, g, uid, quota, true, true) != nil {
			return ErrUnavailable
		}
	}
	var original unix.Stat_t
	statErr := unix.Fstatat(int(parent.Fd()), g.Directory, &original, unix.AT_SYMLINK_NOFOLLOW)
	if statErr == nil && original.Ino != 256 {
		if original.Uid != uid || original.Mode&unix.S_IFMT != unix.S_IFDIR || original.Mode&07777 != 0700 || valid() != nil {
			return ErrUnavailable
		}
		// unlinkat(REMOVEDIR) is atomic and refuses a nonempty or replaced file.
		if err := unix.Unlinkat(int(parent.Fd()), g.Directory, unix.AT_REMOVEDIR); err != nil {
			return ErrUnavailable
		}
		if parent.Sync() != nil {
			return ErrUnavailable
		}
		statErr = unix.ENOENT
	}
	if errors.Is(statErr, unix.ENOENT) {
		if valid() != nil {
			return ErrUnavailable
		}
		if err := runtimequota.CreateSubvolume(parent, g.Directory); err != nil {
			return err
		}
	} else if statErr != nil {
		return ErrUnavailable
	}
	fd, err := unix.Openat(int(parent.Fd()), g.Directory, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return ErrUnavailable
	}
	leaf := os.NewFile(uintptr(fd), "preparing-private-subvolume")
	defer leaf.Close()
	var st, parentStat unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Ino != 256 || (st.Uid != 0 && st.Uid != uid) || unix.Fstat(int(parent.Fd()), &parentStat) != nil || valid() != nil {
		return ErrUnavailable
	}
	if leaf.Chmod(0700) != nil {
		return ErrUnavailable
	}
	if _, err := runtimequota.SetLimit(leaf, quota); err != nil {
		return err
	}
	if valid() != nil || leaf.Chown(int(uid), int(parentStat.Gid)) != nil || leaf.Sync() != nil || parent.Sync() != nil {
		return ErrUnavailable
	}
	var named unix.Stat_t
	if unix.Fstatat(int(parent.Fd()), g.Directory, &named, unix.AT_SYMLINK_NOFOLLOW) != nil || named.Ino != st.Ino || named.Dev != st.Dev || valid() != nil {
		return ErrUnavailable
	}
	return writeHostVolumePolicy(ctx, userRoot, module, g, uid, quota, false, false)
}
