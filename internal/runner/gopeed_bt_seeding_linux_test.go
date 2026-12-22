//go:build linux

package runner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

func btSeedingFixture() bool { return os.Getenv("ANAS_GOPEED_BT_SEEDING") == "1" }

// TEST_CASES: GPD-T-017, GPD-T-019, GPD-T-020
func TestGopeedInstalledBTSeeding(t *testing.T) {
	if !btSeedingFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("new isolated native seeding guest required")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func seedingReceivedBytes() (int, bool) {
	body, err := os.ReadFile(filepath.Join(btFixtureSourceRoot, "requests.jsonl"))
	if err != nil {
		return 0, false
	}
	var total int
	for _, line := range bytes.Split(body, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		var record struct {
			Kind, File string
			Length     int
		}
		if json.Unmarshal(line, &record) != nil || record.Kind == "invalid-upload" {
			return 0, false
		}
		if record.Kind == "received-upload" {
			if record.File != btFixtureNames[0] || record.Length != 16384 {
				return 0, false
			}
			total += record.Length
		}
	}
	return total, true
}

func armBTIdleWindow(t *testing.T, workspace string) {
	t.Helper()
	if !btSeedingFixture() || os.Geteuid() != 0 {
		t.Fatal("not the owned idle-window fixture")
	}
	path := filepath.Join(workspace, ".anas/runtime-state/deployments/dep-admission/gopeed/controller/config.json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != 1000 {
		t.Fatal("unexpected fixture configuration")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	config, err := gateway.Decode(body)
	if err != nil || config.Policy.IdleTimeoutSeconds != 3600 {
		t.Fatal("unexpected bootstrap idle policy", err)
	}
	config.Policy.IdleTimeoutSeconds = 30
	body, err = json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gateway.Decode(body); err != nil {
		t.Fatal(err)
	}
	id, err := fileInstallDocker(t.Context(), nil, "ps", "--no-trunc", "--filter", "label=com.docker.compose.project=admission_gopeed", "--filter", "label=com.docker.compose.service=gateway", "--format", "{{.ID}}")
	container := strings.TrimSpace(string(id))
	if err != nil || !managedContainerID.MatchString(container) {
		t.Fatal("ambiguous fixture controller")
	}
	// Isolate the observation window from browser/bootstrap time. This is an
	// explicit test-admin configuration update, not production plan/apply.
	// Only the exact controller restarts; both engine generations must remain.
	if _, err := fileInstallDocker(t.Context(), nil, "stop", container); err != nil {
		t.Fatal("fixture controller stop", err)
	}
	if os.WriteFile(path, body, 0600) != nil {
		t.Fatal("fixture idle policy write")
	}
	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(info, after) || after.Sys().(*syscall.Stat_t).Uid != 1000 || after.Mode().Perm() != 0600 {
		t.Fatal("fixture config ownership changed")
	}
	if _, err := fileInstallDocker(t.Context(), nil, "start", container); err != nil {
		t.Fatal("fixture controller start", err)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	adRecoveryWait(t, "fixture controller did not recover", 25*time.Second, func() bool {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://127.0.0.1:8080/_anas/health", nil)
		if err != nil {
			return false
		}
		response, err := client.Do(request)
		if err != nil {
			return false
		}
		response.Body.Close()
		return response.StatusCode == http.StatusOK
	})
	t.Log("REAL_SEEDING_IDLE_WINDOW_STARTED idle_seconds=30 controller_only_restart=true")
}

func exerciseBTSeeding(t *testing.T, workspace string, api *engineRuntime.Client, ready map[string]any) {
	t.Helper()
	var browser struct {
		BT      []struct{ ID, Name string } `json:"bt_tasks"`
		Limited struct{ ID, Name string }   `json:"seed_condition_task"`
		Checks  map[string]bool             `json:"checks"`
	}
	body, err := os.ReadFile("/fixture/iam-ui-browser-result.json")
	if err != nil || json.Unmarshal(body, &browser) != nil || len(browser.BT) != 1 || browser.BT[0].Name != btFixtureNames[0] {
		t.Fatal("missing original seeding task")
	}
	if browser.Limited.ID == "" || browser.Limited.Name != btFixtureNames[1] || !browser.Checks["seeding_settings_controls"] || !browser.Checks["bounded_seed_condition"] || !browser.Checks["personal_settings_isolated"] {
		t.Fatal("missing real page settings or conditional seeding proof")
	}
	observe := func(id string) engineRuntime.Result {
		t.Helper()
		state, err := api.Control(t.Context(), id, "inspect", "", 30)
		if err != nil {
			t.Fatal("runtime observation", err)
		}
		return state
	}
	aliceBefore, bobBefore := observe(httpFixtureInstance), observe(multiHTTPInstance)
	if !aliceBefore.Ready() || !bobBefore.Ready() {
		t.Fatal("initial authenticated instances not ready")
	}
	path := filepath.Join(workspace, "userdata/sample_files/Home/alice/Downloads", btFixtureNames[0])
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	want := btFixtureContent(btFixtureNames[0])
	body, err = os.ReadFile(path)
	if err != nil || !bytes.Equal(body, want) || before.Mode().Perm() != 0600 {
		t.Fatal("completed seed file")
	}
	identity := actualADBinding(t, workspace, httpFixtureInstance).Result.Identity
	if before.Sys().(*syscall.Stat_t).Uid != identity.UID || before.Sys().(*syscall.Stat_t).Gid != identity.GID {
		t.Fatal("seed file does not belong to its actual directory identity")
	}
	socket := filepath.Join(workspace, ".anas/runtime-state/shared/gopeed/communications", httpFixtureInstance, "api.sock")
	// The actual host path exceeds sockaddr_un on this fixture. Pin its
	// private IPC directory and connect through a bounded proc-fd path; do
	// not rename, remount or broaden permissions on the product socket.
	ipc, err := os.Open(filepath.Dir(socket))
	if err != nil {
		t.Fatal(err)
	}
	defer ipc.Close()
	observer, err := native.New(fmt.Sprintf("/proc/self/fd/%d/api.sock", ipc.Fd()), admissionToken)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	seedState, err := observer.Seeding(t.Context())
	if err != nil || !seedState.Settings.Keep || len(seedState.Tasks) != 2 {
		t.Fatal("real user seeding defaults", err)
	}
	limitedStopped := false
	for _, task := range seedState.Tasks {
		if task.ID == browser.Limited.ID && !task.Uploading {
			limitedStopped = true
		}
	}
	limitedPath := filepath.Join(filepath.Dir(path), browser.Limited.Name)
	limitedBefore, err := os.Stat(limitedPath)
	limitedBody, readErr := os.ReadFile(limitedPath)
	if !limitedStopped || err != nil || readErr != nil || limitedBefore.Mode().Perm() != 0600 || limitedBefore.Sys().(*syscall.Stat_t).Uid != identity.UID || !bytes.Equal(limitedBody, btFixtureContent(browser.Limited.Name)) {
		t.Fatal("bounded condition stopped task or original file not verified")
	}
	t.Log("REAL_SEEDING_CONTROLS_VERIFIED bounded_time_condition=true other_person_unchanged=true user_selected_keep=true")
	checkWork := func(seed bool) {
		t.Helper()
		work, err := observer.Observe(t.Context())
		if err != nil || !work.Known || work.SeedingRequired != seed || work.OtherWork || work.Downloading != 0 || work.Queued != 0 || work.PostProcessing != 0 {
			t.Fatalf("native seeding work mismatch: %+v %v", work, err)
		}
		decision := control.EvaluateIdle(time.Now(), 30*time.Second, control.Activity{LastAuthenticatedRequest: time.Now().Add(-time.Hour), Work: work})
		if seed && (decision.Stop || decision.Reason != "seeding_required") {
			t.Fatal("zero-upload seed classified idle")
		}
	}
	checkWork(true)
	armBTIdleWindow(t, workspace)
	if a, b := observe(httpFixtureInstance), observe(multiHTTPInstance); !a.Ready() || !b.Ready() || a.Generation != aliceBefore.Generation || b.Generation != bobBefore.Generation {
		t.Fatal("controller restart altered an engine generation")
	}
	// No application/browser requests occur during this real idle interval.
	// Direct native and management observations do not renew user activity.
	finishQuiet := measureGopeedEngine(t, "seed-quiet")
	timer := time.NewTimer(65 * time.Second)
	select {
	case <-t.Context().Done():
		timer.Stop()
		t.Fatal("fixture canceled")
	case <-timer.C:
	}
	finishQuiet()
	alice := observe(httpFixtureInstance)
	bob := observe(multiHTTPInstance)
	if !alice.Ready() || alice.Generation != aliceBefore.Generation || !bob.Stopped() || bob.Generation != bobBefore.Generation {
		t.Fatal("idle worker did not distinguish seeding from idle HTTP")
	}
	checkWork(true)
	if n, ok := seedingReceivedBytes(); !ok || n != 0 {
		t.Fatal("zero-upload control was not quiet")
	}
	t.Log("REAL_SEEDING_ZERO_UPLOAD_IDLE_VERIFIED idle_seconds=30 quiet_seconds=65 ordinary_logout=true idle_other_stopped=true")
	// The receiver only requests pieces after this guest-owned
	// marker. It verifies each block actually uploaded by the real engine.
	finishUpload := measureGopeedEngine(t, "seed-upload")
	if os.WriteFile(filepath.Join(btFixtureSourceRoot, "leech"), nil, 0600) != nil {
		t.Fatal("bounded peer marker")
	}
	adRecoveryWait(t, "actual seed upload after logout", 50*time.Second, func() bool { n, ok := seedingReceivedBytes(); return ok && n >= 256<<10 })
	finishUpload()
	checkWork(true)
	alice = observe(httpFixtureInstance)
	if !alice.Ready() || alice.Generation != aliceBefore.Generation {
		t.Fatal("ordinary logout interrupted uploading")
	}
	t.Log("REAL_SEEDING_UPLOAD_AFTER_LOGOUT_VERIFIED verified_bytes_at_least=262144")
	publishADRecovery(t, "bt-seeding-action", "seed-stop", map[string]any{"origin": ready["origin"], "issuer": ready["issuer"], "spki": ready["spki"], "task": browser.BT[0].ID})
	awaitADRecovery(t, "bt-seeding-result", "seed-stopped")
	if state := observe(httpFixtureInstance); state.Ready() {
		checkWork(false)
	} else if !state.Stopped() {
		t.Fatal("manual stop runtime unknown")
	}
	time.Sleep(time.Second)
	n, ok := seedingReceivedBytes()
	if !ok {
		t.Fatal("invalid peer observation")
	}
	time.Sleep(3 * time.Second)
	if next, ok := seedingReceivedBytes(); !ok || next != n {
		t.Fatal("manual seed stop left actual upload running")
	}
	adRecoveryWait(t, "confirmed manual seed stop never became idle", 75*time.Second, func() bool { return observe(httpFixtureInstance).Stopped() })
	after, err := os.Stat(path)
	body, readErr = os.ReadFile(path)
	if err != nil || readErr != nil || !os.SameFile(before, after) || after.Mode().Perm() != 0600 || before.Sys().(*syscall.Stat_t).Uid != after.Sys().(*syscall.Stat_t).Uid || before.Sys().(*syscall.Stat_t).Gid != after.Sys().(*syscall.Stat_t).Gid || !bytes.Equal(body, want) {
		t.Fatal("idle shutdown changed completed data")
	}
	limitedAfter, err := os.Stat(limitedPath)
	limitedBody, readErr = os.ReadFile(limitedPath)
	if err != nil || readErr != nil || !os.SameFile(limitedBefore, limitedAfter) || limitedAfter.Mode().Perm() != 0600 || !bytes.Equal(limitedBody, btFixtureContent(browser.Limited.Name)) {
		t.Fatal("manual seed stop affected the condition-completed task")
	}
	// Do not use a user request to inspect persistence: that would wake it.
	if state := observe(httpFixtureInstance); state.Generation != aliceBefore.Generation || !state.Stopped() {
		t.Fatal("stop recreated the instance")
	}
	t.Logf("REAL_SEEDING_MANUAL_STOP_AND_IDLE_VERIFIED uploaded_bytes=%d same_task=true same_inode=true mode=0600", n)
	exerciseBTSeedRatioRestart(t, workspace, api, observer, fmt.Sprintf("/proc/self/fd/%d/api.sock", ipc.Fd()))
}
