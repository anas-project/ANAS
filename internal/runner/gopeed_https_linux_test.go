//go:build linux

package runner

// TEST_CASES: GPD-T-037

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The guest SSH session forwards loopback:19443 only to
// raw.githubusercontent.com:443. TLS terminates at the public origin.
func gopeedHTTPSFixture() bool {
	b, err := os.ReadFile("/inputs/https-source")
	return err == nil && string(b) == "raw.githubusercontent.com:443\n"
}

func fixedTLSRelay(t *testing.T, listen, target string) {
	t.Helper()
	l, err := net.Listen("tcp4", listen)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(src net.Conn) {
				defer src.Close()
				dst, err := net.DialTimeout("tcp4", target, 5*time.Second)
				if err != nil {
					return
				}
				defer dst.Close()
				deadline := time.Now().Add(45 * time.Second)
				src.SetDeadline(deadline)
				dst.SetDeadline(deadline)
				go func() { io.Copy(dst, src); dst.(*net.TCPConn).CloseWrite() }()
				io.Copy(src, dst)
			}(c)
		}
	}()
}

// Resolve only the test file hostname in the disposable Alice engine.
// Docker owns this per-container hosts file and removes it with the guest.
func pinGopeedHTTPS(t *testing.T, container string) bool {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	data, err := fileInstallDocker(ctx, nil, "inspect", "--format", "{{.State.Running}} {{.Id}} {{.HostsPath}}", container)
	fields := strings.Fields(string(data))
	if err != nil || len(fields) != 3 || fields[0] != "true" {
		return false
	}
	path := fields[2]
	if !managedContainerID.MatchString(fields[1]) || path != filepath.Join("/fixture/docker/containers", fields[1], "hosts") {
		t.Fatal("unexpected disposable hosts file")
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() {
		t.Fatal("invalid hosts file")
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.WriteString("\n11.254.92.2 raw.githubusercontent.com\n")
	if f.Close() != nil || e != nil {
		t.Fatal("fixed file origin")
	}
	t.Log("HTTPS_FIXED_ORIGIN_READY")
	return true
}
