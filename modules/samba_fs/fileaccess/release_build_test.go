package fileaccess

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TEST_CASES: FILEACCESS-T-028
func TestSMBReleaseNativeGuestGuardsAndSignalExit(t *testing.T) {
	data, err := os.ReadFile("../../../test-env/fixtures/file-access-install/native-guest.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	guards, _, ok := strings.Cut(text, "mkdir -p /run/anas-fileaccess-install")
	if !ok {
		t.Fatal("native fixture initialization boundary missing")
	}
	for _, guard := range []string{`test "$(id -u)" = 0`, `test "$(uname -m)" = x86_64`,
		"anas_fileaccess_fixture=1 /proc/cmdline", "/var/lib/cloud/data/instance-id", "anas-fa-native-*",
		"test ! -e /fixture", "test ! -e /run/docker.sock", "sha256sum -c --strict checksums.sha256"} {
		if !strings.Contains(guards, guard) {
			t.Fatalf("mutation precedes required guard %q", guard)
		}
	}
	_, cleanup, ok := strings.Cut(text, `docker_pid=""`)
	if !ok {
		t.Fatal("missing bounded child cleanup")
	}
	cleanup, _, ok = strings.Cut(cleanup, "\nmkdir /inputs/docker-tools")
	if !ok {
		t.Fatal("cleanup boundary missing")
	}
	for _, mode := range []struct {
		action string
		code   int
	}{{"exit 0", 0}, {"exit 7", 7}, {"kill -TERM $$", 143}, {"kill -INT $$", 130}} {
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		cmd := exec.CommandContext(ctx, "bash", "-c", "set -euo pipefail; docker_pid=''; sync() { :; };\n"+cleanup+"\n"+mode.action)
		output, err := cmd.CombinedOutput()
		cancel()
		code := 0
		if err != nil {
			if exit, ok := err.(*exec.ExitError); ok {
				code = exit.ExitCode()
			} else {
				t.Fatal(err)
			}
		}
		if code != mode.code || !strings.Contains(string(output), "ANAS_NATIVE_RELEASE_EXIT="+strconv.Itoa(mode.code)) {
			t.Fatal("deadline/error misreported as successful release", mode, code, string(output), err)
		}
	}
}

// TEST_CASES: FILEACCESS-T-028
func TestSMBReleaseBuilderUsesActualMachineArchitecture(t *testing.T) {
	body, err := os.ReadFile("../../../test-env/fixtures/file-access-install/build-release.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, block, ok := strings.Cut(string(body), `case "$(uname -m)" in`)
	if !ok {
		t.Fatal("builder does not use the actual kernel architecture")
	}
	block = `case "$(uname -m)" in` + strings.SplitN(block, "\nesac", 2)[0] + "\nesac\nprintf '%s' \"$builder_arch\""
	for machine, expected := range map[string]string{"aarch64": "arm64", "x86_64": "amd64", "unverified": ""} {
		cmd := exec.Command("bash", "-eu", "-c", `uname() { printf '%s' "$FIXTURE_MACHINE"; }; `+block)
		cmd.Env = append(os.Environ(), "FIXTURE_MACHINE="+machine)
		output, err := cmd.CombinedOutput()
		if expected == "" {
			if err == nil {
				t.Fatal("unsupported native builder was accepted")
			}
		} else if err != nil || string(output) != expected {
			t.Fatal(machine, string(output), err)
		}
	}
}

// TEST_CASES: FILEACCESS-T-028
// This is a source contract, not an image-build or architecture acceptance.
// The installed test separately runs the exact Dockerfile and its entrypoint.
func TestSMBReleaseBuildDeclaresRuntimeToolsAndPinnedNativeSource(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "samba_fs", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	for _, name := range []string{"actionabi", "fileaccess", "securefs"} {
		line := "COPY --from=shared internal/" + name + " ./internal/" + name
		if !strings.Contains(text, line) {
			t.Fatalf("file-access builder omits its shared package %s", name)
		}
	}
	runtime, build, ok := strings.Cut(text, "FROM samba_runtime AS native_build")
	if !ok {
		t.Fatal("missing separate native build stage")
	}
	for _, required := range []string{"krb5-user", "bind9-host", "http://ports.ubuntu.com", "samba=${SAMBA_PACKAGE_VERSION}", "SAMBA_PACKAGE_VERSION=2:4.23.6+dfsg-1ubuntu2.2"} {
		if !strings.Contains(runtime, required) {
			t.Fatalf("missing runtime input %q", required)
		}
	}
	for _, required := range []string{"ARG SAMBA_SOURCE_URL=", `"$SAMBA_SOURCE_URL"`, "5bdfd84a100c16b28e81afa3226cbc4df6c33687ddbb606999a60b7aa4e0703f", "sha256sum -c -", "extractall(filter='data')"} {
		if !strings.Contains(build, required) {
			t.Fatalf("unverified native source: missing %q", required)
		}
	}
	_, final, ok := strings.Cut(build, "FROM samba_runtime\n")
	if !ok || !strings.Contains(final, "COPY --from=native_build --chmod=0644 /out/anas_home.so /tmp/anas_home.so") || strings.Contains(final, "apt-get install") {
		t.Fatal("final image must receive only the built extension, not a compiler/source stage")
	}
}

// TEST_CASES: FILEACCESS-T-028
func TestSMBReleaseOnLinkDCDoesNotRequireDefaultRoute(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "samba_fs", "root", "etc", "cont-init.d", "11-samba_fs.sh"))
	if err != nil {
		t.Fatal(err)
	}
	_, route, ok := strings.Cut(string(data), "# canonical name is independently mapped to that bridge above for Kerberos/RPC.\n")
	if !ok {
		t.Fatal("route block missing")
	}
	route, _, ok = strings.Cut(route, "\n# dns\n")
	if !ok {
		t.Fatal("route block boundary missing")
	}
	for _, mode := range []string{"on-link", "routed", "no-route"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			trace := filepath.Join(dir, "trace")
			fake := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$TRACE\"\nif [ \"$*\" = 'route show default' ] && [ \"$MODE\" = routed ]; then echo 'default via 192.0.2.1 dev eth0'; fi\n"
			if os.WriteFile(filepath.Join(dir, "ip"), []byte(fake), 0700) != nil {
				t.Fatal("fake ip")
			}
			transport := "192.0.2.11"
			if mode == "on-link" {
				transport = "192.0.2.10"
			}
			cmd := exec.Command("bash", "-eu", "-c", route)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "TRACE="+trace, "MODE="+mode, "SAMBA_DC_DNS_SERVER=192.0.2.10", "SAMBA_FS_DC_TRANSPORT_IP="+transport)
			body, err := cmd.CombinedOutput()
			calls, _ := os.ReadFile(trace)
			switch mode {
			case "on-link":
				if err != nil || len(calls) != 0 {
					t.Fatal("on-link authority required a default route", err, string(body), string(calls))
				}
			case "routed":
				if err != nil || string(calls) != "route show default\nroute replace 192.0.2.10/32 via 192.0.2.11 dev eth0\n" {
					t.Fatal("incorrect explicit host route", err, string(calls))
				}
			case "no-route":
				if err == nil || strings.Contains(string(calls), "route replace") {
					t.Fatal("missing routed interface was ignored", string(body))
				}
			}
		})
	}
}
