//go:build linux

// TEST_CASES: MAILMOD-T-109
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

const ingressBootstrapTestName = "TestIngressStorageBootstrapFormalCapabilities"

// This test never changes the parent process's capabilities, root or mount
// namespace. The owner guard is supplied only by the isolated runtime owner.
// Missing setup is NOT_EXECUTED, not evidence for or against the product.
func TestIngressStorageBootstrapFormalCapabilities(t *testing.T) {
	scopeRoot, guardPath, guardBytes := ingressBootstrapOwnedScope(t)
	var parentCaps [2]unix.CapUserData
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	if os.Geteuid() != 0 || unix.Capget(&header, &parentCaps[0]) != nil {
		t.Skip("NOT_EXECUTED: root capability setup unavailable")
	}
	if os.Getenv("MAIL_INGRESS_BOOTSTRAP_CHILD") == "1" {
		ingressBootstrapChild(t, scopeRoot)
		return
	}
	for _, capability := range []uint{unix.CAP_CHOWN, unix.CAP_DAC_OVERRIDE, unix.CAP_FOWNER, unix.CAP_SETUID, unix.CAP_SETGID, unix.CAP_SYS_ADMIN, unix.CAP_SYS_CHROOT} {
		if parentCaps[capability/32].Effective&(uint32(1)<<(capability%32)) == 0 {
			t.Skip("NOT_EXECUTED: isolated fixture capability setup unavailable")
		}
	}
	parentNS, err := os.Readlink("/proc/self/ns/mnt")
	if err != nil {
		t.Skip("NOT_EXECUTED: mount namespace identity unavailable")
	}
	root, err := os.MkdirTemp(scopeRoot, "ingress-bootstrap-unit-")
	if err != nil {
		t.Skip("NOT_EXECUTED: isolated fixture directory unavailable")
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Error("isolated fixture cleanup failed")
		}
	})
	cases := []struct {
		name string
		mode os.FileMode
	}{
		{"fresh", 0},
		{"restart-private-nonempty", 0700},
		{"nonprivate-target-owned", 0770},
		{"sticky-target-owned", 0700 | os.ModeSticky},
		{"setuid-target-owned", 0700 | os.ModeSetuid},
		{"setgid-target-owned", 0700 | os.ModeSetgid},
		{"symlink", 0},
		{"regular-file", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolatedRoot := filepath.Join(root, tc.name)
			if err := os.Mkdir(isolatedRoot, 0700); err != nil {
				t.Skip("NOT_EXECUTED: isolated child root unavailable")
			}
			directory := filepath.Join(isolatedRoot, ingressDirectory)
			if err := os.MkdirAll(filepath.Dir(directory), 0700); err != nil {
				t.Skip("NOT_EXECUTED: fixture parent unavailable")
			}
			switch tc.name {
			case "fresh":
			case "symlink":
				if os.Mkdir(filepath.Join(filepath.Dir(directory), "target"), 0700) != nil || os.Symlink("target", directory) != nil {
					t.Skip("NOT_EXECUTED: symlink fixture unavailable")
				}
			case "regular-file":
				if os.WriteFile(directory, []byte("unchanged-fixture"), 0600) != nil {
					t.Skip("NOT_EXECUTED: regular fixture unavailable")
				}
			default:
				if os.Mkdir(directory, 0700) != nil || os.Chown(directory, 65532, 65532) != nil || os.Chmod(directory, tc.mode) != nil {
					t.Skip("NOT_EXECUTED: owned directory fixture unavailable")
				}
				fixtureInfo, fixtureErr := os.Lstat(directory)
				if fixtureErr != nil || fixtureInfo.Mode() != os.ModeDir|tc.mode {
					t.Skip("NOT_EXECUTED: exact fixture mode unavailable")
				}
				if tc.name == "restart-private-nonempty" {
					p := filepath.Join(directory, "preserve")
					if os.WriteFile(p, []byte("retained-source-bytes"), 0600) != nil || os.Chown(p, 65532, 65532) != nil {
						t.Skip("NOT_EXECUTED: retained fixture unavailable")
					}
				}
			}
			cmd := exec.Command(os.Args[0], "-test.run=^"+ingressBootstrapTestName+"$", "-test.timeout=10s", "-test.v")
			cmd.Env = append(os.Environ(), "MAIL_INGRESS_BOOTSTRAP_CHILD=1", "MAIL_INGRESS_BOOTSTRAP_CHILD_ROOT="+isolatedRoot, "MAIL_INGRESS_BOOTSTRAP_CASE="+tc.name, "MAIL_INGRESS_BOOTSTRAP_PARENT_MNT="+parentNS)
			cmd.SysProcAttr = &syscall.SysProcAttr{Unshareflags: syscall.CLONE_NEWNS}
			output, runErr := cmd.CombinedOutput()
			var afterCaps [2]unix.CapUserData
			if unix.Capget(&header, &afterCaps[0]) != nil || afterCaps != parentCaps || os.Geteuid() != 0 {
				t.Fatal("parent capability identity changed")
			}
			currentNS, nsErr := os.Readlink("/proc/self/ns/mnt")
			currentGuard, guardErr := os.ReadFile(guardPath)
			if nsErr != nil || currentNS != parentNS || guardErr != nil || !bytes.Equal(currentGuard, guardBytes) {
				t.Fatal("parent scope or namespace identity changed")
			}
			var exitErr *exec.ExitError
			if !bytes.Contains(output, []byte("INGRESS_BOOTSTRAP_SETUP_READY")) {
				if runErr != nil || bytes.Contains(output, []byte("NOT_EXECUTED")) {
					t.Skip("NOT_EXECUTED: child namespace/chroot/capability setup unavailable")
				}
				t.Fatal("child did not establish a product observation")
			}
			if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 78 {
				t.Skip("NOT_EXECUTED: child setup became unavailable")
			}
			if runErr != nil {
				t.Log(string(output))
				t.Fatal("product bootstrap assertion failed under formal capabilities")
			}
		})
	}
}

