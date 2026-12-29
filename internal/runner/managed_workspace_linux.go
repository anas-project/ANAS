//go:build linux

package runner

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"golang.org/x/sys/unix"
)

// Root management is distinct from the registered workspace's non-root file
// controller. This path only observes already prepared private metadata and
// locks the existing lifecycle file. It never adopts/chowns a workspace,
// creates files for another identity, or changes the consumer's UID.
type managedWorkspaceFile struct {
	files  []*os.File
	names  []string
	before []unix.Stat_t
	uid    uint32
}

func (f *managedWorkspaceFile) close() {
	for _, v := range f.files {
		v.Close()
	}
}
func (f *managedWorkspaceFile) verify() error {
	for i, v := range f.files {
		var actual, named unix.Stat_t
		if unix.Fstat(int(v.Fd()), &actual) != nil || unix.Lstat(f.names[i], &named) != nil {
			return fileaccess.ErrUnverified
		}
		for _, st := range []unix.Stat_t{actual, named} {
			old := f.before[i]
			if st.Dev != old.Dev || st.Ino != old.Ino || st.Mode != old.Mode || st.Uid != old.Uid || st.Gid != old.Gid || st.Nlink != old.Nlink {
				return fileaccess.ErrUnverified
			}
			if i == len(f.files)-1 && (st.Size != old.Size || st.Ctim != old.Ctim || st.Mtim != old.Mtim) {
				return fileaccess.ErrUnverified
			}
		}
	}
	return nil
}
func openManagedWorkspaceFile(workspace, path string) (*managedWorkspaceFile, error) {
	if os.Geteuid() != 0 || os.Getuid() != 0 || !filepath.IsAbs(workspace) || filepath.Clean(workspace) != workspace || filepath.Clean(path) != path || !strings.HasPrefix(path, workspace+"/.anas/") {
		return nil, fileaccess.ErrUnverified
	}
	root, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	defer unix.Close(root)
	wfd, err := unix.Openat2(root, strings.TrimPrefix(workspace, "/"), &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return nil, fileaccess.ErrUnverified
	}
	f := &managedWorkspaceFile{files: []*os.File{os.NewFile(uintptr(wfd), workspace)}, names: []string{workspace}}
	keep := false
	defer func() {
		if !keep {
			f.close()
		}
	}()
	var st unix.Stat_t
	if unix.Fstat(wfd, &st) != nil || st.Uid == 0 || st.Uid == ^uint32(0) || st.Mode&07777 != 0700 {
		return nil, fileaccess.ErrUnverified
	}
	f.uid = st.Uid
	f.before = append(f.before, st)
	parts := strings.Split(strings.TrimPrefix(path, workspace+"/"), "/")
	if len(parts) > 32 {
		return nil, fileaccess.ErrUnverified
	}
	current := workspace
	parent := wfd
	for i, name := range parts {
		flags := unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC
		leaf := i == len(parts)-1
		if !leaf {
			flags |= unix.O_DIRECTORY
		}
		fd, err := unix.Openat(parent, name, flags, 0)
		if err != nil {
			return nil, fileaccess.ErrUnverified
		}
		current = filepath.Join(current, name)
		f.files = append(f.files, os.NewFile(uintptr(fd), current))
		f.names = append(f.names, current)
		if unix.Fstat(fd, &st) != nil {
			return nil, fileaccess.ErrUnverified
		}
		// anasd creates the empty deployment lock as root. Keep the owner
		// requirement for all state files and every parent directory.
		daemonLock := leaf && path == filepath.Join(stateDir(workspace), "state/lock") && st.Uid == 0 && st.Gid == 0 && st.Size == 0
		if st.Uid != f.uid && !daemonLock {
			return nil, fileaccess.ErrUnverified
		}
		if leaf {
			if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Mode&07777 != 0600 || st.Nlink != 1 {
				return nil, fileaccess.ErrUnverified
			}
		} else if st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Mode&07777 != 0700 {
			return nil, fileaccess.ErrUnverified
		}
		f.before = append(f.before, st)
		parent = fd
	}
	if err := f.verify(); err != nil {
		return nil, err
	}
	keep = true
	return f, nil
}
func (a *app) readFileAccessRuntimeState(path string, limit int64) ([]byte, error) {
	if os.Geteuid() != 0 {
		return readFileAccessPrivateFile(path, limit)
	}
	f, err := openManagedWorkspaceFile(a.workspace, path)
	if err != nil {
		return nil, err
	}
	defer f.close()
	body, err := io.ReadAll(io.LimitReader(f.files[len(f.files)-1], limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil, fileaccess.ErrUnverified
	}
	if err := f.verify(); err != nil {
		return nil, err
	}
	return body, nil
}
func (a *app) fileControllerUID() (uint32, error) {
	if os.Geteuid() != 0 {
		return uint32(os.Geteuid()), nil
	}
	f, err := openManagedWorkspaceFile(a.workspace, filepath.Join(a.base, "state/lock"))
	if err != nil {
		return 0, err
	}
	defer f.close()
	return f.uid, nil
}
func acquireManagedRuntimeLock(ctx context.Context, workspace string) (func(), func() error, error) {
	if os.Geteuid() != 0 {
		unlock, err := acquireRuntimeLockModeContext(ctx, stateDir(workspace), unix.LOCK_EX)
		return unlock, func() error { return nil }, err
	}
	var workspaceStat unix.Stat_t
	if unix.Lstat(workspace, &workspaceStat) == nil && workspaceStat.Uid == 0 {
		unlock, err := acquireRuntimeLockModeContext(ctx, stateDir(workspace), unix.LOCK_EX)
		return unlock, func() error { return nil }, err
	}
	f, err := openManagedWorkspaceFile(workspace, filepath.Join(stateDir(workspace), "state/lock"))
	if err != nil {
		return nil, nil, err
	}
	fd := int(f.files[len(f.files)-1].Fd())
	for {
		err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, unix.EAGAIN) && !errors.Is(err, unix.EINTR) {
			f.close()
			return nil, nil, err
		}
		select {
		case <-ctx.Done():
			f.close()
			return nil, nil, ctx.Err()
		case <-time.After(runtimeLockRetryDelay):
		}
	}
	unlock := func() { unix.Flock(fd, unix.LOCK_UN); f.close() }
	if err := f.verify(); err != nil {
		unlock()
		return nil, nil, err
	}
	return unlock, f.verify, nil
}
