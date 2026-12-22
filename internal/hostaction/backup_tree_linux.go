package hostaction

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"github.com/anas-project/ANAS/internal/userinstance"
	samba "github.com/anas-project/ANAS/modules/samba_fs/fileaccess"
	"golang.org/x/sys/unix"
)

// copyBackupEntry works only below already opened directories. Never follow
// links, cross into nested mounts, open devices, or overwrite a destination.
// The caller retains incomplete trees for transaction recovery.
func copyBackupEntry(ctx context.Context, source, target int, name string, depth int, registeredBind bool, stageOwner *uint32) error {
	return copyBackupPath(ctx, source, target, name, depth, registeredBind, stageOwner, nil, "")
}

func copyBackupPath(ctx context.Context, source, target int, name string, depth int, registeredBind bool, stageOwner *uint32, volumes *backupVolumes, relative string) error {
	if depth > 256 || name == "" || name == "." || name == ".." || strings.Contains(name, "/") {
		return ErrDenied
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	resolve := uint64(unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV)
	// The registered userdata bind is itself a separate mount. All nested mounts remain forbidden.
	if registeredBind && depth == 0 && name == "userdata" {
		resolve &^= unix.RESOLVE_NO_XDEV
	}
	path, err := unix.Openat2(source, name, &unix.OpenHow{Flags: unix.O_PATH | unix.O_CLOEXEC, Resolve: resolve})
	if err != nil {
		return err
	}
	defer unix.Close(path)
	var st unix.Stat_t
	if err = unix.Fstat(path, &st); err != nil {
		return err
	}
	dir := st.Mode&unix.S_IFMT == unix.S_IFDIR
	if !dir && (depth == 0 || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Mode&06000 != 0) {
		return ErrDenied
	}
	src, err := os.Open(fmt.Sprintf("/proc/self/fd/%d", path))
	if err != nil {
		return err
	}
	defer src.Close()
	var limit *uint64
	var fd int
	expectedOwner := uint32(os.Geteuid())
	if stageOwner != nil {
		if depth != 0 || !dir {
			return ErrDenied
		}
		expectedOwner = *stageOwner
		fd, err = unix.Openat(target, ".", unix.O_CLOEXEC|unix.O_RDONLY|unix.O_DIRECTORY, 0)
	} else {
		flags := unix.O_CLOEXEC | unix.O_NOFOLLOW
		if dir {
			if limit, err = volumes.directory(src, target, name, relative, st.Ino); err != nil {
				return err
			}
			flags |= unix.O_RDONLY | unix.O_DIRECTORY
		} else {
			flags |= unix.O_WRONLY | unix.O_CREAT | unix.O_EXCL
		}
		fd, err = unix.Openat2(target, name, &unix.OpenHow{Flags: uint64(flags), Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV})
		if err != nil {
			return err
		}

	}
	if err != nil {
		return err
	}
	dst := os.NewFile(uintptr(fd), name)
	defer dst.Close()
	if limit != nil {
		// SUBVOL_CREATE defaults to 0755. Keep the new root private until
		// contents and quota are complete, just like the regular mkdir path.
		var st unix.Stat_t
		if unix.Fstat(fd, &st) != nil || st.Ino != 256 || st.Uid != 0 || dst.Chmod(0700) != nil {
			return ErrDenied
		}
	}
	if dir {
		var current unix.Stat_t
		if unix.Fstat(fd, &current) != nil || current.Uid != expectedOwner || current.Mode&0077 != 0 {
			return ErrDenied
		}
		if stageOwner != nil {
			if entries, e := dst.ReadDir(1); len(entries) != 0 || !errors.Is(e, io.EOF) {
				return ErrDenied
			}
		}
		for {
			entries, e := src.ReadDir(64)
			if errors.Is(e, io.EOF) {
				break
			}
			if e != nil {
				return e
			}
			for _, item := range entries {
				child := item.Name()
				if relative != "" {
					child = relative + "/" + child
				}
				if err = copyBackupPath(ctx, int(src.Fd()), fd, item.Name(), depth+1, false, nil, volumes, child); err != nil {
					return err
				}
			}
		}
	} else if err = copyBackupFile(ctx, dst, src, st.Size); err != nil {
		return err
	}
	var after unix.Stat_t
	if unix.Fstat(int(src.Fd()), &after) != nil || st.Ctim != after.Ctim || st.Size != after.Size {
		return ErrDenied
	}
	if err = unix.Fchown(fd, int(st.Uid), int(st.Gid)); err != nil {
		return err
	}
	if err = unix.Fchmod(fd, st.Mode&03777); err != nil {
		return err
	}
	for _, key := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		if !dir && key == "system.posix_acl_default" {
			continue
		}
		n, e := unix.Fgetxattr(int(src.Fd()), key, nil)
		if errors.Is(e, unix.ENODATA) || errors.Is(e, unix.ENOTSUP) {
			e = unix.Fremovexattr(fd, key)
			if e != nil && !errors.Is(e, unix.ENODATA) && !errors.Is(e, unix.ENOTSUP) {
				return e
			}
			continue
		}
		if e != nil {
			return e
		}
		value := make([]byte, n)
		if got, e := unix.Fgetxattr(int(src.Fd()), key, value); e != nil || got != n {
			return ErrDenied
		}
		if err = unix.Fsetxattr(fd, key, value, 0); err != nil {
			return err
		}
	}
	if err = unix.UtimesNanoAt(fd, "", []unix.Timespec{st.Atim, st.Mtim}, unix.AT_EMPTY_PATH); err != nil {
		return err
	}
	if err = dst.Sync(); err != nil {
		return err
	}
	if limit != nil {
		if *limit > 0 {
			if _, err = runtimequota.SetLimit(dst, int64(*limit)); err != nil {
				return err
			}
		}
		_, err = runtimequota.VerifyLimit(dst, int64(*limit))
	}
	return err
}

