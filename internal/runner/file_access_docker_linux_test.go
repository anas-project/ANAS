//go:build linux

package runner

import (
	"archive/tar"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/compose"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	sambafiles "github.com/anas-project/ANAS/modules/samba_fs/fileaccess"
)

const dockerFileFixture = "/fixture/core-file-install"

func fileInstallDocker(ctx context.Context, input io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/local/bin/docker", append([]string{"--host", "unix:///run/docker.sock"}, args...)...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client"}
	cmd.Stdin = input
	return cmd.CombinedOutput()
}

// TEST_CASES: FILEACCESS-T-023
func TestFileAccessInstalledCoreComposeLifecycle(t *testing.T) {
	if os.Getenv("ANAS_FILEACCESS_DOCKER_TEST_ROOT") == "" {
		t.Skip("dedicated offline Docker VM required")
	}
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, e := os.ReadFile("/proc/cmdline")
	if os.Geteuid() != 0 || err != nil || e != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !strings.Contains(string(cmdline), "anas_fileaccess_fixture=1") {
		t.Fatal("not a disposable fixture")
	}
	body, err := fileInstallDocker(t.Context(), nil, "info", "--format", "{{.DockerRootDir}}")
	if err != nil || strings.TrimSpace(string(body)) != "/fixture/docker" {
		t.Fatal("wrong daemon", err)
	}
	if err := os.Mkdir(dockerFileFixture, 0755); err != nil {
		t.Fatal("fixture must be new", err)
	}
	defer os.RemoveAll(dockerFileFixture)
	image := "anas-core-file-fixture:" + strconv.Itoa(os.Getpid())
	tarfile, err := os.CreateTemp(dockerFileFixture, "image-*.tar")
	if err != nil {
		t.Fatal(err)
	}
	defer tarfile.Close()
	archive := tar.NewWriter(tarfile)
	for name, path := range map[string]string{"fixture-test": os.Args[0], "file-access-guard": "/inputs/bin/file-access-guard", "file-access-prepare": "/inputs/bin/file-access-prepare"} {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		if err := archive.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: info.Size()}); err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(archive, f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if archive.Close() != nil {
		t.Fatal("image archive")
	}
	tarfile.Seek(0, 0)
	if body, err := fileInstallDocker(t.Context(), tarfile, "import", "-", image); err != nil {
		t.Fatalf("image import: %v %s", err, body)
	}
	t.Cleanup(func() { _, _ = fileInstallDocker(context.Background(), nil, "image", "rm", image) })
	workspace := filepath.Join(dockerFileFixture, "workspace")
	if os.Mkdir(workspace, 0700) != nil || os.Chown(workspace, 1000, 1000) != nil {
		t.Fatal("controller workspace")
	}
	// The Provider's userdata is root-controlled. The controller may traverse
	// its workspace but does not acquire the user's personal-file identity.
	for _, path := range []string{filepath.Join(workspace, "userdata"), filepath.Join(workspace, "userdata", "sample_files"), filepath.Join(workspace, "provider-state")} {
		if os.Mkdir(path, 0755) != nil {
			t.Fatal("Provider roots")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFileAccessDockerController$")
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "ANAS_FILEACCESS_CONTROLLER_WORKSPACE=" + workspace, "ANAS_FILEACCESS_TEST_IMAGE=" + image, "DOCKER_HOST=unix:///run/docker.sock", "HOME=/fixture", "TMPDIR=/tmp"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 1000, Gid: 1000, Groups: []uint32{1000}}, Pdeathsig: syscall.SIGKILL}
	body, err = cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(body), "CORE_COMPOSE_FILE_ACCESS_VERIFIED") {
		t.Fatalf("actual Core lifecycle: %v\n%s", err, body)
	}
	path := filepath.Join(workspace, "userdata/sample_files/Home/alice/Downloads/result")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal("payload did not write", err)
	}
	st := info.Sys().(*syscall.Stat_t)
	if st.Uid != 20001 || st.Gid != 20000 || info.Mode().Perm() != 0600 {
		t.Fatal("wrong file identity")
	}
	progress, err := os.ReadFile(filepath.Join(workspace, "data/sample_editor/instances/person/progress"))
	if err != nil || string(progress) != "retained application progress" {
		t.Fatal("repeated preparation lost state", err)
	}
}

