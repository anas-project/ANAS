//go:build linux

// TEST_CASES: GPD-T-003
// admission-init is test-only PID 1 inside an offline disposable VM. It gives
// the real hostd binary an Accept=yes connected fd, preserving PID1 listener
// credentials. It is not a product service manager or a privileged fallback.
package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

func run() int {
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, e := os.ReadFile("/proc/cmdline")
	if os.Getpid() != 1 || os.Geteuid() != 0 || err != nil || e != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !strings.Contains(string(cmdline), "anas_fileaccess_fixture=1") {
		return 2
	}
	if err := os.Mkdir("/run/anas", 0755); err != nil {
		return 2
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: "/run/anas/hostd.sock", Net: "unix"})
	if err != nil {
		return 2
	}
	if os.Chmod("/run/anas/hostd.sock", 0660) != nil || os.Chown("/run/anas/hostd.sock", 0, 1000) != nil {
		listener.Close()
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 330*time.Second)
	defer cancel()
	var workers sync.WaitGroup
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		for {
			connection, err := listener.AcceptUnix()
			if err != nil {
				return
			}
			file, err := connection.File()
			connection.Close()
			if err != nil {
				continue
			}
			command := exec.CommandContext(ctx, "/bin/bash", "-c", `export LISTEN_PID=$$ LISTEN_FDS=1 LISTEN_FDNAMES=connection; exec /inputs/bin/anas-hostd --serve`)
			command.Env = []string{"PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin", "LC_ALL=C"}
			command.ExtraFiles = []*os.File{file}
			command.Stdout, command.Stderr = os.Stdout, os.Stderr
			command.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
			err = command.Start()
			file.Close()
			if err != nil {
				continue
			}
			workers.Add(1)
			go func() { defer workers.Done(); _ = command.Wait() }()
		}
	}()
	tests := exec.CommandContext(ctx, "/inputs/bin/runner-docker.test", "-test.v", "-test.run=^TestGopeedInstalledCoreHostdAdmission$", "-test.timeout=310s")
	tests.Env = []string{"PATH=/usr/local/bin:/usr/sbin:/usr/bin:/bin", "ANAS_GOPEED_HOSTD_ADMISSION=1", "HOME=/fixture", "TMPDIR=/tmp"}
	tests.Stdout, tests.Stderr = os.Stdout, os.Stderr
	err = tests.Run()
	listener.Close()
	<-accepted
	cancel()
	workers.Wait()
	if err != nil {
		return 1
	}
	return 0
}

func main() {
	code := run()
	fmt.Printf("ANAS_INSTALL_BOOTSTRAP_EXIT=%d\n", code)
	if os.Getpid() != 1 {
		os.Exit(code)
	}
	syscall.Sync()
	_ = exec.Command("python3", "/inputs/poweroff.py").Run()
	select {}
}
