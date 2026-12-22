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
	alpineEOF := `error: failed to solve: alpine/git:2.49.1: failed to resolve source metadata for docker.io/alpine/git:2.49.1: failed to do request: Head "https://registry-1.docker.io/v2/alpine/git/manifests/2.49.1": EOF`
	transient := `error: failed to solve: failed to fetch anonymous token: Get "https://ghcr.io/token?scope=repository%3Acirruslabs%2Fflutter%3Apull&service=ghcr.io": unexpected EOF`
	short := "error: failed to solve: failed to compute cache key: short read: expected 752899859 bytes but got 354266368: unexpected EOF"
	layer := "#29 [ui 1/4] FROM ghcr.io/cirruslabs/flutter:3.41.6@sha256:" + strings.Repeat("a", 64) + "\n#29 sha256:" + strings.Repeat("b", 64) + " 353.37MB / 752.90MB 445.5s\n" + short
	pubEOF := `git clone --mirror https://github.com/GopeedLab/flutter_inappwebview.git /root/.pub-cache/_temp/dirtest
fetch-pack: unexpected disconnect while reading sideband packet
fatal: early EOF
error: failed to solve: process "/bin/sh -c flutter pub get && flutter build web --no-web-resources-cdn && dart ../../.github/workflows/scripts/flutter_local_font.dart" did not complete successfully: exit code: 69`
	gitDNS := `#32 10.15 fatal: unable to access 'https://github.com/GopeedLab/gopeed.git/': Could not resolve host: github.com
error: failed to solve: process "/bin/sh -c git init && git remote add origin https://github.com/GopeedLab/gopeed.git && git fetch --depth=1 origin refs/tags/v2.0.0-beta.4 && git checkout --detach FETCH_HEAD && test \"$(git rev-parse HEAD)\" = ebfd113360cc72a0713dc660d26182ba79e0ac3d" did not complete successfully: exit code: 128`
	moduleEOF := `read "https://proxy.golang.org/github.com/klauspost/compress/@v/v1.18.0.zip": unexpected EOF
error: failed to solve: process "/bin/sh -c CGO_ENABLED=0 go build -tags nosqlite,web -o /out/gopeed ./cmd/web" did not complete successfully: exit code: 1`
	moduleModEOF := strings.NewReplacer("read ", "Get ", ".zip", ".mod", "go build -tags", "go build -mod=readonly -tags").Replace(moduleEOF)
	dnsTimeout := strings.Replace(transient, "unexpected EOF", "dial tcp: lookup ghcr.io on 127.0.0.1:53: read udp 127.0.0.1:37371->127.0.0.1:53: i/o timeout", 1)
	for _, item := range []struct {
		name, log, attempt string
		retry              bool
	}{
		{"pinned manifest EOF", alpineEOF, "2", true},
		{"manifest exhausted", alpineEOF, "3", false},
		{"manifest certificate", strings.Replace(alpineEOF, "EOF", "certificate verification failed", 1), "1", false},
		{"manifest unrelated registry", strings.Replace(alpineEOF, "registry-1.docker.io", "other.test", 1), "1", false},
		{"module zip", moduleEOF, "1", true},
		{"read-only module manifest", moduleModEOF, "2", true},
		{"manifest other proxy", strings.Replace(moduleModEOF, "proxy.golang.org", "other.test", 1), "1", false},
		{"manifest compile", strings.Replace(moduleModEOF, "unexpected EOF", "undefined: Foo", 1), "1", false},
		{"module exhausted", moduleEOF, "3", false},
		{"module certificate", strings.Replace(moduleEOF, "unexpected EOF", "certificate verification failed", 1), "1", false},
		{"module host", strings.Replace(moduleEOF, "proxy.golang.org", "other.test", 1), "1", false},
		{"module compile", strings.Replace(moduleEOF, "unexpected EOF", "undefined: Foo", 1), "1", false},
		{"pub EOF", pubEOF, "1", true},
		{"pub final", pubEOF, "3", false},
		{"unrelated pub dependency", strings.Replace(pubEOF, "flutter_inappwebview", "other", 1), "1", false},
		{"pub build error", strings.Replace(pubEOF, "code: 69", "code: 1", 1), "1", false},
		{"pinned git DNS", gitDNS, "1", true},
		{"git final attempt", gitDNS, "3", false},
		{"wrong git tag", strings.Replace(gitDNS, "beta.4", "beta.5", 1), "2", false},
		{"git TLS", strings.Replace(gitDNS, "Could not resolve host", "certificate verification failed", 1), "1", false},
		{"first", transient, "1", true},
		{"partial image layer", layer, "2", true},
		{"partial image exhausted", layer, "3", false},
		{"no layer evidence", short, "1", false},
		{"wrong image", strings.Replace(layer, "ghcr.io", "other.test", 1), "1", false},
		{"guest resolver timeout", dnsTimeout, "1", true},
		{"guest resolver final attempt", dnsTimeout, "3", false},
		{"other resolver", strings.ReplaceAll(dnsTimeout, "127.0.0.1", "192.0.2.5"), "1", false},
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
	if err != nil || !strings.Contains(string(body), "1:--public-release|1:--public-home|1:--public-rename|1:--public-copy|1:--public-owner)") ||
		!strings.Contains(string(body), "--setenv=ANAS_RELEASE_COPY=1 --setenv=ANAS_RELEASE_HOME=1") ||
		!strings.Contains(string(body), `docker create --network none "$llng"`) ||
		!strings.Contains(string(body), `docker cp "$cid:/usr/share/perl5/$path" "/inputs/llng/$path"`) ||
		!strings.Contains(string(body), "ANAS_GOPEED_PUBLIC_RELEASE_IMAGE=1") ||
		!strings.Contains(string(body), "python3 /inputs/verify-public-release-image.py") {
		t.Fatal("original-release branch is not explicitly selected", err)
	}
}
