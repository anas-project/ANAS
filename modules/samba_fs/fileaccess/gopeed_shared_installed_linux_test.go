//go:build linux

package fileaccess

// TEST_CASES: GPD-T-037, GPD-T-038

// TEST_CASES: GPD-T-033
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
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

const sharedGopeedToken = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// The installed engine writes the exact shared binding returned by the real
// Provider. This tests file creation/completion, not Module target selection,
// hostd network admission, browser authentication or public-task ownership.
func TestGopeedInstalledSharedDownloads(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_SHARED_TEST") != "1" {
		t.Skip("explicit new shared-engine guest required")
	}
	runSambaInstalledSharedMatrix(t, exerciseSharedGopeed)
}

func sharedGopeedBody() []byte {
	return bytes.Repeat([]byte("ANAS public Gopeed content with inherited ACL\n"), 16384)
}

// Runs inside the same network=none container, after the actual file guard.
// The held response makes partially written files observable without races.
func TestSharedGopeedHTTPSource(t *testing.T) {
	if os.Getenv("ANAS_SHARED_GOPEED_SOURCE") != "1" {
		t.Skip("fixed loopback source child")
	}
	if os.Args[0] != "/fixture-test" || os.Geteuid() == 0 {
		t.Fatal("not the non-root engine source")
	}
	set, err := access.LoadRuntimeConfiguration()
	if err != nil || access.VerifySelf(t.Context(), set.Bindings) != nil {
		t.Fatal("source did not inherit verified identity/mounts", err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:18080")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	content := sharedGopeedBody()
	var bt http.HandlerFunc
	if os.Getenv("ANAS_SHARED_GOPEED_BT_RESUME_SOURCE") == "1" {
		bt = startPublicBTResumePeer(t)
	} else if os.Getenv("ANAS_SHARED_GOPEED_BT_SOURCE") == "1" {
		bt = startPublicBTPeer(t)
	}
	srv := &http.Server{ReadHeaderTimeout: 2 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bt/announce" && bt != nil {
			bt(w, r)
			return
		}
		if r.URL.Path != "/payload.bin" || r.Method != "GET" && r.Method != "HEAD" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Accept-Ranges", "none")
		if r.Method == "HEAD" {
			return
		}
		_ = os.WriteFile("/run/gopeed/source-get", []byte("GET"), 0600)
		if _, err := w.Write(content[:65536]); err != nil {
			return
		}
		w.(http.Flusher).Flush()
		deadline := time.Now().Add(45 * time.Second)
		for {
			if _, err := os.Stat("/run/gopeed/source-release"); err == nil {
				break
			}
			if time.Now().After(deadline) || r.Context().Err() != nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		_, _ = w.Write(content[65536:])
	})}
	if os.WriteFile("/run/gopeed/source-ready", []byte("ready"), 0600) != nil {
		t.Fatal("source readiness")
	}
	if err := srv.Serve(l); err != nil && err != http.ErrServerClosed {
		t.Fatal(err)
	}
}

type sharedEngine struct {
	name, state, config, ipc string
	call                     func(string, string, any) (json.RawMessage, error)
}

func startSharedEngine(t *testing.T, root, image, person string, binding access.RuntimeBinding) sharedEngine {
	t.Helper()
	if binding.Request.Spec.Scope != "shared" || binding.Request.Spec.Target != "/shared" || binding.Validate() != nil {
		t.Fatal("not the actual shared Provider binding")
	}
	configuration, _ := json.Marshal(map[string]any{"storageDir": "/state", "whiteDownloadDirs": []string{"/shared"}, "apiToken": sharedGopeedToken, "downloadConfig": map[string]any{"maxRunning": 1, "downloadDir": "/shared"}})
	set := access.RuntimeSet{Schema: access.RuntimeSchema, DeploymentID: binding.Request.Context.DeploymentID, Consumer: binding.Request.Context.Consumer, Service: binding.Request.Spec.Service, ControllerUID: 1000, Bindings: []access.RuntimeBinding{binding}}
	return startConfiguredSharedEngine(t, root, image, person, set, configuration, false)
}

