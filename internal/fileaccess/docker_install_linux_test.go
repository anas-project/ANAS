//go:build linux

package fileaccess

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// This test exercises the real Docker/kernel/one-shot-helper boundary, not
// AD identity resolution. Its synthetic identity is explicitly a fixture.
// It cannot select a remote endpoint or operate on an existing daemon.
func dockerInstallBoundary(t *testing.T) string {
	t.Helper()
	root := os.Getenv("ANAS_FILEACCESS_DOCKER_TEST_ROOT")
	if root == "" {
		t.Skip("dedicated offline Docker VM required")
	}
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, e := os.ReadFile("/proc/cmdline")
	if root != "/fixture/runtime-tests" || os.Geteuid() != 0 || err != nil || e != nil ||
		string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !strings.Contains(string(cmdline), "anas_fileaccess_fixture=1") {
		t.Fatal("not the explicitly selected disposable VM")
	}
	var info struct{ DockerRootDir string }
	body, err := dockerInstallCommand(t.Context(), nil, "info", "--format", "{{json .}}")
	if err != nil || json.Unmarshal(body, &info) != nil || info.DockerRootDir != "/fixture/docker" {
		t.Fatal("wrong Docker daemon", err)
	}
	if err := os.Mkdir(root, 0700); err != nil && !os.IsExist(err) {
		t.Fatal(err)
	}
	return root
}

func dockerInstallCommand(ctx context.Context, input io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/local/bin/docker", append([]string{"--host", "unix:///run/docker.sock"}, args...)...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client"}
	cmd.Stdin = input
	return cmd.CombinedOutput()
}

