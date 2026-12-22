//go:build linux

package hostaction

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
)

// Keys are hashes of the exact relative bytes encountered during the pinned
// traversal. No pathname from a backup is ever passed to a filesystem call.
type backupVolumes struct {
	Schema    string            `json:"schema"`
	ID        string            `json:"backup_id"`
	Limits    map[string]uint64 `json:"limits"`
	restoring bool
}

const volumeSchema = "anas.registered-userdata/v1"

func writeBackupVolumes(base int, v *backupVolumes) error {
	raw, e := json.Marshal(v)
	if e != nil || len(raw) > BackupVolumeMaxBytes {
		return ErrDenied
	}
	fd, e := unix.Openat(base, BackupVolumeFile, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if e != nil {
		return e
	}
	f := os.NewFile(uintptr(fd), BackupVolumeFile)
	defer f.Close()
	if _, e = f.Write(raw); e != nil {
		return e
	}
	if e = f.Chmod(0444); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	return unix.Fsync(base)
}

func readBackupVolumes(base int, id, digest string) (*backupVolumes, error) {
	fd, e := unix.Openat2(base, BackupVolumeFile, &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC | unix.O_NONBLOCK, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_XDEV})
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), BackupVolumeFile)
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Uid != 0 || st.Mode&07777 != 0444 || st.Size > BackupVolumeMaxBytes {
		return nil, ErrDenied
	}
	raw, e := io.ReadAll(io.LimitReader(f, BackupVolumeMaxBytes+1))
	if e != nil || len(raw) > BackupVolumeMaxBytes || fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
		return nil, ErrDenied
	}
	var v backupVolumes
	if json.Unmarshal(raw, &v) != nil || v.Schema != volumeSchema || v.ID != id || v.Limits == nil {
		return nil, ErrDenied
	}
	encoded, e := json.Marshal(v)
	if e != nil || !bytes.Equal(raw, encoded) {
		return nil, ErrDenied
	}
	for key, limit := range v.Limits {
		if !backupDigest.MatchString(key) || limit > math.MaxInt64 {
			return nil, ErrDenied
		}
	}
	v.restoring = true
	return &v, nil
}

func (v *backupVolumes) directory(src *os.File, parent int, name, relative string, ino uint64) (*uint64, error) {
	if v == nil || relative == "" {
		return nil, unix.Mkdirat(parent, name, 0700)
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(relative)))
	if v.restoring {
		if limit, ok := v.Limits[key]; ok {
			dup, e := unix.FcntlInt(uintptr(parent), unix.F_DUPFD_CLOEXEC, 0)
			if e != nil {
				return nil, e
			}
			dir := os.NewFile(uintptr(dup), "parent")
			defer dir.Close()
			if e = runtimequota.CreatePlainSubvolume(dir, name); e != nil {
				return nil, e
			}
			delete(v.Limits, key)
			return &limit, nil
		}
	} else if ino == 256 {
		btrfs, e := runtimequota.IsBtrfs(src)
		if e != nil {
			return nil, e
		}
		if btrfs {
			state, e := runtimequota.QuotaStatus(src)
			if e != nil || state.Rescanning || state.Inconsistent {
				return nil, ErrDenied
			}
			u, e := runtimequota.Inspect(src)
			if e != nil || u.LimitBytes > math.MaxInt64 || (state.Enabled && (!u.UsageKnown || !u.Enforced)) {
				return nil, ErrDenied
			}
			v.Limits[key] = u.LimitBytes
		}
	}
	return nil, unix.Mkdirat(parent, name, 0700)
}

func (v *backupVolumes) checkTarget(fd int) error {
	if len(v.Limits) == 0 {
		return nil
	}
	dup, e := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if e != nil {
		return e
	}
	dir := os.NewFile(uintptr(dup), "stage")
	defer dir.Close()
	state, e := runtimequota.QuotaStatus(dir)
	if e != nil || !state.Btrfs || state.Rescanning || state.Inconsistent {
		return ErrDenied
	}
	if !state.Enabled {
		for _, limit := range v.Limits {
			if limit > 0 {
				return ErrDenied
			}
		}
	}
	return nil
}