// Pin both registered roots before resolving the fixed staging paths.
// Only the workspace owner can supply a backup claim or a restore stage.
func executeBackupCopy(ctx context.Context, peer Peer, p BackupCopyParameters) error {
	if !peer.verified || authorizeRuntimeWorkspace(p.WorkspaceID, peer.uid) != nil {
		return ErrDenied
	}
	c, err := runtimeServiceConfig()
	if err != nil || !c.HostActions {
		return ErrDenied
	}
	var workspace, target, userdata string
	for _, w := range c.Workspaces {
		if w.ID == p.WorkspaceID {
			workspace = w.Path
			userdata = w.RuntimeFileAccessRoot
		}
	}
	for _, b := range c.BackupTargets {
		if b.ID == p.TargetID {
			target = b.Path
		}
	}
	if workspace == "" || target == "" {
		return ErrDenied
	}
	open := func(root, sub string, uid uint32) (int, error) {
		base, e := unix.Openat2(unix.AT_FDCWD, root, &unix.OpenHow{Flags: unix.O_CLOEXEC | unix.O_DIRECTORY | unix.O_RDONLY, Resolve: unix.RESOLVE_NO_SYMLINKS})
		if e != nil {
			return -1, e
		}
		defer unix.Close(base)
		fd, e := unix.Openat2(base, sub, &unix.OpenHow{Flags: unix.O_CLOEXEC | unix.O_DIRECTORY | unix.O_RDONLY, Resolve: unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_BENEATH | unix.RESOLVE_NO_XDEV})
		if e != nil {
			return -1, e
		}
		var st unix.Stat_t
		if unix.Fstat(fd, &st) != nil || st.Uid != uid || st.Mode&0022 != 0 {
			unix.Close(fd)
			return -1, ErrDenied
		}
		return fd, nil
	}
	sub, backup := ".", ".tmp-"+p.BackupID
	if p.Direction == "rebind" {
		backup = p.BackupID
	}
	if p.Direction == "restore" {
		workspace += "/.anas-restore-" + p.Tree
		backup = p.BackupID
	}
	w, err := open(workspace, sub, peer.uid)
	if err != nil {
		return err
	}
	defer unix.Close(w)
	b, err := open(target, backup, peer.uid)
	if err != nil {
		return err
	}
	defer unix.Close(b)
	if p.Direction == "rebind" {
		// The registered restore destination must still be empty. Never
		// rewrite a live Provider store or a caller-selected path.
		for _, name := range []string{"data", "userdata"} {
			var st unix.Stat_t
			if unix.Fstatat(w, name, &st, unix.AT_SYMLINK_NOFOLLOW) != unix.ENOENT {
				return ErrDenied
			}
		}
		// The copy changes the stage owner to the original tree owner.
		// A root-owned userdata tree must remain root-owned after copying.
		stage := func(tree string) (int, error) {
			var st unix.Stat_t
			if unix.Fstatat(b, tree, &st, unix.AT_SYMLINK_NOFOLLOW) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || (st.Uid != peer.uid && st.Uid != 0) || st.Mode&0022 != 0 {
				return -1, ErrDenied
			}
			return open(workspace+"/.anas-restore-"+tree, ".", st.Uid)
		}
		data, e := stage("data")
		if e != nil {
			return e
		}
		defer unix.Close(data)
		users, e := stage("userdata")
		if e != nil {
			return e
		}
		defer unix.Close(users)
		if _, e = samba.RebindStaged(ctx, data, users); e != nil {
			return e
		}
		return userinstance.RebindRestoredApplications(ctx, data)
	}
	if p.Tree == "userdata" {
		if p.Direction == "save" {
			v := &backupVolumes{Schema: volumeSchema, ID: p.BackupID, Limits: map[string]uint64{}}
			if err = copyBackupPath(ctx, w, b, p.Tree, 0, userdata == workspace+"/userdata", nil, v, ""); err != nil {
				return err
			}
			return writeBackupVolumes(b, v)
		}
		v, e := readBackupVolumes(b, p.BackupID, p.VolumeDigest)
		if e != nil {
			return e
		}
		if err = v.checkTarget(w); err != nil {
			return err
		}
		if err = copyBackupPath(ctx, b, w, p.Tree, 0, false, &peer.uid, v, ""); err != nil {
			return err
		}
		if len(v.Limits) != 0 {
			return ErrDenied
		}
		return nil
	}
	if p.Direction == "restore" {
		return copyBackupEntry(ctx, b, w, p.Tree, 0, false, &peer.uid)
	}
	return copyBackupEntry(ctx, w, b, p.Tree, 0, userdata == workspace+"/userdata", nil)
}

// Materializing holes in incomplete downloads can exhaust the original Home
// quota during restore. Both descriptors are private and dst is newly created.
func copyBackupFile(ctx context.Context, dst, src *os.File, size int64) error {
	fd := int(src.Fd())
	for pos := int64(0); pos < size; {
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := unix.Seek(fd, pos, unix.SEEK_DATA)
		if errors.Is(err, unix.ENXIO) {
			break
		}
		end := size
		if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTSUP) {
			// Filesystems without extent queries still support a full copy.
			data = pos
		} else if err != nil {
			return err
		} else if end, err = unix.Seek(fd, data, unix.SEEK_HOLE); err != nil {
			return err
		}
		if data < pos || end <= data || end > size {
			return ErrDenied
		}
		if _, err = dst.Seek(data, io.SeekStart); err != nil {
			return err
		}
		reader := io.NewSectionReader(src, data, end-data)
		for remaining := end - data; remaining > 0; {
			if err = ctx.Err(); err != nil {
				return err
			}
			n, err := io.CopyN(dst, reader, min(remaining, 8<<20))
			if err != nil {
				return err
			}
			remaining -= n
		}
		pos = end
	}
	return dst.Truncate(size)
}
