//go:build linux

package runtimequota

import (
	"encoding/binary"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/unix"
)

// CheckBackend never enables filesystem quotas or starts a rescan. The
// authorized parent need not itself be a subvolume root.
func CheckBackend(parent *os.File) error {
	if parent == nil {
		return ErrUnavailable
	}
	var fs unix.Statfs_t
	if unix.Fstatfs(int(parent.Fd()), &fs) != nil {
		return ErrUnavailable
	}
	if fs.Type != unix.BTRFS_SUPER_MAGIC {
		return ErrUnsupported
	}
	v := nativeVolume{file: parent}
	raw, err := v.item(statusKey, 0)
	if err != nil || !statusItemSize(len(raw)) {
		return ErrUnsupported
	}
	flags := binary.LittleEndian.Uint64(raw[16:24])
	if binary.LittleEndian.Uint64(raw[:8]) != 1 || flags & ^uint64(7) != 0 || flags&1 == 0 {
		return ErrUnsupported
	}
	if flags&6 != 0 {
		return ErrInconsistent
	}
	return nil
}

// CreateSubvolume takes only a caller-authorized parent FD and one basename.
// Existing objects are never adopted, removed, or replaced here.
func CreateSubvolume(parent *os.File, name string) error {
	if parent == nil || name == "" || len(name) > 255 || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return ErrSubvolume
	}
	if err := CheckBackend(parent); err != nil {
		return err
	}
	var args [4096]byte
	copy(args[56:], name) // btrfs_ioctl_vol_args_v2.name
	if err := ioctl(parent.Fd(), 0x50009418, unsafe.Pointer(&args[0])); err != nil {
		return err
	}
	if ioctl(parent.Fd(), ioctlSync, nil) != nil {
		return ErrUnavailable
	}
	return parent.Sync()
}

// IsBtrfs reports whether the directory is on Btrfs.
func IsBtrfs(directory *os.File) (bool, error) {
	if directory == nil {
		return false, ErrUnavailable
	}
	var fs unix.Statfs_t
	if unix.Fstatfs(int(directory.Fd()), &fs) != nil {
		return false, ErrUnavailable
	}
	return fs.Type == unix.BTRFS_SUPER_MAGIC, nil
}

// CreatePlainSubvolume creates one subvolume under a Btrfs parent without
// reading quota state, so an unprivileged container root can use it. Quota
// limits are written later by the host. Existing objects are never adopted.
func CreatePlainSubvolume(parent *os.File, name string) error {
	if parent == nil || name == "" || len(name) > 255 || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return ErrSubvolume
	}
	btrfs, err := IsBtrfs(parent)
	if err != nil {
		return err
	}
	if !btrfs {
		return ErrUnsupported
	}
	var args [4096]byte
	copy(args[56:], name) // btrfs_ioctl_vol_args_v2.name
	if err := ioctl(parent.Fd(), 0x50009418, unsafe.Pointer(&args[0])); err != nil {
		return err
	}
	return parent.Sync()
}

// QuotaState describes Btrfs quota accounting for the filesystem holding a
// directory. Reading it needs the host's CAP_SYS_ADMIN.
type QuotaState struct {
	Btrfs        bool `json:"btrfs"`
	Enabled      bool `json:"enabled"`
	Rescanning   bool `json:"rescanning"`
	Inconsistent bool `json:"inconsistent"`
}

func QuotaStatus(directory *os.File) (QuotaState, error) {
	btrfs, err := IsBtrfs(directory)
	if err != nil || !btrfs {
		return QuotaState{}, err
	}
	state := QuotaState{Btrfs: true}
	v := nativeVolume{file: directory}
	raw, err := v.item(statusKey, 0)
	if err == ErrUnsupported || err == nil && raw == nil {
		return state, nil
	}
	if err != nil || !statusItemSize(len(raw)) || binary.LittleEndian.Uint64(raw[:8]) != 1 {
		return QuotaState{}, ErrUnavailable
	}
	flags := binary.LittleEndian.Uint64(raw[16:24])
	if flags & ^uint64(7) != 0 {
		// Simple quota mode accounts shared extents differently; unsupported.
		return QuotaState{}, ErrUnsupported
	}
	state.Enabled, state.Rescanning, state.Inconsistent = flags&1 != 0, flags&2 != 0, flags&4 != 0
	return state, nil
}

const ioctlQuotaCtl = 0xc0109428 // BTRFS_IOC_QUOTA_CTL

// SetQuota turns Btrfs quota accounting on (which starts a rescan) or off for
// the whole filesystem holding directory. Turning it off drops every qgroup
// limit on that filesystem; callers keep their intended limits elsewhere.
func SetQuota(directory *os.File, enable bool) error {
	btrfs, err := IsBtrfs(directory)
	if err != nil {
		return err
	}
	if !btrfs {
		return ErrUnsupported
	}
	args := struct{ Cmd, Status uint64 }{Cmd: 2}
	if enable {
		args.Cmd = 1
	}
	if err := ioctl(directory.Fd(), ioctlQuotaCtl, unsafe.Pointer(&args)); err != nil {
		return err
	}
	return nil
}