func startConfiguredSharedEngine(t *testing.T, root, image, person string, set access.RuntimeSet, configuration []byte, guarded bool) sharedEngine {
	t.Helper()
	if set.Validate() != nil || set.ControllerUID != 1000 {
		t.Fatal("actual Provider binding set required")
	}
	var config struct {
		Token string `json:"apiToken"`
	}
	if json.Unmarshal(configuration, &config) != nil || len(config.Token) != 64 {
		t.Fatal("native configuration token")
	}
	base, err := os.MkdirTemp(root, "gopeed-")
	if err != nil || os.Chmod(base, 0711) != nil {
		t.Fatal("private application scope")
	}
	e := sharedEngine{name: "anas-shared-gopeed-" + person, state: base + "/state", config: base + "/config", ipc: base + "/ipc"}
	t.Cleanup(func() {
		if t.Failed() {
			log, _ := sambaInstallDocker(context.Background(), nil, "logs", e.name)
			_ = os.WriteFile("/fixture/logs/"+e.name+"-private.log", log, 0600)
		}
		_, _ = sambaInstallDocker(context.Background(), nil, "rm", "-f", e.name)
		_ = os.RemoveAll(base)
	})
	id := set.Bindings[0].Result.Identity
	var objects [3]access.ObjectReference
	for i, p := range []string{e.state, e.config, e.ipc} {
		if os.Mkdir(p, 0700) != nil || os.Chown(p, 1000, 1000) != nil {
			t.Fatal("new platform-owned application directory")
		}
		st, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		x := st.Sys().(*syscall.Stat_t)
		objects[i] = access.ObjectReference{Device: uint64(x.Dev), Inode: x.Ino}
	}
	plan := access.ApplicationPlan{Schema: access.ApplicationSchema, Instance: person, Runtime: set, ControllerGID: 1000, State: objects[0], Config: objects[1], IPC: objects[2], Files: map[string][]byte{"config.json": configuration}}
	if plan.Validate() != nil {
		t.Fatal("invalid application plan")
	}
	raw, _ := json.Marshal(plan)
	args := []string{"run", "--rm", "--network=none", "--user=0:0", "--read-only", "--cap-drop=ALL", "--cap-add=CHOWN", "--cap-add=DAC_OVERRIDE", "--cap-add=FOWNER", "--security-opt=no-new-privileges:true", "--env", "ANAS_FILE_ACCESS_APPLICATION_REQUEST=" + string(raw), "--entrypoint=/file-access-prepare"}
	for i, p := range []string{e.state, e.config, e.ipc} {
		args = append(args, "--mount", "type=bind,src="+p+",dst="+[]string{"/state", "/config", "/ipc"}[i])
	}
	if body, err := sambaInstallDocker(t.Context(), nil, append(args, image)...); err != nil || strings.TrimSpace(string(body)) != `{"prepared":true}` {
		t.Fatalf("actual file/state preparation failed: %v %s", err, body)
	}
	args = []string{"run", "-d", "--name", e.name, "--network=none", "--user=" + fmt.Sprintf("%d:%d", id.UID, id.GID), "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges:true", "--memory=256m", "--pids-limit=128", "--env=HOME=/state", "--env=TMPDIR=/tmp", "--tmpfs=/tmp:rw,nosuid,nodev,noexec,mode=1777,size=33554432", "--entrypoint=/file-access-guard"}
	for _, gid := range id.Groups {
		if gid != id.GID {
			args = append(args, "--group-add="+strconv.FormatUint(uint64(gid), 10))
		}
	}
	for _, binding := range set.Bindings {
		mount := "type=bind,src=" + binding.Result.Binding.Source + ",dst=" + binding.Request.Spec.Target
		if binding.Result.Binding.ReadOnly {
			mount += ",readonly"
		}
		args = append(args, "--mount", mount)
	}
	for _, mount := range []string{"type=bind,src=" + e.state + ",dst=/state", "type=bind,src=" + e.config + ",dst=/run/anas/file-access,readonly", "type=bind,src=" + e.ipc + ",dst=/run/gopeed", "type=bind,src=/inputs/bin/samba-shared.test,dst=/fixture-test,readonly"} {
		args = append(args, "--mount", mount)
	}
	command := []string{image, "/gopeed", "-c", "/run/anas/file-access/config.json"}
	originalRelease := os.Getenv("ANAS_GOPEED_ORIGINAL_RELEASE_MATRIX") == "1"
	if originalRelease && os.Getenv("ANAS_GOPEED_PUBLIC_ENGINE_PATCH") == "1" {
		t.Fatal("original release matrix cannot replace the engine")
	}
	if os.Getenv("ANAS_GOPEED_PUBLIC_ENGINE_PATCH") == "1" {
		var proof struct {
			SHA256 string `json:"binary_sha256"`
		}
		body, err := os.ReadFile("/inputs/gopeed-current-proof.json")
		binary, e := os.ReadFile("/inputs/bin/gopeed-current")
		if err != nil || e != nil || json.Unmarshal(body, &proof) != nil || fmt.Sprintf("%x", sha256.Sum256(binary)) != proof.SHA256 {
			t.Fatal("current patched engine provenance missing")
		}
		args = append(args, "--mount", "type=bind,src=/inputs/bin/gopeed-current,dst=/gopeed,readonly")
	}
	if guarded {
		args = append(args, "--mount", "type=bind,src="+e.ipc+",dst=/run/anas/guard")
		if !originalRelease {
			args = append(args, "--mount", "type=bind,src=/inputs/bin/engine-guard,dst=/engine-guard,readonly")
		}
		command = []string{image, "/engine-guard"}
	}
	if body, err := sambaInstallDocker(t.Context(), nil, append(args, command...)...); err != nil {
		t.Fatalf("native shared engine: %v %s", err, body)
	}
	if originalRelease {
		var observed struct {
			Image  string
			Mounts []struct{ Destination string }
		}
		raw, err := sambaInstallDocker(t.Context(), nil, "inspect", "--format", "{{json .}}", e.name)
		if err != nil || json.Unmarshal(raw, &observed) != nil || observed.Image != image {
			t.Fatal("original release container image differs", err)
		}
		for _, mount := range observed.Mounts {
			for _, executable := range []string{"/gopeed", "/engine-guard", "/file-access-guard", "/file-access-prepare", "/anas-gopeed"} {
				if mount.Destination == "/" || mount.Destination == executable || strings.HasPrefix(executable, mount.Destination+"/") {
					t.Fatal("original release executable was overlaid")
				}
			}
		}
		t.Log("GOPEED_ORIGINAL_RELEASE_RUNTIME_VERIFIED executables_overlaid=false image=" + image)
	}
	if guarded {
		raw, err := sambaInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Pid}}", e.name)
		pid, e2 := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil || e2 != nil || pid <= 1 {
			t.Fatal("actual guarded PID")
		}
		var status runtimeguard.Status
		sharedEngineWait(t, "waiting for exact startup fence", func() bool {
			var err error
			status, err = runtimeguard.Exchange(t.Context(), e.ipc+"/guard.sock", pid, id.UID, runtimeguard.Request{})
			return err == nil
		})
		// Fixed root fixture release is not hostd network/quota acceptance.
		_, err = runtimeguard.Exchange(t.Context(), e.ipc+"/guard.sock", pid, id.UID, runtimeguard.Request{Nonce: status.Nonce, Generation: strings.Repeat("a", 64), LimitsDigest: strings.Repeat("b", 64), MinFreeBytes: 1, Release: true})
		if err != nil {
			t.Fatal("fixture guard release", err)
		}
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", e.ipc+"/api.sock")
	}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 4 * time.Second}
	e.call = func(method, path string, value any) (json.RawMessage, error) {
		var data []byte
		if value != nil {
			data, _ = json.Marshal(value)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, "http://fixture/api/v1/"+path, bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-Api-Token", config.Token)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, 65537))
		var reply struct {
			Code int             `json:"code"`
			Data json.RawMessage `json:"data"`
		}
		if err != nil || res.StatusCode != 200 || len(body) > 65536 || json.Unmarshal(body, &reply) != nil || reply.Code != 0 {
			return nil, fmt.Errorf("native request rejected, status=%d", res.StatusCode)
		}
		return reply.Data, nil
	}
	sharedEngineWait(t, "guarded engine startup", func() bool {
		raw, err := e.call("GET", "info", nil)
		var info struct {
			Version string `json:"version"`
		}
		return err == nil && json.Unmarshal(raw, &info) == nil && info.Version == "2.0.0-beta.4"
	})
	startSharedEngineSource(t, e)
	return e
}

