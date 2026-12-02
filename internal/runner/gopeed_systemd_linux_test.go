//go:build linux

package runner

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/hostaction"
)

// This reuses the real Core/job/hostd/kernel test, changing only the service
// manager: native systemd installs the packaged template and generated file
// access profile. It does not run the public release downloader/installer.
// TEST_CASES: GPD-T-004
func TestGopeedInstalledSystemdHostdAdmission(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_SYSTEMD_ADMISSION") != "1" {
		t.Skip("explicit disposable native systemd VM required")
	}
	pid1, err := os.ReadFile("/proc/1/comm")
	cloud, e := os.ReadFile("/var/lib/cloud/data/instance-id")
	if err != nil || e != nil || strings.TrimSpace(string(pid1)) != "systemd" || !strings.HasPrefix(string(cloud), "anas-fa-native-") {
		t.Fatal("not the isolated systemd guest")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func systemdAdmissionCommand(t *testing.T, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "/usr/bin/systemctl", args...)
	body, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture systemd %s: %v\n%s", args[0], err, body)
	}
	return body
}

func installGopeedSystemdAdmission(t *testing.T) {
	t.Helper()
	for _, path := range []string{"/etc/systemd/system/anas-hostd.socket", "/etc/systemd/system/anas-hostd@.service", "/run/anas/hostd.sock", "/usr/local/lib/anas"} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatal("refusing an existing installation", path)
		}
	}
	if os.MkdirAll("/usr/local/lib/anas", 0755) != nil {
		t.Fatal("fixture executable directory")
	}
	binary, err := os.ReadFile("/inputs/bin/anas-hostd")
	if err != nil || os.WriteFile("/usr/local/lib/anas/anas-hostd", binary, 0755) != nil {
		t.Fatal("install actual hostd")
	}
	for _, name := range []string{"anas-hostd.socket", "anas-hostd@.service"} {
		body, err := os.ReadFile(filepath.Join("/inputs/systemd", name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "anas-hostd.socket" {
			// Exactly the installer enrollment substitutions; no socket or
			// service sandbox relaxation is supplied by the test.
			body = bytes.ReplaceAll(body, []byte("SocketGroup=root\n"), []byte("SocketGroup=1000\n"))
			body = bytes.ReplaceAll(body, []byte("SocketMode=0600\n"), []byte("SocketMode=0660\n"))
		}
		if err := os.WriteFile(filepath.Join("/etc/systemd/system", name), body, 0644); err != nil {
			t.Fatal(err)
		}
	}
	c, err := consoleconfig.LoadService("/etc/anas/anasd.yml")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := hostaction.RuntimeWriteProfile(c)
	if err != nil || os.Mkdir("/etc/systemd/system/anas-hostd@.service.d", 0755) != nil || os.WriteFile("/etc/systemd/system/anas-hostd@.service.d/10-file-access.conf", []byte(profile), 0644) != nil {
		t.Fatal("install actual generated file profile", err)
	}
	// The fixed probe runs under the SAME template before the real executable.
	// It adds no capability, writable mount or privileged action. Its failure
	// must abort activation rather than yielding a false sandbox pass.
	probe := "[Service]\nEnvironment=ANAS_GOPEED_SYSTEMD_SANDBOX=1\nExecStartPre=/inputs/bin/runner-docker.test -test.run=^TestGopeedSystemdAdmissionSandbox$\n"
	if os.WriteFile("/etc/systemd/system/anas-hostd@.service.d/90-fixture-probe.conf", []byte(probe), 0644) != nil {
		t.Fatal("install fixed sandbox probe")
	}
	if os.Mkdir("/home/anas-unregistered-fixture", 0700) != nil || os.WriteFile("/home/anas-unregistered-fixture/hidden", []byte("not a registered workspace"), 0600) != nil {
		t.Fatal("unregistered Home sentinel")
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if t.Failed() {
			body, _ := exec.CommandContext(ctx, "/usr/bin/journalctl", "--no-pager", "-n", "160", "-u", "anas-hostd@*").CombinedOutput()
			t.Logf("actual activation diagnostics:\n%s", body)
		}
		for _, args := range [][]string{{"stop", "anas-hostd.socket"}, {"stop", "anas-hostd@*.service"}} {
			if body, err := exec.CommandContext(ctx, "/usr/bin/systemctl", args...).CombinedOutput(); err != nil {
				t.Errorf("fixture stop: %v %s", err, body)
			}
		}
	})
	systemdAdmissionCommand(t, "daemon-reload")
	systemdAdmissionCommand(t, "start", "anas-hostd.socket")
	systemdAdmissionCommand(t, "is-active", "--quiet", "anas-hostd.socket")
}

func TestGopeedSystemdAdmissionSandbox(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_SYSTEMD_SANDBOX") != "1" {
		return
	}
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	if os.Geteuid() != 0 || os.Getppid() != 1 || err != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" {
		t.Fatal("not the fixed systemd activation probe")
	}
	status, err := os.ReadFile("/proc/self/status")
	if err != nil || !bytes.Contains(status, []byte("NoNewPrivs:\t1\n")) {
		t.Fatal("NoNewPrivileges not active")
	}
	for _, path := range []string{dockerFileFixture + "/workspace/sandbox-must-not-write", "/fixture/sandbox-must-not-write"} {
		if err := os.WriteFile(path, []byte("denied"), 0600); !errors.Is(err, syscall.EROFS) {
			t.Fatal("read-only filesystem restriction not effective", err)
		}
	}
	if _, err := os.Stat("/home/anas-unregistered-fixture/hidden"); !os.IsNotExist(err) {
		t.Fatal("unregistered home was exposed", err)
	}
	if os.WriteFile("/run/anas/systemd-sandbox-verified", []byte("readonly-workspace protected-home no-new-privileges\n"), 0600) != nil {
		t.Fatal("cannot record sandbox result")
	}
}
