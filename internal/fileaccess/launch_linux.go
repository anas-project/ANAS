//go:build linux

package fileaccess

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

const RuntimeConfigurationPath = "/run/anas/file-access/runtime-binding.json"

// LoadRuntimeConfiguration only accepts the root-owned, non-writable receipt
// written by the one-shot preparation helper. It does not accept an env path.
func LoadRuntimeConfiguration() (RuntimeSet, error) {
	return ReadRuntimeConfiguration(RuntimeConfigurationPath)
}

// ReadRuntimeConfiguration grants nothing. Callers also match deployment,
// consumer, service and actor before using fields from this protected receipt.
func ReadRuntimeConfiguration(name string) (RuntimeSet, error) {
	if !validPath(name) {
		return RuntimeSet{}, ErrInvalid
	}
	root, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return RuntimeSet{}, ErrUnverified
	}
	defer unix.Close(root)
	return readRuntimeAt(root, strings.TrimPrefix(name, "/"), 0)
}

func readRuntimeAt(root int, name string, extra uint64) (RuntimeSet, error) {
	fd, err := unix.Openat2(root, name, &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | extra})
	if err != nil {
		return RuntimeSet{}, ErrUnverified
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Uid != 0 || st.Gid != 0 || st.Nlink != 1 || st.Mode&0022 != 0 || st.Size <= 0 || st.Size > MaxJSONBytes {
		return RuntimeSet{}, ErrUnverified
	}
	body, err := io.ReadAll(io.LimitReader(file, MaxJSONBytes+1))
	if err != nil {
		return RuntimeSet{}, ErrUnverified
	}
	set, err := ParseRuntimeSet(body)
	if err != nil {
		return RuntimeSet{}, err
	}
	if err := checkApplicationACL(file, applicationACL(6, map[uint32]uint16{set.ControllerUID: 4, set.Bindings[0].Result.Identity.UID: 4}), nil); err != nil {
		return RuntimeSet{}, err
	}
	return set, nil
}

// LaunchVerified keeps PID 1 while entering an existing trusted guard or
// application. The consumer cannot execute until after the kernel-mounted
// object and process identity have been verified. It never drops a failed
// proof to a plain exec and never searches PATH for an executable.
func LaunchVerified(ctx context.Context, args []string) error {
	if ctx == nil || len(args) == 0 || !validPath(args[0]) {
		return ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Root ownership and a read-only ACL do not prove the configuration mount
	// is read-only. Verify the actual mount before executing any payload, even
	// for Consumers that do not use the separate host-resource startup guard.
	mounts, err := readRuntimeProc("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	readOnly, err := exactMountReadOnly(mounts, "/run/anas/file-access")
	if err != nil || !readOnly {
		return fmt.Errorf("%w: application configuration requires an exact read-only mount", ErrUnverified)
	}
	set, err := LoadRuntimeConfiguration()
	if err != nil {
		return err
	}
	if err := VerifySelf(ctx, set.Bindings); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := unix.Exec(args[0], args, os.Environ()); err != nil {
		return fmt.Errorf("%w: verified payload could not be executed", ErrUnverified)
	}
	return nil
}
