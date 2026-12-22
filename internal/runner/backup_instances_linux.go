package runner

import (
	"context"

	"github.com/anas-project/ANAS/internal/userinstance"
	"golang.org/x/sys/unix"
)

// Local copy and subvolume restore bypass hostd's staged copy.
func rebindBackupInstances(workspace string) error {
	fd, err := unix.Openat2(unix.AT_FDCWD, dataDir(workspace), &unix.OpenHow{Flags: unix.O_CLOEXEC | unix.O_RDONLY | unix.O_DIRECTORY, Resolve: unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	return userinstance.RebindRestoredApplications(context.Background(), fd)
}
