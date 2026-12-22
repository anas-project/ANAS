//go:build linux

package runner

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TEST_CASES: GPD-T-008, GPD-T-017, GPD-T-019, GPD-T-020
// Observe only the fixture's first engine. Read the kernel counters directly
// so the observation cannot renew a gateway lease or wake a stopped engine.
func measureGopeedEngine(t *testing.T, phase string) func() {
	t.Helper()
	out, err := fileInstallDocker(t.Context(), nil, "ps", "--no-trunc", "--filter", "label=com.docker.compose.project=admission_gopeed", "--filter", "label=com.docker.compose.service="+httpFixtureEngine, "--format", "{{.ID}}")
	id := strings.TrimSpace(string(out))
	if err != nil || !managedContainerID.MatchString(id) {
		t.Fatal("capacity engine identity", err)
	}
	out, err = fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Pid}}", id)
	pid, parseErr := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || parseErr != nil || pid < 2 {
		t.Fatal("capacity engine PID")
	}
	proc := "/proc/" + strconv.Itoa(pid)
	read := func(path string) string {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return strings.TrimSpace(string(b))
	}
	number := func(value string) int64 {
		v, e := strconv.ParseInt(value, 10, 64)
		if e != nil || v < 0 {
			t.Fatal("capacity counter", value)
		}
		return v
	}
	name, ok := strings.CutPrefix(read(proc+"/cgroup"), "0::/")
	if !ok || !filepath.IsLocal(name) || !strings.Contains(filepath.Base(name), id) {
		t.Fatal("capacity engine cgroup")
	}
	root := filepath.Join("/sys/fs/cgroup", name)
	field := func(file, key string) int64 {
		for line := range strings.SplitSeq(read(root+"/"+file), "\n") {
			if value, found := strings.CutPrefix(line, key+" "); found {
				return number(value)
			}
		}
		t.Fatal("missing capacity field", key)
		return 0
	}
	type usage struct{ cpu, memory, cache, reads, writes, rx, tx int64 }
	sample := func() usage {
		if read(proc+"/cgroup") != "0::/"+name {
			t.Fatal("capacity engine changed")
		}
		u := usage{cpu: field("cpu.stat", "usage_usec"), memory: number(read(root + "/memory.current")), cache: field("memory.stat", "file")}
		for _, pair := range strings.Fields(read(root + "/io.stat")) {
			k, v, _ := strings.Cut(pair, "=")
			switch k {
			case "rbytes":
				u.reads += number(v)
			case "wbytes":
				u.writes += number(v)
			}
		}
		interfaces := 0
		for line := range strings.SplitSeq(read(proc+"/net/dev"), "\n") {
			iface, data, found := strings.Cut(line, ":")
			if !found || strings.TrimSpace(iface) == "lo" {
				continue
			}
			fields := strings.Fields(data)
			if len(fields) != 16 {
				t.Fatal("unexpected network counters")
			}
			u.rx += number(fields[0])
			u.tx += number(fields[8])
			interfaces++
		}
		if interfaces == 0 {
			t.Fatal("missing engine network")
		}
		return u
	}
	before := sample()
	start := time.Now()
	return func() {
		after := sample()
		if after.cpu < before.cpu || after.reads < before.reads || after.writes < before.writes || after.rx < before.rx || after.tx < before.tx {
			t.Fatal("capacity counters reset")
		}
		t.Logf("ENGINE_USAGE phase=%s ms=%d cpu_us=%d memory=%d file_cache=%d read=%d write=%d rx=%d tx=%d", phase, time.Since(start).Milliseconds(), after.cpu-before.cpu, after.memory, after.cache, after.reads-before.reads, after.writes-before.writes, after.rx-before.rx, after.tx-before.tx)
	}
}