func startSharedEngineSource(t *testing.T, e sharedEngine) {
	t.Helper()
	if err := os.Remove(e.ipc + "/source-ready"); err != nil && !os.IsNotExist(err) {
		t.Fatal("stale source readiness", err)
	}
	if body, err := sambaInstallDocker(t.Context(), nil, "exec", "-d", "--env=ANAS_SHARED_GOPEED_SOURCE=1", "--env=ANAS_SHARED_GOPEED_BT_SOURCE="+os.Getenv("ANAS_GOPEED_SHARED_BT_TEST"), "--env=ANAS_SHARED_GOPEED_BT_RESUME_SOURCE="+os.Getenv("ANAS_GOPEED_PUBLIC_BT_RESUME"), e.name, "/fixture-test", "-test.run=^TestSharedGopeedHTTPSource$", "-test.timeout=120s"); err != nil {
		t.Fatalf("loopback source: %v %s", err, body)
	}
	sharedEngineWait(t, "verified loopback source", func() bool { _, err := os.Stat(e.ipc + "/source-ready"); return err == nil })
}

func sharedEngineWait(t *testing.T, reason string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !fn() {
		if time.Now().After(deadline) {
			t.Fatal(reason)
		}
		time.Sleep(40 * time.Millisecond)
	}
}
func sharedEngineCreate(t *testing.T, e sharedEngine, name string) string {
	t.Helper()
	raw, err := e.call("POST", "tasks", map[string]any{"req": map[string]any{"url": "http://127.0.0.1:18080/payload.bin"}, "opts": map[string]any{"name": name, "path": "/shared"}})
	var task string
	if err != nil || json.Unmarshal(raw, &task) != nil || task == "" {
		t.Fatal("native shared task creation", err)
	}
	return task
}
func sharedEngineStatus(t *testing.T, e sharedEngine, task string) string {
	t.Helper()
	raw, err := e.call("GET", "tasks/"+task, nil)
	var state struct {
		Status string `json:"status"`
	}
	if err != nil || json.Unmarshal(raw, &state) != nil {
		t.Fatal("native task observation", err)
	}
	return state.Status
}