func TestFileAccessDockerController(t *testing.T) {
	workspace := os.Getenv("ANAS_FILEACCESS_CONTROLLER_WORKSPACE")
	if workspace == "" {
		return
	}
	if workspace != dockerFileFixture+"/workspace" || os.Geteuid() != 1000 {
		t.Fatal("controller fixture boundary")
	}
	image := os.Getenv("ANAS_FILEACCESS_TEST_IMAGE")
	if !strings.HasPrefix(image, "anas-core-file-fixture:") {
		t.Fatal("fixture image")
	}
	base := filepath.Join(workspace, ".anas")
	modules := filepath.Join(base, "deployments/dep-install/modules")
	providerDir, consumerDir := filepath.Join(modules, "sample_files"), filepath.Join(modules, "sample_editor")
	for _, path := range []string{providerDir, consumerDir} {
		if os.MkdirAll(path, 0700) != nil {
			t.Fatal("artifact directories")
		}
	}
	env := map[string]string{"DATA_PATH": filepath.Join(workspace, "data"), "USER_DATA_PATH": filepath.Join(workspace, "userdata"), "CONTAINER_PREFIX": "core_file_install_", fileAccessProviderRootEnv: filepath.Join(workspace, "userdata/sample_files"), "ANAS_DEPLOYMENT_ID": "dep-install", "ANAS_MODULE_SHARED_RUNTIME_STATE_PATH": filepath.Join(base, "runtime-state/shared/sample_editor"), "ANAS_MODULE_RUNTIME_STATE_PATH": filepath.Join(base, "runtime-state/deployments/dep-install/sample_editor")}
	writeJSON := func(path string, value any) {
		t.Helper()
		body, err := json.Marshal(value)
		if err != nil || os.WriteFile(path, body, 0600) != nil {
			t.Fatal("fixture write", err)
		}
	}
	for _, dir := range []string{providerDir, consumerDir} {
		if err := writeEnv(filepath.Join(dir, ".env"), env); err != nil {
			t.Fatal(err)
		}
	}
	providerCompose := map[string]any{"services": map[string]any{"files": map[string]any{"image": image, "network_mode": "none", "entrypoint": []string{"/fixture-test", "-test.run=^TestFileAccessDockerIdle$"}, "volumes": []string{env[fileAccessProviderRootEnv] + ":/userdata", filepath.Join(workspace, "provider-state") + ":/provider-state"}}}}
	writeJSON(filepath.Join(providerDir, "compose.json"), providerCompose)
	consumerCompose := map[string]any{"services": map[string]any{
		"controller": map[string]any{"image": image, "network_mode": "none", "entrypoint": []string{"/fixture-test", "-test.run=^TestFileAccessDockerIdle$"}},
		"editor": map[string]any{"image": image, "network_mode": "none", "user": "65534:65534", "entrypoint": []string{"/file-access-guard", "/fixture-test", "-test.run=^TestFileAccessDockerPayload$"}, "command": []string{}, "healthcheck": map[string]bool{"disable": true}, "read_only": true, "restart": "no", "cap_drop": []string{"ALL"}, "security_opt": []string{"no-new-privileges:true"}, "volumes": []any{
			fileInstallBind(filepath.Join(workspace, "data/sample_editor/instances/person"), "/state", false), fileInstallBind(filepath.Join(workspace, "data/sample_editor/configs/person"), "/run/anas/file-access", true), fileInstallBind(filepath.Join(base, "runtime-state/shared/sample_editor/communications/person"), "/run/editor", false)}},
		"prepare": map[string]any{"image": image, "network_mode": "none", "entrypoint": []string{"/file-access-prepare"}, "command": []string{}, "user": "0:0", "read_only": true, "restart": "no", "cap_drop": []string{"ALL"}, "cap_add": []string{"CHOWN", "DAC_OVERRIDE", "FOWNER"}, "security_opt": []string{"no-new-privileges:true"}},
	}}
	writeJSON(filepath.Join(consumerDir, "compose.json"), consumerCompose)
	spec := fileaccess.Spec{Actor: "11111111-1111-4111-8111-111111111111", Scope: "personal", Purpose: "downloads", Access: "read_write", Service: "editor", Target: "/downloads", DeletionPolicy: "retain"}
	decl := &fileaccess.Declaration{Schema: fileaccess.DeclarationSchema, PreparationService: "prepare", Instances: []fileaccess.InstanceRequest{{ID: "person", Service: "editor", IPCTargets: []string{"/run/editor"}, Resources: []fileaccess.ResourceIntent{{ID: "downloads", Spec: spec}}}}}
	mod := Module{Name: "sample_editor", SourceDir: consumerDir, RuntimeType: "compose", ComposeFile: "compose.json", FileAccess: decl, ManagedInstances: &deployment.ManagedInstances{Schema: deployment.ManagedInstancesSchema, ControllerService: "controller", Instances: map[string]string{"person": "editor"}}}
	operations := map[string]ProviderOperation{}
	for _, operation := range []string{"ensure", "inspect"} {
		operations[operation] = ProviderOperation{Runtime: "compose_exec", Service: "files", Command: []string{"/fixture-test", "-test.run=^TestFileAccessDockerProvider$", "--", operation}}
	}
	provider := Module{Name: "sample_files", SourceDir: providerDir, RuntimeType: "compose", ComposeFile: "compose.json", ContractProviders: []ContractProvider{{Name: fileaccess.Contract, Version: fileaccess.Version, Interface: fileaccess.Interface, Operations: operations}}}
	raw, _ := json.Marshal(spec)
	var intent map[string]any
	json.Unmarshal(raw, &intent)
	a := &app{workspace: workspace, base: base, artifactRoot: modules, env: env, envOwner: map[string]string{}, reg: map[string]Module{mod.Name: mod, provider.Name: provider}, resourceRequests: []ResourceRequest{{Consumer: mod.Name, ID: "downloads", Contract: fileaccess.Contract, ContractVersion: fileaccess.Version, Provider: provider.Name, Interface: fileaccess.Interface, Spec: intent}}, compose: compose.CLI{Bin: []string{"/usr/local/bin/docker", "--host", "unix:///run/docker.sock", "compose"}}, commandContext: t.Context()}
	defer func() {
		_ = a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "down", "--timeout", "1")
		_ = a.runCompose(providerDir, provider.Name, provider.ComposeFile, env, "down", "--timeout", "1")
	}()
	if err := a.runCompose(providerDir, provider.Name, provider.ComposeFile, env, "up", "-d", "files"); err != nil {
		t.Fatal(err)
	}
	if err := applyHookRuntimeFiles(env["ANAS_MODULE_RUNTIME_STATE_PATH"], map[string]string{"applications/person/config.json": `{"fixture":true}`}); err != nil {
		t.Fatal(err)
	}
	if err := a.prepareFileAccessModule(mod, modules); err != nil {
		t.Fatal("real Provider/helper activation", err)
	}
	set, err := a.verifyFileAccessInstance(mod, "person")
	if err != nil || set.Bindings[0].Result.Identity.UID != 20001 {
		t.Fatal("real prepared runtime", err)
	}
	if err := a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "create", "--no-build", "editor"); err != nil {
		t.Fatal(err)
	}
	if err := a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "start", "editor"); err != nil {
		t.Fatal(err)
	}
	id, err := a.outputCompose(consumerDir, mod.Name, mod.ComposeFile, env, "ps", "-aq", "editor")
	if err != nil {
		t.Fatal(err)
	}
	status, err := fileInstallDocker(t.Context(), nil, "wait", strings.TrimSpace(id))
	if err != nil || strings.TrimSpace(string(status)) != "0" {
		t.Fatal("payload outcome", string(status), err)
	}
	logs, _ := fileInstallDocker(t.Context(), nil, "logs", strings.TrimSpace(id))
	if !strings.Contains(string(logs), "CORE_PAYLOAD_WRITE_VERIFIED") {
		t.Fatal("payload evidence", string(logs))
	}
	// The same real preparation pass must preserve state and keep the same
	// personal object; a repeated apply cannot silently switch ownership.
	if err := a.prepareFileAccessModule(mod, modules); err != nil {
		t.Fatal("idempotent re-apply", err)
	}
	again, err := a.verifyFileAccessInstance(mod, "person")
	if err != nil || *again.Bindings[0].Result.Binding != *set.Bindings[0].Result.Binding {
		t.Fatal("repeated preparation replaced the file object", err)
	}
	// A protected runtime projection is mandatory independently of the
	// retained container object. Removing it must block another start, while
	// ordinary stop/down remains available for withdrawal and cleanup.
	if err := os.Remove(filepath.Join(a.fileAccessRuntimeDirectory(mod.Name), "runtime.json")); err != nil {
		t.Fatal(err)
	}
	if err := a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "start", "editor"); err == nil {
		t.Fatal("unprepared existing container restarted")
	}
	if err := a.runCompose(consumerDir, mod.Name, mod.ComposeFile, env, "stop", "--timeout", "1", "editor"); err != nil {
		t.Fatal("withdrawal blocked by missing projection", err)
	}
	fmt.Println("CORE_COMPOSE_FILE_ACCESS_VERIFIED")
}

