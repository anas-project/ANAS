// TEST_CASES: MAILMOD-T-062
package cloudrelay

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func credentialACL(uid uint32, permission uint16) []byte {
	acl := []byte{
		2, 0, 0, 0,
		1, 0, 0, 0, 255, 255, 255, 255,
		2, 0, 0, 0, 0, 0, 0, 0,
		4, 0, 0, 0, 255, 255, 255, 255,
		16, 0, 0, 0, 255, 255, 255, 255,
		32, 0, 0, 0, 255, 255, 255, 255,
	}
	for _, offset := range []int{6, 14, 30} {
		binary.LittleEndian.PutUint16(acl[offset:offset+2], permission)
	}
	binary.LittleEndian.PutUint32(acl[16:20], uid)
	return acl
}

func TestSystemdCredentialAccessAcceptsOnlyServicePrincipal(t *testing.T) {
	const uid = uint32(64586)
	for _, directory := range []bool{false, true} {
		kind, permission := uint32(unix.S_IFREG), uint32(0400)
		if directory {
			kind, permission = unix.S_IFDIR, 0500
		}
		name := "file"
		if directory {
			name = "directory"
		}
		t.Run(name, func(t *testing.T) {
			legacy := unix.Stat_t{Uid: uid, Gid: 0, Mode: kind | permission, Nlink: 1}
			modern := unix.Stat_t{Uid: 0, Gid: 0, Mode: kind | permission | permission>>3, Nlink: 1}
			acl := credentialACL(uid, uint16(permission>>6))
			if !systemdCredentialAccess(legacy, nil, uid, directory) || !systemdCredentialAccess(modern, acl, uid, directory) {
				t.Fatal("private legacy or ACL credential rejected")
			}
			for _, mutation := range []string{"wrong-owner", "wrong-group", "write", "execute", "special", "world", "wrong-type", "missing-acl", "wrong-user", "extra-user", "group-access", "other-access", "write-acl", "wrong-mask", "unknown-version", "truncated", "legacy-acl"} {
				t.Run(mutation, func(t *testing.T) {
					stat, bad := modern, append([]byte(nil), acl...)
					switch mutation {
					case "wrong-owner":
						stat.Uid = uid + 1
					case "wrong-group":
						stat.Gid = uid
					case "write":
						stat.Mode |= 0200
					case "execute":
						stat.Mode ^= 0100
					case "special":
						stat.Mode |= 04000
					case "world":
						stat.Mode |= 0004
					case "wrong-type":
						stat.Mode = stat.Mode&07777 | unix.S_IFIFO
					case "missing-acl":
						bad = nil
					case "wrong-user":
						binary.LittleEndian.PutUint32(bad[16:20], uid+1)
					case "extra-user":
						bad = append(bad, bad[12:20]...)
					case "group-access":
						bad[22] = 4
					case "other-access":
						bad[38] = 4
					case "write-acl":
						bad[14] |= 2
					case "wrong-mask":
						bad[30] = 0
					case "unknown-version":
						bad[0] = 3
					case "truncated":
						bad = bad[:len(bad)-1]
					case "legacy-acl":
						stat = legacy
					}
					if systemdCredentialAccess(stat, bad, uid, directory) {
						t.Fatal("unsafe credential accepted")
					}
				})
			}
			modern.Uid = uid
			if systemdCredentialAccess(modern, acl, uid, directory) {
				t.Fatal("non-root ACL credential accepted")
			}
			legacy.Uid = uid + 1
			if systemdCredentialAccess(legacy, nil, uid, directory) {
				t.Fatal("another service's private credential accepted")
			}
		})
	}
	stat := unix.Stat_t{Uid: 0, Gid: 0, Mode: unix.S_IFREG | 0440, Nlink: 2}
	if systemdCredentialAccess(stat, credentialACL(uid, 4), uid, false) {
		t.Fatal("hardlinked credential accepted")
	}
}

func TestSystemdCredentialReadOnlyModeDoesNotTrustWritableFilesystem(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "runtime.json")
	if err := os.WriteFile(path, []byte("untrusted"), 0400); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if secureSystemdCredential(int(f.Fd()), false) {
		t.Fatal("ordinary read-only file trusted as a systemd credential")
	}
	if err = os.Chmod(directory, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(directory, 0700) })
	d, err := os.Open(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if secureSystemdCredential(int(d.Fd()), true) {
		t.Fatal("ordinary read-only directory trusted as a systemd credential")
	}
	if _, err = loadSystemdRuntimeConfig(d); err == nil {
		t.Fatal("untrusted credential directory read")
	}
}
