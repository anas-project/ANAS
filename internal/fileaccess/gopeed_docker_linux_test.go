//go:build linux

package fileaccess_test

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimeguard"
	"golang.org/x/sys/unix"
)

const installedGopeedToken = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func installedEngineDocker(ctx context.Context, input io.Reader, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/local/bin/docker", append([]string{"--host", "unix:///run/docker.sock"}, args...)...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client"}
	cmd.Stdin = input
	return cmd.CombinedOutput()
}

// TEST_CASES: FILEACCESS-T-024
func TestDockerInstalledPinnedGopeedHTTPAndRestart(t *testing.T) {
	runInstalledGopeedHTTPAndRestart(t, nil)
}

// TEST_CASES: FILEACCESS-T-026
// The real Samba fixture writes this exact root-only handoff immediately
// after the production Provider returned its observation. This is not a
// production admission bypass and is never read outside the disposable VM.
func TestDockerInstalledGopeedFromSambaBinding(t *testing.T) {
	if os.Getenv("ANAS_FILEACCESS_REAL_PROVIDER_TEST") != "1" {
		t.Skip("explicit real Samba fixture required")
	}
	name := "/fixture/samba-gopeed-binding.json"
	fd, err := unix.Open(name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Uid != 0 || st.Nlink != 1 || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Mode&0777 != 0600 {
		t.Fatal("untrusted fixture Provider result")
	}
	body, err := io.ReadAll(io.LimitReader(file, access.MaxJSONBytes+1))
	if err != nil {
		t.Fatal(err)
	}
	set, err := access.ParseRuntimeSet(body)
	if err != nil || len(set.Bindings) != 1 || set.Consumer != "gopeed" || set.DeploymentID != "dep-real-identity" || set.ControllerUID != 1000 || set.Bindings[0].Request.Context.Provider != "samba_fs" {
		t.Fatal("not the actual Samba fixture binding", err)
	}
	binding := set.Bindings[0]
	if !strings.HasPrefix(binding.Result.Binding.Source, "/fixture/samba-identity-") || !strings.HasPrefix(binding.Result.Identity.Authority, "S-1-5-21-") {
		t.Fatal("synthetic or out-of-fixture identity")
	}
	runInstalledGopeedHTTPAndRestart(t, &binding)
}

func runInstalledGopeedHTTPAndRestart(t *testing.T, observedBinding *access.RuntimeBinding) {
	if os.Getenv("ANAS_FILEACCESS_GOPEED_ENGINE") == "" {
		t.Skip("explicit pinned upstream engine fixture required")
	}
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, e := os.ReadFile("/proc/cmdline")
	if os.Geteuid() != 0 || err != nil || e != nil || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" || !strings.Contains(string(cmdline), "anas_fileaccess_fixture=1") {
		t.Fatal("not the isolated VM")
	}
	info, err := installedEngineDocker(t.Context(), nil, "info", "--format", "{{.DockerRootDir}}")
	if err != nil || strings.TrimSpace(string(info)) != "/fixture/docker" {
		t.Fatal("wrong Docker daemon")
	}
	base, err := os.MkdirTemp("/fixture", "gopeed-installed-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	if os.Chmod(base, 0711) != nil {
		t.Fatal("fixture traversal")
	}
	files := map[string]string{"file-access-prepare": "/inputs/bin/file-access-prepare", "file-access-guard": "/inputs/bin/file-access-guard", "engine-guard": "/inputs/bin/engine-guard", "gopeed": "/inputs/bin/gopeed", "fixture-test": os.Args[0]}
	archiveFile, err := os.CreateTemp(base, "image-*.tar")
	if err != nil {
		t.Fatal(err)
	}
	defer archiveFile.Close()
	archive := tar.NewWriter(archiveFile)
	for name, path := range files {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		st, err := file.Stat()
		if err != nil {
			t.Fatal(err)
		}
		if archive.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: st.Size()}) != nil {
			t.Fatal("image entry")
		}
		_, err = io.Copy(archive, file)
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if archive.Close() != nil {
		t.Fatal("image tar")
	}
	archiveFile.Seek(0, 0)
	image := "anas-gopeed-installed-fixture:" + strconv.Itoa(os.Getpid())
	if body, err := installedEngineDocker(t.Context(), archiveFile, "import", "-", image); err != nil {
		t.Fatalf("image import: %v %s", err, body)
	}
	name := "gopeed-installed-fixture-" + strconv.Itoa(os.Getpid())
	defer func() {
		_, _ = installedEngineDocker(context.Background(), nil, "rm", "-f", name)
		_, _ = installedEngineDocker(context.Background(), nil, "image", "rm", image)
	}()
	downloads := filepath.Join(base, "downloads")
	roots := [3]string{filepath.Join(base, "state"), filepath.Join(base, "config"), filepath.Join(base, "ipc")}
	for _, path := range roots {
		if os.Mkdir(path, 0700) != nil || os.Chown(path, 1000, 1000) != nil {
			t.Fatal("initial objects")
		}
	}
	var set access.RuntimeSet
	if observedBinding == nil {
		// Independent fixed-identity test retained for the preparation boundary.
		if os.Mkdir(downloads, 0700) != nil || os.Chown(downloads, 20001, 20000) != nil {
			t.Fatal("synthetic file identity")
		}
		fileInfo, err := os.Stat(downloads)
		if err != nil {
			t.Fatal(err)
		}
		st := fileInfo.Sys().(*syscall.Stat_t)
		permission := []byte(`{"uid":20001,"gid":20000,"mode":448,"access_acl":null,"default_acl":null}`)
		spec := access.Spec{Actor: "11111111-1111-4111-8111-111111111111", Scope: "personal", Purpose: "downloads", Access: "read_write", Service: "engine", Target: "/downloads", DeletionPolicy: "retain"}
		digest, _ := spec.Digest()
		request, err := access.NewRequest(access.Context{DeploymentID: "dep-fixture", Consumer: "gopeed", ResourceID: "downloads", Provider: "fixture_files", BindingVersion: digest}, spec)
		if err != nil {
			t.Fatal(err)
		}
		result := access.Result{APIVersion: access.APIVersion, Stage: access.StagePrepared, Context: request.Context, SpecDigest: digest, Identity: access.Identity{Anchor: spec.Actor, Authority: "fixture-domain", Principal: "fixture-person", UID: 20001, GID: 20000, Groups: []uint32{20000, 20002}}, Mapping: access.MappingObservation{UIDMap: "0 0 4294967295", GIDMap: "0 0 4294967295"}, Binding: &access.Binding{Source: downloads, Device: uint64(st.Dev), Inode: st.Ino, ReadOnly: false, ACLProfile: "posix_basic", ACLDigest: fmt.Sprintf("sha256:%x", sha256.Sum256(permission))}}
		set = access.RuntimeSet{Schema: access.RuntimeSchema, DeploymentID: "dep-fixture", Consumer: "gopeed", Service: "engine", ControllerUID: 1000, Bindings: []access.RuntimeBinding{{Request: request, Result: result}}}
	} else {
		// Reuse the exact real Provider observation: no synthetic ID, ACL
		// digest, directory preparation or source chown on this branch.
		downloads = observedBinding.Result.Binding.Source
		set = access.RuntimeSet{Schema: access.RuntimeSchema, DeploymentID: observedBinding.Request.Context.DeploymentID, Consumer: observedBinding.Request.Context.Consumer, Service: observedBinding.Request.Spec.Service, ControllerUID: 1000, Bindings: []access.RuntimeBinding{*observedBinding}}
	}
	if set.Validate() != nil {
		t.Fatal("invalid runtime binding")
	}
	engineID := set.Bindings[0].Result.Identity
	engineUser := fmt.Sprintf("%d:%d", engineID.UID, engineID.GID)
	var objects [3]access.ObjectReference
	for i, path := range roots {
		f, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		s := f.Sys().(*syscall.Stat_t)
		objects[i] = access.ObjectReference{Device: uint64(s.Dev), Inode: s.Ino}
	}
	// This is the exact initial configuration currently produced by the Hook.
	configuration, _ := json.Marshal(map[string]any{"storageDir": "/state", "whiteDownloadDirs": []string{"/downloads"}, "apiToken": installedGopeedToken, "downloadConfig": map[string]any{"maxRunning": 2, "downloadDir": "/downloads"}})
	plan := access.ApplicationPlan{Schema: access.ApplicationSchema, Instance: "fixture", Runtime: set, ControllerGID: 1000, State: objects[0], Config: objects[1], IPC: objects[2], Files: map[string][]byte{"config.json": configuration}}
	if err := plan.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(plan)
	args := []string{"run", "--rm", "--network=none", "--user=0:0", "--read-only", "--cap-drop=ALL", "--cap-add=CHOWN", "--cap-add=DAC_OVERRIDE", "--cap-add=FOWNER", "--security-opt=no-new-privileges:true", "--env", "ANAS_FILE_ACCESS_APPLICATION_REQUEST=" + string(raw), "--entrypoint=/file-access-prepare"}
	for i, target := range []string{"/state", "/config", "/ipc"} {
		args = append(args, "--mount", "type=bind,src="+roots[i]+",dst="+target)
	}
	if body, err := installedEngineDocker(t.Context(), nil, append(args, image)...); err != nil || strings.TrimSpace(string(body)) != `{"prepared":true}` {
		t.Fatalf("real engine preparation: %v %s", err, body)
	}
	args = []string{"create", "--name", name, "--network=none", "--user=" + engineUser, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges:true", "--env", "HOME=/state", "--env", "TMPDIR=/tmp", "--tmpfs", "/tmp:rw,noexec,nosuid,nodev,mode=1777,size=67108864", "--entrypoint=/file-access-guard"}
	for _, gid := range engineID.Groups {
		if gid != engineID.GID {
			args = append(args, "--group-add="+strconv.FormatUint(uint64(gid), 10))
		}
	}
	for _, mount := range []string{"type=bind,src=" + downloads + ",dst=/downloads", "type=bind,src=" + roots[0] + ",dst=/state", "type=bind,src=" + roots[1] + ",dst=/run/anas/file-access,readonly", "type=bind,src=" + roots[2] + ",dst=/run/gopeed", "type=bind,src=" + roots[2] + ",dst=/run/anas/guard"} {
		args = append(args, "--mount", mount)
	}
	if body, err := installedEngineDocker(t.Context(), nil, append(args, image, "/engine-guard")...); err != nil {
		t.Fatalf("real engine create: %v %s", err, body)
	}
	var taskID string
	var previousSocket uint64
	previousFD := -1
	defer func() {
		if previousFD >= 0 {
			unix.Close(previousFD)
		}
	}()
	for generation := 0; generation < 2; generation++ {
		if body, err := installedEngineDocker(t.Context(), nil, "start", name); err != nil {
			t.Fatalf("start: %v %s", err, body)
		}
		var observed struct {
			Id    string
			State struct {
				Pid       int
				StartedAt string
			}
			Config struct{ User string }
		}
		body, err := installedEngineDocker(t.Context(), nil, "inspect", "--format", "{{json .}}", name)
		if err != nil || json.Unmarshal(body, &observed) != nil || observed.Config.User != engineUser || observed.State.Pid <= 1 {
			t.Fatal("actual engine identity", err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
		socket := filepath.Join(roots[2], runtimeguard.SocketName)
		var status runtimeguard.Status
		for {
			status, err = runtimeguard.Exchange(ctx, socket, observed.State.Pid, engineID.UID, runtimeguard.Request{})
			if err == nil {
				break
			}
			if ctx.Err() != nil {
				logs, _ := installedEngineDocker(t.Context(), nil, "logs", name)
				cancel()
				t.Fatalf("guard readiness: %v %s", err, logs)
			}
			time.Sleep(25 * time.Millisecond)
		}
		// Explicit fixture-only release: this proves the engine/file/IPC path,
		// not the separate hostd network, quota or production admission policy.
		version := fmt.Sprintf("%x", sha256.Sum256([]byte(observed.Id+"\x00"+observed.State.StartedAt)))
		_, err = runtimeguard.Exchange(ctx, socket, observed.State.Pid, engineID.UID, runtimeguard.Request{Nonce: status.Nonce, Generation: version, LimitsDigest: strings.Repeat("b", 64), MinFreeBytes: 1, Release: true})
		cancel()
		if err != nil {
			t.Fatal("fixture startup release", err)
		}
		if generation == 0 {
			if body, err := installedEngineDocker(t.Context(), nil, "exec", "-d", name, "/fixture-test", "-test.run=^TestInstalledGopeedHTTPSource$"); err != nil {
				t.Fatalf("fixture HTTP source: %v %s", err, body)
			}
		}
		client := exec.Command(os.Args[0], "-test.run=^TestInstalledGopeedAPIClient$")
		client.Env = []string{"ANAS_INSTALLED_GOPEED_SOCKET=" + filepath.Join(roots[2], "api.sock"), "ANAS_INSTALLED_GOPEED_TASK=" + taskID}
		client.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 1000, Gid: 1000, Groups: []uint32{1000}}, Pdeathsig: syscall.SIGKILL}
		output, err := client.CombinedOutput()
		if err != nil {
			logs, _ := installedEngineDocker(t.Context(), nil, "logs", name)
			t.Fatalf("non-root engine API generation %d: %v\n%s\n%s", generation, err, output, logs)
		}
		for _, line := range strings.Split(string(output), "\n") {
			if strings.HasPrefix(line, "INSTALLED_GOPEED_TASK=") {
				taskID = strings.TrimPrefix(line, "INSTALLED_GOPEED_TASK=")
			}
		}
		if taskID == "" {
			t.Fatal("missing actual task")
		}
		denied := exec.Command(os.Args[0], "-test.run=^TestInstalledGopeedAPIClient$")
		denied.Env = []string{"ANAS_INSTALLED_GOPEED_SOCKET=" + filepath.Join(roots[2], "api.sock"), "ANAS_INSTALLED_GOPEED_DENIED=1"}
		denied.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 30001, Gid: 30000, Groups: []uint32{}}, Pdeathsig: syscall.SIGKILL}
		if body, err := denied.CombinedOutput(); err != nil {
			t.Fatalf("third-user socket boundary: %v %s", err, body)
		}
		info, err := os.Lstat(filepath.Join(roots[2], "api.sock"))
		if err != nil {
			t.Fatal(err)
		}
		inode := info.Sys().(*syscall.Stat_t).Ino
		if generation > 0 && inode == previousSocket {
			t.Fatal("API socket was not recreated")
		}
		previousSocket = inode
		if previousFD >= 0 {
			unix.Close(previousFD)
		}
		previousFD, err = unix.Open(filepath.Join(roots[2], "api.sock"), unix.O_PATH|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		if err != nil {
			t.Fatal("pin socket generation", err)
		}
		content, err := os.ReadFile(filepath.Join(downloads, "fixture.bin"))
		if err != nil || !bytes.Equal(content, installedGopeedContent()) {
			t.Fatal("actual downloaded content differs", err)
		}
		info, err = os.Stat(filepath.Join(downloads, "fixture.bin"))
		if err != nil {
			t.Fatal(err)
		}
		owner := info.Sys().(*syscall.Stat_t)
		if owner.Uid != engineID.UID || owner.Gid != engineID.GID || info.Mode().Perm() != 0600 {
			t.Fatal("download escaped personal identity", owner.Uid, owner.Gid, info.Mode())
		}
		fmt.Printf("GOPEED_HTTP_GENERATION=%d bytes=%d sha256=%x uid=%d gid=%d\n", generation, len(content), sha256.Sum256(content), owner.Uid, owner.Gid)
		if body, err := installedEngineDocker(t.Context(), nil, "stop", "--time", "5", name); err != nil {
			t.Fatalf("stop: %v %s", err, body)
		}
	}
	fmt.Println("PINNED_GOPEED_HTTP_AND_SOCKET_RESTART_VERIFIED")
	if observedBinding != nil {
		fmt.Printf("REAL_SAMBA_GOPEED_DOWNLOAD_VERIFIED anchor=%s uid=%d gid=%d\n", engineID.Anchor, engineID.UID, engineID.GID)
	}
}