func fileInstallBind(source, target string, readonly bool) map[string]any {
	return map[string]any{"type": "bind", "source": source, "target": target, "read_only": readonly, "bind": map[string]bool{"create_host_path": false}}
}

func TestFileAccessDockerIdle(t *testing.T) {
	if os.Args[0] != "/fixture-test" {
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	<-ctx.Done()
	os.Exit(0)
}

// TEST_CASES: GPD-T-008
func TestFileAccessDockerProvider(t *testing.T) {
	raw := os.Getenv(fileAccessRequestEnv)
	if raw == "" {
		return
	}
	request, err := fileaccess.ParseRequest([]byte(raw))
	if err != nil {
		os.Exit(81)
	}
	second := os.Getenv("ANAS_GOPEED_MULTI") == "1" && request.Spec.Actor == multiHTTPAnchor && request.Context.Consumer == "gopeed"
	if request.Spec.Actor != "11111111-1111-4111-8111-111111111111" && !second {
		os.Exit(82)
	}
	// Identity is a known synthetic fixture. Directory preparation and Core
	// execution below are the production implementations, not a JSON stub.
	candidate := sambafiles.Candidate{Identity: fileaccess.Identity{Anchor: request.Spec.Actor, Authority: "S-1-5-21-111-222-333", Principal: "S-1-5-21-111-222-333-1101", UID: 20001, GID: 20000, Groups: []uint32{20000, 20002}}, Mapping: fileaccess.MappingObservation{UIDMap: "0 0 4294967295", GIDMap: "0 0 4294967295"}, AccountName: "alice", HomeRelative: "Home/alice"}
	if second {
		candidate.Identity.Principal = "S-1-5-21-111-222-333-1102"
		candidate.Identity.UID = 20003
		candidate.AccountName = "bob"
		candidate.HomeRelative = "Home/bob"
	}
	preparer, err := sambafiles.NewDirectoryPreparer(sambafiles.PreparationConfig{DataRoot: "/userdata", StateRoot: "/provider-state/claims", HostRoot: dockerFileFixture + "/workspace/userdata/sample_files"})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(83)
	}
	var object sambafiles.DirectoryObservation
	if os.Args[len(os.Args)-1] == "ensure" {
		object, err = preparer.EnsurePersonal(t.Context(), candidate, request.Spec.Purpose)
	} else {
		object, err = preparer.InspectPersonal(t.Context(), candidate, request.Spec.Purpose)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(84)
	}
	digest, _ := request.Spec.Digest()
	result := fileaccess.Result{APIVersion: fileaccess.APIVersion, Stage: fileaccess.StagePrepared, Context: request.Context, SpecDigest: digest, Identity: candidate.Identity, Mapping: candidate.Mapping, Binding: &fileaccess.Binding{Source: object.Source, ReadOnly: false, Device: object.Device, Inode: object.Inode, ACLProfile: "posix_basic", ACLDigest: object.ACLDigest}}
	if json.NewEncoder(os.Stdout).Encode(result) != nil {
		os.Exit(85)
	}
	os.Exit(0)
}

func TestFileAccessDockerPayload(t *testing.T) {
	if os.Args[0] != "/fixture-test" {
		return
	}
	if os.Geteuid() != 20001 || os.Getegid() != 20000 {
		t.Fatal("wrong actual identity")
	}
	if os.WriteFile("/downloads/result", []byte("Core + Compose actual write"), 0600) != nil {
		t.Fatal("actual download write")
	}
	if os.WriteFile("/state/progress", []byte("retained application progress"), 0600) != nil {
		t.Fatal("actual state write")
	}
	fmt.Println("CORE_PAYLOAD_WRITE_VERIFIED")
}
