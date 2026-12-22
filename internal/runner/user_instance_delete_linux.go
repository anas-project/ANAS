package runner

import (
	"errors"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/userinstance"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"strconv"
)

// No path is taken from a receipt, the browser, or the application. Open the
// workspace and its data volume without following links. Beneath either
// private root, disallow bind mounts as well as ordinary mount crossings.
func removePrivateInstance(workspace, module, id string) error {
	if !filepath.IsAbs(workspace) || filepath.Clean(workspace) != workspace || workspace == "/" || !deployment.ValidManagedInstanceID(module) || !userinstance.ValidID(id) {
		return errInstanceRegistry
	}
	type target struct {
		parent int
		name   string
		inode  string
		token  bool
	}
	var targets []target
	for _, root := range []string{dataDir(workspace), stateDir(workspace)} {
		base, dir, err := openTemporaryRoot(root)
		if err != nil {
			return err
		}
		defer base.Close()
		defer dir.Close()
		paths := []string{filepath.Join("runtime-state", "shared", module, "communications")}
		if root == dataDir(workspace) {
			paths = nil
			for _, name := range []string{"instances", "configs", "tokens"} {
				paths = append(paths, filepath.Join(".user-instances", module, name))
			}
		}
		for _, path := range paths {
			parent, err := temporaryOpenChild(int(dir.Fd()), path)
			if err != nil {
				return err
			}
			defer unix.Close(parent)
			name := id
			token := filepath.Base(path) == "tokens"
			if token {
				name += ".json"
			}
			var st unix.Stat_t
			err = unix.Fstatat(parent, name, &st, unix.AT_SYMLINK_NOFOLLOW)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			if token {
				if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Mode&0077 != 0 {
					return errInstanceRegistry
				}
			} else if st.Mode&unix.S_IFMT != unix.S_IFDIR {
				return errInstanceRegistry
			}
			targets = append(targets, target{parent, name, strconv.FormatUint(st.Ino, 10), token})
		}
	}
	for _, v := range targets {
		if v.token {
			if err := unix.Unlinkat(v.parent, v.name, 0); err != nil {
				return err
			}
			if err := unix.Fsync(v.parent); err != nil {
				return err
			}
		} else if err := temporaryRemoveAt(v.parent, v.name, v.inode, false); err != nil {
			return err
		}
	}
	return nil
}
