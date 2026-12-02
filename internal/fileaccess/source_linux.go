//go:build linux

package fileaccess

import (
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// OpenPreparedSource opens the exact Provider-observed object. It never
// creates a directory, changes its owner or converts it into a quota volume.
// The caller owns the returned descriptor and must recheck before committing
// an operation whose authorization depends on this observation.
func OpenPreparedSource(binding RuntimeBinding, approvedRoot string) (*os.File, error) {
	if binding.Validate() != nil || ValidateSourcePath(binding.Result.Binding.Source, approvedRoot) != nil {
		return nil, ErrUnverified
	}
	root, err := unix.Open("/", unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrUnverified
	}
	defer unix.Close(root)
	base, err := unix.Openat2(root, strings.TrimPrefix(approvedRoot, "/"), &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return nil, ErrUnverified
	}
	defer unix.Close(base)
	fd, err := unix.Openat2(base, strings.TrimPrefix(binding.Result.Binding.Source, approvedRoot+"/"), &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV,
	})
	if err != nil {
		return nil, ErrUnverified
	}
	file := os.NewFile(uintptr(fd), binding.Result.Binding.Source)
	if err := VerifyPreparedDirectory(file, binding); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

// VerifyPreparedDirectory compares a live descriptor with trusted preparation
// evidence. Permission changes and object replacement invalidate the binding.
func VerifyPreparedDirectory(file *os.File, binding RuntimeBinding) error {
	if file == nil || binding.Validate() != nil {
		return ErrUnverified
	}
	var st unix.Stat_t
	object := binding.Result.Binding
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR ||
		uint64(st.Dev) != object.Device || st.Ino != object.Inode ||
		!matchesPreparedDirectoryProfile(binding, st) {
		return ErrUnverified
	}
	digest, err := runtimePermissionDigest(int(file.Fd()), st)
	if err != nil || digest != object.ACLDigest {
		return ErrUnverified
	}
	return nil
}

// The trusted Provider validates the exact ACL meaning. This verifies its
// immutable permission snapshot on the actual fd as well as the narrow owner
// profile; a shared request never borrows personal ownership or root identity.
func matchesPreparedDirectoryProfile(binding RuntimeBinding, st unix.Stat_t) bool {
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return false
	}
	switch binding.Request.Spec.Scope {
	case "personal":
		return st.Uid == binding.Result.Identity.UID && st.Gid == binding.Result.Identity.GID && st.Mode&07777 == 0700
	case "shared":
		return st.Uid == 0 && st.Gid != 0 && st.Gid != ^uint32(0) && st.Mode&07777 == 02770
	default:
		return false
	}
}
