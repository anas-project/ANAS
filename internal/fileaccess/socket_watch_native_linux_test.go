//go:build linux

package fileaccess

import (
	"bufio"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TEST_CASES: FILEACCESS-T-021
func TestSocketWatcherNativeRecreationAndForeignUID(t *testing.T) {
	if os.Geteuid() != 0 || os.Getenv("ANAS_FILEACCESS_APP_TEST_ROOT") != "/fixture" {
		t.Skip("explicit disposable Linux VM required")
	}
	base, err := os.MkdirTemp("/fixture", "socket-watch-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	if os.Chmod("/fixture", 0711) != nil {
		t.Fatal("private fixture parent")
	}
	defer os.Chmod("/fixture", 0700)
	if os.Chown(base, 20001, 20000) != nil || os.Chmod(base, 0700) != nil {
		t.Fatal("fixture owner")
	}
	acl := make([]byte, 4)
	binary.LittleEndian.PutUint32(acl, 2)
	for _, e := range [][3]uint32{{1, 7, ^uint32(0)}, {2, 7, 1000}, {4, 0, ^uint32(0)}, {16, 7, ^uint32(0)}, {32, 0, ^uint32(0)}} {
		var b [8]byte
		binary.LittleEndian.PutUint16(b[:2], uint16(e[0]))
		binary.LittleEndian.PutUint16(b[2:4], uint16(e[1]))
		binary.LittleEndian.PutUint32(b[4:], e[2])
		acl = append(acl, b[:]...)
	}
	if unix.Setxattr(base, "system.posix_acl_access", acl, 0) != nil {
		t.Fatal("fixture controller ACL")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	server := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSocketWatcherNativeServer$")
	server.Env = []string{"ANAS_SOCKET_WATCH_SERVER=" + base}
	server.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 20001, Gid: 20000, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
	output, err := server.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	server.Stderr = os.Stderr
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { server.Process.Kill(); server.Wait() }()
	scanner := bufio.NewScanner(output)
	rounds := 0
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "LISTENER_READY ") {
			continue
		}
		generation := strings.TrimPrefix(line, "LISTENER_READY ")
		for _, role := range []struct {
			name     string
			uid, gid uint32
		}{{"foreign", 30001, 30000}, {"controller", 1000, 1000}} {
			client := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSocketWatcherNativeClient$")
			client.Env = []string{"ANAS_SOCKET_WATCH_CLIENT=" + filepath.Join(base, "api.sock"), "ANAS_SOCKET_WATCH_ROLE=" + role.name, "ANAS_SOCKET_WATCH_GENERATION=" + generation}
			client.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: role.uid, Gid: role.gid, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
			body, err := client.CombinedOutput()
			if err != nil || !strings.Contains(string(body), "SOCKET_ACCESS_VERIFIED") {
				t.Fatalf("generation=%s role=%s err=%v output=%s", generation, role.name, err, body)
			}
		}
		rounds++
	}
	if err := server.Wait(); err != nil || rounds != 2 {
		t.Fatal("socket recreation/invalid replacement", rounds, err)
	}
}

func TestSocketWatcherNativeServer(t *testing.T) {
	base := os.Getenv("ANAS_SOCKET_WATCH_SERVER")
	if base == "" {
		return
	}
	if !strings.HasPrefix(base, "/fixture/socket-watch-") || os.Geteuid() != 20001 {
		t.Fatal("fixture boundary")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	name := filepath.Join(base, "api.sock")
	done, err := WatchSocketController(ctx, name, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for generation := 0; generation < 2; generation++ {
		listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: name, Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		// Simulate a listener that always resets its socket to owner-only. A
		// default directory ACL alone cannot prove the cross-UID access boundary.
		if os.Chmod(name, 0600) != nil {
			t.Fatal("fixture socket mode")
		}
		listener.SetDeadline(time.Now().Add(4 * time.Second))
		fmt.Printf("LISTENER_READY %d\n", generation)
		conn, err := listener.AcceptUnix()
		if err != nil {
			listener.Close()
			t.Fatal(err)
		}
		fmt.Fprintf(conn, "generation-%d", generation)
		conn.Close()
		listener.Close()
	}
	outside := filepath.Join(base, "not-a-socket")
	if os.WriteFile(outside, []byte("untouched"), 0600) != nil || os.Symlink(outside, name) != nil {
		t.Fatal("invalid replacement fixture")
	}
	select {
	case err := <-done:
		if err == nil || ctx.Err() != nil {
			t.Fatal("invalid replacement did not fail closed", err)
		}
	case <-ctx.Done():
		t.Fatal("socket event was not handled")
	}
	if body, err := os.ReadFile(outside); err != nil || string(body) != "untouched" {
		t.Fatal("symlink target content changed", err)
	}
	info, err := os.Stat(outside)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("symlink target permissions changed", err)
	}
}

func TestSocketWatcherNativeClient(t *testing.T) {
	name := os.Getenv("ANAS_SOCKET_WATCH_CLIENT")
	if name == "" {
		return
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	for {
		conn, err := (&net.Dialer{}).DialContext(ctx, "unix", name)
		if os.Getenv("ANAS_SOCKET_WATCH_ROLE") == "foreign" {
			if err == nil {
				conn.Close()
				t.Fatal("foreign UID accessed socket")
			}
			fmt.Println("SOCKET_ACCESS_VERIFIED")
			return
		}
		if err == nil {
			conn.SetDeadline(time.Now().Add(time.Second))
			body, e := io.ReadAll(conn)
			conn.Close()
			if e != nil || string(body) != "generation-"+os.Getenv("ANAS_SOCKET_WATCH_GENERATION") {
				t.Fatal("wrong socket generation", string(body), e)
			}
			fmt.Println("SOCKET_ACCESS_VERIFIED")
			return
		}
		if ctx.Err() != nil {
			t.Fatal("controller never acquired the exact socket", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
