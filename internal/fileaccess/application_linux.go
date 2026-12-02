//go:build linux

package fileaccess

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const applicationRecordName = ".anas-file-access.json"

type applicationRecord struct {
	Version       int             `json:"version"`
	Consumer      string          `json:"consumer"`
	Instance      string          `json:"instance"`
	Anchor        string          `json:"anchor"`
	Authority     string          `json:"authority"`
	Principal     string          `json:"principal"`
	UID           uint32          `json:"uid"`
	GID           uint32          `json:"gid"`
	ControllerUID uint32          `json:"controller_uid"`
	ControllerGID uint32          `json:"controller_gid"`
	State         ObjectReference `json:"state"`
	Config        ObjectReference `json:"config"`
	IPC           ObjectReference `json:"ipc"`
	Phase         string          `json:"phase"`
}

// PrepareApplication only operates on three fixed mount roots. Root is used
// for these metadata changes, never for the application. Host mount selection
// and the observed inode triplet must be supplied by the trusted lifecycle.
func PrepareApplication(ctx context.Context, plan ApplicationPlan) error {
	return prepareApplicationAt(ctx, plan, [3]string{"/state", "/config", "/ipc"})
}

func prepareApplicationAt(ctx context.Context, plan ApplicationPlan, roots [3]string) error {
	if ctx == nil || plan.Validate() != nil || os.Geteuid() != 0 || os.Getegid() != 0 {
		return ErrInvalid
	}
	uidMap, err := readRuntimeProc("/proc/self/uid_map")
	if err != nil {
		return err
	}
	gidMap, err := readRuntimeProc("/proc/self/gid_map")
	if err != nil || (MappingObservation{UIDMap: uidMap, GIDMap: gidMap}).Validate() != nil {
		return ErrUnsupported
	}
	base, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return ErrUnverified
	}
	defer unix.Close(base)
	var directories [3]*os.File
	defer func() {
		for _, file := range directories {
			if file != nil {
				_ = file.Close()
			}
		}
	}()
	objects := [3]ObjectReference{plan.State, plan.Config, plan.IPC}
	for index, name := range roots {
		if !validPath(name) {
			return ErrInvalid
		}
		fd, err := unix.Openat2(base, strings.TrimPrefix(name, "/"), &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC | unix.O_NOFOLLOW, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS})
		if err != nil {
			return fmt.Errorf("%w: application mount unavailable", ErrUnverified)
		}
		directories[index] = os.NewFile(uintptr(fd), name)
		if applicationObject(fd) != objects[index] {
			return fmt.Errorf("%w: application mount was replaced", ErrUnverified)
		}
	}
	state, config, ipc := directories[0], directories[1], directories[2]
	// The flock is on the fixed configuration directory object itself, so no
	// writable-user lock pathname can be swapped beneath the privileged helper.
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err = unix.Flock(int(config.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, unix.EWOULDBLOCK) {
			return ErrUnverified
		}
		timer := time.NewTimer(20 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	defer unix.Flock(int(config.Fd()), unix.LOCK_UN)
	id := plan.Runtime.Bindings[0].Result.Identity
	want := applicationRecord{Version: 1, Consumer: plan.Runtime.Consumer, Instance: plan.Instance, Anchor: id.Anchor, Authority: id.Authority, Principal: id.Principal, UID: id.UID, GID: id.GID, ControllerUID: plan.Runtime.ControllerUID, ControllerGID: plan.ControllerGID, State: plan.State, Config: plan.Config, IPC: plan.IPC, Phase: "pending"}
	record, exists, err := readApplicationRecord(config)
	if err != nil {
		return err
	}
	if exists {
		compare := record
		compare.Phase = "pending"
		// IPC is transient. A stopped-instance lifecycle may replace that one
		// empty controller-owned object while retaining the same stable state,
		// config and account ownership. No user file or state is re-adopted.
		if record.Phase == "prepared" && record.IPC != want.IPC {
			compare.IPC = want.IPC
			if compare != want || !applicationDirectoryEmpty(ipc) || checkApplicationDirectory(ipc, plan.Runtime.ControllerUID, plan.ControllerGID, 0700, nil, nil) != nil {
				return fmt.Errorf("%w: replacement IPC object is not a fresh platform directory", ErrUnverified)
			}
			pending := want
			pending.Phase = "ipc_pending"
			body, _ := json.Marshal(pending)
			if err := replaceApplicationFile(config, applicationRecordName, body, nil); err != nil {
				return err
			}
			record = pending
		}
		compare = record
		compare.Phase = "pending"
		if compare != want || (record.Phase != "pending" && record.Phase != "prepared" && record.Phase != "ipc_pending") {
			return fmt.Errorf("%w: application ownership does not match", ErrUnverified)
		}
	} else {
		for _, file := range directories {
			var st unix.Stat_t
			if unix.Fstat(int(file.Fd()), &st) != nil || st.Uid != plan.Runtime.ControllerUID || st.Gid != plan.ControllerGID || st.Mode&07777 != 0700 || !applicationDirectoryEmpty(file) {
				return fmt.Errorf("%w: unclaimed application directory", ErrUnverified)
			}
			if err := checkApplicationACL(file, nil, nil); err != nil {
				return err
			}
		}
		body, _ := json.Marshal(want)
		if err := replaceApplicationFile(config, applicationRecordName, body, nil); err != nil {
			return err
		}
	}
	controller := plan.Runtime.ControllerUID
	configACL := applicationACL(7, map[uint32]uint16{controller: 5, id.UID: 5})
	ipcACL := applicationACL(7, map[uint32]uint16{controller: 7})
	if exists && (record.Phase == "prepared" || record.Phase == "ipc_pending") {
		if err := checkApplicationDirectory(state, id.UID, id.GID, 0700, nil, nil); err != nil {
			return err
		}
		if err := checkApplicationDirectory(config, 0, 0, 0750, configACL, nil); err != nil {
			return err
		}
		if record.Phase == "ipc_pending" {
			var st unix.Stat_t
			if unix.Fstat(int(ipc.Fd()), &st) != nil || (st.Uid != controller && st.Uid != id.UID) || st.Mode&0007 != 0 || !applicationDirectoryEmpty(ipc) {
				return ErrUnverified
			}
			if err := setApplicationDirectory(ipc, id.UID, id.GID, 0700, ipcACL, ipcACL); err != nil {
				return err
			}
		} else {
			if err := checkApplicationDirectory(ipc, id.UID, id.GID, 0770, ipcACL, ipcACL); err != nil {
				return err
			}
		}
	} else {
		// Only recorded, empty initial objects can be transferred. Never chown
		// existing task databases, tokens or stale IPC recursively during retries.
		if !applicationDirectoryEmpty(state) || !applicationDirectoryEmpty(ipc) {
			return ErrUnverified
		}
		for index, file := range directories {
			var st unix.Stat_t
			if unix.Fstat(int(file.Fd()), &st) != nil {
				return ErrUnverified
			}
			allowed := st.Uid == controller || (index == 1 && st.Uid == 0) || (index != 1 && st.Uid == id.UID)
			if !allowed || st.Mode&0007 != 0 {
				return ErrUnverified
			}
		}
		if err := setApplicationDirectory(state, id.UID, id.GID, 0700, nil, nil); err != nil {
			return err
		}
		if err := setApplicationDirectory(config, 0, 0, 0700, configACL, nil); err != nil {
			return err
		}
		if err := setApplicationDirectory(ipc, id.UID, id.GID, 0700, ipcACL, ipcACL); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	files := make(map[string][]byte, len(plan.Files)+1)
	for name, body := range plan.Files {
		files[name] = body
	}
	files["runtime-binding.json"], err = json.Marshal(plan.Runtime)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	fileACL := applicationACL(6, map[uint32]uint16{controller: 4, id.UID: 4})
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := replaceApplicationFile(config, name, files[name], fileACL); err != nil {
			return err
		}
	}
	want.Phase = "prepared"
	body, _ := json.Marshal(want)
	if err := replaceApplicationFile(config, applicationRecordName, body, nil); err != nil {
		return err
	}
	if err := checkApplicationDirectory(state, id.UID, id.GID, 0700, nil, nil); err != nil {
		return err
	}
	if err := checkApplicationDirectory(config, 0, 0, 0750, configACL, nil); err != nil {
		return err
	}
	if err := checkApplicationDirectory(ipc, id.UID, id.GID, 0770, ipcACL, ipcACL); err != nil {
		return err
	}
	for index, file := range directories {
		if applicationObject(int(file.Fd())) != objects[index] {
			return ErrUnverified
		}
	}
	return ctx.Err()
}

func applicationObject(fd int) ObjectReference {
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return ObjectReference{}
	}
	return ObjectReference{Device: uint64(st.Dev), Inode: st.Ino}
}

