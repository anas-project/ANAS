//go:build linux

package runner

// TEST_CASES: GPD-T-028
import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/runtimelimits"
	"github.com/anas-project/ANAS/internal/userinstance"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	gopeedconfig "github.com/anas-project/ANAS/modules/gopeed/config"
)

// Both engines are running, with no per-user overrides yet. Test a valid
// pair of limits so static schema checks cannot mask overcommit at apply.
func rejectSelectiveCapacityReduction(t *testing.T, workspace, bundle, deploymentID string) {
	t.Helper()
	set := func(key, value string) {
		if err := runConfig([]string{"set", "gopeed." + key, value, "--defer", "-w", workspace, "--root", bundle}, false); err != nil {
			t.Fatal("stage capacity", key, err)
		}
	}
	set("max_running_users", "1")
	for _, users := range []string{"1", "2"} {
		set("max_users", users)
		service := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), bundle, nil)
		if plan, err := service.Plan(t.Context(), application.PlanRequest{}); err != nil || plan.Digest == "" {
			t.Fatal("capacity plan", err)
		}
		_, err := service.Apply(t.Context(), application.ApplyRequest{Confirmed: true, NoSnapshot: true})
		problem, ok := application.ErrorOf(err)
		if !ok {
			t.Fatalf("capacity reduction accepted or unclassified: enrolled=%s running=1 err=%v", users, err)
		}
		if users == "1" {
			if problem.Code != "manifest_failed" || problem.Message != errInstanceRegistry.Error() {
				t.Fatal("unexpected registration refusal", problem.Code)
			}
		} else if problem.Code != "managed_running_limit" {
			t.Fatal("unexpected running limit refusal", problem.Code)
		}
		active, e := loadActiveState(stateDir(workspace))
		if e != nil || active.ActiveDeployment != deploymentID || active.RuntimeStatus != "running" {
			t.Fatal("capacity refusal changed deployment")
		}
		t.Logf("CAPACITY_REDUCTION_DENIED enrolled=%s running=1 code=%s", users, problem.Code)
	}
	set("max_running_users", "2")
}

func setSelectivePolicy(t *testing.T, workspace, bundle string, rename bool) {
	t.Helper()
	bob := gopeedconfig.User{Anchor: multiHTTPAnchor, Enabled: true}
	set := func(key string, user any) error {
		raw, err := json.Marshal(map[string]any{key: user, "bob": bob})
		if err != nil {
			t.Fatal(err)
		}
		return runConfig([]string{"set", "gopeed.users", string(raw), "--defer", "-w", workspace, "--root", bundle}, false)
	}
	alice := gopeedconfig.User{Anchor: fileAccessTestAnchor, Enabled: true}
	key := "alice"
	if rename {
		key = "record_renamed"
	} else {
		path := workspaceConfigPath(workspace)
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		zero := int64(0)
		invalid := alice
		invalid.Overrides.MaxRunningTasks = &zero
		unknown := map[string]any{"anchor": alice.Anchor, "enabled": true, "overrides": map[string]int{"max_users": 3}}
		for _, probe := range []struct {
			name   string
			person any
		}{
			{"duplicate", bob}, {"zero_tasks", invalid}, {"unknown", unknown},
		} {
			rejected := set(key, probe.person)
			e, ok := rejected.(*CLIError)
			after, readErr := os.ReadFile(path)
			if !ok || e.Code != "config_invalid" || !strings.Contains(e.Message, "gopeed config validation") || readErr != nil || !bytes.Equal(before, after) {
				t.Fatalf("policy rejection %s: %v", probe.name, rejected)
			}
			t.Log("PERSONAL_POLICY_DENIED", probe.name)
		}
	}
	memory := int64(192 << 20)
	alice.Overrides.MemoryLimitBytes = &memory
	if err := set(key, alice); err != nil {
		t.Fatal("personal configuration transaction", err)
	}
}

func selectiveApplyFixture() bool { return os.Getenv("ANAS_GOPEED_SELECTIVE") == "1" }

