//go:build linux

package fileaccess

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func applicationLinuxFixture(t *testing.T) (ApplicationPlan, [3]string) {
	t.Helper()
	base := os.Getenv("ANAS_FILEACCESS_APP_TEST_ROOT")
	if os.Geteuid() != 0 || base == "" {
		t.Skip("requires explicitly selected disposable Linux fixture root")
	}
	var info unix.Stat_t
	if unix.Lstat(base, &info) != nil || info.Uid != 0 || info.Mode&unix.S_IFMT != unix.S_IFDIR || info.Mode&07777 != 0700 {
		t.Fatal("unsafe Linux application test root")
	}
	root, err := os.MkdirTemp(base, "app-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	plan := applicationFixture(t)
	roots := [3]string{}
	objects := []*ObjectReference{&plan.State, &plan.Config, &plan.IPC}
	for index, name := range []string{"state", "config", "ipc"} {
		roots[index] = filepath.Join(root, name)
		if os.Mkdir(roots[index], 0700) != nil || os.Chown(roots[index], int(plan.Runtime.ControllerUID), int(plan.ControllerGID)) != nil {
			t.Fatal("create synthetic application root")
		}
		var st unix.Stat_t
		if unix.Lstat(roots[index], &st) != nil {
			t.Fatal("inspect synthetic application root")
		}
		*objects[index] = ObjectReference{Device: uint64(st.Dev), Inode: st.Ino}
	}
	return plan, roots
}

// TEST_CASES: FILEACCESS-T-017
func TestApplicationLinuxActualDistinctUIDPermissions(t *testing.T) {
	plan, roots := applicationLinuxFixture(t)
	if err := prepareApplicationAt(context.Background(), plan, roots); err != nil {
		t.Fatal(err)
	}
	stateFile := filepath.Join(roots[0], "engine-state")
	if os.WriteFile(stateFile, []byte("task state"), 0600) != nil || os.Chown(stateFile, 20001, 20000) != nil {
		t.Fatal("state fixture")
	}
	for _, role := range []struct {
		name     string
		uid, gid uint32
	}{{"engine", 20001, 20000}, {"controller", 1000, 1000}, {"foreign", 30001, 30000}} {
		t.Run(role.name, func(t *testing.T) {
			var files []*os.File
			for _, path := range roots {
				f, err := os.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				files = append(files, f)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestApplicationLinuxCredentialChild$")
			cmd.Env = []string{"ANAS_APPLICATION_CREDENTIAL_ROLE=" + role.name}
			cmd.ExtraFiles = files
			cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: role.uid, Gid: role.gid, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
			out, err := cmd.CombinedOutput()
			if err != nil || !bytes.Contains(out, []byte("APPLICATION_DAC_VERIFIED")) {
				t.Fatalf("actual uid permissions %s: %v\n%s", role.name, err, out)
			}
		})
	}
}

func TestApplicationLinuxCredentialChild(t *testing.T) {
	role := os.Getenv("ANAS_APPLICATION_CREDENTIAL_ROLE")
	if role == "" {
		return
	}
	check := func(fd int, name string, flags int, want bool) {
		opened, err := unix.Openat(fd, name, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
		if opened >= 0 {
			_ = unix.Close(opened)
		}
		if (err == nil) != want {
			fmt.Fprintln(os.Stderr, "unexpected access", role, name, flags, err)
			os.Exit(92)
		}
	}
	check(3, "engine-state", unix.O_RDONLY, role == "engine")
	check(3, "engine-state", unix.O_WRONLY, role == "engine")
	check(4, "config.json", unix.O_RDONLY, role != "foreign")
	check(4, "config.json", unix.O_WRONLY, false)
	check(4, applicationRecordName, unix.O_RDONLY, false)
	if role == "engine" {
		// Use the owner process, including its real umask and Go socket creation.
		// A named controller ACL is reapplied after the guard's deliberate chmod.
		old := unix.Umask(0077)
		defer unix.Umask(old)
		path := "/proc/self/fd/5/guard.sock"
		listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(93)
		}
		defer listener.Close()
		if os.Chmod(path, 0600) != nil {
			os.Exit(94)
		}
		// Descriptor aliases intentionally cannot be accepted by the public
		// no-symlink helper. Verify the kernel ACL operation on this fixture fd.
		acl := applicationACL(6, map[uint32]uint16{1000: 6})
		if unix.Lsetxattr(path, "system.posix_acl_access", acl, 0) != nil {
			os.Exit(95)
		}
		got := make([]byte, len(acl))
		if n, err := unix.Lgetxattr(path, "system.posix_acl_access", got); err != nil || n != len(acl) || !bytes.Equal(got, acl) {
			os.Exit(96)
		}
	}
	fmt.Println("APPLICATION_DAC_VERIFIED", role)
	os.Exit(0)
}

// TEST_CASES: FILEACCESS-T-017
func TestApplicationLinuxExactDirectoriesAndIdempotency(t *testing.T) {
	plan, roots := applicationLinuxFixture(t)
	if err := prepareApplicationAt(context.Background(), plan, roots); err != nil {
		t.Fatal(err)
	}
	for index, name := range roots {
		var st unix.Stat_t
		if unix.Lstat(name, &st) != nil {
			t.Fatal("prepared directory unavailable")
		}
		uid := plan.Runtime.Bindings[0].Result.Identity.UID
		mode := uint32(0700)
		if index == 1 {
			uid, mode = 0, 0750
		}
		if index == 2 {
			mode = 0770
		}
		if st.Uid != uid || st.Mode&07777 != mode {
			t.Fatalf("wrong object identity or mode: %d %+v", index, st)
		}
	}
	if body, err := os.ReadFile(filepath.Join(roots[1], "config.json")); err != nil || string(body) != string(plan.Files["config.json"]) {
		t.Fatal("configuration not written accurately", err)
	}
	if err := os.WriteFile(filepath.Join(roots[0], "retain"), []byte("progress"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := prepareApplicationAt(context.Background(), plan, roots); err != nil {
		t.Fatal("idempotent preparation failed", err)
	}
	if body, err := os.ReadFile(filepath.Join(roots[0], "retain")); err != nil || string(body) != "progress" {
		t.Fatal("existing application content changed")
	}
}

// TEST_CASES: FILEACCESS-T-017
func TestApplicationLinuxRejectsUnknownAssetsAndReplacedObjects(t *testing.T) {
	for _, mode := range []string{"nonempty", "symlink", "wrong-inode", "wrong-controller", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			plan, roots := applicationLinuxFixture(t)
			ctx := context.Background()
			switch mode {
			case "nonempty":
				if os.WriteFile(filepath.Join(roots[0], "unknown"), []byte("do not adopt"), 0600) != nil {
					t.Fatal("fixture")
				}
			case "symlink":
				original := roots[0] + "-original"
				if os.Rename(roots[0], original) != nil || os.Symlink(original, roots[0]) != nil {
					t.Fatal("fixture")
				}
			case "wrong-inode":
				plan.State.Inode++
			case "wrong-controller":
				plan.Runtime.ControllerUID++
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if err := prepareApplicationAt(ctx, plan, roots); err == nil {
				t.Fatal("unsafe preparation accepted")
			}
			if _, err := os.Stat(filepath.Join(roots[1], "runtime-binding.json")); !os.IsNotExist(err) {
				t.Fatal("failed preparation published runtime configuration")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-017
func TestApplicationLinuxRecreatesOnlyEmptyTransientIPC(t *testing.T) {
	plan, roots := applicationLinuxFixture(t)
	if err := prepareApplicationAt(context.Background(), plan, roots); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roots[0], "retained"), []byte("task progress"), 0600); err != nil {
		t.Fatal(err)
	}
	if os.Rename(roots[2], roots[2]+"-old") != nil || os.Mkdir(roots[2], 0700) != nil || os.Chown(roots[2], int(plan.Runtime.ControllerUID), int(plan.ControllerGID)) != nil {
		t.Fatal("fresh IPC fixture")
	}
	var st unix.Stat_t
	if unix.Lstat(roots[2], &st) != nil {
		t.Fatal("IPC object")
	}
	plan.IPC = ObjectReference{Device: uint64(st.Dev), Inode: st.Ino}
	if err := prepareApplicationAt(context.Background(), plan, roots); err != nil {
		t.Fatal("stopped IPC regeneration failed", err)
	}
	if body, err := os.ReadFile(filepath.Join(roots[0], "retained")); err != nil || string(body) != "task progress" {
		t.Fatal("state changed during IPC-only replacement")
	}
	if err := prepareApplicationAt(context.Background(), plan, roots); err != nil {
		t.Fatal("recreated IPC not idempotent", err)
	}
}

// TEST_CASES: FILEACCESS-T-017
func TestRestoredApplicationRequiresRecordedOwnerAndPermissions(t *testing.T) {
	plan, roots := applicationLinuxFixture(t)
	if err := prepareApplicationAt(t.Context(), plan, roots); err != nil {
		t.Fatal(err)
	}
	state, err := os.Open(roots[0])
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()
	config, err := os.Open(roots[1])
	if err != nil {
		t.Fatal(err)
	}
	defer config.Close()
	record, ok, err := readApplicationRecord(config)
	if err != nil || !ok {
		t.Fatal("missing ownership record")
	}
	record.Config.Inode += 100
	record.State.Inode += 200
	if err := replaceApplicationFile(config, applicationRecordName, encode(t, record), nil); err != nil {
		t.Fatal(err)
	}
	rebind := func(anchor string) error {
		return RebindRestoredApplication(state, config, plan.Runtime.Consumer, plan.Instance, anchor, plan.Runtime.ControllerUID)
	}
	if prepareApplicationAt(t.Context(), plan, roots) == nil || rebind("another-owner") == nil {
		t.Fatal("accepted stale objects or wrong owner")
	}
	if state.Chmod(0755) != nil || rebind(record.Anchor) == nil || state.Chmod(0700) != nil {
		t.Fatal("accepted changed state permissions")
	}
	if got, _, err := readApplicationRecord(config); err != nil || got != record {
		t.Fatal("failed validation rewrote ownership")
	}
	for i := 0; i < 2; i++ {
		if err := rebind(record.Anchor); err != nil {
			t.Fatal(err)
		}
	}
	if err := prepareApplicationAt(t.Context(), plan, roots); err != nil {
		t.Fatal(err)
	}
}
