//go:build !linux

package hostsetup

import (
	"errors"
	"os"
	"syscall"
)

func filesystemOf(path string) (Filesystem, error) {
	if _, err := os.Stat(path); err != nil {
		return Filesystem{}, err
	}
	return Filesystem{Type: "other"}, errors.ErrUnsupported
}

func ownerUID(path string) int {
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid)
	}
	return -1
}
