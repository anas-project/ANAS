//go:build unix

package dms

import (
	"fmt"
	"os"
	"syscall"

	"github.com/anas-project/ANAS/internal/securefs"
	"golang.org/x/sys/unix"
)

func validateOutboundObservationLogInfo(info os.FileInfo) (string, error) {
	if info == nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 0 || info.Mode().Perm() != 0600 && info.Mode().Perm() != 0640 && info.Mode().Perm() != 0644 || securefs.ValidateCurrentOwner(info, "native log") != nil || securefs.ValidateSingleLink(info, "native log") != nil {
		return "", ErrUnavailable
	}
	state, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", ErrUnavailable
	}
	return fmt.Sprintf("%d:%d", state.Dev, state.Ino), nil
}

func openOutboundObservationLog(path string) (*os.File, string, int64, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, "", 0, ErrUnavailable
	}
	identity, err := validateOutboundObservationLogInfo(before)
	if err != nil {
		return nil, "", 0, err
	}
	// O_NOFOLLOW rejects a replaced final symlink; O_NONBLOCK avoids hanging
	// on a raced FIFO/device before descriptor type and identity validation.
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, "", 0, ErrUnavailable
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		_ = unix.Close(fd)
		return nil, "", 0, ErrUnavailable
	}
	opened, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, "", 0, ErrUnavailable
	}
	openedID, err := validateOutboundObservationLogInfo(opened)
	if err != nil || openedID != identity || !os.SameFile(before, opened) || verifyOutboundObservationLog(file, path, identity, opened.Size()) != nil {
		_ = file.Close()
		return nil, "", 0, ErrUnavailable
	}
	return file, identity, opened.Size(), nil
}

func verifyOutboundObservationLog(file *os.File, path, identity string, minimumSize int64) error {
	opened, err := file.Stat()
	if err != nil {
		return ErrUnavailable
	}
	openedID, err := validateOutboundObservationLogInfo(opened)
	current, pathErr := os.Lstat(path)
	if err != nil || pathErr != nil || openedID != identity || opened.Size() < minimumSize {
		return ErrUnavailable
	}
	currentID, err := validateOutboundObservationLogInfo(current)
	if err != nil || currentID != identity || !os.SameFile(opened, current) || current.Size() < minimumSize {
		return ErrUnavailable
	}
	return nil
}