func exerciseSharedGopeed(t *testing.T, root, member, mode, guest string, bindings map[string]access.RuntimeBinding) {
	t.Helper()
	metadata, err := os.ReadFile("/inputs/gopeed-release.json")
	var image struct {
		ID string `json:"image_id"`
	}
	if err != nil || json.Unmarshal(metadata, &image) != nil || !strings.HasPrefix(image.ID, "sha256:") {
		t.Fatal("exact Gopeed release required")
	}
	run := func(args ...string) []byte {
		t.Helper()
		body, err := sambaInstallDocker(t.Context(), nil, args...)
		if err != nil {
			t.Fatalf("isolated shared operation %s: %v %s", args[0], err, body)
		}
		return body
	}
	if strings.TrimSpace(string(run("image", "inspect", "--format", "{{.Id}}", image.ID))) != image.ID {
		t.Fatal("release identity changed")
	}
	share := filepath.Base(filepath.Dir(bindings["alice"].Result.Binding.Source))
	if share != "Collective_"+mode+"_"+guest {
		t.Fatal("shared directory was hardcoded")
	}
	smb := func(person, command string, want bool) {
		t.Helper()
		args := []string{"exec", member, "smbclient", "//127.0.0.1/" + share}
		if person == "guest" {
			args = append(args, "-U", "anonymous%", "-N")
		} else {
			args = append(args, "-A", "/fixture-auth/"+person)
		}
		body, err := sambaInstallDocker(t.Context(), nil, append(args, "-c", command)...)
		if (err == nil) != want {
			t.Fatalf("actual Gopeed file SMB role=%s expected=%v error=%v response=%s", person, want, err, body)
		}
	}
	alice := startSharedEngine(t, root, image.ID, "alice", bindings["alice"])
	task := sharedEngineCreate(t, alice, "public-alice.bin")
	path := filepath.Join(bindings["alice"].Result.Binding.Source, "public-alice.bin")
	sharedEngineWait(t, "engine never wrote the held shared download", func() bool {
		st, err := os.Stat(path)
		return err == nil && st.Size() >= 65536
	})
	if sharedEngineStatus(t, alice, task) == "done" {
		t.Fatal("source did not hold unfinished download")
	}
	smb("bob", "get Downloads/public-alice.bin /fixture-transfer/unfinished", true)
	body, err := os.ReadFile(root + "/transfer/unfinished")
	if err != nil || len(body) < 65536 || !bytes.Equal(body[:65536], sharedGopeedBody()[:65536]) {
		t.Fatal("unfinished shared bytes are not actually visible")
	}
	if os.WriteFile(alice.ipc+"/source-release", []byte("release"), 0600) != nil {
		t.Fatal("source release")
	}
	sharedEngineWait(t, "native shared task did not finish", func() bool { return sharedEngineStatus(t, alice, task) == "done" })
	body, err = os.ReadFile(path)
	st, e := os.Stat(path)
	parent, e2 := os.Stat(filepath.Dir(path))
	if err != nil || e != nil || e2 != nil || !bytes.Equal(body, sharedGopeedBody()) || st.Sys().(*syscall.Stat_t).Uid != bindings["alice"].Result.Identity.UID || st.Sys().(*syscall.Stat_t).Gid != parent.Sys().(*syscall.Stat_t).Gid || st.Mode().Perm()&0117 != 0 {
		t.Fatal("completed shared data/owner/setgid group/executable/others boundary")
	}
	acl := make([]byte, 4096)
	n, err := unix.Getxattr(path, "system.posix_acl_access", acl)
	if err != nil || n == 0 {
		t.Fatal("native engine lost inherited ACL")
	}
	smb("bob", "get Downloads/public-alice.bin /fixture-transfer/complete", true)
	smb("guest", "get Downloads/public-alice.bin /fixture-transfer/guest-public", guest == "Yes")
	smb("guest", "put /fixture-transfer/payload Downloads/public-alice.bin", false)
	smb("bob", "put /fixture-transfer/payload Downloads/public-alice.bin", mode == "all_rw")
	smb("jane doe", "put /fixture-transfer/payload Downloads/public-alice.bin", true)
	smb("o_brien", "rename Downloads/public-alice.bin Downloads/public-renamed.bin", true)
	smb("alice", "del Downloads/public-renamed.bin", true)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cross-writer rename/delete did not act on native output")
	}
	bob := startSharedEngine(t, root, image.ID, "bob", bindings["bob"])
	if os.WriteFile(bob.ipc+"/source-release", []byte("release"), 0600) != nil {
		t.Fatal("reader source release")
	}
	bobTask := sharedEngineCreate(t, bob, "public-bob.bin")
	if mode == "all_rw" {
		sharedEngineWait(t, "ordinary writer did not finish", func() bool { return sharedEngineStatus(t, bob, bobTask) == "done" })
		body, err := os.ReadFile(filepath.Join(bindings["bob"].Result.Binding.Source, "public-bob.bin"))
		if err != nil || !bytes.Equal(body, sharedGopeedBody()) {
			t.Fatal("ordinary writer native bytes")
		}
	} else {
		sharedEngineWait(t, "read-only native task did not report failure", func() bool { return sharedEngineStatus(t, bob, bobTask) == "error" })
		if _, err := os.Stat(filepath.Join(bindings["bob"].Result.Binding.Source, "public-bob.bin")); !os.IsNotExist(err) {
			t.Fatal("read-only mount was bypassed by native downloader")
		}
	}
	// A shared download must not make the task DB, config or socket shared.
	for _, e := range []sharedEngine{alice, bob} {
		info, err := os.Stat(e.state)
		if err != nil || info.Mode().Perm() != 0700 {
			t.Fatal("private application state was widened")
		}
		run("stop", "--time", "5", e.name)
		state := strings.TrimSpace(string(run("inspect", "--format", "{{.State.Pid}} {{.State.ExitCode}}", e.name)))
		if state != "0 0" && state != "0 143" {
			t.Fatal("native engine did not stop", state)
		}
	}
	t.Logf("GOPEED_SHARED_HTTP_VERIFIED mode=%s guest=%s bytes=%d sha256=%x unfinished_visible=true inherited_acl=true cross_writer=true readonly_engine=true private_state=true", mode, guest, len(sharedGopeedBody()), sha256.Sum256(sharedGopeedBody()))
}