func TestGopeedInstalledSelectiveApply(t *testing.T) {
	if !selectiveApplyFixture() || !formalHookFixture() || !applyPublishFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() {
		t.Skip("new isolated selective-apply guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

// A bounded deterministic source avoids allocating a large response in the
// small source container. It supports the actual engine's HEAD/Range requests.
const selectiveContentSize int64 = 128 << 20

type selectiveContent struct {
	position int64
	size     int64
	observer bool
}

// Keep the observer's real HTTP transfer live across the two publishes.
// Share this clock across Range requests. Rate probes use the unpaced URL.
var observerSource sync.Mutex

func (s *selectiveContent) Read(p []byte) (int, error) {
	if s.position >= s.size {
		return 0, io.EOF
	}
	n := len(p)
	if int64(n) > s.size-s.position {
		n = int(s.size - s.position)
	}
	if s.observer {
		observerSource.Lock()
		time.Sleep(time.Duration(n) * time.Second / (1 << 20))
		observerSource.Unlock()
	}
	for i := 0; i < n; i++ {
		p[i] = byte((s.position + int64(i)) % 251)
	}
	s.position += int64(n)
	return n, nil
}
func (s *selectiveContent) Seek(offset int64, whence int) (int64, error) {
	next := offset
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		next += s.position
	case io.SeekEnd:
		next += s.size
	default:
		return 0, fmt.Errorf("invalid seek")
	}
	if next < 0 {
		return 0, fmt.Errorf("negative seek")
	}
	s.position = next
	return next, nil
}

func selectiveEngineClient(t *testing.T, workspace, id, token string) bandwidthAPI {
	t.Helper()
	d, err := os.Open(filepath.Join(workspace, ".anas/runtime-state/shared/gopeed/communications", id))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	socket := fmt.Sprintf("/proc/self/fd/%d/api.sock", d.Fd())
	tr := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", socket)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	return bandwidthAPI{http: &http.Client{Transport: tr, Timeout: 5 * time.Second}, token: token}
}

// Read only the marked guest's exact retained engine and its kernel rules.
// These private diagnostics are independent of hostd's success/failure result;
// no repair command or raw credential is collected here.
func selectiveNetworkObservation(t *testing.T, workspace, instance, name string, limits *deployment.RuntimeLimits) map[string]any {
	t.Helper()
	if !selectiveApplyFixture() || os.Geteuid() != 0 || workspace != dockerFileFixture+"/workspace" {
		t.Fatal("selective network observation scope")
	}
	raw, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Pid}} {{.Id}}", name)
	fields := strings.Fields(string(raw))
	if err != nil || len(fields) != 2 {
		t.Fatal("retained network owner observation", err)
	}
	pid, err := strconv.Atoi(fields[0])
	if err != nil || pid <= 1 || !managedContainerID.MatchString(fields[1]) {
		t.Fatal("retained network process identity")
	}
	iface, err := runtimelimits.HostVeth(pid, fields[1])
	if err != nil {
		t.Fatal("retained network interface", err)
	}
	addresses := []string{}
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range interfaces {
		values, e := i.Addrs()
		if e != nil {
			t.Fatal(e)
		}
		for _, v := range values {
			ip, _, e := net.ParseCIDR(v.String())
			if e != nil {
				t.Fatal(e)
			}
			addresses = append(addresses, ip.String())
		}
	}
	sort.Strings(addresses)
	prefixes, err := runtimelimits.IsolationPrefixes(addresses)
	if err != nil {
		t.Fatal(err)
	}
	n := runtimelimits.Network{Scope: fmt.Sprintf("%x", sha256.Sum256([]byte(workspace+"\x00gopeed")))[:32], BlockedPrefixes: prefixes, Links: []runtimelimits.Link{}}
	ids := []string{}
	for id := range limits.Instances {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		link := runtimelimits.Link{Instance: id}
		if id == instance {
			link.Interface = iface
		}
		n.Links = append(n.Links, link)
	}
	observation := map[string]any{"host_addresses": addresses, "expected_network": n, "network_matches": runtimelimits.VerifyNetwork(t.Context(), n) == nil}
	for _, hook := range []string{"ingress", "egress"} {
		cmd := exec.CommandContext(t.Context(), "/usr/sbin/tc", "-j", "filter", "show", "dev", iface, hook)
		body, e := cmd.Output()
		var filters any
		if e != nil || json.Unmarshal(body, &filters) != nil {
			t.Fatal("read retained kernel filter", e)
		}
		observation[hook] = filters
	}
	return observation
}

