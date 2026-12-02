package main

// TEST_CASES: GPD-T-030, GPD-T-037
import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This source contract cannot establish that an image builds or starts. The
// separately marked native VM executes the original Dockerfiles end-to-end.
func TestReleaseBuildFixtureRequiresNewGuestAndOriginalDockerfiles(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "test-env", "fixtures", "file-access-install", "native-gopeed-release-guest.sh"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	guard, _, ok := strings.Cut(text, "mkdir -p /run/anas-fileaccess-install")
	if !ok {
		t.Fatal("missing first mutation boundary")
	}
	for _, required := range []string{`test "$(id -u)" = 0`, `test "$(uname -m)" = x86_64`,
		"anas_fileaccess_fixture=1 /proc/cmdline", "/var/lib/cloud/data/instance-id", "anas-fa-native-*",
		"test ! -e /fixture", "test ! -e /run/docker.sock", "sha256sum -c --strict checksums.sha256", "source bundle mismatch"} {
		if !strings.Contains(guard, required) {
			t.Fatal("missing pre-mutation guard", required)
		}
	}
	for _, required := range []string{"trap 'exit 143' TERM", "trap 'exit 130' INT", "ANAS_GOPEED_RELEASE_EXIT=%s",
		"--data-root=/fixture/docker", "'{{.DockerRootDir}}')\" = /fixture/docker", "--root /fixture/buildkit",
		"--local shared=/inputs/source", "--opt context:shared=local:shared", "--opt platform=linux/amd64",
		"85aa27c480fc9159705d21a3e66abe305f8dc708b8aeecd1e87bbc5c3de98642", "nft list table inet anas_release_build",
		"modules/traefik/traefik", "modules/llng/llng", "modules/gopeed", "dockerfile=service/Dockerfile",
		"--metadata-file", "/inputs/verify-gopeed-release.py"} {
		if !strings.Contains(text, required) {
			t.Fatal("missing bounded real build step", required)
		}
	}
	if strings.Contains(text, "docker import") || strings.Contains(text, "--privileged") || strings.Contains(text, "--push") {
		t.Fatal("release fixture imports an approximation or publishes externally")
	}
}

func TestReleaseRegistryRetryIsBoundedTransportOnly(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "test-env", "fixtures", "file-access-install", "native-gopeed-release-guest.sh"))
	if err != nil {
		t.Fatal(err)
	}
	_, tail, ok := strings.Cut(string(body), "release_registry_retryable() {")
	function, _, closed := strings.Cut(tail, "\n}")
	if !ok || !closed {
		t.Fatal("missing bounded registry retry decision")
	}
	function = "release_registry_retryable() {" + function + "\n}\n"
	transient := `error: failed to solve: failed to fetch anonymous token: Get "https://ghcr.io/token?scope=repository%3Acirruslabs%2Fflutter%3Apull&service=ghcr.io": unexpected EOF`
	for _, item := range []struct {
		name, log, attempt string
		retry              bool
	}{
		{"first", transient, "1", true},
		{"second", transient, "2", true},
		{"last", transient, "3", false},
		{"compile", "error: failed to solve: executor failed: go build exited 1", "1", false},
		{"tls", strings.Replace(transient, "unexpected EOF", "x509: certificate signed by unknown authority", 1), "1", false},
		{"authentication", strings.Replace(transient, "unexpected EOF", "401 Unauthorized", 1), "1", false},
		{"unrelated", "error: test assertion failed: unexpected EOF", "1", false},
	} {
		t.Run(item.name, func(t *testing.T) {
			log := filepath.Join(t.TempDir(), "build.log")
			if err := os.WriteFile(log, []byte(item.log+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			// Execute only the pure predicate, never source the privileged fixture.
			cmd := exec.Command("bash", "-c", function+`release_registry_retryable "$1" "$2"`, "fixture", log, item.attempt)
			if got := cmd.Run() == nil; got != item.retry {
				t.Fatal("unexpected retry decision", got)
			}
		})
	}
}

// Scope guards supplement, but do not replace, the actual new-VM image test.
func TestPublicReleaseFixtureExtractsWithoutRuntimeSubstitution(t *testing.T) {
	root := filepath.Join("..", "..", "..", "test-env", "fixtures", "file-access-install")
	body, err := os.ReadFile(filepath.Join(root, "verify-public-release-image.py"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, required := range []string{"os.geteuid() != 0", "anas_fileaccess_fixture=1", "'{{.DockerRootDir}}'", "'/fixture/docker'",
		"container['State']['Status'] != 'created'", "container['State']['Pid'] != 0", "container['Mounts']",
		"expected[binary+'_sha256']", "'/inputs/formal-gopeed/engine/patches'", "'original_release_image': True",
		"'image_id': image['Id'], 'base_image_id': image['Id']", "path.chmod(0o600)"} {
		if !strings.Contains(text, required) {
			t.Fatal("missing immutable release verification", required)
		}
	}
	for _, prohibited := range []string{"run('commit'", "run('start'", "run('build'", "run('import'", "run('cp', str("} {
		if strings.Contains(text, prohibited) {
			t.Fatal("release verifier may replace or execute the extraction container", prohibited)
		}
	}
	body, err = os.ReadFile(filepath.Join(root, "native-ad-llng-ui-guest.sh"))
	if err != nil || !strings.Contains(string(body), "1:--public-release)") ||
		!strings.Contains(string(body), "ANAS_GOPEED_PUBLIC_RELEASE_IMAGE=1") ||
		!strings.Contains(string(body), "python3 /inputs/verify-public-release-image.py") {
		t.Fatal("original-release branch is not explicitly selected", err)
	}
}
