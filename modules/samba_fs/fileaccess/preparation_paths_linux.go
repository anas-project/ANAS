//go:build linux

package fileaccess

import (
	"context"
	"errors"
	"os"
	"path"
	"strings"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"github.com/anas-project/ANAS/internal/securefs"
	"golang.org/x/sys/unix"
)

type preparationSession struct {
	preparer           *DirectoryPreparer
	data, homes, state *os.File
	lock               *os.File
	locked             bool
	openRoot           func(string, bool) (*os.File, error)
}

func (p *DirectoryPreparer) openSession(ctx context.Context, create bool) (_ *preparationSession, result error) {
	return p.openWithRoots(ctx, create, openPreparationRoot)
}
func (p *DirectoryPreparer) openWithRoots(ctx context.Context, create bool, openRoot func(string, bool) (*os.File, error)) (_ *preparationSession, result error) {
	s := &preparationSession{preparer: p, openRoot: openRoot}
	defer func() {
		if result != nil {
			s.close()
		}
	}()
	var err error
	s.data, err = s.openRoot(p.config.DataRoot, false)
	if err != nil {
		return nil, err
	}
	if _, err := inspectPreparationParent(s.data); err != nil {
		return nil, err
	}
	s.homes, err = openPreparationDirectory(s.data, "Home")
	if errors.Is(err, unix.ENOENT) && create {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.homes, err = createPreparationDirectory(s.data, "Home", 0711)
		if errors.Is(err, unix.EEXIST) {
			s.homes, err = openPreparationDirectory(s.data, "Home")
		}
	}
	if err != nil {
		return nil, preparationBlocked("Home parent is unavailable")
	}
	if _, err := inspectPreparationParent(s.homes); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.state, err = s.openRoot(p.config.StateRoot, create)
	if err != nil {
		return nil, err
	}
	if _, _, err := inspectPreparationPrivate(s.state, 0, 0, false); err != nil {
		return nil, preparationBlocked("private preparation state is unsafe")
	}
	flags := unix.O_RDONLY
	if create {
		flags = unix.O_RDWR
	}
	s.lock, err = openPreparationFile(s.state, "store.lock", flags, 0)
	if errors.Is(err, unix.ENOENT) && create {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s.lock, err = openPreparationFile(s.state, "store.lock", unix.O_RDWR|unix.O_CREAT|unix.O_EXCL, 0600)
		if err == nil {
			if s.lock.Chmod(0600) != nil || s.lock.Sync() != nil || s.state.Sync() != nil {
				return nil, preparationBlocked("preparation lock is not durable")
			}
		} else if errors.Is(err, unix.EEXIST) {
			s.lock, err = openPreparationFile(s.state, "store.lock", unix.O_RDWR, 0)
		}
	}
	if err != nil {
		return nil, preparationBlocked("preparation lock is unavailable")
	}
	if _, err := inspectPreparationRecord(s.lock); err != nil {
		return nil, err
	}
	if err := securefs.Lock(ctx, nil, s.lock, preparationBlocked("preparation store is closed")); err != nil {
		return nil, err
	}
	s.locked = true
	if err := s.check(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *preparationSession) close() {
	if s.locked {
		_ = securefs.Unlock(s.lock)
	}
	for _, file := range []*os.File{s.lock, s.state, s.homes, s.data} {
		if file != nil {
			_ = file.Close()
		}
	}
}

func (s *preparationSession) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, item := range []struct {
		name string
		file *os.File
	}{{s.preparer.config.DataRoot, s.data}, {s.preparer.config.StateRoot, s.state}} {
		current, err := s.openRoot(item.name, false)
		if err != nil {
			return err
		}
		same := samePreparationFile(current, item.file)
		_ = current.Close()
		if !same {
			return preparationBlocked("a configured root was replaced")
		}
	}
	if _, err := inspectPreparationParent(s.data); err != nil {
		return err
	}
	if _, err := inspectPreparationParent(s.homes); err != nil {
		return err
	}
	if _, _, err := inspectPreparationPrivate(s.state, 0, 0, false); err != nil {
		return err
	}
	if err := checkPreparationName(s.data, "Home", s.homes); err != nil {
		return err
	}
	if _, err := inspectPreparationRecord(s.lock); err != nil {
		return err
	}
	return checkPreparationName(s.state, "store.lock", s.lock)
}