func exerciseSelectiveGopeedApply(t *testing.T, workspace, originalTask string, previous *engineRuntime.Client, step func(string) string) {
	t.Helper()
	if !selectiveApplyFixture() || os.Geteuid() != 0 {
		t.Fatal("selective observer scope")
	}
	proof := map[string]any{"scope": "real Module/Hook/CLI apply; one stopped user changed while another performs actual HTTP download; explicit external IAM/edge metadata doubles remain"}
	t.Cleanup(func() {
		raw, _ := json.MarshalIndent(proof, "", "  ")
		_ = os.WriteFile("/fixture/logs/selective-apply.json", raw, 0600)
	})
	container := func(name string) string {
		t.Helper()
		raw, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Id}} {{.State.Pid}} {{.State.StartedAt}} {{.RestartCount}} {{.State.Status}}", name)
		if err != nil {
			t.Fatal("selective exact container observation", err)
		}
		return strings.TrimSpace(string(raw))
	}
	owners := publishedOwners(t, workspace)
	aliceID, bobID := owners[0].ID, owners[1].ID
	if owners[0].Engine == nil || owners[1].Engine == nil {
		t.Fatal("missing registered engines")
	}
	bobName := owners[1].Engine.Container
	aliceName := owners[0].Engine.Container
	bobBefore := container(bobName)
	aliceBefore := container(aliceName)
	bobState, err := previous.Control(t.Context(), bobID, "inspect", "", 30)
	if err != nil || !bobState.Ready() {
		t.Fatal("observer not actually ready", err)
	}
	client := selectiveEngineClient(t, workspace, bobID, publishedEngineToken(t, workspace, owners[1]))
	var taskID string
	if err := client.call(t.Context(), "POST", "tasks", map[string]any{"req": map[string]any{"url": formalHookSource + "selective-live.bin?observer=1"}, "opts": map[string]any{"name": "selective-live.bin"}}, &taskID); err != nil {
		t.Fatal("live observer download", err)
	}
	var first bandwidthTask
	adRecoveryWait(t, "observer starts actual payload", 15*time.Second, func() bool {
		return client.call(t.Context(), "GET", "tasks/"+taskID, nil, &first) == nil && first.Progress.Downloaded > 1<<20 && first.Progress.Downloaded < selectiveContentSize/4
	})
	configRoot := instanceRoots(workspace, "gopeed", bobID)[1]
	type witness struct {
		info os.FileInfo
		body []byte
	}
	receipts := map[string]witness{}
	for _, name := range []string{"runtime-binding.json", "config.json"} {
		path := filepath.Join(configRoot, name)
		info, e := os.Stat(path)
		raw, e2 := os.ReadFile(path)
		if e != nil || e2 != nil {
			t.Fatal("observer receipt", e, e2)
		}
		receipts[path] = witness{info, raw}
	}
	// Observe through the original engine Unix socket throughout control-plane
	// replacement; a new gateway must not disguise a stopped/restarted task.
	watchCtx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var mu sync.Mutex
	var samples []int64
	var watchError string
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		last := first.Progress.Downloaded
		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
			}
			var state bandwidthTask
			err := client.call(watchCtx, "GET", "tasks/"+taskID, nil, &state)
			if watchCtx.Err() != nil {
				return
			}
			mu.Lock()
			if err != nil || state.ID != taskID || state.Progress.Downloaded < last || state.Status == "pause" || state.Status == "error" {
				watchError = "observer task interrupted, replaced or regressed"
				mu.Unlock()
				return
			}
			last = state.Progress.Downloaded
			samples = append(samples, last)
			mu.Unlock()
		}
	}()
	finishWatch := func() { cancel(); <-done }
	defer finishWatch()
	activeBefore, e := loadActiveState(stateDir(workspace))
	if e != nil {
		t.Fatal(e)
	}
	priorManifest, e := loadDeploymentManifest(deploymentArtifactDir(stateDir(workspace), activeBefore.ActiveDeployment))
	if e != nil {
		t.Fatal(e)
	}
	_, priorLimits, e := userinstance.GuardedInstance(priorManifest.Modules["gopeed"].UserInstance, multiHTTPAnchor, bobID)
	if e != nil {
		t.Fatal(e)
	}
	networkEvidence := map[string]any{"before": selectiveNetworkObservation(t, workspace, bobID, bobName, priorLimits)}
	t.Cleanup(func() {
		raw, _ := json.MarshalIndent(networkEvidence, "", "  ")
		_ = os.WriteFile("/fixture/logs/selective-network.json", raw, 0600)
	})
	if step("reject") != activeBefore.ActiveDeployment {
		t.Fatal("active-user refusal changed deployment")
	}
	if container(bobName) != bobBefore || container(aliceName) != aliceBefore {
		t.Fatal("refused personal update mutated a user")
	}
	alice, err := previous.Control(t.Context(), aliceID, "inspect", "", 30)
	if err != nil {
		t.Fatal(err)
	}
	alice, err = previous.Control(t.Context(), aliceID, "stop", alice.Generation, 30)
	if err != nil || !alice.Stopped() {
		t.Fatal("explicit affected-user stop", err)
	}
	id := step("publish")
	verifyFormalGopeedArtifact(t, workspace, id)
	manifest, err := loadDeploymentManifest(deploymentArtifactDir(stateDir(workspace), id))
	if err != nil {
		t.Fatal(err)
	}
	m := manifest.Modules["gopeed"]
	if manifest.APIVersion != deployment.UserInstanceManifestAPIVersion || len(m.InstanceOrigins) != 1 || m.InstanceOrigins[bobID].Deployment != activeBefore.ActiveDeployment {
		t.Fatal("candidate retained wrong instance authority")
	}
	if container(bobName) != bobBefore {
		t.Fatal("unaffected running instance was recreated")
	}
	cert, err := os.ReadFile("/etc/anas/http-tls/cert.pem")
	pool := x509.NewCertPool()
	if err != nil || !pool.AppendCertsFromPEM(cert) {
		t.Fatal("core trust")
	}
	httpClient := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}, Timeout: 40 * time.Second}
	defer httpClient.CloseIdleConnections()
	refreshPublishedOwners(t, workspace, httpClient, []string{aliceID, bobID})
	current := publishedOwners(t, workspace)
	if current[0].Engine == nil || current[0].Engine.Container == aliceName || current[1].Engine == nil || *current[1].Engine != *owners[1].Engine || current[0].TokenDigest != owners[0].TokenDigest || current[1].TokenDigest != owners[1].TokenDigest {
		t.Fatal("owner credential or engine replacement mismatch")
	}
	aliceName = current[0].Engine.Container
	api, err := engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: httpFixtureAPI, Workspace: "main", DeploymentID: id, TokenFile: "/fixture/http-credentials/downloads/token", HTTPClient: httpClient})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := api.Control(t.Context(), bobID, "inspect", "", 30)
	if err != nil || !bob.Ready() || bob.Generation != bobState.Generation {
		t.Fatal("retained instance lost managed readiness", err)
	}
	alice, err = api.Control(t.Context(), aliceID, "inspect", "", 30)
	if err != nil || alice.State != "created" {
		t.Fatal("affected instance not rebuilt stopped", err)
	}
	if _, err := previous.Control(t.Context(), aliceID, "start", alice.Generation, 30); err == nil {
		t.Fatal("previous deployment authorized affected engine")
	}
	networkEvidence["after_publication_before_start"] = selectiveNetworkObservation(t, workspace, bobID, bobName, priorLimits)
	if step("observe") != id || container(bobName) != bobBefore {
		t.Fatal("inspection changed active deployment or observer")
	}
	alice, err = api.Control(t.Context(), aliceID, "start", alice.Generation, 30)
	if err != nil || !alice.Ready() {
		t.Fatal("changed instance failed safe readmission", err)
	}
	mem, err := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.HostConfig.Memory}}", aliceName)
	if err != nil || strings.TrimSpace(string(mem)) != "201326592" {
		t.Fatal("personal memory policy not applied", err)
	}
	aliceClient := selectiveEngineClient(t, workspace, aliceID, publishedEngineToken(t, workspace, owners[0]))
	adRecoveryWait(t, "changed engine serves original task", 20*time.Second, func() bool {
		var task bandwidthTask
		return aliceClient.call(t.Context(), "GET", "tasks/"+originalTask, nil, &task) == nil &&
			task.ID == originalTask && task.Status == "done" && task.Progress.Downloaded == int64(len(admissionContent()))
	})
	var newTask string
	if err := aliceClient.call(t.Context(), "POST", "tasks", map[string]any{"req": map[string]any{"url": formalHookSource + "published-selective-alice.bin"}, "opts": map[string]any{"name": "published-selective-alice.bin"}}, &newTask); err != nil {
		t.Fatal(err)
	}
	adRecoveryWait(t, "changed user download", 20*time.Second, func() bool {
		var v bandwidthTask
		return aliceClient.call(t.Context(), "GET", "tasks/"+newTask, nil, &v) == nil && v.Status == "done" && v.Progress.Downloaded == int64(len(admissionContent()))
	})
	// Rename only the configuration key, then repeat the identical apply.
	aliceReady := container(aliceName)
	renamedID := step("publish")
	renamed := publishedOwners(t, workspace)
	if renamedID == id || container(bobName) != bobBefore || container(aliceName) != aliceReady {
		t.Fatal("record rename replaced an engine")
	}
	for i, owner := range owners {
		if renamed[i].Engine == nil || *renamed[i].Engine != *current[i].Engine || renamed[i].ID != owner.ID || renamed[i].TokenDigest != owner.TokenDigest {
			t.Fatal("record rename changed ownership")
		}
	}
	t.Log("PERSONAL_POLICY_RECORD_RENAMED")
	noopID := step("publish")
	if noopID == renamedID || container(bobName) != bobBefore || container(aliceName) != aliceReady {
		t.Fatal("no-op apply disturbed running users")
	}
	api, err = engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: httpFixtureAPI, Workspace: "main", DeploymentID: noopID, TokenFile: "/fixture/http-credentials/downloads/token", HTTPClient: httpClient})
	if err != nil {
		t.Fatal(err)
	}
	for _, instance := range []string{aliceID, bobID} {
		v, e := api.Control(t.Context(), instance, "inspect", "", 30)
		if e != nil || !v.Ready() {
			t.Fatal("unchanged deployment metadata broke readiness", e)
		}
	}
	for path, before := range receipts {
		after, e := os.Stat(path)
		body, e2 := os.ReadFile(path)
		if e != nil || e2 != nil || !os.SameFile(before.info, after) || before.info.Mode() != after.Mode() || before.info.Sys().(*syscall.Stat_t).Uid != after.Sys().(*syscall.Stat_t).Uid || !bytes.Equal(before.body, body) {
			t.Fatal("observer configuration/receipt was rewritten")
		}
	}
	var after bandwidthTask
	if err := client.call(t.Context(), "GET", "tasks/"+taskID, nil, &after); err != nil || after.Progress.Downloaded <= first.Progress.Downloaded || after.Progress.Downloaded >= selectiveContentSize || after.Status == "done" {
		t.Fatal("observer was not continuously transferring across the update", err)
	}
	finishWatch()
	finishWatch = func() {}
	mu.Lock()
	count := len(samples)
	failure := watchError
	mu.Unlock()
	if failure != "" || count < 4 {
		t.Fatal("continuous observer proof", failure, count)
	}
	proof["samples"], proof["bytes_before"], proof["bytes_after_update"] = count, first.Progress.Downloaded, after.Progress.Downloaded
	adRecoveryWait(t, "observer download completion", 190*time.Second, func() bool {
		var v bandwidthTask
		return client.call(t.Context(), "GET", "tasks/"+taskID, nil, &v) == nil && v.Status == "done" && v.Progress.Downloaded == selectiveContentSize
	})
	f, err := os.Open(filepath.Join(workspace, "userdata/sample_files/Home/bob/Downloads/selective-live.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() != selectiveContentSize || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != publishedBinding(t, workspace, 1).Result.Identity.UID {
		t.Fatal("observer complete file identity")
	}
	buf := make([]byte, 64<<10)
	var offset int64
	for {
		n, e := f.Read(buf)
		for i, b := range buf[:n] {
			if b != byte((offset+int64(i))%251) {
				t.Fatal("observer payload corruption")
			}
		}
		offset += int64(n)
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
	}
	if container(bobName) != bobBefore {
		t.Fatal("observer generation changed before completion")
	}
	for _, instance := range []string{aliceID, bobID} {
		v, e := api.Control(t.Context(), instance, "inspect", "", 30)
		if e != nil {
			t.Fatal(e)
		}
		v, e = api.Control(t.Context(), instance, "stop", v.Generation, 30)
		if e != nil || !v.Stopped() {
			t.Fatal("selective final stop", e)
		}
	}
	proof["changed_instance"], proof["retained_instance"], proof["no_op_retains_both"], proof["observer_receipt_unchanged"], proof["verified_bytes"], proof["passed"] = true, true, true, true, offset, true
	t.Logf("REAL_SELECTIVE_APPLY_VERIFIED observer_bytes=%d samples=%d unchanged_generation=true receipt_unchanged=true noop=true", offset, count)
}