func dockerInstallImage(t *testing.T, root string) string {
	t.Helper()
	file, err := os.CreateTemp(root, "image-*.tar")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	defer os.Remove(file.Name())
	archive := tar.NewWriter(file)
	for name, source := range map[string]string{
		"file-access-prepare": "/inputs/bin/file-access-prepare",
		"file-access-guard":   "/inputs/bin/file-access-guard",
		"fixture-test":        os.Args[0],
	} {
		f, err := os.Open(source)
		if err != nil {
			t.Fatal(err)
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: st.Size()}); err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(archive, f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	name := "anas-fileaccess-fixture:" + strconv.Itoa(os.Getpid())
	body, err := dockerInstallCommand(t.Context(), file, "import", "-", name)
	if err != nil {
		t.Fatalf("import isolated test image: %v %s", err, body)
	}
	t.Cleanup(func() { _, _ = dockerInstallCommand(context.Background(), nil, "image", "rm", name) })
	return name
}

// TEST_CASES: FILEACCESS-T-022
func TestDockerInstalledPreparationAndActualIdentity(t *testing.T) {
	root := dockerInstallBoundary(t)
	image := dockerInstallImage(t, root)
	base, err := os.MkdirTemp(root, "instance-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	source := filepath.Join(base, "downloads")
	if os.Mkdir(source, 0700) != nil || os.Chown(source, 20001, 20000) != nil {
		t.Fatal("source fixture")
	}
	file, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil {
		t.Fatal("source metadata")
	}
	digest, err := runtimePermissionDigest(int(file.Fd()), st)
	file.Close()
	if err != nil {
		t.Fatal(err)
	}
	set, _, _ := runtimeFixture(t)
	set.Bindings[0].Result.Binding = &Binding{Source: source, ReadOnly: false, Device: uint64(st.Dev), Inode: st.Ino, ACLProfile: "posix_basic", ACLDigest: digest}
	var objects [3]ObjectReference
	roots := [3]string{filepath.Join(base, "state"), filepath.Join(base, "config"), filepath.Join(base, "ipc")}
	for i, path := range roots {
		if os.Mkdir(path, 0700) != nil || os.Chown(path, 1000, 1000) != nil {
			t.Fatal("application fixture")
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		objects[i] = applicationObject(int(f.Fd()))
		f.Close()
	}
	plan := ApplicationPlan{Schema: ApplicationSchema, Instance: "fixture-instance", Runtime: set, ControllerGID: 1000, State: objects[0], Config: objects[1], IPC: objects[2], Files: map[string][]byte{"config.json": []byte(`{"test":"synthetic fixture only"}`)}}
	body, err := json.Marshal(plan)
	if err != nil || plan.Validate() != nil {
		t.Fatal("invalid fixture plan", err)
	}
	prepare := []string{"run", "--rm", "--network=none", "--user=0:0", "--read-only", "--cap-drop=ALL", "--cap-add=CHOWN", "--cap-add=DAC_OVERRIDE", "--cap-add=FOWNER", "--security-opt=no-new-privileges:true", "--env", "ANAS_FILE_ACCESS_APPLICATION_REQUEST=" + string(body)}
	for i, target := range []string{"/state", "/config", "/ipc"} {
		prepare = append(prepare, "--mount", "type=bind,src="+roots[i]+",dst="+target)
	}
	output, err := dockerInstallCommand(t.Context(), nil, append(append([]string{}, prepare...), "--entrypoint=/file-access-prepare", image)...)
	if err != nil || strings.TrimSpace(string(output)) != `{"prepared":true}` {
		diagnostic, _ := dockerInstallCommand(t.Context(), nil, append(append([]string{}, prepare...), "--entrypoint=/fixture-test", image, "-test.run=^TestDockerPreparationDiagnostic$")...)
		t.Fatalf("actual three-capability preparation: %v %s\n%s", err, output, diagnostic)
	}
	output, err = dockerInstallCommand(t.Context(), nil, append(append([]string{}, prepare...), "--entrypoint=/fixture-test", image, "-test.run=^TestDockerPreparationDiagnostic$")...)
	if err != nil || !bytes.Contains(output, []byte("PREPARATION_CAPABILITIES_VERIFIED")) {
		t.Fatalf("actual helper credentials: %v %s", err, output)
	}
	for _, mode := range []string{"valid", "extra-group", "wrong-uid", "config-rw", "config-not-exact", "config-shadow", "wrong-inode"} {
		t.Run(mode, func(t *testing.T) {
			args := []string{"run", "--rm", "--network=none", "--user=20001:20000", "--group-add=20002", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges:true", "--env", "ANAS_DOCKER_FIXTURE_PAYLOAD=" + mode, "--entrypoint=/file-access-guard"}
			if mode == "extra-group" {
				args = append(args, "--group-add=30000")
			}
			if mode == "wrong-uid" {
				args = append(args, "--user=20003:20000")
			}
			config := ",readonly"
			if mode == "config-rw" {
				config = ""
			}
			mountSource := source
			if mode == "wrong-inode" {
				mountSource = filepath.Join(base, "replacement")
				if os.Mkdir(mountSource, 0700) != nil || os.Chown(mountSource, 20001, 20000) != nil {
					t.Fatal("replacement fixture")
				}
			}
			configurationMount := "type=bind,src=" + roots[1] + ",dst=/run/anas/file-access" + config
			if mode == "config-not-exact" {
				parent := filepath.Join(base, "config-parent")
				if os.Mkdir(parent, 0755) != nil || os.Rename(roots[1], filepath.Join(parent, "file-access")) != nil {
					t.Fatal("non-exact config fixture")
				}
				defer func() {
					if err := os.Rename(filepath.Join(parent, "file-access"), roots[1]); err != nil {
						t.Error("restore fixture configuration", err)
					}
				}()
				configurationMount = "type=bind,src=" + parent + ",dst=/run/anas,readonly"
			}
			for _, mount := range []string{"type=bind,src=" + mountSource + ",dst=/downloads", "type=bind,src=" + roots[0] + ",dst=/state", configurationMount, "type=bind,src=" + roots[2] + ",dst=/run/fixture"} {
				args = append(args, "--mount", mount)
			}
			if mode == "config-shadow" {
				args = append(args, "--mount", "type=bind,src="+filepath.Join(roots[1], "config.json")+",dst=/run/anas/file-access/config.json")
			}
			args = append(args, image, "/fixture-test", "-test.run=^TestDockerFixturePayload$")
			output, err := dockerInstallCommand(t.Context(), nil, args...)
			if mode == "valid" {
				if err != nil || !bytes.Contains(output, []byte("ACTUAL_PAYLOAD_WRITE_VERIFIED")) {
					t.Fatalf("actual payload: %v %s", err, output)
				}
				info, err := os.Stat(filepath.Join(source, "valid"))
				if err != nil {
					t.Fatal(err)
				}
				owner := info.Sys().(*syscall.Stat_t)
				if owner.Uid != 20001 || owner.Gid != 20000 || info.Mode().Perm() != 0600 {
					t.Fatal("wrong actual file owner/mode", owner.Uid, owner.Gid, info.Mode())
				}
			} else {
				if err == nil {
					t.Fatalf("unsafe container executed payload: %s", output)
				}
				if _, err := os.Stat(filepath.Join(mountSource, mode)); !os.IsNotExist(err) {
					t.Fatal("rejected payload wrote a file")
				}
			}
		})
	}
}

func TestDockerPreparationDiagnostic(t *testing.T) {
	if os.Getenv("ANAS_FILE_ACCESS_APPLICATION_REQUEST") == "" {
		return
	}
	status, err := readRuntimeProc("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseProcessStatus(status)
	if err != nil || p.UIDs != [4]uint32{} || p.GIDs != [4]uint32{} || !p.NoNewPrivileges || p.Capabilities[1] != 11 || p.Capabilities[2] != 11 {
		t.Fatal("not the exact three capabilities", p, err)
	}
	plan, err := ParseApplicationPlan([]byte(os.Getenv("ANAS_FILE_ACCESS_APPLICATION_REQUEST")))
	if err != nil {
		t.Fatal(err)
	}
	if err := PrepareApplication(t.Context(), plan); err != nil {
		t.Fatal("diagnostic preparation", err)
	}
	fmt.Println("PREPARATION_CAPABILITIES_VERIFIED")
}

func TestDockerFixturePayload(t *testing.T) {
	mode := os.Getenv("ANAS_DOCKER_FIXTURE_PAYLOAD")
	if mode == "" {
		return
	}
	if os.Geteuid() != 20001 {
		t.Fatal("wrong real payload identity")
	}
	if err := os.WriteFile("/downloads/"+mode, []byte("actual Docker write"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("/state/progress", []byte("retained state"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("/run/anas/file-access/config.json", []byte("must not write"), 0600); !errors.Is(err, syscall.EROFS) {
		t.Fatal("configuration is not kernel read-only", err)
	}
	fmt.Println("ACTUAL_PAYLOAD_WRITE_VERIFIED")
}
