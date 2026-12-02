//go:build linux

package runtimeguard

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestGuardNativePayload(t *testing.T) {
	args := flag.Args()
	if len(args) != 1 {
		t.Skip("private PID namespace payload")
	}
	if os.Getpid() == 1 || !regexp.MustCompile(`^/tmp/anas-gopeed-guard-[A-Za-z0-9]{6}/downloads/payload(-escaped)?$`).MatchString(args[0]) {
		t.Fatal("payload fixture scope")
	}
	f, err := os.OpenFile(args[0], os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if !strings.HasSuffix(args[0], "-escaped") {
		escaped := exec.Command(os.Args[0], "-test.run=^TestGuardNativePayload$", "--", args[0]+"-escaped")
		escaped.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if escaped.Start() != nil {
			t.Fatal("escaped process group fixture")
		}
	}
	block := make([]byte, 8192)
	for {
		st, err := f.Stat()
		if err != nil {
			return
		}
		if st.Size() < 4<<20 {
			if _, err := f.Write(block); err != nil {
				return
			}
			f.Sync()
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestGuardNativeReadOnlyPeer(t *testing.T) {
	if os.Getenv("ANAS_GUARD_READ_CLIENT") != "1" {
		t.Skip("private non-root status client")
	}
	pid, err := strconv.Atoi(os.Getenv("ANAS_GUARD_SERVER_PID"))
	if err != nil {
		t.Fatal(err)
	}
	status, err := Exchange(t.Context(), os.Getenv("ANAS_GUARD_READ_SOCKET"), pid, uint32(os.Geteuid()), Request{})
	if err != nil {
		t.Fatal("service status", err)
	}
	diagnostic, e := ReadStatus(t.Context(), os.Getenv("ANAS_GUARD_READ_SOCKET"), uint32(os.Geteuid()))
	if e != nil || diagnostic.Nonce != status.Nonce {
		t.Fatal("read-only diagnostic status", e)
	}
	if _, e = ReadStatus(t.Context(), os.Getenv("ANAS_GUARD_READ_SOCKET"), uint32(os.Geteuid()+1)); e == nil {
		t.Fatal("diagnostic accepted wrong kernel uid")
	}
	q := Request{Nonce: status.Nonce, Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64), MinFreeBytes: 4 << 20, Release: true}
	if _, err := Exchange(t.Context(), os.Getenv("ANAS_GUARD_READ_SOCKET"), pid, uint32(os.Geteuid()), q); err == nil {
		t.Fatal("non-root peer released payload")
	}
}

// TEST_CASES: GPD-T-034
func TestGuardNativePrivatePIDNamespace(t *testing.T) {
	if os.Getenv("ANAS_GUARD_CHILD") == "1" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		base := os.Getenv("ANAS_GUARD_NATIVE_DIR")
		additional := []string{}
		if os.Getenv("ANAS_GUARD_SHARED_LOW_WATER") == "1" {
			additional = append(additional, filepath.Join(base, "shared"))
		}
		if err := RunWithObserver(ctx, filepath.Join(base, "guard.sock"), filepath.Join(base, "downloads"), os.Args[0], []string{"-test.run=^TestGuardNativePayload$", "--", filepath.Join(base, "downloads/payload")}, uint32(os.Geteuid()), additional...); err != nil {
			t.Fatal(err)
		}
		return
	}
	base := os.Getenv("ANAS_GUARD_NATIVE_DIR")
	if base == "" {
		t.Skip("fresh private tmpfs fixture required")
	}
	if os.Geteuid() != 0 || !regexp.MustCompile(`^/tmp/anas-gopeed-guard-[A-Za-z0-9]{6}$`).MatchString(base) {
		t.Fatal("root private fixture required")
	}
	marker, err := os.ReadFile(filepath.Join(base, "fixture"))
	if err != nil || string(marker) != "anas guard fixture v1\n" {
		t.Fatal("missing fixture marker")
	}
	var fs unix.Statfs_t
	if unix.Statfs(filepath.Join(base, "downloads"), &fs) != nil || fs.Type != unix.TMPFS_MAGIC {
		t.Fatal("fresh private tmpfs required")
	}
	const uid = 12345
	const gid = 12346
	paths := []string{base, filepath.Join(base, "downloads")}
	fillTarget := filepath.Join(base, "downloads")
	if os.Getenv("ANAS_GUARD_SHARED_LOW_WATER") == "1" {
		fillTarget = filepath.Join(base, "shared")
		var shared unix.Statfs_t
		if unix.Statfs(fillTarget, &shared) != nil || shared.Type != unix.TMPFS_MAGIC || shared.Fsid == fs.Fsid {
			t.Fatal("independent disposable shared tmpfs required")
		}
		paths = append(paths, fillTarget)
	}
	for _, dir := range paths {
		if os.Chown(dir, uid, gid) != nil || os.Chmod(dir, 0700) != nil {
			t.Fatal("fixture permissions")
		}
	}
	command := exec.Command(os.Args[0], "-test.run=^TestGuardNativePrivatePIDNamespace$", "-test.count=1")
	command.Env = append(os.Environ(), "ANAS_GUARD_CHILD=1")
	command.SysProcAttr = &syscall.SysProcAttr{Cloneflags: unix.CLONE_NEWPID, Credential: &syscall.Credential{Uid: uid, Gid: gid, Groups: []uint32{}}}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { command.Process.Kill(); command.Wait() }()
	socket := filepath.Join(base, "guard.sock")
	var initial Status
	deadline := time.Now().Add(3 * time.Second)
	for {
		initial, err = Exchange(t.Context(), socket, command.Process.Pid, uid, Request{})
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("guard not listening", err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	reader := exec.Command(os.Args[0], "-test.run=^TestGuardNativeReadOnlyPeer$", "-test.count=1")
	reader.Env = append(os.Environ(), "ANAS_GUARD_READ_CLIENT=1", "ANAS_GUARD_READ_SOCKET="+socket, "ANAS_GUARD_SERVER_PID="+strconv.Itoa(command.Process.Pid))
	reader.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: gid, Groups: []uint32{}}}
	if output, err := reader.CombinedOutput(); err != nil {
		t.Fatal("read-only peer", err, string(output))
	}
	payload := filepath.Join(base, "downloads/payload")
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(payload); !os.IsNotExist(err) || initial.Running || initial.Released {
		t.Fatal("payload started before a host proof")
	}
	// Kernel PID mismatch is refused before any proof is sent.
	if _, err := Exchange(t.Context(), socket, command.Process.Pid+1, uid, Request{}); err == nil {
		t.Fatal("wrong kernel PID accepted")
	}
	q := Request{Nonce: initial.Nonce, Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64), MinFreeBytes: 4 << 20, Release: true}
	if _, err := Exchange(t.Context(), socket, command.Process.Pid, uid, q); err != nil {
		t.Fatal(err)
	}
	size := func() int64 {
		s, err := os.Stat(payload)
		if err != nil {
			return 0
		}
		total := s.Size()
		if escaped, err := os.Stat(payload + "-escaped"); err == nil {
			total += escaped.Size()
		}
		return total
	}
	deadline = time.Now().Add(time.Second)
	for size() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("valid proof did not release payload")
		}
		time.Sleep(25 * time.Millisecond)
	}
	before := size()
	time.Sleep(1200 * time.Millisecond)
	if size() <= before {
		t.Fatal("background writes incorrectly depend on periodic host renewal")
	}
	stopped := size()
	// Consume ONLY a disposable tmpfs filler to cross the actual filesystem low
	// water mark while proofs are renewed. Never fill the host filesystem.
	filler := filepath.Join(fillTarget, "filler")
	fill, err := os.OpenFile(filler, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	block := make([]byte, 1<<20)
	for i := 0; i < 13; i++ {
		if _, err := fill.Write(block); err != nil {
			t.Fatal(err)
		}
	}
	fill.Close()
	if _, err := Exchange(t.Context(), socket, command.Process.Pid, uid, q); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	stopped = size()
	time.Sleep(250 * time.Millisecond)
	status, err := Exchange(t.Context(), socket, command.Process.Pid, uid, Request{})
	if err != nil || size() != stopped || status.SpaceOK || status.Running {
		t.Fatal("real low water did not pause writes", status, err)
	}
	if os.Getenv("ANAS_GUARD_SHARED_LOW_WATER") == "1" {
		if unix.Statfs(filepath.Join(base, "downloads"), &fs) != nil || fs.Bavail*uint64(fs.Bsize) < q.MinFreeBytes {
			t.Fatal("personal filesystem was full: not an independent shared-space proof")
		}
		t.Log("SHARED_FILESYSTEM_LOW_WATER_VERIFIED personal_space_available=true shared_space_low=true all_writes_paused=true")
	}
	if os.Remove(filler) != nil {
		t.Fatal("remove private filler")
	}
	deadline = time.Now().Add(time.Second)
	for size() == stopped {
		if time.Now().After(deadline) {
			t.Fatal("space recovery did not resume under the bound startup proof")
		}
		time.Sleep(25 * time.Millisecond)
	}
	if _, err := Exchange(t.Context(), socket, command.Process.Pid, uid, Request{Nonce: initial.Nonce, Revoke: true}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	stopped = size()
	time.Sleep(250 * time.Millisecond)
	if size() != stopped {
		t.Fatal("revocation did not freeze writes")
	}
	if st, err := os.Stat(payload); err != nil || st.Size() == 0 {
		t.Fatal("progress was deleted")
	}
	t.Log("PID 1: pre-release writes absent; exact kernel peer bound; no heartbeat dependency; revoke and real tmpfs low water pause writes; space recovery resumes; progress retained; pid=" + strconv.Itoa(command.Process.Pid))
}
