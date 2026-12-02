//go:build linux

package privatefiles

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/anas-project/ANAS/internal/securefs"
	"golang.org/x/sys/unix"
)

// OpenHostVolume is a read-only host executor boundary. The uid and userRoot
// must be obtained from a registered, frozen deployment, never request fields.
// It does not adopt directories, grant access, or change the recovery policy.
// Every path component is opened without following links. The returned leaf
// descriptor pins the exact object whose quota the executor may inspect/change.
func OpenHostVolume(userRoot, module string, g Grant, uid uint32) (*os.File, VolumePolicy, error) {
	return openHostVolume(userRoot, module, g, uid, false)
}

func openHostVolume(userRoot, module string, g Grant, uid uint32, pending bool) (*os.File, VolumePolicy, error) {
	parent, policy, err := openHostGrant(userRoot, module, g, uid, pending)
	if err != nil {
		return nil, policy, err
	}
	defer parent.Close()
	fd, err := unix.Openat(int(parent.Fd()), g.Directory, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, policy, ErrUnavailable
	}
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Uid != uid || st.Mode&07777 != 0700 {
		unix.Close(fd)
		return nil, policy, ErrUnavailable
	}
	return os.NewFile(uintptr(fd), "host-private-volume"), policy, nil
}

func openHostGrant(userRoot, module string, g Grant, uid uint32, pending bool) (*os.File, VolumePolicy, error) {
	if os.Geteuid() != 0 || !namePattern.MatchString(module) || g.Access != "write" || (&Declaration{Schema: Schema, Grants: []Grant{g}}).Validate() != nil {
		return nil, VolumePolicy{}, ErrUnavailable
	}
	root, err := rootPath(userRoot)
	if err != nil {
		return nil, VolumePolicy{}, err
	}
	dir, err := openHostPath(root, uid)
	if err != nil {
		return nil, VolumePolicy{}, err
	}
	defer dir.Close()
	openDir := func(parent *os.File, name string) (*os.File, error) {
		fd, err := unix.Openat(int(parent.Fd()), name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return nil, ErrUnavailable
		}
		var st unix.Stat_t
		if unix.Fstat(fd, &st) != nil || st.Uid != uid || st.Mode&07777 != 0700 {
			unix.Close(fd)
			return nil, ErrUnavailable
		}
		return os.NewFile(uintptr(fd), "host-private-directory"), nil
	}
	meta, err := openDir(dir, ".anas")
	if err != nil {
		return nil, VolumePolicy{}, err
	}
	defer meta.Close()
	fd, err := unix.Openat(int(meta.Fd()), "registry.json", unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, VolumePolicy{}, ErrUnavailable
	}
	f := os.NewFile(uintptr(fd), "host-private-registry")
	defer f.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Uid != uid || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Mode&07777 != 0600 || st.Nlink != 1 {
		return nil, VolumePolicy{}, ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil {
		return nil, VolumePolicy{}, ErrUnavailable
	}
	c, _, err := parseCatalog(raw)
	o, exists := c.Owners[g.OwnerAnchor]
	policy, recorded := o.Volumes[g.Directory]
	if err != nil || !exists || o.StorageID != g.StorageID || o.Grants[module+"/"+g.Directory] != "write" || recorded && (policy.Module != module || policy.Preparing && !pending) {
		return nil, VolumePolicy{}, ErrUnavailable
	}
	owner, err := openDir(dir, g.StorageID)
	if err != nil {
		return nil, VolumePolicy{}, err
	}
	return owner, policy, nil
}

// RecordHostVolumeLimit updates ONLY an existing managed volume's recovery
// policy, after the host executor has stopped writers and verified the kernel
// limit. It retains the workspace owner, grants and the original single store.
func RecordHostVolumeLimit(ctx context.Context, userRoot, module string, g Grant, uid uint32, quota int64) error {
	return writeHostVolumePolicy(ctx, userRoot, module, g, uid, quota, false, false)
}

func writeHostVolumePolicy(ctx context.Context, userRoot, module string, g Grant, uid uint32, quota int64, pending, create bool) error {
	if ctx == nil || ctx.Err() != nil || quota < 0 {
		return ErrInvalid
	}
	if os.Geteuid() != 0 || !namePattern.MatchString(module) || g.Access != "write" || (&Declaration{Schema: Schema, Grants: []Grant{g}}).Validate() != nil {
		return ErrInvalid
	}
	root, err := rootPath(userRoot)
	if err != nil {
		return err
	}
	meta, err := openHostPath(filepath.Join(root, ".anas"), uid)
	if err != nil {
		return err
	}
	defer meta.Close()
	open := func(name string, flags int) (*os.File, unix.Stat_t, error) {
		var st unix.Stat_t
		fd, err := unix.Openat(int(meta.Fd()), name, flags|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if err != nil {
			return nil, st, ErrUnavailable
		}
		if unix.Fstat(fd, &st) != nil || st.Uid != uid || st.Mode&07777 != 0600 || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 {
			unix.Close(fd)
			return nil, st, ErrUnavailable
		}
		return os.NewFile(uintptr(fd), "host-private-record"), st, nil
	}
	lock, lockStat, err := open("registry.lock", unix.O_RDWR)
	if err != nil {
		return err
	}
	defer lock.Close()
	if securefs.Lock(ctx, nil, lock, ErrUnavailable) != nil {
		return ErrUnavailable
	}
	defer securefs.Unlock(lock)
	f, st, err := open("registry.json", unix.O_RDONLY)
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	f.Close()
	if err != nil {
		return ErrUnavailable
	}
	c, _, err := parseCatalog(raw)
	o := c.Owners[g.OwnerAnchor]
	prior, exists := o.Volumes[g.Directory]
	if err != nil || (!exists && !create) || exists && prior.Module != module || o.StorageID != g.StorageID || o.Grants[module+"/"+g.Directory] != "write" {
		return ErrUnavailable
	}
	if o.Volumes == nil {
		o.Volumes = map[string]VolumePolicy{}
	}
	// A private leaf shared with another writer cannot be converted here.
	for key, access := range o.Grants {
		if access == "write" && key != module+"/"+g.Directory && strings.HasSuffix(key, "/"+g.Directory) {
			return ErrUnavailable
		}
	}
	o.Volumes[g.Directory] = VolumePolicy{Module: module, QuotaBytes: quota, Preparing: pending}
	c.Schema = volumeCatalogSchema
	c.Owners[g.OwnerAnchor] = o
	body, err := json.Marshal(c)
	if err != nil || len(body) > 4<<20 {
		return ErrUnavailable
	}
	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return ErrUnavailable
	}
	name := ".registry-host-" + hex.EncodeToString(suffix[:])
	fd, err := unix.Openat(int(meta.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return ErrUnavailable
	}
	tmp := os.NewFile(uintptr(fd), "host-private-policy")
	defer tmp.Close()
	defer unix.Unlinkat(int(meta.Fd()), name, 0)
	if securefs.WriteAll(tmp, body) != nil || tmp.Chown(int(uid), int(st.Gid)) != nil || tmp.Chmod(0600) != nil || tmp.Sync() != nil {
		return ErrUnavailable
	}
	var named, lockNamed unix.Stat_t
	if ctx.Err() != nil || unix.Fstatat(int(meta.Fd()), "registry.json", &named, unix.AT_SYMLINK_NOFOLLOW) != nil || named.Ino != st.Ino || named.Dev != st.Dev || unix.Fstatat(int(meta.Fd()), "registry.lock", &lockNamed, unix.AT_SYMLINK_NOFOLLOW) != nil || lockNamed.Ino != lockStat.Ino || lockNamed.Dev != lockStat.Dev {
		return ErrUnavailable
	}
	// An uncooperative writer changing the old inode must also be detected.
	current, _, err := open("registry.json", unix.O_RDONLY)
	if err != nil {
		return err
	}
	latest, err := io.ReadAll(io.LimitReader(current, (4<<20)+1))
	current.Close()
	if err != nil || !bytes.Equal(raw, latest) {
		return ErrUnavailable
	}
	if unix.Renameat(int(meta.Fd()), name, int(meta.Fd()), "registry.json") != nil || meta.Sync() != nil {
		return ErrUnavailable
	}
	if pending {
		return nil
	}
	check, policy, err := OpenHostVolume(userRoot, module, g, uid)
	if err != nil {
		return err
	}
	check.Close()
	if policy.QuotaBytes != quota {
		return ErrUnavailable
	}
	return nil
}

func openHostPath(path string, uid uint32) (*os.File, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, ErrUnavailable
	}
	fd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrUnavailable
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, part := range parts {
		next, err := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		unix.Close(fd)
		if err != nil {
			return nil, ErrUnavailable
		}
		fd = next
		var st unix.Stat_t
		if unix.Fstat(fd, &st) != nil || (st.Uid != 0 && st.Uid != uid) || st.Mode&0022 != 0 && !(st.Uid == 0 && st.Mode&unix.S_ISVTX != 0) || i == len(parts)-1 && (st.Uid != uid || st.Mode&07777 != 0700) {
			unix.Close(fd)
			return nil, ErrUnavailable
		}
	}
	return os.NewFile(uintptr(fd), "host-private-root"), nil
}
