//go:build linux

package hostsetup

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestDoctorInstallPlanResolvesOnThisHost checks, on a real Debian or Ubuntu
// host, that the sources an install plan would use are reachable, signed by
// keys the host trusts, and offer every planned package. It downloads the
// packages into a temporary directory with a private apt state, so nothing is
// installed and the host's apt configuration is untouched.
//
// Run as root with ANAS_DOCTOR_LIVE_APT=1; optional ANAS_DOCTOR_LIVE_SOURCE
// (distro or docker-ce) and ANAS_DOCTOR_LIVE_SPEEDUP=1.
func TestDoctorInstallPlanResolvesOnThisHost(t *testing.T) {
	if os.Getenv("ANAS_DOCTOR_LIVE_APT") != "1" || os.Geteuid() != 0 {
		t.Skip("set ANAS_DOCTOR_LIVE_APT=1 and run as root on a Debian or Ubuntu host")
	}
	source := os.Getenv("ANAS_DOCTOR_LIVE_SOURCE")
	if source == "" {
		source = DockerSourceDistro
	}
	speedup := os.Getenv("ANAS_DOCTOR_LIVE_SPEEDUP") == "1"
	env := HostEnv()
	// Plan as if nothing were installed, so every package is resolved.
	env.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	plan, err := BuildInstallPlan(env, []string{NeedDocker, NeedCompose, NeedBtrfs}, source, speedup)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	// The apt sandbox user must be able to enter the private state.
	if err := os.Chmod(root, 0755); err != nil {
		t.Fatal(err)
	}
	keyPath := DockerKeyPath
	sourceList := ""
	var parts string
	for _, f := range plan.Files {
		switch f.Path {
		case DockerKeyPath:
			keyPath = filepath.Join(root, "docker.asc")
			if err := os.WriteFile(keyPath, f.Content, 0644); err != nil {
				t.Fatal(err)
			}
		case DockerSourcePath:
			parts = string(f.Content)
		case MirrorAPTDir + "/sources.list":
			sourceList = string(f.Content)
		}
	}
	listFile := filepath.Join(root, "sources.list")
	if speedup {
		if err := os.WriteFile(listFile, []byte(strings.ReplaceAll(sourceList, DockerKeyPath, keyPath)), 0644); err != nil {
			t.Fatal(err)
		}
	} else {
		// Without speedup the plan relies on the host's own sources, plus the
		// docker-ce source it writes; read the same files privately.
		partsDir := filepath.Join(root, "sources.list.d")
		if err := os.MkdirAll(partsDir, 0755); err != nil {
			t.Fatal(err)
		}
		entries, _ := filepath.Glob("/etc/apt/sources.list.d/*")
		for _, entry := range entries {
			if filepath.Base(entry) == filepath.Base(DockerSourcePath) {
				continue
			}
			body, err := os.ReadFile(entry)
			if err == nil {
				_ = os.WriteFile(filepath.Join(partsDir, filepath.Base(entry)), body, 0644)
			}
		}
		if parts != "" {
			if err := os.WriteFile(filepath.Join(partsDir, "docker.sources"), []byte(strings.ReplaceAll(parts, DockerKeyPath, keyPath)), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if body, err := os.ReadFile("/etc/apt/sources.list"); err == nil {
			_ = os.WriteFile(listFile, body, 0644)
		} else {
			_ = os.WriteFile(listFile, nil, 0644)
		}
		sourceList = filepath.Join(root, "sources.list.d")
	}
	for _, dir := range []string{"lists/partial", "archives/partial"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	partsOption := "Dir::Etc::sourceparts=-"
	if !speedup {
		partsOption = "Dir::Etc::sourceparts=" + sourceList
	}
	options := []string{
		"-o", "Dir::Etc::sourcelist=" + listFile, "-o", partsOption,
		"-o", "Dir::State::lists=" + filepath.Join(root, "lists"),
		"-o", "Dir::Cache::archives=" + filepath.Join(root, "archives"),
		"-o", "Dir::Cache::pkgcache=", "-o", "Dir::Cache::srcpkgcache=",
	}
	run := func(args ...string) {
		cmd := exec.Command("apt-get", append(options, args...)...)
		cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
		out, err := cmd.CombinedOutput()
		t.Logf("apt-get %s\n%s", strings.Join(args, " "), lastLines(string(out), 25))
		if err != nil {
			t.Fatalf("apt-get %s: %v", args[0], err)
		}
	}
	run("update")
	run(append([]string{"install", "--download-only", "-y", "--no-install-recommends", "--reinstall"}, plan.Packages...)...)
	debs, _ := filepath.Glob(filepath.Join(root, "archives", "*.deb"))
	if len(debs) == 0 {
		t.Fatal("no package was downloaded")
	}
	t.Logf("source=%s speedup=%v packages=%s downloaded=%d", source, speedup, strings.Join(plan.Packages, " "), len(debs))
}

func lastLines(text string, lines int) string {
	all := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n")
}
