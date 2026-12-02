//go:build linux

package runtimeguard

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TEST_CASES: FILEACCESS-T-017
func TestGuardNativeDistinctObserverCannotReleaseOrRevoke(t *testing.T) {
	if os.Getenv("ANAS_FILEACCESS_APP_TEST_ROOT") == "" || os.Geteuid() != 0 {
		t.Skip("explicit disposable Linux VM required")
	}
	base, err := os.MkdirTemp("/tmp", "anas-observer-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	if os.Chmod(base, 0711) != nil {
		t.Fatal("fixture parent")
	}
	ipc, downloads := filepath.Join(base, "ipc"), filepath.Join(base, "downloads")
	for _, dir := range []string{ipc, downloads} {
		if os.Mkdir(dir, 0700) != nil || os.Chown(dir, 20001, 20000) != nil {
			t.Fatal("fixture identities")
		}
	}
	// Independent fixture ACL: owner rwx, named controller rwx, no owning
	// group or world access. Production AllowSocketController sets the socket.
	acl := make([]byte, 4)
	binary.LittleEndian.PutUint32(acl, 2)
	for _, entry := range [][3]uint32{{1, 7, ^uint32(0)}, {2, 7, 1000}, {4, 0, ^uint32(0)}, {16, 7, ^uint32(0)}, {32, 0, ^uint32(0)}} {
		var raw [8]byte
		binary.LittleEndian.PutUint16(raw[:2], uint16(entry[0]))
		binary.LittleEndian.PutUint16(raw[2:4], uint16(entry[1]))
		binary.LittleEndian.PutUint32(raw[4:], entry[2])
		acl = append(acl, raw[:]...)
	}
	if unix.Setxattr(ipc, "system.posix_acl_access", acl, 0) != nil {
		t.Fatal("fixture controller ACL")
	}
	server := exec.Command(os.Args[0], "-test.run=^TestGuardNativeObserverServer$")
	server.Env = []string{"ANAS_OBSERVER_SERVER=" + base}
	server.SysProcAttr = &syscall.SysProcAttr{Cloneflags: unix.CLONE_NEWPID, Credential: &syscall.Credential{Uid: 20001, Gid: 20000, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Process.Kill(); _ = server.Wait() }()
	socket := filepath.Join(ipc, "guard.sock")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		if _, err := Exchange(ctx, socket, server.Process.Pid, 20001, Request{}); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("protected guard socket did not become ready")
		}
		time.Sleep(15 * time.Millisecond)
	}
	for _, role := range []struct {
		name     string
		uid, gid uint32
	}{{"controller", 1000, 1000}, {"foreign", 30001, 30000}} {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestGuardNativeObserverClient$")
		cmd.Env = []string{"ANAS_OBSERVER_SOCKET=" + socket, "ANAS_OBSERVER_PID=" + strconv.Itoa(server.Process.Pid), "ANAS_OBSERVER_ROLE=" + role.name}
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: role.uid, Gid: role.gid, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
		body, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(body), "GUARD_OBSERVER_VERIFIED") {
			t.Fatalf("observer %s: %v\n%s", role.name, err, body)
		}
	}
}

func TestGuardNativeObserverServer(t *testing.T) {
	base := os.Getenv("ANAS_OBSERVER_SERVER")
	if base == "" {
		return
	}
	if os.Getpid() != 1 || !strings.HasPrefix(base, "/tmp/anas-observer-") {
		os.Exit(91)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := RunWithObserver(ctx, filepath.Join(base, "ipc/guard.sock"), filepath.Join(base, "downloads"), "/bin/busybox", []string{"sleep", "30"}, 1000); err != nil {
		os.Exit(92)
	}
	os.Exit(0)
}

func TestGuardNativeObserverClient(t *testing.T) {
	role := os.Getenv("ANAS_OBSERVER_ROLE")
	if role == "" {
		return
	}
	pid, err := strconv.Atoi(os.Getenv("ANAS_OBSERVER_PID"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	socket := os.Getenv("ANAS_OBSERVER_SOCKET")
	status, err := ReadStatus(ctx, socket, 20001)
	if role == "foreign" {
		if err == nil {
			t.Fatal("foreign UID read another engine's guard")
		}
	} else {
		if err != nil || status.Nonce == "" || status.Released {
			t.Fatal("controller could not read a waiting engine", err)
		}
		if _, err := ReadStatus(ctx, socket, 1000); err == nil {
			t.Fatal("controller accepted its own UID as the engine")
		}
		for _, request := range []Request{
			{Nonce: status.Nonce, Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64), Release: true},
			{Nonce: status.Nonce, Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64), Revoke: true},
		} {
			if _, err := Exchange(ctx, socket, pid, 20001, request); err == nil {
				t.Fatal("non-root observer acquired privileged guard authority")
			}
		}
	}
	fmt.Println("GUARD_OBSERVER_VERIFIED", role)
}
