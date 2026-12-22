//go:build linux

package fileaccess

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"golang.org/x/sys/unix"
)

const preparationXattrLimit = 64 << 10

type preparationPermissions struct {
	UID        uint32 `json:"uid"`
	GID        uint32 `json:"gid"`
	Mode       uint32 `json:"mode"`
	AccessACL  []byte `json:"access_acl"`
	DefaultACL []byte `json:"default_acl"`
}

func inspectPreparationParent(file *os.File) (unix.Stat_t, error) {
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR ||
		st.Uid != 0 || st.Mode&0022 != 0 {
		return st, preparationBlocked("Home ancestry must only be writable by root")
	}
	_, err := inspectPreparationACL(file, st, false)
	return st, err
}

func inspectPreparationPrivate(file *os.File, uid, gid uint32, allowDefault bool) (unix.Stat_t, string, error) {
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR ||
		st.Uid != uid || st.Gid != gid || st.Mode&07777 != 0700 {
		return st, "", preparationBlocked("private directory owner, group or mode is unverified")
	}
	digest, err := inspectPreparationACL(file, st, allowDefault)
	return st, digest, err
}

var errPreparationTimeChanged = preparationBlocked("directory timestamp changed during inspection")

func inspectPreparationACL(file *os.File, before unix.Stat_t, allowDefault bool) (string, error) {
	accepts := func(accessACL, defaultACL []byte) bool {
		return minimalPreparationACL(accessACL, before.Mode&0777) &&
			(len(defaultACL) == 0 || allowDefault && minimalPreparationACL(defaultACL, 0700))
	}
	digest, err := inspectPreparationACLProfile(file, before, accepts)
	// Concurrent creation of Home or store.lock changes its parent ctime.
	// Repeat the full ACL check once on the same root-owned descriptor.
	// Never retry a changed owner, mode, unsupported ACL or unreadable xattr.
	if before.Uid == 0 && errors.Is(err, errPreparationTimeChanged) {
		var current unix.Stat_t
		if unix.Fstat(int(file.Fd()), &current) == nil && sameDirectoryPermissions(before, current) {
			return inspectPreparationACLProfile(file, current, accepts)
		}
	}
	return digest, err
}

func sameDirectoryPermissions(a, b unix.Stat_t) bool {
	return a.Dev == b.Dev && a.Ino == b.Ino && a.Uid == b.Uid && a.Gid == b.Gid && a.Mode == b.Mode
}

func inspectPreparationACLProfile(file *os.File, before unix.Stat_t, accepts func([]byte, []byte) bool) (string, error) {
	fd := int(file.Fd())
	// listxattr may hide names in some namespaces. Probe the names used by
	// this Provider's fixed Samba acl_xattr configuration independently, and
	// never treat a permission/unsupported error as evidence of absence.
	// Custom ACL storage names or hidden trusted.* metadata are not a
	// supported profile; this is not proof about every possible Samba setup.
	for _, name := range []string{"security.NTACL", "user.NTACL", "user.SAMBA_PAI"} {
		_, err := unix.Fgetxattr(fd, name, nil)
		if errors.Is(err, unix.ENODATA) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("%w: Samba ACL metadata cannot be verified", access.ErrUnsupported)
		}
		return "", fmt.Errorf("%w: Samba ACL metadata is present", access.ErrUnsupported)
	}
	size, err := unix.Flistxattr(fd, nil)
	if err != nil || size < 0 || size > preparationXattrLimit {
		return "", fmt.Errorf("%w: directory ACL metadata cannot be read", access.ErrUnsupported)
	}
	names := make([]byte, size)
	if size > 0 {
		n, err := unix.Flistxattr(fd, names)
		if err != nil || n != size || names[size-1] != 0 {
			return "", preparationBlocked("directory ACL metadata changed or is unreadable")
		}
	}
	for _, name := range strings.Split(string(names), "\x00") {
		if name == "" || name == "system.posix_acl_access" || name == "system.posix_acl_default" {
			continue
		}
		lower := strings.ToLower(name)
		if strings.Contains(lower, "acl") || strings.Contains(lower, "samba") {
			return "", fmt.Errorf("%w: non-POSIX ACL metadata is present", access.ErrUnsupported)
		}
	}
	read := func(name string) ([]byte, error) {
		size, err := unix.Fgetxattr(fd, name, nil)
		if errors.Is(err, unix.ENODATA) {
			return nil, nil
		}
		if err != nil || size <= 0 || size > preparationXattrLimit {
			return nil, fmt.Errorf("%w: directory ACL is unreadable", access.ErrUnsupported)
		}
		value := make([]byte, size)
		n, err := unix.Fgetxattr(fd, name, value)
		if err != nil || n != size {
			return nil, preparationBlocked("directory ACL changed while being read")
		}
		return value, nil
	}
	accessACL, err := read("system.posix_acl_access")
	if err != nil {
		return "", err
	}
	defaultACL, err := read("system.posix_acl_default")
	if err != nil {
		return "", err
	}
	if !accepts(accessACL, defaultACL) {
		return "", fmt.Errorf("%w: directory ACL exceeds the verified basic profile", access.ErrUnsupported)
	}
	var after unix.Stat_t
	if unix.Fstat(fd, &after) != nil || !sameDirectoryPermissions(before, after) {
		return "", preparationBlocked("directory permissions changed during inspection")
	}
	if before.Ctim != after.Ctim {
		return "", errPreparationTimeChanged
	}
	body, _ := json.Marshal(preparationPermissions{
		UID: before.Uid, GID: before.Gid, Mode: before.Mode & 07777,
		AccessACL: accessACL, DefaultACL: defaultACL,
	})
	return fmt.Sprintf("sha256:%x", sha256.Sum256(body)), nil
}

// Linux's POSIX ACL xattr format is version 2 and uses little-endian entries.
// Only the three base entries are supported. Named users/groups and ACL masks
// require a wider authorization model and are deliberately rejected here.
func minimalPreparationACL(value []byte, mode uint32) bool {
	if len(value) == 0 {
		return true
	}
	if len(value) != 4+3*8 || binary.LittleEndian.Uint32(value[:4]) != 2 {
		return false
	}
	for i, tag := range []uint16{0x01, 0x04, 0x20} {
		entry := value[4+i*8 : 12+i*8]
		expected := uint16(mode >> uint(6-3*i) & 7)
		if binary.LittleEndian.Uint16(entry[:2]) != tag ||
			binary.LittleEndian.Uint16(entry[2:4]) != expected ||
			binary.LittleEndian.Uint32(entry[4:]) != ^uint32(0) {
			return false
		}
	}
	return true
}
