//go:build linux

package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

const multiHTTPAnchor = "22222222-2222-4222-8222-222222222222"
const multiHTTPInstance = "u-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
const multiHTTPEngine = "engine_bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
const multiHTTPToken = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

func multiHTTPFixture() bool { return os.Getenv("ANAS_GOPEED_MULTI") == "1" }

// TEST_CASES: GPD-T-008
// Same actual HTTP/daemon/hostd chain as T007, now with two independent
// kernel identities, roots, credentials and instances. The issuer and AD
// observations are still synthetic; this is not formal IAM/UI acceptance.
func TestGopeedInstalledMultiUserHTTP(t *testing.T) {
	if !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("new native two-user VM required")
	}
	pid1, err := os.ReadFile("/proc/1/comm")
	cloud, e := os.ReadFile("/var/lib/cloud/data/instance-id")
	if err != nil || e != nil || strings.TrimSpace(string(pid1)) != "systemd" || !strings.HasPrefix(string(cloud), "anas-fa-native-") {
		t.Fatal("not isolated systemd")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func addGopeedMultiInstance(t *testing.T, workspace string, compose map[string]any, mod *Module, resource ResourceRequest) ResourceRequest {
	t.Helper()
	services := compose["services"].(map[string]any)
	body, err := json.Marshal(services[httpFixtureEngine])
	if err != nil {
		t.Fatal(err)
	}
	var engine map[string]any
	if json.Unmarshal(body, &engine) != nil {
		t.Fatal("second engine copy")
	}
	ipc := filepath.Join(workspace, ".anas/runtime-state/shared/gopeed/communications", multiHTTPInstance)
	engine["volumes"] = []any{fileInstallBind(filepath.Join(workspace, "data/gopeed/instances", multiHTTPInstance), "/state", false), fileInstallBind(filepath.Join(workspace, "data/gopeed/configs", multiHTTPInstance), "/run/anas/file-access", true), fileInstallBind(ipc, "/run/gopeed", false), fileInstallBind(ipc, "/run/anas/guard", false)}
	services[multiHTTPEngine] = engine
	spec := fileaccess.Spec{Actor: multiHTTPAnchor, Scope: "personal", Purpose: "downloads", Access: "read_write", Service: multiHTTPEngine, Target: "/downloads", DeletionPolicy: "retain"}
	mod.FileAccess.Instances = append(mod.FileAccess.Instances, fileaccess.InstanceRequest{ID: multiHTTPInstance, Service: multiHTTPEngine, IPCTargets: []string{"/run/gopeed", "/run/anas/guard"}, Resources: []fileaccess.ResourceIntent{{ID: "downloads_bob", Spec: spec}}})
	mod.ManagedInstances.Instances[multiHTTPInstance] = multiHTTPEngine
	mod.RuntimeLimits.Instances[multiHTTPInstance] = deployment.InstanceLimits{Service: multiHTTPEngine, FileTarget: "/downloads", QuotaBytes: 0}
	raw, _ := json.Marshal(spec)
	var intent map[string]any
	if json.Unmarshal(raw, &intent) != nil {
		t.Fatal("second intent")
	}
	resource.ID = "downloads_bob"
	resource.Spec = intent
	return resource
}

type multiHTTPCall func(string, string, *http.Cookie, string, map[string]string) (int, []byte, http.Header)
type multiHTTPLogin func(string, int64) *http.Cookie

func exerciseGopeedMultiHTTP(t *testing.T, workspace string, issuer *httpOIDCFixture, client *http.Client, runtimeClient *engineRuntime.Client, call multiHTTPCall, login multiHTTPLogin) {
	t.Helper()
	wait := func(reason string, deadline time.Duration, check func() bool) {
		t.Helper()
		until := time.Now().Add(deadline)
		for !check() {
			if time.Now().After(until) || t.Context().Err() != nil {
				t.Fatal(reason)
			}
			time.Sleep(80 * time.Millisecond)
		}
	}
	inspect := func(id string) engineRuntime.Result {
		t.Helper()
		v, err := runtimeClient.Control(t.Context(), id, "inspect", "", 60)
		if err != nil {
			t.Fatal("actual instance observation", id, err)
		}
		return v
	}
	docker := func(args ...string) []byte {
		t.Helper()
		b, e := fileInstallDocker(t.Context(), nil, args...)
		if e != nil {
			t.Fatalf("isolated Docker %s failed: %v %s", args[0], e, b)
		}
		return b
	}
	containerID := func(service string) string {
		t.Helper()
		b := docker("ps", "-a", "--no-trunc", "--filter", "label=com.docker.compose.project=admission_gopeed", "--filter", "label=com.docker.compose.service="+service, "--format", "{{.ID}}")
		id := strings.TrimSpace(string(b))
		if !managedContainerID.MatchString(id) {
			t.Fatal("ambiguous registered container")
		}
		return id
	}
	gatewayID, aliceID, bobID := containerID("gateway"), containerID(httpFixtureEngine), containerID(multiHTTPEngine)
	if aliceID == bobID {
		t.Fatal("two people share a container")
	}
	initialA, initialB := inspect(httpFixtureInstance), inspect(multiHTTPInstance)
	if initialA.State != "created" || initialB.State != "created" {
		t.Fatal("opening gateway woke engines")
	}
	// Two independent policies and tokens must be present before any wake.
	configPath := filepath.Join(workspace, ".anas/runtime-state/deployments/dep-admission/gopeed/controller/config.json")
	configBody, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := gateway.Decode(configBody)
	if err != nil || len(cfg.Instances) != 2 || cfg.Instances[0].Token == cfg.Instances[1].Token {
		t.Fatal("two-user wiring", err)
	}
	alice := login(fileAccessTestAnchor, time.Now().Add(-time.Minute).Unix())
	bob := login(multiHTTPAnchor, time.Now().Add(-time.Minute).Unix())
	response := func(c *http.Cookie, method, path, input string) []byte {
		t.Helper()
		headers := map[string]string{}
		if method != "GET" {
			headers["Origin"] = httpFixtureOrigin
			headers["Content-Type"] = "application/json"
		}
		status, body, _ := call(method, path, c, input, headers)
		var v struct {
			Code int             `json:"code"`
			Data json.RawMessage `json:"data"`
		}
		if status != 200 || json.Unmarshal(body, &v) != nil || v.Code != 0 || v.Data == nil {
			t.Fatal("own API failed", method, path, status)
		}
		return v.Data
	}
	download := func(c *http.Cookie, name string) string {
		t.Helper()
		raw := response(c, "POST", "/api/v1/tasks", `{"req":{"url":"http://11.254.91.2:18080/admission.bin"},"opts":{"name":"`+name+`","path":"/downloads"}}`)
		var id string
		if json.Unmarshal(raw, &id) != nil || id == "" {
			t.Fatal("real task creation")
		}
		wait("real HTTP task did not finish", 45*time.Second, func() bool {
			raw := response(c, "GET", "/api/v1/tasks/"+id, "")
			var value struct {
				Status string `json:"status"`
			}
			return json.Unmarshal(raw, &value) == nil && value.Status == "done"
		})
		return id
	}
	// Four actual requests compete to wake the SAME registered first instance.
	// Require one Docker start event, not merely one returned configuration.
	started := time.Now().UTC()
	var group sync.WaitGroup
	codes := make(chan int, 4)
	for i := 0; i < 4; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			r, e := http.NewRequestWithContext(t.Context(), "GET", httpFixtureOrigin+"/api/v1/info", nil)
			if e != nil {
				codes <- 0
				return
			}
			r.AddCookie(alice)
			v, e := client.Do(r)
			if e != nil {
				codes <- 0
				return
			}
			io.Copy(io.Discard, io.LimitReader(v.Body, 65536))
			v.Body.Close()
			codes <- v.StatusCode
		}()
	}
	group.Wait()
	close(codes)
	for code := range codes {
		if code != 200 {
			t.Fatal("concurrent wake rejected", code)
		}
	}
	runningA := inspect(httpFixtureInstance)
	if !runningA.Ready() {
		t.Fatal("first user not ready")
	}
	events := docker("events", "--since", started.Format(time.RFC3339Nano), "--until", time.Now().UTC().Format(time.RFC3339Nano), "--filter", "type=container", "--filter", "container="+aliceID, "--filter", "event=start", "--format", "{{.Action}}")
	if strings.TrimSpace(string(events)) != "start" {
		t.Fatal("concurrent wake did not produce one start", string(events))
	}
	taskA := download(alice, "admission.bin")
	rejectSecond := func(label string) {
		t.Helper()
		for i := 0; i < 3; i++ {
			code, body, headers := call("GET", "/api/v1/info", bob, "", nil)
			if code != 503 || headers.Get("X-ANAS-Download-State") != "capacity_full" || !bytes.Contains(body, []byte("retry after")) {
				t.Fatal("budget bypass", label, code)
			}
		}
		a, b := inspect(httpFixtureInstance), inspect(multiHTTPInstance)
		if !a.Ready() || a.Generation != runningA.Generation || b.State != "created" || b.Generation != initialB.Generation {
			t.Fatal("rejection changed a running or denied instance", label)
		}
		t.Log("REAL_TWO_USER_BUDGET_REFUSED", label)
	}
	rejectSecond("running-count")
	csrf := func(c *http.Cookie) string {
		t.Helper()
		status, body, _ := call("GET", "/_anas/session", c, "", nil)
		var v struct {
			CSRF string `json:"csrf_token"`
		}
		if status != 200 || json.Unmarshal(body, &v) != nil || v.CSRF == "" {
			t.Fatal("session metadata")
		}
		return v.CSRF
	}
	code, _, _ := call("POST", "/oidc/logout", alice, "", map[string]string{"Origin": httpFixtureOrigin, "X-CSRF-Token": csrf(alice)})
	if code != 200 {
		t.Fatal("ordinary logout")
	}
	rejectSecond("ordinary-logout-keeps-slot")
	// Change only an administrator-owned gateway policy in its declared runtime
	// directory, then restart that exact gateway. Engines are not restarted.
	// This tests recovery/counting, not the separate plan/apply workflow.
	restartGateway := func(maxUsers, budget int64) {
		t.Helper()
		docker("stop", "--timeout", "10", gatewayID)
		cfg.Policy.MaxRunningUsers = maxUsers
		cfg.Policy.RuntimeMemoryBudgetBytes = budget
		cfg.Policy.DefaultUserPolicy.FileServeBPS = 16 << 10
		cfg.Policy.GlobalFileServeBPS = 32 << 10
		if cfg.Policy.Validate() != nil {
			t.Fatal("invalid administrator fixture budget")
		}
		raw, e := json.Marshal(cfg)
		if e != nil {
			t.Fatal(e)
		}
		next := configPath + ".next"
		if os.WriteFile(next, raw, 0600) != nil || os.Chown(next, 1000, 1000) != nil || os.Rename(next, configPath) != nil {
			t.Fatal("fixture policy replace")
		}
		docker("start", gatewayID)
		wait("gateway restart did not inspect both instances", 35*time.Second, func() bool {
			r, e := client.Get("http://127.0.0.1:8080/_anas/health")
			if e != nil {
				return false
			}
			r.Body.Close()
			return r.StatusCode == 200
		})
		if code, _, _ := call("GET", "/api/v1/tasks", bob, "", nil); code != 401 {
			t.Fatal("gateway restart revived old cookie", code)
		}
		alice = login(fileAccessTestAnchor, time.Now().Add(-time.Minute).Unix())
		bob = login(multiHTTPAnchor, time.Now().Add(-time.Minute).Unix())
		if a := inspect(httpFixtureInstance); !a.Ready() || a.Generation != runningA.Generation {
			t.Fatal("gateway recovery restarted another engine")
		}
	}
	restartGateway(2, 384<<20) // 128 MiB controller + one 256 MiB engine.
	rejectSecond("memory-despite-free-slot")
	restartGateway(2, 640<<20)
	if code, _, _ := call("GET", "/api/v1/info", bob, "", map[string]string{"X-ANAS-Anchor": fileAccessTestAnchor, "X-Api-Token": admissionToken}); code != 200 {
		t.Fatal("released capacity cannot admit second user", code)
	}
	runningB := inspect(multiHTTPInstance)
	if !runningB.Ready() {
		t.Fatal("second runtime proof")
	}
	taskB := download(bob, "bob.bin")
	if taskA == taskB {
		t.Fatal("unexpected task identity collision")
	}
	// Positive own-access and corresponding foreign-access checks use the same
	// real task IDs and bytes. A blanket-deny implementation cannot pass.
	for _, check := range []struct {
		cookie, other                   *http.Cookie
		own, foreign, name, foreignName string
	}{{alice, bob, taskA, taskB, "admission.bin", "bob.bin"}, {bob, alice, taskB, taskA, "bob.bin", "admission.bin"}} {
		status, body, _ := call("GET", "/fs/tasks/"+check.own+"/"+check.name, check.cookie, "", nil)
		if status != 200 || !bytes.Equal(body, admissionContent()) {
			t.Fatal("own file read", status)
		}
		for _, method := range []string{"GET", "DELETE"} {
			status, body, _ := call(method, "/api/v1/tasks/"+check.foreign, check.cookie, "", map[string]string{"Origin": httpFixtureOrigin, "X-ANAS-Anchor": fileAccessTestAnchor, "X-Target-Uri": "http://foreign", "X-Api-Token": admissionToken})
			var v struct {
				Code int `json:"code"`
			}
			if method == "GET" && status == 200 && json.Unmarshal(body, &v) == nil && v.Code == 0 {
				t.Fatal("foreign task access", method)
			}
			// Fixed Gopeed Delete applies a filter and returns success when it
			// matches nothing. Its HTTP status cannot prove a cross-user write.
			// Independently read the target from the actual owner's instance.
			ownView := response(check.other, "GET", "/api/v1/tasks/"+check.foreign, "")
			if !bytes.Contains(ownView, []byte(`"done"`)) {
				t.Fatal("foreign DELETE changed the owner's task")
			}
		}
		status, body, _ = call("GET", "/fs/tasks/"+check.foreign+"/"+check.foreignName, check.cookie, "", nil)
		if status == 200 || bytes.Equal(body, admissionContent()) {
			t.Fatal("foreign file access")
		}
	}
	// A positive destructive control rules out a test that simply disables all
	// deletion. Only this extra task is removed; retained download tasks above
	// must remain present through revocation and restart.
	disposable := download(bob, "delete-control.bin")
	response(bob, "DELETE", "/api/v1/tasks/"+disposable, "")
	wait("own DELETE had no actual effect", 5*time.Second, func() bool {
		status, raw, _ := call("GET", "/api/v1/tasks/"+disposable, bob, "", nil)
		var v struct {
			Code int `json:"code"`
		}
		return status == 200 && json.Unmarshal(raw, &v) == nil && v.Code != 0
	})
	for _, object := range []struct {
		home, file string
		uid        uint32
	}{{"alice", "admission.bin", 20001}, {"bob", "bob.bin", 20003}} {
		path := filepath.Join(workspace, "userdata/sample_files/Home", object.home, "Downloads", object.file)
		body, e := os.ReadFile(path)
		info, statErr := os.Stat(path)
		if e != nil || statErr != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("actual private file content")
		}
		stat := info.Sys().(*syscall.Stat_t)
		if stat.Uid != object.uid || stat.Gid != 20000 || info.Mode().Perm() != 0600 {
			t.Fatal("private file ownership")
		}
		t.Logf("ACTUAL_TWO_USER_FILE user=%s bytes=%d sha256=%x uid=%d gid=%d", object.home, len(body), sha256.Sum256(body), stat.Uid, stat.Gid)
	}
	t.Log("REAL_TWO_USER_TASK_FILE_ISOLATION_VERIFIED")
	// Start a deliberately throttled real file response. Revoke Alice only
	// after authenticated bytes have arrived, not before a request began.
	streamCtx, cancelStream := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancelStream()
	req, _ := http.NewRequestWithContext(streamCtx, "GET", httpFixtureOrigin+"/fs/tasks/"+taskA+"/admission.bin", nil)
	req.AddCookie(alice)
	stream, err := client.Do(req)
	if err != nil || stream.StatusCode != 200 {
		t.Fatal("authenticated stream start", err)
	}
	defer stream.Body.Close()
	first := make([]byte, 1024)
	n, err := io.ReadFull(stream.Body, first)
	if err != nil || n != len(first) {
		t.Fatal("no actual authorized stream bytes", err)
	}
	type outcome struct {
		n   int64
		err error
	}
	done := make(chan outcome, 1)
	go func() { n, err := io.Copy(io.Discard, stream.Body); done <- outcome{n, err} }()
	cutoff := time.Now().Add(-time.Second).Unix()
	event := issuer.sign(t, map[string]any{"iss": httpFixtureIssuer, "sub": fileAccessTestAnchor, "aud": "anas-gopeed", "iat": time.Now().Unix(), "jti": "multi-policy-alice", "sub_id": map[string]string{"format": "iss_sub", "iss": httpFixtureIssuer, "sub": fileAccessTestAnchor}, "events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}, "https://schemas.openid.net/secevent/caep/event-type/session-revoked": map[string]any{"initiating_entity": "policy", "event_timestamp": cutoff}}})
	status, _, _ := call("POST", "/oidc/backchannel-logout", nil, url.Values{"logout_token": {event}}.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	if status != 200 {
		t.Fatal("policy revoke", status)
	}
	select {
	case result := <-done:
		if result.n+int64(n) >= int64(len(admissionContent())) || streamCtx.Err() != nil {
			t.Fatal("revocation did not truncate live file response", result.n, result.err)
		}
		t.Logf("REAL_REVOKED_STREAM_TRUNCATED bytes=%d total=%d", result.n+int64(n), len(admissionContent()))
	case <-time.After(8 * time.Second):
		cancelStream()
		t.Fatal("actual stream survived revocation")
	}
	wait("Alice did not stop", 60*time.Second, func() bool {
		v, e := runtimeClient.Control(t.Context(), httpFixtureInstance, "inspect", "", 30)
		return e == nil && v.Stopped()
	})
	if b := inspect(multiHTTPInstance); !b.Ready() || b.Generation != runningB.Generation {
		t.Fatal("Alice revocation stopped or restarted Bob")
	}
	if code, _, _ := call("GET", "/api/v1/tasks/"+taskB, bob, "", nil); code != 200 {
		t.Fatal("Bob lost access after Alice revocation")
	}
	if code, _, _ := call("GET", "/api/v1/tasks/"+taskA, alice, "", nil); code != 401 {
		t.Fatal("Alice old cookie revived")
	}
	alice = login(fileAccessTestAnchor, time.Now().Unix())
	if code, _, _ := call("GET", "/api/v1/info", alice, "", nil); code != 403 {
		t.Fatal("fresh authentication bypassed resume latch", code)
	}
	wait("revoke not acknowledged", 10*time.Second, func() bool {
		_, body, _ := call("GET", "/_anas/session", alice, "", nil)
		var v struct {
			Pending bool `json:"stop_pending"`
		}
		return json.Unmarshal(body, &v) == nil && !v.Pending
	})
	status, _, _ = call("POST", "/_anas/resume", alice, "", map[string]string{"Origin": httpFixtureOrigin, "X-CSRF-Token": csrf(alice)})
	if status != 204 || !inspect(httpFixtureInstance).Stopped() {
		t.Fatal("explicit resume eagerly started engine", status)
	}
	response(alice, "GET", "/api/v1/tasks/"+taskA, "")
	if b := inspect(multiHTTPInstance); !b.Ready() || b.Generation != runningB.Generation {
		t.Fatal("readmission changed another instance")
	}
	for _, object := range []struct{ home, file string }{{"alice", "admission.bin"}, {"bob", "bob.bin"}} {
		body, e := os.ReadFile(filepath.Join(workspace, "userdata/sample_files/Home", object.home, "Downloads", object.file))
		if e != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("revocation destroyed task data", e)
		}
	}
	// The real kernel mount lists must retain only the corresponding Downloads
	// leaf and narrow app state/config/IPC. No Docker or hostd socket is attached.
	for _, id := range []string{aliceID, bobID} {
		raw := docker("inspect", "--format", "{{json .Mounts}}", id)
		var mounts []struct{ Source, Destination string }
		if json.Unmarshal(raw, &mounts) != nil {
			t.Fatal("mount observation")
		}
		for _, m := range mounts {
			if strings.Contains(m.Source, "docker.sock") || strings.Contains(m.Source, "hostd.sock") || m.Destination == "/userdata" || m.Destination == "/Home" {
				t.Fatal("runtime authority leaked")
			}
		}
	}
	t.Log("REAL_TWO_USER_SELECTIVE_REVOCATION_VERIFIED")
	t.Log("REAL_ANASD_GATEWAY_MULTIUSER_VERIFIED")
}