func ingressBootstrapOwnedScope(t *testing.T) (string, string, []byte) {
	t.Helper()
	if os.Getenv("MAIL_INGRESS_BOOTSTRAP_LINUX") != "1" {
		t.Skip("NOT_EXECUTED: isolated owner authorization required")
	}
	p := os.Getenv("MAIL_INGRESS_BOOTSTRAP_OWNER_GUARD")
	i, err := os.Lstat(p)
	if err != nil || !filepath.IsAbs(p) || i.Mode() != 0600 || i.Size() > 4096 {
		t.Skip("NOT_EXECUTED: private owner guard unavailable")
	}
	stat, ok := i.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 || stat.Gid != 0 {
		t.Skip("NOT_EXECUTED: owner guard identity invalid")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Skip("NOT_EXECUTED: owner guard unreadable")
	}
	var guard struct {
		Schema    string `json:"schema"`
		VMID      string `json:"vm_id"`
		Hostname  string `json:"hostname"`
		MachineID string `json:"machine_id"`
		ScopeRoot string `json:"scope_root"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&guard) != nil || d.Decode(new(any)) != io.EOF || guard.Schema != "anas.mail-ingress-bootstrap-owner/v1" || !regexp.MustCompile(`^anas-mail-lab-[0-9a-f]{12}$`).MatchString(guard.VMID) {
		t.Skip("NOT_EXECUTED: owner guard schema invalid")
	}
	wantRoot := "/var/lib/anas-mail-go-test-" + strings.TrimPrefix(guard.VMID, "anas-mail-lab-")
	hostname, hostErr := os.Hostname()
	machineID, machineErr := os.ReadFile("/etc/machine-id")
	rootInfo, rootErr := os.Lstat(wantRoot)
	resolved, pathErr := filepath.EvalSymlinks(wantRoot)
	if hostErr != nil || machineErr != nil || guard.Hostname != hostname || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(guard.MachineID) || guard.MachineID != strings.TrimSpace(string(machineID)) || guard.ScopeRoot != wantRoot || p != filepath.Join(wantRoot, "ingress-bootstrap-owner.json") || rootErr != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 || pathErr != nil || resolved != wantRoot {
		t.Skip("NOT_EXECUTED: actual owned host/scope mismatch")
	}
	rootStat, ok := rootInfo.Sys().(*syscall.Stat_t)
	if !ok || rootStat.Uid != 0 || rootInfo.Mode().Perm()&0022 != 0 {
		t.Skip("NOT_EXECUTED: owned scope permissions invalid")
	}
	return wantRoot, p, raw
}

func ingressBootstrapChild(t *testing.T, scopeRoot string) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	setupUnavailable := func() { fmt.Fprintln(os.Stdout, "NOT_EXECUTED: isolated child setup unavailable"); os.Exit(78) }
	root := os.Getenv("MAIL_INGRESS_BOOTSTRAP_CHILD_ROOT")
	rel, err := filepath.Rel(scopeRoot, root)
	parts := strings.Split(rel, string(os.PathSeparator))
	resolved, resolveErr := filepath.EvalSymlinks(root)
	info, statErr := os.Lstat(root)
	if err != nil || resolveErr != nil || resolved != root || len(parts) != 2 || !strings.HasPrefix(parts[0], "ingress-bootstrap-unit-") || statErr != nil || info.Mode() != os.ModeDir|0700 {
		setupUnavailable()
	}
	rootOwner, rootOwnerOK := info.Sys().(*syscall.Stat_t)
	if !rootOwnerOK || rootOwner.Uid != 0 || rootOwner.Gid != 0 {
		setupUnavailable()
	}
	ns, err := os.Readlink("/proc/self/ns/mnt")
	if err != nil || ns == os.Getenv("MAIL_INGRESS_BOOTSTRAP_PARENT_MNT") || os.Getenv("MAIL_INGRESS_BOOTSTRAP_PARENT_MNT") == "" {
		setupUnavailable()
	}
	if unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, "") != nil || unix.Chroot(root) != nil || os.Chdir("/") != nil {
		setupUnavailable()
	}
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var caps [2]unix.CapUserData
	for _, capability := range []uint{unix.CAP_CHOWN, unix.CAP_DAC_OVERRIDE, unix.CAP_SETUID, unix.CAP_SETGID} {
		caps[capability/32].Effective |= uint32(1) << (capability % 32)
		caps[capability/32].Permitted |= uint32(1) << (capability % 32)
	}
	if unix.Capset(&header, &caps[0]) != nil {
		setupUnavailable()
	}
	var actualCaps [2]unix.CapUserData
	if unix.Capget(&header, &actualCaps[0]) != nil || actualCaps != caps || os.Geteuid() != 0 {
		setupUnavailable()
	}
	kind := os.Getenv("MAIL_INGRESS_BOOTSTRAP_CASE")
	before, beforeErr := os.Lstat(ingressDirectory)
	if kind == "restart-private-nonempty" && !errors.Is(os.Chmod(ingressDirectory, 0700), unix.EPERM) {
		setupUnavailable()
	}
	fmt.Fprintln(os.Stdout, "INGRESS_BOOTSTRAP_SETUP_READY")
	productErr := prepareIngressStorage()
	if kind == "fresh" || kind == "restart-private-nonempty" {
		if productErr != nil {
			t.Fatal("product rejected valid initial or retained private storage")
		}
		after, err := os.Lstat(ingressDirectory)
		if err != nil || after.Mode() != os.ModeDir|0700 {
			t.Fatal("product did not retain exact private directory mode")
		}
		owner, ok := after.Sys().(*syscall.Stat_t)
		if !ok || owner.Uid != 65532 || owner.Gid != 65532 {
			t.Fatal("product did not retain service ownership")
		}
		if kind == "restart-private-nonempty" {
			retained, err := os.ReadFile(filepath.Join(ingressDirectory, "preserve"))
			if beforeErr != nil || !os.SameFile(before, after) || err != nil || !bytes.Equal(retained, []byte("retained-source-bytes")) {
				t.Fatal("product changed retained storage identity or bytes")
			}
		}
		if prepareIngressStorage() != nil {
			t.Fatal("second bootstrap rejected its own valid persistent directory")
		}
		return
	}
	if productErr == nil {
		t.Fatal("product accepted invalid or unrepairable storage")
	}
	after, err := os.Lstat(ingressDirectory)
	if beforeErr != nil || err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() || before.Sys().(*syscall.Stat_t).Uid != after.Sys().(*syscall.Stat_t).Uid || before.Sys().(*syscall.Stat_t).Gid != after.Sys().(*syscall.Stat_t).Gid {
		t.Fatal("failed bootstrap changed the rejected storage identity")
	}
}