// Only the configured root may cross a mount boundary. Its absolute ancestry
// must be root-controlled; below it openat2 refuses links and nested mounts.
func openPreparationRoot(name string, create bool) (*os.File, error) {
	if !path.IsAbs(name) || path.Clean(name) != name || name == "/" {
		return nil, preparationBlocked("configured root spelling is invalid")
	}
	fd, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, preparationBlocked("filesystem root is unavailable")
	}
	defer func() {
		if fd >= 0 {
			_ = unix.Close(fd)
		}
	}()
	parts := strings.Split(strings.TrimPrefix(name, "/"), "/")
	for i, part := range parts {
		next, err := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		created := false
		if errors.Is(err, unix.ENOENT) && create && i == len(parts)-1 {
			err = unix.Mkdirat(fd, part, 0700)
			created = err == nil
			if err == nil || errors.Is(err, unix.EEXIST) {
				next, err = unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
			}
		}
		if err != nil {
			return nil, preparationBlocked("configured root is unavailable or contains a link")
		}
		var st unix.Stat_t
		if unix.Fstat(next, &st) != nil || st.Uid != 0 || st.Mode&unix.S_IFMT != unix.S_IFDIR ||
			(st.Mode&0022 != 0 && !(st.Mode&unix.S_ISVTX != 0 && i < len(parts)-1)) {
			_ = unix.Close(next)
			return nil, preparationBlocked("configured root ancestry is not root-controlled")
		}
		if created {
			if unix.Fchmod(next, 0700) != nil || unix.Fsync(next) != nil || unix.Fsync(fd) != nil {
				_ = unix.Close(next)
				return nil, preparationBlocked("private state directory is not durable")
			}
		}
		_ = unix.Close(fd)
		fd = next
	}
	file := os.NewFile(uintptr(fd), "file-access-root")
	fd = -1
	return file, nil
}

func openPreparationDirectory(parent *os.File, name string) (*os.File, error) {
	return openPreparationAt(parent, name, unix.O_RDONLY|unix.O_DIRECTORY, 0)
}

func openPreparationFile(parent *os.File, name string, flags int, mode uint32) (*os.File, error) {
	return openPreparationAt(parent, name, flags|unix.O_NONBLOCK, mode)
}

func openPreparationAt(parent *os.File, name string, flags int, mode uint32) (*os.File, error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return nil, preparationBlocked("invalid directory entry")
	}
	fd, err := unix.Openat2(int(parent.Fd()), name, &unix.OpenHow{
		Flags: uint64(flags | unix.O_NOFOLLOW | unix.O_CLOEXEC), Mode: uint64(mode),
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV,
	})
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "file-access-object"), nil
}

func createPreparationDirectory(parent *os.File, name string, mode uint32) (*os.File, error) {
	if _, err := inspectPreparationParent(parent); err != nil {
		return nil, err
	}
	if err := unix.Mkdirat(int(parent.Fd()), name, mode); err != nil {
		return nil, err
	}
	file, err := openPreparationDirectory(parent, name)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Uid != 0 ||
		file.Chmod(os.FileMode(mode)) != nil || file.Sync() != nil || parent.Sync() != nil ||
		checkPreparationName(parent, name, file) != nil {
		_ = file.Close()
		return nil, preparationBlocked("new directory could not be verified")
	}
	return file, nil
}

// createPreparationHome creates a new Home. On Btrfs each Home is its own
// subvolume, so Core can limit and back up its usage; elsewhere it is an
// ordinary directory. Both are root-owned 0700 until ownership is recorded.
func createPreparationHome(parent *os.File, name string) (*os.File, error) {
	if _, err := inspectPreparationParent(parent); err != nil {
		return nil, err
	}
	btrfs, err := runtimequota.IsBtrfs(parent)
	if err != nil {
		return nil, preparationBlocked("Home parent filesystem is unknown")
	}
	if !btrfs {
		return createPreparationDirectory(parent, name, 0700)
	}
	if err := runtimequota.CreatePlainSubvolume(parent, name); err != nil {
		if errors.Is(err, unix.EEXIST) {
			return nil, err
		}
		return nil, preparationBlocked("new Home subvolume could not be created")
	}
	file, err := openPreparationDirectory(parent, name)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Uid != 0 || st.Ino != btrfsSubvolumeRootInode ||
		file.Chmod(0700) != nil || file.Sync() != nil || parent.Sync() != nil ||
		checkPreparationName(parent, name, file) != nil {
		_ = file.Close()
		return nil, preparationBlocked("new Home subvolume could not be verified")
	}
	return file, nil
}

// Every Btrfs subvolume root directory has this inode number.
const btrfsSubvolumeRootInode = 256

func checkPreparationName(parent *os.File, name string, file *os.File) error {
	var opened, named unix.Stat_t
	if unix.Fstat(int(file.Fd()), &opened) != nil ||
		unix.Fstatat(int(parent.Fd()), name, &named, unix.AT_SYMLINK_NOFOLLOW) != nil ||
		opened.Dev != named.Dev || opened.Ino != named.Ino ||
		opened.Mode&unix.S_IFMT != named.Mode&unix.S_IFMT {
		return preparationBlocked("directory entry was replaced")
	}
	return nil
}

func samePreparationFile(a, b *os.File) bool {
	var left, right unix.Stat_t
	return unix.Fstat(int(a.Fd()), &left) == nil && unix.Fstat(int(b.Fd()), &right) == nil &&
		left.Dev == right.Dev && left.Ino == right.Ino && left.Mode&unix.S_IFMT == right.Mode&unix.S_IFMT
}

func inspectPreparationRecord(file *os.File) (unix.Stat_t, error) {
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Uid != 0 || st.Mode&unix.S_IFMT != unix.S_IFREG ||
		st.Mode&07777 != 0600 || st.Nlink != 1 {
		return st, preparationBlocked("preparation record must be a private root-owned single-link file")
	}
	return st, nil
}
