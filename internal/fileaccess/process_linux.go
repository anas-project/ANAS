//go:build linux

package fileaccess

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// VerifyProcess is the host-side counterpart of VerifySelf. The PID is taken
// from the selected runtime container, never from an application request. A
// pidfd and an opened proc directory prevent PID reuse from changing the
// subject midway through the check. The kernel's proc root link is the only
// intentionally followed magic link; paths beneath that root cannot use one.
func VerifyProcess(ctx context.Context, pid int, bindings []RuntimeBinding) error {
	if ctx == nil || ctx.Err() != nil || pid <= 1 || len(bindings) == 0 || os.Geteuid() != 0 {
		return ErrUnverified
	}
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return ErrUnverified
	}
	defer unix.Close(pidfd)
	alive := func() bool {
		fds := []unix.PollFd{{Fd: int32(pidfd), Events: unix.POLLIN}}
		n, err := unix.Poll(fds, 0)
		return err == nil && n == 0 && ctx.Err() == nil
	}
	proc, err := unix.Open("/proc/"+strconv.Itoa(pid), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return ErrUnverified
	}
	defer unix.Close(proc)
	read := func(name string) (string, error) {
		fd, err := unix.Openat(proc, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return "", ErrUnverified
		}
		file := os.NewFile(uintptr(fd), name)
		defer file.Close()
		body, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
		if err != nil || len(body) == 0 || len(body) > 1<<20 {
			return "", ErrUnverified
		}
		return string(body), nil
	}
	status, err := read("status")
	if err != nil {
		return err
	}
	process, err := parseProcessStatus(status)
	if err != nil {
		return err
	}
	process.Mapping.UIDMap, err = read("uid_map")
	if err != nil {
		return err
	}
	process.Mapping.GIDMap, err = read("gid_map")
	if err != nil {
		return err
	}
	mounts, err := read("mountinfo")
	if err != nil {
		return err
	}
	root, err := unix.Openat(proc, "root", unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return ErrUnverified
	}
	defer unix.Close(root)
	if !alive() {
		return ErrUnverified
	}
	if err := verifyRuntimeView(ctx, process, mounts, root, bindings); err != nil {
		return err
	}
	// Credentials, namespace mappings and mounts must remain unchanged for the
	// observation window. No caller-controlled timer or cached proof substitutes.
	for name, before := range map[string]string{"status": status, "uid_map": process.Mapping.UIDMap, "gid_map": process.Mapping.GIDMap, "mountinfo": mounts} {
		after, err := read(name)
		if err != nil {
			return err
		}
		if name == "status" {
			observed, err := parseProcessStatus(after)
			if err != nil {
				return err
			}
			observed.Mapping = process.Mapping
			for _, binding := range bindings {
				object := binding.Result.Binding
				if binding.VerifyObserved(observed, MountObservation{Target: binding.Request.Spec.Target, Device: object.Device, Inode: object.Inode, ReadOnly: object.ReadOnly}) != nil {
					return ErrUnverified
				}
			}
		} else if after != before {
			return fmt.Errorf("%w: runtime observation changed", ErrUnverified)
		}
	}
	if !alive() {
		return ErrUnverified
	}
	return nil
}
