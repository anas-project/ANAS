//go:build linux

package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TEST_CASES: GPD-T-008
// Start each bounded workload directly in the verified engine cgroup.
// Never run a fallback workload if clone3 or cgroup v2 is unavailable.
func verifyGopeedPressure(t *testing.T, alice, bob string, docker func(...string) []byte, peer func()) {
	t.Helper()
	cloud, err := os.ReadFile("/var/lib/cloud/data/instance-id")
	if err != nil || !strings.HasPrefix(string(cloud), "anas-fa-native-") || !multiHTTPFixture() || os.Geteuid() != 0 {
		t.Fatal("pressure requires isolated guest")
	}
	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(raw))
	}
	group := func(id string) string {
		pid, err := strconv.Atoi(strings.TrimSpace(string(docker("inspect", "--format", "{{.State.Pid}}", id))))
		if err != nil || pid < 2 || !managedContainerID.MatchString(id) {
			t.Fatal("engine PID")
		}
		name, ok := strings.CutPrefix(read("/proc/"+strconv.Itoa(pid)+"/cgroup"), "0::/")
		if !ok || !filepath.IsLocal(name) || !strings.Contains(filepath.Base(name), id) {
			t.Fatal("unexpected cgroup")
		}
		root := filepath.Join("/sys/fs/cgroup", name)
		for file, want := range map[string]string{"cpu.max": "50000 100000", "memory.max": "268435456", "pids.max": "128", "memory.oom.group": "0"} {
			if got := read(filepath.Join(root, file)); got != want {
				t.Fatalf("unsafe pressure target %s=%s", file, got)
			}
		}
		return root
	}
	a, b := group(alice), group(bob)
	if a == b {
		t.Fatal("shared engine cgroup")
	}
	dir, err := os.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	counter := func(root, file, key string) int64 {
		for _, line := range strings.Split(read(filepath.Join(root, file)), "\n") {
			k, v, ok := strings.Cut(line, " ")
			if ok && k == key {
				n, e := strconv.ParseInt(v, 10, 64)
				if e == nil {
					return n
				}
			}
		}
		t.Fatal("missing kernel counter", file, key)
		return 0
	}
	for _, test := range []struct{ file, key, code string }{
		{"cpu.stat", "nr_throttled", `import time
deadline=time.monotonic()+2
while time.monotonic()<deadline: pass`},
		{"pids.events", "max", `import threading
stop=threading.Event()
try:
 for i in range(128): threading.Thread(target=stop.wait,args=(3,)).start()
except RuntimeError: pass
finally: stop.set()`},
		{"memory.events", "oom_kill", `with open("/proc/self/oom_score_adj","w") as score: score.write("1000")
buf=bytearray(288*1024*1024)`},
	} {
		before := counter(a, test.file, test.key)
		peerBefore := counter(b, "memory.events", "oom_kill")
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		cmd := exec.CommandContext(ctx, "/usr/bin/python3", "-I", "-S", "-c", test.code)
		cmd.Dir = "/"
		cmd.Env = []string{"LANG=C"}
		cmd.SysProcAttr = &syscall.SysProcAttr{UseCgroupFD: true, CgroupFD: int(dir.Fd()), Credential: &syscall.Credential{Uid: 65534, Gid: 65534}, Pdeathsig: syscall.SIGKILL}
		err := cmd.Run()
		timedOut := ctx.Err() != nil
		cancel()
		var exit *exec.ExitError
		if test.key == "oom_kill" {
			if !errors.As(err, &exit) || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
				t.Fatal("expected worker OOM", err)
			}
		} else if err != nil {
			t.Fatal(test.file, err)
		}
		delta := counter(a, test.file, test.key) - before
		if timedOut || delta <= 0 || counter(b, "memory.events", "oom_kill") != peerBefore || group(bob) != b || group(alice) != a {
			t.Fatal("pressure isolation", test.file, delta)
		}
		peer()
		t.Logf("REAL_PRESSURE_VERIFIED file=%s counter=%s delta=%d peer_unchanged=true", test.file, test.key, delta)
	}
}