func installedGopeedContent() []byte {
	return bytes.Repeat([]byte("ANAS actual Gopeed isolated HTTP content\n"), 4096)
}

func TestInstalledGopeedHTTPSource(t *testing.T) {
	if os.Args[0] != "/fixture-test" {
		return
	}
	listener, err := net.Listen("tcp", "127.0.0.1:18080")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "fixture.bin", time.Unix(1, 0), bytes.NewReader(installedGopeedContent()))
	})}
	if os.WriteFile("/run/gopeed/source-ready", []byte("ready"), 0600) != nil {
		t.Fatal("source readiness")
	}
	if err := server.Serve(listener); err != nil {
		t.Fatal(err)
	}
}

func TestInstalledGopeedAPIClient(t *testing.T) {
	socket := os.Getenv("ANAS_INSTALLED_GOPEED_SOCKET")
	if socket == "" {
		return
	}
	if os.Getenv("ANAS_INSTALLED_GOPEED_DENIED") == "1" {
		if os.Geteuid() != 30001 || !strings.HasPrefix(socket, "/fixture/gopeed-installed-") {
			t.Fatal("third-user fixture boundary")
		}
		conn, err := net.DialTimeout("unix", socket, time.Second)
		if conn != nil {
			conn.Close()
		}
		if !errors.Is(err, syscall.EACCES) {
			t.Fatal("foreign user was not denied by file permissions", err)
		}
		return
	}
	if os.Geteuid() != 1000 || !strings.HasPrefix(socket, "/fixture/gopeed-installed-") {
		t.Fatal("controller boundary")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	call := func(method, path string, data []byte) (json.RawMessage, error) {
		req, err := http.NewRequestWithContext(ctx, method, "http://fixture/api/v1/"+path, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Api-Token", installedGopeedToken)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, 65537))
		if err != nil || res.StatusCode != 200 || len(body) > 65536 {
			return nil, fmt.Errorf("invalid API response")
		}
		var result struct {
			Code int             `json:"code"`
			Data json.RawMessage `json:"data"`
			Msg  string          `json:"msg"`
		}
		if json.Unmarshal(body, &result) != nil || result.Code != 0 {
			return nil, fmt.Errorf("upstream API rejected fixture: %s", result.Msg)
		}
		return result.Data, nil
	}
	for {
		raw, err := call("GET", "info", nil)
		if err == nil {
			var info struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &info) != nil || info.Version != "1.9.3" {
				t.Fatal("wrong pinned version")
			}
			break
		}
		if ctx.Err() != nil {
			t.Fatal("API never became available", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	configRaw, err := call("GET", "config", nil)
	var actualConfig struct {
		DownloadDir string `json:"downloadDir"`
		MaxRunning  int    `json:"maxRunning"`
	}
	if err != nil || json.Unmarshal(configRaw, &actualConfig) != nil || actualConfig.DownloadDir != "/downloads" || actualConfig.MaxRunning != 2 {
		t.Fatal("actual initial/restored configuration", actualConfig, err)
	}
	badRequest, _ := http.NewRequestWithContext(ctx, "GET", "http://fixture/api/v1/info", nil)
	badRequest.Header.Set("X-Api-Token", "invalid-fixture-token")
	badResponse, err := client.Do(badRequest)
	if err != nil {
		t.Fatal(err)
	}
	badResponse.Body.Close()
	if badResponse.StatusCode != http.StatusUnauthorized {
		t.Fatal("incorrect API token accepted")
	}
	task := os.Getenv("ANAS_INSTALLED_GOPEED_TASK")
	if task == "" {
		for {
			if _, err := os.Stat(filepath.Join(filepath.Dir(socket), "source-ready")); err == nil {
				break
			}
			if ctx.Err() != nil {
				t.Fatal("HTTP source not ready")
			}
			time.Sleep(25 * time.Millisecond)
		}
		raw, err := call("POST", "tasks", []byte(`{"req":{"url":"http://127.0.0.1:18080/fixture.bin"},"opts":{"name":"fixture.bin","path":"/downloads"}}`))
		if err != nil || json.Unmarshal(raw, &task) != nil || task == "" {
			t.Fatal("actual task creation", err)
		}
	}
	for {
		raw, err := call("GET", "tasks/"+task, nil)
		if err != nil {
			t.Fatal(err)
		}
		var taskState struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if json.Unmarshal(raw, &taskState) != nil {
			t.Fatal("task response")
		}
		if taskState.Status == "done" {
			break
		}
		if taskState.Status == "error" || ctx.Err() != nil {
			t.Fatal("download did not complete", taskState.Status, taskState.Error)
		}
		time.Sleep(50 * time.Millisecond)
	}
	fmt.Println("INSTALLED_GOPEED_TASK=" + task)
}
