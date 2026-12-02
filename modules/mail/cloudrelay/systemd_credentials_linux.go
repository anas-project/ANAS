package cloudrelay

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Pin the credential directory instead of trusting its environment-variable
// name. No path component may be a symlink or writable by another principal.
func openSystemdCredentialDir(path string) (*os.File, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
		return nil, ErrRuntimeConfiguration
	}
	fd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrRuntimeConfiguration
	}
	for _, name := range strings.Split(path[1:], "/") {
		var stat unix.Stat_t
		if unix.Fstat(fd, &stat) != nil || stat.Uid != 0 && stat.Uid != uint32(os.Geteuid()) || stat.Mode&0022 != 0 {
			unix.Close(fd)
			return nil, ErrRuntimeConfiguration
		}
		next, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		unix.Close(fd)
		if err != nil {
			return nil, ErrRuntimeConfiguration
		}
		fd = next
	}
	if !secureSystemdCredential(fd, true) {
		unix.Close(fd)
		return nil, ErrRuntimeConfiguration
	}
	return os.NewFile(uintptr(fd), "systemd relay credentials"), nil
}

func loadSystemdRuntimeConfig(directory *os.File) (RuntimeConfig, error) {
	if directory == nil || !secureSystemdCredential(int(directory.Fd()), true) {
		return RuntimeConfig{}, ErrRuntimeConfiguration
	}
	fd, err := unix.Openat(int(directory.Fd()), "runtime.json", unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return RuntimeConfig{}, ErrRuntimeConfiguration
	}
	f := os.NewFile(uintptr(fd), "systemd relay configuration")
	defer f.Close()
	var parent, file unix.Stat_t
	if !secureSystemdCredential(fd, false) || unix.Fstat(int(directory.Fd()), &parent) != nil || unix.Fstat(fd, &file) != nil || parent.Dev != file.Dev {
		return RuntimeConfig{}, ErrRuntimeConfiguration
	}
	return readRuntimeConfig(f)
}

func secureSystemdCredential(fd int, directory bool) bool {
	var stat unix.Stat_t
	var fs unix.Statfs_t
	if unix.Fstat(fd, &stat) != nil || unix.Fstatfs(fd, &fs) != nil || fs.Flags&unix.ST_RDONLY == 0 || fs.Type != unix.TMPFS_MAGIC && fs.Type != unix.RAMFS_MAGIC {
		return false
	}
	// Linux stores access ACLs in this fixed, little-endian format. Bound the
	// read to exactly the five entries systemd needs; extra identities fail.
	var acl [44]byte
	n, err := unix.Fgetxattr(fd, "system.posix_acl_access", acl[:])
	if errors.Is(err, unix.ENODATA) || errors.Is(err, unix.EOPNOTSUPP) {
		n = 0
	} else if err != nil {
		return false
	}
	return systemdCredentialAccess(stat, acl[:n], uint32(os.Geteuid()), directory)
}

func systemdCredentialAccess(stat unix.Stat_t, acl []byte, uid uint32, directory bool) bool {
	kind, permission := uint32(unix.S_IFREG), uint16(4)
	if directory {
		kind, permission = unix.S_IFDIR, 5
	} else if stat.Nlink != 1 {
		return false
	}
	if stat.Mode&unix.S_IFMT != kind {
		return false
	}
	// Older systemd versions chown the private 0400/0500 object to the
	// service user. It must not carry a hidden named-user or named-group ACL.
	if stat.Uid == uid && stat.Mode&07777 == uint32(permission)<<6 && len(acl) == 0 {
		return true
	}
	// Recent systemd versions retain root ownership and grant only this UID
	// access by ACL. The apparent group bits are the ACL mask, not group access.
	if uid == 0 || stat.Uid != 0 || stat.Gid != 0 || stat.Mode&07777 != uint32(permission)<<6|uint32(permission)<<3 {
		return false
	}
	var expected [44]byte
	binary.LittleEndian.PutUint32(expected[:4], 2)
	for i, entry := range []struct {
		tag, permission uint16
		id              uint32
	}{{1, permission, ^uint32(0)}, {2, permission, uid}, {4, 0, ^uint32(0)}, {16, permission, ^uint32(0)}, {32, 0, ^uint32(0)}} {
		offset := 4 + i*8
		binary.LittleEndian.PutUint16(expected[offset:offset+2], entry.tag)
		binary.LittleEndian.PutUint16(expected[offset+2:offset+4], entry.permission)
		binary.LittleEndian.PutUint32(expected[offset+4:offset+8], entry.id)
	}
	return bytes.Equal(acl, expected[:])
}
