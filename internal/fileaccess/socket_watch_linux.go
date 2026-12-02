//go:build linux

package fileaccess

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// WatchSocketController installs an inode-bound inotify watch before the
// payload starts. Socket creation/recreation and chmod trigger the exact
// named-controller ACL; it never scans users or polls permissions. A lost
// watch, overflow or invalid replacement is an error: the caller must cancel
// the payload's existing guard. This runs as the non-root socket owner.
func WatchSocketController(ctx context.Context, name string, controller uint32) (<-chan error, error) {
	if ctx == nil || ctx.Err() != nil || !validPath(name) || os.Geteuid() == 0 || !validID(controller) || controller == uint32(os.Geteuid()) {
		return nil, ErrInvalid
	}
	parent, base := filepath.Dir(name), filepath.Base(name)
	if parent == "/" || !applicationFileName.MatchString(base) {
		return nil, ErrInvalid
	}
	root, err := unix.Open("/", unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrUnverified
	}
	defer unix.Close(root)
	directory, err := unix.Openat2(root, strings.TrimPrefix(parent, "/"), &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return nil, ErrUnverified
	}
	defer unix.Close(directory)
	var st unix.Stat_t
	if unix.Fstat(directory, &st) != nil || st.Uid != uint32(os.Geteuid()) {
		return nil, ErrUnverified
	}
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, ErrUnverified
	}
	events := os.NewFile(uintptr(fd), "file access socket events")
	watch, err := unix.InotifyAddWatch(fd, "/proc/self/fd/"+strconv.Itoa(directory), unix.IN_CREATE|unix.IN_MOVED_TO|unix.IN_ATTRIB|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_UNMOUNT)
	if err != nil {
		events.Close()
		return nil, ErrUnverified
	}
	ensure := func() error {
		if _, err := os.Lstat(name); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return ErrUnverified
		}
		return AllowSocketController(name, controller)
	}
	if err := ensure(); err != nil {
		events.Close()
		return nil, err
	}
	done := make(chan error, 1)
	go func() {
		defer close(done)
		defer events.Close()
		stop := context.AfterFunc(ctx, func() { events.Close() })
		defer stop()
		buffer := make([]byte, 64<<10)
		for {
			n, err := events.Read(buffer)
			if err != nil {
				if ctx.Err() != nil {
					done <- ctx.Err()
				} else {
					done <- ErrUnverified
				}
				return
			}
			for offset := 0; offset < n; {
				if n-offset < unix.SizeofInotifyEvent {
					done <- ErrUnverified
					return
				}
				header := buffer[offset : offset+unix.SizeofInotifyEvent]
				wd := int(int32(binary.NativeEndian.Uint32(header[:4])))
				mask := binary.NativeEndian.Uint32(header[4:8])
				length := int(binary.NativeEndian.Uint32(header[12:16]))
				if length > n-offset-unix.SizeofInotifyEvent || mask&(unix.IN_Q_OVERFLOW|unix.IN_IGNORED|unix.IN_DELETE_SELF|unix.IN_MOVE_SELF|unix.IN_UNMOUNT) != 0 || wd != watch {
					done <- ErrUnverified
					return
				}
				eventName := strings.TrimRight(string(buffer[offset+unix.SizeofInotifyEvent:offset+unix.SizeofInotifyEvent+length]), "\x00")
				offset += unix.SizeofInotifyEvent + length
				if eventName == base {
					if err := ensure(); err != nil {
						done <- err
						return
					}
				}
			}
		}
	}()
	return done, nil
}
