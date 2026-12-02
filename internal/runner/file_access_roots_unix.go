//go:build linux || darwin

package runner

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/securefs"
)

func prepareFileApplicationRoots(paths [3]string) ([3]fileaccess.ObjectReference, error) {
	var result [3]fileaccess.ObjectReference
	for index, path := range paths {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsAny(path, ":\x00\n\r$") {
			return result, fileaccess.ErrInvalid
		}
		parent, created, err := securefs.OpenDirectory(filepath.Dir(path), "file application parent")
		if err != nil {
			return result, err
		}
		err = securefs.SyncCreatedDirectoryEntries(created)
		_ = parent.Close()
		if err != nil {
			return result, err
		}
		root, err := os.OpenRoot(filepath.Dir(path))
		if err != nil {
			return result, err
		}
		name := filepath.Base(path)
		err = root.Mkdir(name, 0700)
		if err != nil && !os.IsExist(err) {
			root.Close()
			return result, err
		}
		info, err := root.Lstat(name)
		_ = root.Close()
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return result, fileaccess.ErrUnverified
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Ino == 0 {
			return result, fileaccess.ErrUnverified
		}
		result[index] = fileaccess.ObjectReference{Device: uint64(st.Dev), Inode: uint64(st.Ino)}
	}
	return result, nil
}
