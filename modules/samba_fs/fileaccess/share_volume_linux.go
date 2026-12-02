//go:build linux

package fileaccess

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
)

// EnsureShareVolume creates the shared directory under root when it is
// missing: a subvolume on Btrfs, so Core can limit and back up its usage,
// otherwise an ordinary directory. An existing object is left as it is.
func EnsureShareVolume(root, name string) error {
	if name == "" || len(name) > 255 || name == "." || name == ".." || name == "Home" || strings.ContainsAny(name, "/\x00") {
		return fmt.Errorf("invalid shared directory name")
	}
	parent, err := os.OpenFile(root, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer parent.Close()
	var st unix.Stat_t
	if err := unix.Fstatat(int(parent.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW); err == nil {
		if st.Mode&unix.S_IFMT != unix.S_IFDIR {
			return fmt.Errorf("shared directory path is not a directory")
		}
		return nil
	} else if !errors.Is(err, unix.ENOENT) {
		return err
	}
	btrfs, err := runtimequota.IsBtrfs(parent)
	if err != nil {
		return err
	}
	if btrfs {
		return runtimequota.CreatePlainSubvolume(parent, name)
	}
	if err := unix.Mkdirat(int(parent.Fd()), name, 0755); err != nil {
		return err
	}
	return parent.Sync()
}