func applicationDirectoryEmpty(file *os.File) bool {
	fd, err := unix.Openat(int(file.Fd()), ".", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	reader := os.NewFile(uintptr(fd), "application-directory")
	defer reader.Close()
	names, err := reader.Readdirnames(1)
	return len(names) == 0 && errors.Is(err, io.EOF)
}

func readApplicationRecord(directory *os.File) (applicationRecord, bool, error) {
	var result applicationRecord
	fd, err := unix.Openat(int(directory.Fd()), applicationRecordName, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, unix.ENOENT) {
		return result, false, nil
	}
	if err != nil {
		return result, false, ErrUnverified
	}
	file := os.NewFile(uintptr(fd), applicationRecordName)
	defer file.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Uid != 0 || st.Gid != 0 || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || st.Mode&07777 != 0600 {
		return result, false, ErrUnverified
	}
	body, err := io.ReadAll(io.LimitReader(file, MaxJSONBytes+1))
	if err != nil || len(body) > MaxJSONBytes || json.Unmarshal(body, &result) != nil {
		return result, false, ErrUnverified
	}
	canonical, _ := json.Marshal(result)
	if !bytes.Equal(body, canonical) {
		return result, false, ErrUnverified
	}
	return result, true, nil
}

func applicationACL(owner uint16, users map[uint32]uint16) []byte {
	ids := make([]uint32, 0, len(users))
	for id := range users {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	value := make([]byte, 4)
	binary.LittleEndian.PutUint32(value, 2)
	appendEntry := func(tag, perm uint16, id uint32) {
		var entry [8]byte
		binary.LittleEndian.PutUint16(entry[:2], tag)
		binary.LittleEndian.PutUint16(entry[2:4], perm)
		binary.LittleEndian.PutUint32(entry[4:], id)
		value = append(value, entry[:]...)
	}
	appendEntry(1, owner, ^uint32(0))
	mask := uint16(0)
	for _, id := range ids {
		appendEntry(2, users[id], id)
		mask |= users[id]
	}
	appendEntry(4, 0, ^uint32(0))
	appendEntry(16, mask, ^uint32(0))
	appendEntry(32, 0, ^uint32(0))
	return value
}

func checkApplicationACL(file *os.File, access, defaults []byte) error {
	for _, item := range []struct {
		name string
		want []byte
	}{{"system.posix_acl_access", access}, {"system.posix_acl_default", defaults}} {
		size, err := unix.Fgetxattr(int(file.Fd()), item.name, nil)
		if errors.Is(err, unix.ENODATA) && item.want == nil {
			continue
		}
		if err != nil || size != len(item.want) || size == 0 {
			return ErrUnverified
		}
		got := make([]byte, size)
		n, err := unix.Fgetxattr(int(file.Fd()), item.name, got)
		if err != nil || n != size || !bytes.Equal(got, item.want) {
			return ErrUnverified
		}
	}
	return nil
}

func setApplicationDirectory(file *os.File, uid, gid, mode uint32, access, defaults []byte) error {
	if err := file.Chown(int(uid), int(gid)); err != nil {
		return ErrUnverified
	}
	if err := file.Chmod(os.FileMode(mode)); err != nil {
		return ErrUnverified
	}
	for _, item := range []struct {
		name  string
		value []byte
	}{{"system.posix_acl_access", access}, {"system.posix_acl_default", defaults}} {
		if item.value == nil {
			if err := unix.Fremovexattr(int(file.Fd()), item.name); err != nil && !errors.Is(err, unix.ENODATA) {
				return ErrUnverified
			}
		} else if err := unix.Fsetxattr(int(file.Fd()), item.name, item.value, 0); err != nil {
			return ErrUnverified
		}
	}
	return file.Sync()
}

func checkApplicationDirectory(file *os.File, uid, gid, mode uint32, access, defaults []byte) error {
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Uid != uid || st.Gid != gid || st.Mode&07777 != mode {
		return ErrUnverified
	}
	return checkApplicationACL(file, access, defaults)
}

func replaceApplicationFile(directory *os.File, name string, body, acl []byte) error {
	var old unix.Stat_t
	err := unix.Fstatat(int(directory.Fd()), name, &old, unix.AT_SYMLINK_NOFOLLOW)
	if err == nil && (old.Mode&unix.S_IFMT != unix.S_IFREG || old.Uid != 0 || old.Nlink != 1) {
		return ErrUnverified
	}
	if err != nil && !errors.Is(err, unix.ENOENT) {
		return ErrUnverified
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	temporary := ".prepare-" + hex.EncodeToString(random[:])
	fd, err := unix.Openat(int(directory.Fd()), temporary, unix.O_WRONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_CREAT|unix.O_EXCL, 0600)
	if err != nil {
		return ErrUnverified
	}
	file := os.NewFile(uintptr(fd), temporary)
	defer file.Close()
	defer unix.Unlinkat(int(directory.Fd()), temporary, 0)
	if file.Chmod(0600) != nil || file.Chown(0, 0) != nil {
		return ErrUnverified
	}
	if n, err := file.Write(body); err != nil || n != len(body) {
		return ErrUnverified
	}
	if acl != nil && unix.Fsetxattr(fd, "system.posix_acl_access", acl, 0) != nil {
		return ErrUnverified
	}
	if file.Sync() != nil || unix.Renameat(int(directory.Fd()), temporary, int(directory.Fd()), name) != nil || directory.Sync() != nil {
		return ErrUnverified
	}
	return nil
}

// AllowSocketController reapplies the exact controller ACL after a trusted
// listener creates/recreates its socket. It never changes a foreign-owned
// object, and grants no group/world access. It runs as the non-root engine.
func AllowSocketController(name string, controller uint32) error {
	if !validPath(name) || !validID(controller) || os.Geteuid() == 0 || controller == uint32(os.Geteuid()) {
		return ErrInvalid
	}
	index := strings.LastIndex(name, "/")
	directory := name[:index]
	base := name[index+1:]
	if directory == "" || !applicationFileName.MatchString(base) {
		return ErrInvalid
	}
	root, err := unix.Open("/", unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return ErrUnverified
	}
	defer unix.Close(root)
	fd, err := unix.Openat2(root, strings.TrimPrefix(directory, "/"), &unix.OpenHow{Flags: unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC, Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS})
	if err != nil {
		return ErrUnverified
	}
	defer unix.Close(fd)
	var before, after unix.Stat_t
	socket, err := unix.Openat(fd, base, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return ErrUnverified
	}
	defer unix.Close(socket)
	if unix.Fstat(socket, &before) != nil || before.Mode&unix.S_IFMT != unix.S_IFSOCK || before.Uid != uint32(os.Geteuid()) || before.Nlink != 1 {
		return ErrUnverified
	}
	// O_PATH pins the socket inode; following this kernel fd link cannot
	// change permissions on a newly substituted pathname or symlink target.
	anchored := "/proc/self/fd/" + strconv.Itoa(socket)
	want := applicationACL(6, map[uint32]uint16{controller: 6})
	got := make([]byte, len(want))
	n, readErr := unix.Getxattr(anchored, "system.posix_acl_access", got)
	if (readErr != nil || n != len(want) || !bytes.Equal(got, want)) && unix.Setxattr(anchored, "system.posix_acl_access", want, 0) != nil {
		return ErrUnverified
	}
	if unix.Fstatat(fd, base, &after, unix.AT_SYMLINK_NOFOLLOW) != nil || before.Ino != after.Ino || before.Dev != after.Dev || after.Uid != before.Uid {
		return ErrUnverified
	}
	return nil
}
