//go:build linux

package fileaccess

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TEST_CASES: FILEACCESS-T-016
func TestRuntimeNativeMountedObjectAndKernelCredentials(t *testing.T) {
	base := os.Getenv("ANAS_FILEACCESS_APP_TEST_ROOT")
	if os.Geteuid() != 0 || base == "" {
		t.Skip("requires an explicitly selected disposable Linux VM")
	}
	for _, mode := range []string{"valid", "valid-readonly", "wrong-inode", "extra-group", "wrong-uid", "readonly-mismatch", "writable-root", "changed-acl"} {
		t.Run(mode, func(t *testing.T) {
			root, err := os.MkdirTemp(base, "runtime-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(root)
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRuntimeNativeChild$", "-test.v")
			cmd.Env = []string{"PATH=/bin:/usr/bin", "ANAS_FILEACCESS_NATIVE_MODE=" + mode, "ANAS_FILEACCESS_NATIVE_ROOT=" + root, "ANAS_FILEACCESS_HOST_CHECK=1"}
			cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: unix.CLONE_NEWNS, Pdeathsig: syscall.SIGKILL}
			output, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			input, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			var diagnostic bytes.Buffer
			cmd.Stderr = &diagnostic
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			lines := bufio.NewScanner(output)
			lines.Buffer(make([]byte, 4096), MaxJSONBytes+1024)
			observed, completed := false, false
			for lines.Scan() {
				line := lines.Text()
				if strings.HasPrefix(line, "HOST_FILE_BINDING:") {
					set, parseErr := ParseRuntimeSet([]byte(strings.TrimPrefix(line, "HOST_FILE_BINDING:")))
					if parseErr != nil {
						t.Error("invalid fixture binding", parseErr)
					} else {
						hostErr := VerifyProcess(ctx, cmd.Process.Pid, set.Bindings)
						valid := mode == "valid" || mode == "valid-readonly"
						if (hostErr == nil) != valid {
							t.Errorf("host process verification %s: %v", mode, hostErr)
						}
					}
					observed = true
					input.Close()
				}
				completed = completed || strings.Contains(line, "NATIVE_FILE_ACCESS_EXPECTATION_MET")
			}
			input.Close()
			if err := cmd.Wait(); err != nil || !observed || !completed {
				t.Fatalf("native observation %s: %v\n%s", mode, err, diagnostic.String())
			}
		})
	}
}

func TestRuntimeNativeChild(t *testing.T) {
	mode := os.Getenv("ANAS_FILEACCESS_NATIVE_MODE")
	if mode == "" {
		return
	}
	root := os.Getenv("ANAS_FILEACCESS_NATIVE_ROOT")
	fail := func(err error) { fmt.Fprintln(os.Stderr, "native fixture failure:", err); os.Exit(91) }
	if os.Geteuid() != 0 || !strings.HasPrefix(root, "/fixture/") {
		fail(ErrInvalid)
	}
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		fail(err)
	}
	guest, source := filepath.Join(root, "guest"), filepath.Join(root, "source")
	for _, path := range []string{guest, source, filepath.Join(guest, "downloads"), filepath.Join(guest, "proc")} {
		if err := os.Mkdir(path, 0755); err != nil {
			fail(err)
		}
	}
	if err := os.Chmod(source, 0700); err != nil {
		fail(err)
	}
	if err := os.Chown(source, 20001, 20000); err != nil {
		fail(err)
	}
	if err := unix.Mount(source, filepath.Join(guest, "downloads"), "", unix.MS_BIND, ""); err != nil {
		fail(err)
	}
	if err := unix.Mount("proc", filepath.Join(guest, "proc"), "proc", 0, ""); err != nil {
		fail(err)
	}
	file, err := os.Open(source)
	if err != nil {
		fail(err)
	}
	var st unix.Stat_t
	if err := unix.Fstat(int(file.Fd()), &st); err != nil {
		fail(err)
	}
	digest, err := runtimePermissionDigest(int(file.Fd()), st)
	file.Close()
	if err != nil {
		fail(err)
	}
	set, _, _ := runtimeFixture(t)
	set.Bindings[0].Result.Binding = &Binding{Source: source, ReadOnly: false, Device: uint64(st.Dev), Inode: st.Ino, ACLProfile: "posix_basic", ACLDigest: digest}
	if mode == "wrong-inode" {
		set.Bindings[0].Result.Binding.Inode++
	}
	if mode == "valid-readonly" {
		set.Bindings[0].Request.Spec.Access = "read_only"
		set.Bindings[0].Result.SpecDigest, _ = set.Bindings[0].Request.Spec.Digest()
		set.Bindings[0].Result.Binding.ReadOnly = true
	}
	if mode == "readonly-mismatch" || mode == "valid-readonly" {
		if err := unix.Mount("", filepath.Join(guest, "downloads"), "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, ""); err != nil {
			fail(err)
		}
	}
	if mode == "changed-acl" {
		if err := os.Chmod(source, 0750); err != nil {
			fail(err)
		}
	}
	if err := unix.Mount(guest, guest, "", unix.MS_BIND|unix.MS_REC, ""); err != nil {
		fail(err)
	}
	if mode != "writable-root" {
		if err := unix.Mount("", guest, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY, ""); err != nil {
			fail(err)
		}
	}
	if err := unix.Chroot(guest); err != nil {
		fail(err)
	}
	if err := os.Chdir("/"); err != nil {
		fail(err)
	}
	groups := []int{20002}
	if mode == "extra-group" {
		groups = append(groups, 40004)
	}
	if err := syscall.Setgroups(groups); err != nil {
		fail(err)
	}
	if err := syscall.Setgid(20000); err != nil {
		fail(err)
	}
	uid := 20001
	if mode == "wrong-uid" {
		uid = 20003
	}
	if err := syscall.Setuid(uid); err != nil {
		fail(err)
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		fail(err)
	}
	err = VerifySelf(context.Background(), set.Bindings)
	if (err == nil) != (mode == "valid" || mode == "valid-readonly") {
		body, _ := json.Marshal(set)
		fail(fmt.Errorf("mode %s yielded %v, expected valid only: %s", mode, err, body))
	}
	if os.Getenv("ANAS_FILEACCESS_HOST_CHECK") == "1" {
		body, _ := json.Marshal(set)
		fmt.Println("HOST_FILE_BINDING:" + string(body))
		var acknowledgement [1]byte
		_, _ = os.Stdin.Read(acknowledgement[:])
	}
	if mode == "valid" {
		if err := os.WriteFile("/downloads/own-result", []byte("actual user write"), 0600); err != nil {
			fail(err)
		}
	}
	if mode == "valid-readonly" {
		if err := os.WriteFile("/downloads/not-allowed", []byte("must fail"), 0600); !errors.Is(err, syscall.EROFS) {
			fail(fmt.Errorf("read-only mount allowed write or failed for wrong reason: %v", err))
		}
	}
	fmt.Println("NATIVE_FILE_ACCESS_EXPECTATION_MET", mode)
	os.Exit(0)
}
