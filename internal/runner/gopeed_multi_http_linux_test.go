//go:build linux

package runner

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

const queueContentSize = 4 << 20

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
	t.Setenv("ANAS_GOPEED_BT_RECOVERY", "1")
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
	if err != nil || len(cfg.Instances) != 2 || cfg.Instances[0].TokenDigest != userinstance.TokenDigest(admissionToken) ||
		cfg.Instances[1].TokenDigest != userinstance.TokenDigest(multiHTTPToken) {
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
	finishIdle := measureGopeedEngine(t, "idle")
	time.Sleep(2 * time.Second)
	finishIdle()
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
	// Try a direct engine settings write, then exceed the real task limit.
	// Use the same source clock for all HTTP ranges so the first tasks stay
	// active while the third waits. Observe completion without renewing a session.
	if cfg.Policy.DefaultUserPolicy.MaxRunningTasks != 2 {
		t.Fatal("queue fixture requires two slots")
	}
	if status, _, h := call("POST", "/api/v1/config", alice, `{"downloadConfig":{"maxRunning":8}}`, map[string]string{"Origin": httpFixtureOrigin, "Content-Type": "application/json"}); status != 403 || h.Get("X-ANAS-Download-State") != "managed_setting" {
		t.Fatal("direct concurrency write not denied", status)
	}
	queue := map[string]string{}
	for _, name := range []string{"queue-a.bin", "queue-b.bin", "queue-c.bin"} {
		var id string
		raw := response(alice, "POST", "/api/v1/tasks", `{"req":{"url":"http://11.254.91.2:18080/queue.bin?item=`+name+`"},"opts":{"name":"`+name+`","path":"/downloads"}}`)
		if json.Unmarshal(raw, &id) != nil || id == "" || queue[id] != "" {
			t.Fatal("distinct queue task required")
		}
		queue[id] = name
	}
	samples := 0
	wait("two streaming tasks and one queued task", 10*time.Second, func() bool {
		running, waiting, progress := 0, 0, 0
		for id := range queue {
			var task bandwidthTask
			if json.Unmarshal(response(alice, "GET", "/api/v1/tasks/"+id, ""), &task) != nil || task.ID != id {
				t.Fatal("queue observation")
			}
			switch task.Status {
			case "running":
				running++
				if task.Progress.Downloaded > 0 {
					progress++
				}
			case "wait", "ready":
				waiting++
				if task.Progress.Downloaded != 0 {
					t.Fatal("queued task transferred bytes")
				}
			default:
				t.Fatal("unexpected queue state", task.Status)
			}
		}
		if running > 2 {
			t.Fatal("concurrency exceeded")
		}
		if running == 2 && waiting == 1 && progress == 2 {
			samples++
		} else {
			samples = 0
		}
		return samples >= 4
	})
	finishDownload := measureGopeedEngine(t, "download")
	t.Log("REAL_TASK_LIMIT_VERIFIED running=2 queued=1 config=403")
	code, _, _ := call("POST", "/oidc/logout", alice, "", map[string]string{"Origin": httpFixtureOrigin, "X-CSRF-Token": csrf(alice)})
	if code != 200 {
		t.Fatal("ordinary logout")
	}
	rejectSecond("ordinary-logout-keeps-slot")
	if status, _, _ := call("GET", "/api/v1/tasks", alice, "", nil); status != 401 {
		t.Fatal("ordinary logout kept session")
	}
	for _, name := range queue {
		path := filepath.Join(workspace, gopeedFixtureData(), "Home/alice/Downloads", name)
		wait("queue did not drain after logout", 45*time.Second, func() bool {
			info, e := os.Stat(path)
			if e != nil || info.Size() != queueContentSize {
				return false
			}
			data, err := os.ReadFile(path)
			if err != nil || len(data) != queueContentSize {
				return false
			}
			for i, b := range data {
				if b != byte(i%251) {
					return false
				}
			}
			return true
		})
	}
	finishDownload()
	t.Log("REAL_QUEUE_AFTER_LOGOUT_VERIFIED files=3 bytes_each=4194304")
	// Change only an administrator-owned gateway policy in its declared runtime
	// directory, then restart that exact gateway. Engines are not restarted.
	// This tests recovery/counting, not the separate plan/apply workflow.
	restartGateway := func(maxUsers, budget int64) {
		t.Helper()
		prior := inspect(httpFixtureInstance)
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
		alice = login(fileAccessTestAnchor, time.Now().Unix())
		bob = login(multiHTTPAnchor, time.Now().Unix())
		if a := inspect(httpFixtureInstance); a.State != prior.State || a.Generation != prior.Generation || (!prior.Stopped() && (!a.Ready() || a.Generation != runningA.Generation)) {
			t.Fatal("gateway recovery restarted another engine")
		}
	}
	// Force a new connection pool and a fresh readiness decision for the
	// already running engine. Only the private guest socket is substituted.
	startup := cfg.Policy.StartupTimeoutSeconds
	cfg.Policy.StartupTimeoutSeconds = 5
	restartGateway(1, 640<<20)
	cfg.Policy.StartupTimeoutSeconds = startup
	taskPath := "/api/v1/tasks/" + taskA
	withUnavailableGopeed(t, workspace, taskPath, func() {
		start := time.Now()
		code, _, _ := call("GET", taskPath, alice, "", nil)
		if elapsed := time.Since(start); code != 503 || elapsed < 4*time.Second || elapsed > 15*time.Second {
			t.Fatal("unexpected readiness failure", code, elapsed)
		}
	})
	var recovered bandwidthTask
	if json.Unmarshal(response(alice, "GET", taskPath, ""), &recovered) != nil || recovered.ID != taskA || recovered.Status != "done" {
		t.Fatal("readiness recovery lost original task")
	}
	if a := inspect(httpFixtureInstance); !a.Ready() || a.Generation != runningA.Generation || !inspect(multiHTTPInstance).Stopped() ||
		containerID(httpFixtureEngine) != aliceID || containerID(multiHTTPEngine) != bobID {
		t.Fatal("readiness recovery changed engine identity or peer state")
	}
	t.Log("REAL_HEALTH_GATE_VERIFIED status=503 forwarded=0 recovered=original peer=stopped")
	// A successful file response lasts longer than the entire idle window.
	// Unauthorized traffic must neither renew the window nor wake a stopped user.
	cfg.Policy.IdleTimeoutSeconds = 4
	restartGateway(1, 640<<20)
	idleReq, err := http.NewRequestWithContext(t.Context(), "GET", httpFixtureOrigin+"/fs/tasks/"+taskA+"/admission.bin", nil)
	if err != nil {
		t.Fatal(err)
	}
	idleReq.AddCookie(alice)
	finishServe := measureGopeedEngine(t, "serve")
	startedStream := time.Now()
	idleStream, err := client.Do(idleReq)
	if err != nil {
		t.Fatal("open idle file response", err)
	}
	defer idleStream.Body.Close()
	prefix := make([]byte, 1024)
	if _, err = io.ReadFull(idleStream.Body, prefix); err != nil || idleStream.StatusCode != 200 {
		t.Fatal("idle response prefix", err, idleStream.StatusCode)
	}
	time.Sleep(4500 * time.Millisecond)
	if a := inspect(httpFixtureInstance); !a.Ready() || a.Generation != runningA.Generation {
		t.Fatal("idle scan changed streaming generation")
	}
	rest, err := io.ReadAll(io.LimitReader(idleStream.Body, 1<<20))
	finishServe()
	elapsed := time.Since(startedStream)
	if err != nil || !bytes.Equal(append(prefix, rest...), admissionContent()) || elapsed <= 6*time.Second {
		t.Fatal("idle lease fixture", err, elapsed)
	}
	// Start a separate quiet window. Once the file response closes, immediate
	// shutdown is also valid if the last request already expired.
	response(alice, "GET", "/api/v1/tasks/"+taskA, "")
	runningA = inspect(httpFixtureInstance)
	if !runningA.Ready() {
		t.Fatal("missing active idle baseline")
	}
	denied := 0
	wait("idle engine held by unauthenticated traffic", 40*time.Second, func() bool {
		if status, _, _ := call("GET", "/api/v1/info", nil, "", nil); status != 401 {
			t.Fatal("unauthenticated access", status)
		}
		denied++
		a, e := runtimeClient.Control(t.Context(), httpFixtureInstance, "inspect", "", 30)
		if e == nil && a.Stopped() {
			return true
		}
		time.Sleep(250 * time.Millisecond)
		return false
	})
	if denied < 2 {
		t.Fatal("no repeated unauthorized traffic while waiting for idle stop")
	}
	if status, _, _ := call("GET", "/api/v1/info", nil, "", nil); status != 401 || !inspect(httpFixtureInstance).Stopped() {
		t.Fatal("unauthorized wake")
	}
	var original bandwidthTask
	wake := time.Now()
	if json.Unmarshal(response(alice, "GET", "/api/v1/tasks/"+taskA, ""), &original) != nil || original.ID != taskA || original.Status != "done" {
		t.Fatal("missing original task after idle stop")
	}
	latency := time.Since(wake)
	afterIdle := inspect(httpFixtureInstance)
	if !afterIdle.Ready() || afterIdle.Generation == runningA.Generation || !inspect(multiHTTPInstance).Stopped() {
		t.Fatal("idle wake did not isolate the owner")
	}
	runningA = afterIdle
	t.Logf("REAL_IDLE_VERIFIED idle_s=4 file_ms=%d denied=%d wake_ms=%d original_task=true", elapsed.Milliseconds(), denied, latency.Milliseconds())
	// Withhold metadata before logout. Only the source and engine socket
	// are observed during the quiet window, so no session can renew it.
	verifyMagnetLogout := func() {
		marker := func(name string) {
			if err := os.WriteFile(filepath.Join(btFixtureSourceRoot, name), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
		seen := func(kind string) bool {
			log, err := os.ReadFile(filepath.Join(btFixtureSourceRoot, "requests.jsonl"))
			return err == nil && bytes.Contains(log, []byte(`"kind":"`+kind+`"`))
		}
		marker("hold-metadata")
		name := btFixtureNames[1]
		body := fmt.Sprintf(`{"req":{"url":%q},"opts":{"name":%q}}`, btFixtureURL(name, true), name)
		var id string
		if json.Unmarshal(response(alice, "POST", "/api/v1/tasks", body), &id) != nil || id == "" {
			t.Fatal("magnet task creation")
		}
		wait("pending metadata request", 25*time.Second, func() bool { return seen("metadata-wait") })
		if code, _, _ := call("POST", "/oidc/logout", alice, "", map[string]string{"Origin": httpFixtureOrigin, "X-CSRF-Token": csrf(alice)}); code != 200 {
			t.Fatal("magnet logout", code)
		}
		if code, _, _ := call("GET", "/api/v1/tasks", alice, "", nil); code != 401 {
			t.Fatal("magnet session survived", code)
		}
		time.Sleep(6500 * time.Millisecond)
		if a := inspect(httpFixtureInstance); !a.Ready() || a.Generation != runningA.Generation || !inspect(multiHTTPInstance).Stopped() || seen("metadata") {
			t.Fatal("metadata wait did not preserve owner isolation")
		}
		marker("release")
		engine := selectiveEngineClient(t, workspace, httpFixtureInstance, admissionToken)
		wait("magnet completion", time.Minute, func() bool {
			var task bandwidthTask
			return engine.call(t.Context(), "GET", "tasks/"+id, nil, &task) == nil && task.ID == id && task.Status == "done"
		})
		got, err := os.ReadFile(filepath.Join(workspace, gopeedFixtureData(), "Home/alice/Downloads", name))
		if err != nil || !bytes.Equal(got, btFixtureContent(name)) || !seen("metadata") {
			t.Fatal("magnet content after logout", err)
		}
		t.Logf("REAL_MAGNET_LOGOUT_VERIFIED quiet_ms=6500 idle_s=4 bytes=%d", len(got))
	}
	verifyMagnetLogout()
	alice = login(fileAccessTestAnchor, time.Now().Unix())
	cfg.Policy.IdleTimeoutSeconds = 3600
	// Both engines alone fit at 639 MiB. Counting the 128 MiB controller
	// leaves the budget 1 MiB short. The next check admits at exactly 640.
	restartGateway(2, 639<<20)
	rejectSecond("memory-despite-free-slot")
	restartGateway(2, 640<<20)
	if code, _, _ := call("GET", "/api/v1/info", bob, "", map[string]string{"X-ANAS-Anchor": fileAccessTestAnchor, "X-Api-Token": admissionToken}); code != 200 {
		t.Fatal("released capacity cannot admit second user", code)
	}
	runningB := inspect(multiHTTPInstance)
	if !runningB.Ready() {
		t.Fatal("second runtime proof")
	}
	t.Log("REAL_TWO_USER_BUDGET_BOUNDARY controller_mib=128 engines_mib=512 refused_mib=639 admitted_mib=640")
	taskB := download(bob, "bob.bin")
	if taskA == taskB {
		t.Fatal("unexpected task identity collision")
	}
	verifyGopeedPressure(t, aliceID, bobID, docker, func() {
		if b := inspect(multiHTTPInstance); !b.Ready() || b.Generation != runningB.Generation {
			t.Fatal("peer affected by pressure")
		}
		if code, body, _ := call("GET", "/fs/tasks/"+taskB+"/bob.bin", bob, "", nil); code != 200 || !bytes.Equal(body, admissionContent()) {
			t.Fatal("peer file after pressure", code)
		}
	})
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
		path := filepath.Join(workspace, gopeedFixtureData()+"/Home", object.home, "Downloads", object.file)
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
	// Race an authenticated wake with a stop for the previously observed
	// generation. Stop may finish first or be rejected after the wake.
	stopped := inspect(httpFixtureInstance)
	stopResult := make(chan error, 1)
	raceStart := time.Now().UTC()
	go func() {
		v, e := runtimeClient.Control(t.Context(), httpFixtureInstance, "stop", stopped.Generation, 30)
		if e == nil && (!v.Stopped() || v.Generation != stopped.Generation) {
			t.Error("stop applied to another generation")
		}
		stopResult <- e
	}()
	var retained struct{ ID, Status string }
	rawTask := response(alice, "GET", "/api/v1/tasks/"+taskA, "")
	stopErr := <-stopResult
	if stopErr != nil && stopErr != engineRuntime.ErrUnknown {
		t.Fatal("concurrent stop rejected before execution", stopErr)
	}
	current := inspect(httpFixtureInstance)
	if json.Unmarshal(rawTask, &retained) != nil || retained.ID != taskA || retained.Status != "done" || !current.Ready() || current.Generation == stopped.Generation {
		t.Fatal("concurrent wake lost the owner's original task")
	}
	if _, e := runtimeClient.Control(t.Context(), httpFixtureInstance, "stop", stopped.Generation, 30); e != engineRuntime.ErrUnknown {
		t.Fatal("old generation stop was not rejected", e)
	}
	after := inspect(httpFixtureInstance)
	if !after.Ready() || after.Generation != current.Generation || containerID(httpFixtureEngine) != aliceID || containerID(multiHTTPEngine) != bobID {
		t.Fatal("concurrent control replaced or stopped a container")
	}
	starts := docker("events", "--since", raceStart.Format(time.RFC3339Nano), "--until", time.Now().UTC().Format(time.RFC3339Nano), "--filter", "type=container", "--filter", "container="+aliceID, "--filter", "event=start", "--format", "{{.Action}}")
	if strings.TrimSpace(string(starts)) != "start" {
		t.Fatal("expected exactly one start in wake/stop race", string(starts))
	}
	t.Logf("REAL_WAKE_STOP_RACE_VERIFIED starts=1 old_stop_confirmed=%t task_retained=true same_container=true", stopErr == nil)

	if b := inspect(multiHTTPInstance); !b.Ready() || b.Generation != runningB.Generation {
		t.Fatal("readmission changed another instance")
	}
	for _, object := range []struct{ home, file string }{{"alice", "admission.bin"}, {"bob", "bob.bin"}} {
		body, e := os.ReadFile(filepath.Join(workspace, gopeedFixtureData()+"/Home", object.home, "Downloads", object.file))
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
	verifyMultiLogout(t, issuer, call, login, alice, bob)
	if b := inspect(multiHTTPInstance); !b.Ready() || b.Generation != runningB.Generation || !inspect(httpFixtureInstance).Ready() {
		t.Fatal("ordinary logout changed running engines")
	}
	// Keep the task observer outside the gateway after logout. A status
	// poll from the user would renew activity and invalidate the test.
	alice = login(fileAccessTestAnchor, time.Now().Unix())
	archive := logoutArchive(t)
	createArchive := func(name, expected string) string {
		body := fmt.Sprintf(`{"req":{"url":"http://11.254.91.2:18080/logout.zip?item=%s"},"opts":{"name":"%s.zip","path":"/downloads","extra":{"autoExtract":true,"checksum":{"algorithm":"sha256","expected":"%s"}}}}`, name, name, expected)
		var id string
		if json.Unmarshal(response(alice, "POST", "/api/v1/tasks", body), &id) != nil || id == "" {
			t.Fatal("archive task creation")
		}
		return id
	}
	finishVerify := measureGopeedEngine(t, "download-verify-extract")
	good := createArchive("verified", fmt.Sprintf("%x", sha256.Sum256(archive)))
	bad := createArchive("mismatch", strings.Repeat("0", 64))
	if good == bad {
		t.Fatal("duplicate archive tasks")
	}
	engine := selectiveEngineClient(t, workspace, httpFixtureInstance, admissionToken)
	type observation struct {
		ID, Status string
		Progress   struct {
			Downloaded    int64
			ExtractStatus string
		}
	}
	read := func(id string) observation {
		var task observation
		if err := engine.call(t.Context(), "GET", "tasks/"+id, nil, &task); err != nil || task.ID != id {
			t.Fatal("archive task observation", err)
		}
		return task
	}
	wait("both archive downloads active", 15*time.Second, func() bool {
		for _, id := range []string{good, bad} {
			task := read(id)
			if task.Status != "running" || task.Progress.Downloaded <= 0 {
				return false
			}
		}
		return true
	})
	if code, _, _ := call("POST", "/oidc/logout", alice, "", map[string]string{"Origin": httpFixtureOrigin, "X-CSRF-Token": csrf(alice)}); code != 200 {
		t.Fatal("archive logout", code)
	}
	if code, _, _ := call("GET", "/api/v1/tasks", alice, "", nil); code != 401 {
		t.Fatal("archive session survived", code)
	}
	for _, id := range []string{good, bad} {
		task := read(id)
		if task.Status != "running" || task.Progress.Downloaded >= int64(len(archive)) {
			t.Fatal("archive already completed before logout")
		}
	}
	wait("checksum and extraction after logout", 45*time.Second, func() bool {
		ok, wrong := read(good), read(bad)
		if wrong.Status == "done" || ok.Status == "error" || ok.Progress.ExtractStatus == "error" {
			t.Fatal("archive verification", ok.Status, wrong.Status, ok.Progress.ExtractStatus)
		}
		return ok.Status == "done" && ok.Progress.ExtractStatus == "done" && wrong.Status == "error" && wrong.Progress.ExtractStatus == ""
	})
	out := filepath.Join(workspace, gopeedFixtureData(), "Home/alice/Downloads")
	for name, want := range map[string][]byte{"verified.zip": archive, "after-logout.bin": logoutArchiveContent()} {
		body, e := os.ReadFile(filepath.Join(out, name))
		if e != nil || !bytes.Equal(body, want) {
			t.Fatal("archive bytes after logout", name, e)
		}
	}
	if peer := inspect(multiHTTPInstance); !peer.Ready() || peer.Generation != runningB.Generation {
		t.Fatal("archive changed peer")
	}
	finishVerify()
	t.Log("REAL_LOGOUT_EXTRACTION_VERIFIED sha256=accepted mismatch=error extracted=4194304")
	// Two unfinished downloads in the native store must not race the new
	// one-task limit on cold start. Count requests at the source, including
	// the interval before the gateway can return the first task snapshot.
	alice = login(fileAccessTestAnchor, time.Now().Unix())
	var restored [2]string
	for i := range restored {
		name := fmt.Sprintf("restore-limit-%d.bin", i)
		body := fmt.Sprintf(`{"req":{"url":"http://11.254.91.2:18080/queue.bin?item=%s"},"opts":{"name":%q,"path":"/downloads"}}`, name, name)
		if json.Unmarshal(response(alice, "POST", "/api/v1/tasks", body), &restored[i]) != nil || restored[i] == "" {
			t.Fatal("restore queue creation")
		}
	}
	if restored[0] == restored[1] {
		t.Fatal("duplicate restore task")
	}
	observeTask := func(id string) bandwidthTask {
		var task bandwidthTask
		if json.Unmarshal(response(alice, "GET", "/api/v1/tasks/"+id, ""), &task) != nil || task.ID != id {
			t.Fatal("restore task identity")
		}
		return task
	}
	wait("both restore tasks running", 15*time.Second, func() bool {
		for _, id := range restored {
			v := observeTask(id)
			if v.Status != "running" || v.Progress.Downloaded <= 0 {
				return false
			}
		}
		return true
	})
	sourceID := containerID("source")
	requests := func() [2]int {
		raw := docker("logs", sourceID)
		return [2]int{bytes.Count(raw, []byte("LIMIT_REQUEST_0")), bytes.Count(raw, []byte("LIMIT_REQUEST_1"))}
	}
	beforeStop := inspect(httpFixtureInstance)
	stoppedA, err := runtimeClient.Control(t.Context(), httpFixtureInstance, "stop", beforeStop.Generation, 30)
	if err != nil || !stoppedA.Stopped() {
		t.Fatal("stop before reducing concurrency", err)
	}
	beforeRequests := requests()
	if beforeRequests[0] == 0 || beforeRequests[1] == 0 {
		t.Fatal("source positive control", beforeRequests)
	}
	t.Log("RESTORE_LIMIT_SOURCE_ACTIVE", beforeRequests)
	cfg.Policy.DefaultUserPolicy.MaxRunningTasks = 1
	restartGateway(2, 640<<20)
	for _, id := range restored {
		if task := observeTask(id); task.Status != "pause" {
			t.Fatal("recovery task was not paused", task.Status)
		}
	}
	if requests() != beforeRequests {
		t.Fatal("automatic transfer before explicit resume")
	}
	for _, id := range restored {
		status, body, _ := call("PUT", "/api/v1/tasks/"+id+"/continue", alice, "", map[string]string{"Origin": httpFixtureOrigin, "Content-Type": "application/json"})
		var r struct{ Code *int }
		if status != 200 || json.Unmarshal(body, &r) != nil || r.Code == nil || *r.Code != 0 {
			t.Fatal("continue after lowering task limit", status)
		}
	}
	// Continue may give the newly selected task priority and requeue
	// the previous one. Require progress only for the active task.
	queued := false
	lastActive := -1
	var lastProgress [2]int64
	wait("serial completion after lowering task limit", 45*time.Second, func() bool {
		first, second := observeTask(restored[0]), observeTask(restored[1])
		observed := [2]bandwidthTask{first, second}
		if first.Status == "running" && second.Status == "running" && observeTask(restored[0]).Status == "running" {
			t.Fatal("restored tasks exceeded one slot")
		}
		for active, v := range observed {
			other := 1 - active
			w := observed[other]
			if v.Status != "running" || (w.Status != "wait" && w.Status != "ready") {
				continue
			}
			if lastActive == active && v.Progress.Downloaded > lastProgress[active] && w.Progress.Downloaded == lastProgress[other] && !queued {
				t.Logf("RESTORE_ONE_SLOT active=%d waiting=%d waiting_bytes=%d", active, other, w.Progress.Downloaded)
				queued = true
			}
			lastActive = active
			lastProgress = [2]int64{first.Progress.Downloaded, second.Progress.Downloaded}
		}
		return first.Status == "done" && second.Status == "done"
	})
	afterRequests := requests()
	if !queued || afterRequests[0] <= beforeRequests[0] || afterRequests[1] <= beforeRequests[1] || containerID(httpFixtureEngine) != aliceID {
		t.Fatal("missing serial restore evidence", queued, beforeRequests, afterRequests)
	}
	t.Logf("RESTORED_TASK_LIMIT_VERIFIED old=2 new=1 paused=2 startup_requests=0 queued=true completed=2 requests=%v", afterRequests)
	t.Log("REAL_ANASD_GATEWAY_MULTIUSER_VERIFIED")
}

// Use two disposable signing keys. Only the test issuer's key is advertised
// by the fixture. No real directory credential or browser token is exported.
func verifyMultiLogout(t *testing.T, issuer *httpOIDCFixture, call multiHTTPCall, login multiHTTPLogin, alice, bob *http.Cookie) {
	t.Helper()
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	untrusted := &httpOIDCFixture{key: other}
	now := time.Now().Unix()
	event := func(id, subject, sid, audience string, issued int64, signer *httpOIDCFixture) string {
		claims := map[string]any{"iss": httpFixtureIssuer, "aud": audience, "iat": issued, "jti": id, "events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}}}
		if subject != "" {
			claims["sub"] = subject
		}
		if sid != "" {
			claims["sid"] = sid
		}
		return signer.sign(t, claims)
	}
	notify := func(token string, want int) {
		t.Helper()
		code, _, _ := call("POST", "/oidc/backchannel-logout", nil, url.Values{"logout_token": {token}}.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
		if code != want {
			t.Fatalf("logout result %d want %d", code, want)
		}
	}
	session := func(c *http.Cookie, want int) {
		t.Helper()
		code, _, _ := call("GET", "/_anas/session", c, "", nil)
		if code != want {
			t.Fatalf("session result %d want %d", code, want)
		}
	}
	const client = "anas-gopeed"
	for _, raw := range []string{
		event("untrusted", fileAccessTestAnchor, "", client, now, untrusted),
		event("expired", fileAccessTestAnchor, "", client, now-600, issuer),
		event("future", fileAccessTestAnchor, "", client, now+600, issuer),
		event("another-client", fileAccessTestAnchor, "", "other", now, issuer),
		event("no-scope", "", "", client, now, issuer),
	} {
		notify(raw, 400)
		session(alice, 200)
		session(bob, 200)
	}
	notify(event("mismatched", fileAccessTestAnchor, "fixture-session-"+multiHTTPAnchor, client, now, issuer), 200)
	session(alice, 200)
	session(bob, 200)
	sid := event("sid-only", "", "fixture-session-"+fileAccessTestAnchor, client, now, issuer)
	notify(sid, 200)
	session(alice, 401)
	session(bob, 200)
	for time.Now().Unix() <= now {
		time.Sleep(25 * time.Millisecond)
	}
	alice = login(fileAccessTestAnchor, time.Now().Unix())
	notify(sid, 200)
	session(alice, 200)
	session(bob, 200)
	// A repeated ID is acknowledged without applying a different subject.
	notify(event("sid-only", multiHTTPAnchor, "", client, now, issuer), 200)
	session(bob, 200)
	notify(event("subject-only", multiHTTPAnchor, "", client, time.Now().Unix(), issuer), 200)
	session(bob, 401)
	session(alice, 200)
	t.Log("OIDC_LOGOUT_SCOPE_VERIFIED rejected=5 mismatched=true sid=true replay=true subject=true")
}

// Use a directory descriptor to stay within the Linux Unix socket path limit.
func withUnavailableGopeed(t *testing.T, workspace, taskPath string, request func()) {
	t.Helper()
	dir, err := os.Open(filepath.Join(stateDir(workspace), "runtime-state/shared/gopeed/communications", httpFixtureInstance))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	path := fmt.Sprintf("/proc/self/fd/%d/api.sock", dir.Fd())
	held := path + ".held"
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSocket == 0 {
		t.Fatal("expected live engine socket", err)
	}
	if _, err := os.Lstat(held); !os.IsNotExist(err) {
		t.Fatal("socket backup path unavailable", err)
	}
	if err := os.Rename(path, held); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Rename(held, path); err != nil {
			t.Fatal(err)
		}
		if restored, err := os.Lstat(path); err != nil || !os.SameFile(info, restored) {
			t.Fatal("original socket missing", err)
		}
	}()
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	stat := info.Sys().(*syscall.Stat_t)
	if err := os.Chown(path, int(stat.Uid), int(stat.Gid)); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, info.Mode().Perm()); err != nil {
		t.Fatal(err)
	}
	var probes, forwarded atomic.Int32
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/info":
			probes.Add(1)
		case taskPath:
			forwarded.Add(1)
		}
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusServiceUnavailable)
	})}
	go server.Serve(listener)
	defer server.Close()
	request()
	if n := probes.Load(); n < 2 || n > 12 || forwarded.Load() != 0 {
		t.Fatal("readiness probes and forwarded requests", n, forwarded.Load())
	}
	t.Log("readiness probes", probes.Load())
}

func logoutArchiveContent() []byte { return bytes.Repeat([]byte("ANAS"), 1<<20) }

func logoutArchive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: "after-logout.bin", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = entry.Write(logoutArchiveContent()); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type archiveSource struct{ *bytes.Reader }

func (r archiveSource) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	observerSource.Lock()
	time.Sleep(time.Duration(n) * time.Second / (1 << 20))
	observerSource.Unlock()
	return n, err
}
