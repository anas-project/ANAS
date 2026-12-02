//go:build linux

package fileaccess

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// VerifySelf closes the bind-source check/use gap: the payload is still not
// running when the kernel-mounted object and actual process credentials are
// compared with the trusted preparation result. A pathname-only preflight is
// deliberately insufficient. The caller must keep the verified target mounted
// and must not have mount capabilities or writable runtime configuration.
func VerifySelf(ctx context.Context, bindings []RuntimeBinding) error {
	if ctx == nil || len(bindings) == 0 {
		return fmt.Errorf("%w: runtime file bindings are missing", ErrInvalid)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	status, err := readRuntimeProc("/proc/self/status")
	if err != nil {
		return err
	}
	process, err := parseProcessStatus(status)
	if err != nil {
		return err
	}
	process.Mapping.UIDMap, err = readRuntimeProc("/proc/self/uid_map")
	if err != nil {
		return err
	}
	process.Mapping.GIDMap, err = readRuntimeProc("/proc/self/gid_map")
	if err != nil {
		return err
	}
	mounts, err := readRuntimeProc("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	root, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("%w: container root is unavailable", ErrUnverified)
	}
	defer unix.Close(root)
	return verifyRuntimeView(ctx, process, mounts, root, bindings)
}

func verifyRuntimeView(ctx context.Context, process ProcessObservation, mounts string, root int, bindings []RuntimeBinding) error {
	rootReadOnly, err := exactMountReadOnly(mounts, "/")
	if err != nil || !rootReadOnly {
		return fmt.Errorf("%w: runtime root must be read-only", ErrUnverified)
	}
	seen := map[string]bool{}
	for _, binding := range bindings {
		if binding.Validate() != nil || seen[binding.Request.Spec.Target] {
			return fmt.Errorf("%w: invalid or repeated runtime target", ErrInvalid)
		}
		target := binding.Request.Spec.Target
		seen[target] = true
		readOnly, err := exactMountReadOnly(mounts, target)
		if err != nil {
			return err
		}
		fd, err := unix.Openat2(root, strings.TrimPrefix(target, "/"), &unix.OpenHow{
			Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW,
			Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS,
		})
		if err != nil {
			return fmt.Errorf("%w: runtime target cannot be opened safely", ErrUnverified)
		}
		var st unix.Stat_t
		err = unix.Fstat(fd, &st)
		if err != nil {
			_ = unix.Close(fd)
			return fmt.Errorf("%w: mounted object cannot be inspected", ErrUnverified)
		}
		if !matchesPreparedDirectoryProfile(binding, st) {
			_ = unix.Close(fd)
			return fmt.Errorf("%w: mounted directory profile is unsupported", ErrUnverified)
		}
		digest, aclErr := runtimePermissionDigest(fd, st)
		_ = unix.Close(fd)
		if aclErr != nil || digest != binding.Result.Binding.ACLDigest {
			return fmt.Errorf("%w: mounted directory permissions changed", ErrUnverified)
		}
		if err := binding.VerifyObserved(process, MountObservation{Target: target, Device: uint64(st.Dev), Inode: st.Ino, ReadOnly: readOnly}); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	return nil
}

func readRuntimeProc(name string) (string, error) {
	file, err := os.Open(name)
	if err != nil {
		return "", fmt.Errorf("%w: runtime procfs observation is unavailable", ErrUnverified)
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || len(body) == 0 || len(body) > 1<<20 {
		return "", fmt.Errorf("%w: runtime procfs observation is incomplete", ErrUnverified)
	}
	return string(body), nil
}

func parseProcessStatus(body string) (ProcessObservation, error) {
	var result ProcessObservation
	seen := map[string]bool{}
	for _, line := range strings.Split(body, "\n") {
		name, raw, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if name != "Uid" && name != "Gid" && name != "Groups" && name != "NoNewPrivs" && name != "CapInh" && name != "CapPrm" && name != "CapEff" && name != "CapAmb" {
			continue
		}
		if seen[name] {
			return result, fmt.Errorf("%w: repeated process status field", ErrUnverified)
		}
		seen[name] = true
		parts := strings.Fields(raw)
		switch name {
		case "Uid", "Gid", "Groups":
			if (name != "Groups" && len(parts) != 4) || len(parts) > 65536 {
				return result, fmt.Errorf("%w: invalid process credential field", ErrUnverified)
			}
			for index, part := range parts {
				value, err := strconv.ParseUint(part, 10, 32)
				if err != nil {
					return result, fmt.Errorf("%w: invalid process credential value", ErrUnverified)
				}
				switch name {
				case "Uid":
					result.UIDs[index] = uint32(value)
				case "Gid":
					result.GIDs[index] = uint32(value)
				case "Groups":
					result.Groups = append(result.Groups, uint32(value))
				}
			}
		case "NoNewPrivs":
			if len(parts) != 1 || (parts[0] != "0" && parts[0] != "1") {
				return result, fmt.Errorf("%w: invalid privilege state", ErrUnverified)
			}
			result.NoNewPrivileges = parts[0] == "1"
		default:
			if len(parts) != 1 {
				return result, ErrUnverified
			}
			value, err := strconv.ParseUint(parts[0], 16, 64)
			if err != nil {
				return result, ErrUnverified
			}
			for index, key := range []string{"CapInh", "CapPrm", "CapEff", "CapAmb"} {
				if key == name {
					result.Capabilities[index] = value
				}
			}
		}
	}
	if len(seen) != 8 {
		return result, fmt.Errorf("%w: incomplete process status", ErrUnverified)
	}
	return result, nil
}

func exactMountReadOnly(body, target string) (bool, error) {
	found, readonly := false, false
	scanner := bufio.NewScanner(strings.NewReader(body))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	decode := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			return false, fmt.Errorf("%w: malformed mount observation", ErrUnverified)
		}
		point := decode.Replace(fields[4])
		if target != "/" && strings.HasPrefix(point, target+"/") {
			return false, fmt.Errorf("%w: nested file mount is unsupported", ErrUnverified)
		}
		if point != target {
			continue
		}
		separator := -1
		for index, field := range fields[6:] {
			if field == "-" {
				separator = index + 6
				break
			}
		}
		if separator < 6 || len(fields) != separator+4 {
			return false, ErrUnverified
		}
		if found {
			return false, fmt.Errorf("%w: stacked runtime mounts", ErrUnverified)
		}
		found = true
		options := strings.Split(fields[5], ",")
		ro, rw := false, false
		for _, option := range options {
			ro = ro || option == "ro"
			rw = rw || option == "rw"
		}
		if ro == rw {
			return false, fmt.Errorf("%w: ambiguous mount options", ErrUnverified)
		}
		readonly = ro
	}
	if scanner.Err() != nil || !found {
		return false, fmt.Errorf("%w: exact file mount is missing", ErrUnverified)
	}
	return readonly, nil
}

// Match the Provider's canonical permission digest on the actual mounted fd.
// This is a narrow private-directory profile, not a general Windows ACL parser.
func runtimePermissionDigest(fd int, before unix.Stat_t) (string, error) {
	for _, name := range []string{"security.NTACL", "user.NTACL", "user.SAMBA_PAI"} {
		_, err := unix.Fgetxattr(fd, name, nil)
		if !errors.Is(err, unix.ENODATA) {
			return "", ErrUnverified
		}
	}
	size, err := unix.Flistxattr(fd, nil)
	if err != nil || size < 0 || size > MaxJSONBytes {
		return "", ErrUnverified
	}
	names := make([]byte, size)
	if size != 0 {
		if count, err := unix.Flistxattr(fd, names); err != nil || count != size || names[size-1] != 0 {
			return "", ErrUnverified
		}
	}
	for _, name := range strings.Split(string(names), "\x00") {
		if name == "" || name == "system.posix_acl_access" || name == "system.posix_acl_default" {
			continue
		}
		lower := strings.ToLower(name)
		if strings.Contains(lower, "acl") || strings.Contains(lower, "samba") {
			return "", ErrUnverified
		}
	}
	read := func(name string) ([]byte, error) {
		size, err := unix.Fgetxattr(fd, name, nil)
		if errors.Is(err, unix.ENODATA) {
			return nil, nil
		}
		if err != nil || size <= 0 || size > MaxJSONBytes {
			return nil, ErrUnverified
		}
		value := make([]byte, size)
		if count, err := unix.Fgetxattr(fd, name, value); err != nil || count != size {
			return nil, ErrUnverified
		}
		return value, nil
	}
	accessACL, err := read("system.posix_acl_access")
	if err != nil {
		return "", err
	}
	defaultACL, err := read("system.posix_acl_default")
	if err != nil {
		return "", err
	}
	var after unix.Stat_t
	if unix.Fstat(fd, &after) != nil || before.Dev != after.Dev || before.Ino != after.Ino || before.Uid != after.Uid || before.Gid != after.Gid || before.Mode != after.Mode || before.Ctim != after.Ctim {
		return "", ErrUnverified
	}
	body, err := json.Marshal(struct {
		UID        uint32 `json:"uid"`
		GID        uint32 `json:"gid"`
		Mode       uint32 `json:"mode"`
		AccessACL  []byte `json:"access_acl"`
		DefaultACL []byte `json:"default_acl"`
	}{before.Uid, before.Gid, before.Mode & 07777, accessACL, defaultACL})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(body)), nil
}
