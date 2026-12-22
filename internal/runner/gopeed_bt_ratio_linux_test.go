//go:build linux

package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

// TEST_CASES: GPD-T-020
// Extends the actual AD/IAM/page scenario, after its user-selected settings
// and explicit seed stop have idled the original engine. The new transfer is
// an exact private-API protocol probe; it is not a Flutter task-button claim.
func exerciseBTSeedRatioRestart(t *testing.T, workspace string, api *engineRuntime.Client, observer *native.Client, socket string) {
	t.Helper()
	if !btSeedingFixture() || os.Geteuid() != 0 {
		t.Fatal("not the isolated ratio scenario")
	}
	settings := native.SeedingSettings{Keep: false, Ratio: 0.25, Seconds: 0}
	var browser struct {
		Settings native.SeedingSettings `json:"settings"`
		Passed   bool                   `json:"passed"`
	}
	body, err := os.ReadFile("/fixture/bt-seeding-result.json")
	if err != nil || json.Unmarshal(body, &browser) != nil || !browser.Passed || browser.Settings != settings {
		t.Fatal("ratio settings were not selected through the real page")
	}
	proof := map[string]any{"settings": settings, "threshold_payload_bytes": btFixtureSize / 4, "scope": "page-selected settings, actual managed restart, exact private native transfer probe"}
	t.Cleanup(func() {
		raw, _ := json.MarshalIndent(proof, "", "  ")
		_ = os.WriteFile("/fixture/logs/bt-ratio-observations.json", raw, 0600)
	})
	observe := func(id string) engineRuntime.Result {
		t.Helper()
		v, e := api.Control(t.Context(), id, "inspect", "", 30)
		if e != nil {
			t.Fatal("ratio runtime inspect", e)
		}
		return v
	}
	original, other := observe(httpFixtureInstance), observe(multiHTTPInstance)
	if !original.Stopped() || !other.Stopped() {
		t.Fatal("the preceding idle result was not retained")
	}
	containerID := func(service string) string {
		t.Helper()
		v, e := fileInstallDocker(t.Context(), nil, "ps", "-a", "--no-trunc", "--filter", "label=com.docker.compose.project=admission_gopeed", "--filter", "label=com.docker.compose.service="+service, "--format", "{{.ID}}")
		id := strings.TrimSpace(string(v))
		if e != nil || !managedContainerID.MatchString(id) {
			t.Fatal("ambiguous ratio fixture container")
		}
		return id
	}
	engineID, sourceID := containerID(httpFixtureEngine), containerID("source")
	sourceBefore, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Id}} {{.State.Pid}} {{.State.StartedAt}}", sourceID)
	if e != nil {
		t.Fatal("source baseline")
	}
	type fileSnapshot struct {
		info os.FileInfo
		body []byte
	}
	files := map[string]fileSnapshot{}
	for _, entry := range []struct{ home, name string }{{"alice", btFixtureNames[0]}, {"alice", btFixtureNames[1]}, {"alice", "admission.bin"}, {"bob", "bob-ui.bin"}} {
		p := filepath.Join(workspace, "userdata/sample_files/Home", entry.home, "Downloads", entry.name)
		info, e := os.Stat(p)
		raw, re := os.ReadFile(p)
		if e != nil || re != nil || info.Mode().Perm() != 0600 {
			t.Fatal("original file baseline")
		}
		files[p] = fileSnapshot{info, raw}
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("unexpected native redirect") }}
	// Fixed local authority only. No Pause, DELETE or configuration mutation
	// is available in this probe, so they cannot imitate a ratio-triggered stop.
	call := func(method, path string, payload any, target any) error {
		if !(method == "GET" && (path == "config" || strings.HasPrefix(path, "tasks/")) || method == "POST" && path == "tasks") {
			return errors.New("unsupported ratio probe operation")
		}
		var raw []byte
		if payload != nil {
			raw, _ = json.Marshal(payload)
		}
		req, e := http.NewRequestWithContext(t.Context(), method, "http://gopeed.invalid/api/v1/"+path, bytes.NewReader(raw))
		if e != nil {
			return e
		}
		req.Header.Set("X-Api-Token", admissionToken)
		req.Header.Set("Content-Type", "application/json")
		res, e := client.Do(req)
		if e != nil {
			return e
		}
		defer res.Body.Close()
		raw, e = io.ReadAll(io.LimitReader(res.Body, 65537))
		var reply struct {
			Code int
			Data json.RawMessage
		}
		if e != nil || len(raw) > 65536 || res.StatusCode != 200 || json.Unmarshal(raw, &reply) != nil || reply.Code != 0 {
			return errors.New("native ratio observation unavailable")
		}
		return json.Unmarshal(reply.Data, target)
	}
	start := func(stopped engineRuntime.Result) engineRuntime.Result {
		t.Helper()
		observer.Close()
		transport.CloseIdleConnections()
		v, e := api.Control(t.Context(), httpFixtureInstance, "start", stopped.Generation, 90)
		if e != nil || !v.Ready() || v.Generation == stopped.Generation || containerID(httpFixtureEngine) != engineID {
			t.Fatal("managed ratio restart failed", e)
		}
		adRecoveryWait(t, "native config after actual process restart", 25*time.Second, func() bool { s, e := observer.Seeding(t.Context()); return e == nil && s.Settings == settings })
		return v
	}
	stop := func(running engineRuntime.Result) engineRuntime.Result {
		t.Helper()
		v, e := api.Control(t.Context(), httpFixtureInstance, "stop", running.Generation, 30)
		actual, de := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.State.Pid}} {{.State.ExitCode}}", engineID)
		proof["last_stop"] = map[string]any{"managed_state": v.State, "managed_ok": e == nil, "inspect_ok": de == nil, "pid_exit": strings.TrimSpace(string(actual))}
		if e != nil || !v.Stopped() || de != nil || strings.TrimSpace(string(actual)) != "0 0" {
			t.Fatalf("ratio engine did not exit normally: managed_ok=%v state=%s inspect_ok=%v pid_exit=%q", e == nil, v.State, de == nil, strings.TrimSpace(string(actual)))
		}
		return v
	}
	if os.Remove(filepath.Join(btFixtureSourceRoot, "leech")) != nil {
		t.Fatal("owned source must return to serving the new torrent")
	}
	running := start(original)
	state, e := observer.Seeding(t.Context())
	if e != nil || len(state.Tasks) != 2 {
		t.Fatal("original stopped tasks lost after native reopen", e)
	}
	for _, task := range state.Tasks {
		if task.Uploading {
			t.Fatal("old seed resumed without consent")
		}
	}
	var configBefore map[string]any
	if call("GET", "config", nil, &configBefore) != nil {
		t.Fatal("native config baseline")
	}
	proof["settings_after_first_restart"] = state.Settings
	t.Log("REAL_SEED_RATIO_SETTINGS_REOPENED keep=false ratio=0.25 seconds=0 original_tasks_stopped=true")
	var task string
	if call("POST", "tasks", map[string]any{"req": map[string]any{"url": btFixtureURL(btRatioName, false)}, "opts": map[string]any{"name": btRatioName}}, &task) != nil || !native.ValidSeedTaskID(task) {
		t.Fatal("bounded ratio task creation")
	}
	type taskState struct {
		ID, Status string
		Uploading  bool
		Progress   struct{ Downloaded int64 }
	}
	readTask := func() (taskState, error) { var v taskState; e := call("GET", "tasks/"+task, nil, &v); return v, e }
	adRecoveryWait(t, "ratio torrent did not complete", 45*time.Second, func() bool {
		v, e := readTask()
		return e == nil && v.ID == task && v.Status == "done" && v.Uploading && v.Progress.Downloaded == btFixtureSize
	})
	path := filepath.Join(workspace, "userdata/sample_files/Home/alice/Downloads", btRatioName)
	info, e := os.Stat(path)
	content, re := os.ReadFile(path)
	identity := actualADBinding(t, workspace, httpFixtureInstance).Result.Identity
	if e != nil || re != nil || !bytes.Equal(content, btFixtureContent(btRatioName)) || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != identity.UID || info.Sys().(*syscall.Stat_t).Gid != identity.GID {
		t.Fatal("ratio task content or actual owner")
	}
	files[path] = fileSnapshot{info, content}
	received := func() (int, error) {
		raw, e := os.ReadFile(filepath.Join(btFixtureSourceRoot, "requests.jsonl"))
		if e != nil {
			return 0, e
		}
		return btRatioVerifiedUpload(raw)
	}
	quiet, e := received()
	if e != nil || quiet != 0 {
		t.Fatal("ratio upload started before receiver admission")
	}
	time.Sleep(5 * time.Second)
	if v, e := readTask(); e != nil || !v.Uploading {
		t.Fatal("zero upload triggered the disabled time condition")
	}
	if os.WriteFile(filepath.Join(btFixtureSourceRoot, "leech"), nil, 0600) != nil {
		t.Fatal("owned ratio receiver marker")
	}
	adRecoveryWait(t, "ratio peer did not receive the below-threshold sample", 45*time.Second, func() bool { n, e := received(); return e == nil && n == 256<<10 })
	time.Sleep(4 * time.Second)
	type seedSnapshot struct {
		SeedBytes int64   `json:"seedBytes"`
		SeedRatio float64 `json:"seedRatio"`
		SeedTime  int64   `json:"seedTime"`
	}
	readStats := func() seedSnapshot {
		var data struct {
			Snapshot *seedSnapshot `json:"snapshot"`
		}
		if err := call("GET", "tasks/"+task+"/stats", nil, &data); err != nil || data.Snapshot == nil {
			t.Fatal("native seed snapshot unavailable", err)
		}
		return *data.Snapshot
	}
	stats := readStats()
	v, e := readTask()
	held, pe := received()
	if e != nil || !v.Uploading || pe != nil || held != 256<<10 || stats.SeedBytes != 256<<10 || stats.SeedRatio != 0.125 {
		t.Fatal("below-threshold seed did not remain active", held, stats)
	}
	proof["below_threshold_verified_bytes"] = held
	t.Log("REAL_SEED_RATIO_BELOW_THRESHOLD_VERIFIED received=262144 ratio=0.125 remains_uploading=true")
	if os.WriteFile(filepath.Join(btFixtureSourceRoot, "ratio-release"), nil, 0600) != nil {
		t.Fatal("owned ratio gate release")
	}
	adRecoveryWait(t, "ratio did not stop uploading without Pause", 30*time.Second, func() bool {
		v, e := readTask()
		return e == nil && v.ID == task && v.Status == "done" && !v.Uploading && v.Progress.Downloaded == btFixtureSize
	})
	final, pe := received()
	stats = readStats()
	if pe != nil || final < btFixtureSize/4 || stats.SeedBytes < btFixtureSize/4 || stats.SeedRatio < 0.25 || math.Abs(stats.SeedRatio-float64(stats.SeedBytes)/btFixtureSize) > 1e-12 {
		t.Fatal("stop did not have both peer and native ratio evidence", final, stats)
	}
	still := observe(httpFixtureInstance)
	if !still.Ready() || still.Generation != running.Generation {
		t.Fatal("engine exit impersonated native ratio stop")
	}
	time.Sleep(4 * time.Second)
	if n, e := received(); e != nil || n != final {
		t.Fatal("upload continued after ratio stop")
	}
	proof["verified_upload_bytes"] = final
	proof["native_seed_bytes"] = stats.SeedBytes
	proof["native_ratio"] = stats.SeedRatio
	proof["task_id"] = task
	t.Logf("REAL_SEED_RATIO_THRESHOLD_VERIFIED received=%d native_bytes=%d ratio=%g seconds=0 no_pause=true engine_generation_unchanged=true", final, stats.SeedBytes, stats.SeedRatio)
	// Reopen the same task/config store again after automatic stop. Neither
	// the user's defaults nor the stopped task may depend on process memory.
	running = start(stop(still))
	state, e = observer.Seeding(t.Context())
	var configAfter map[string]any
	if e != nil || state.Settings != settings || len(state.Tasks) != 3 || call("GET", "config", nil, &configAfter) != nil || !reflect.DeepEqual(configBefore, configAfter) {
		t.Fatal("native reopen changed saved personal or managed configuration", e)
	}
	found := false
	for _, item := range state.Tasks {
		if item.Uploading {
			t.Fatal("reopened completed task resumed uploading")
		}
		found = found || item.ID == task
	}
	if !found {
		t.Fatal("ratio task was replaced")
	}
	time.Sleep(5 * time.Second)
	if n, e := received(); e != nil || n != final {
		t.Fatal("reopened completed ratio task uploaded again")
	}
	for p, prior := range files {
		info, e := os.Stat(p)
		raw, re := os.ReadFile(p)
		if e != nil || re != nil || !os.SameFile(prior.info, info) || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Uid != prior.info.Sys().(*syscall.Stat_t).Uid || info.Sys().(*syscall.Stat_t).Gid != prior.info.Sys().(*syscall.Stat_t).Gid || !bytes.Equal(prior.body, raw) {
			t.Fatal("ratio/restart changed an original file")
		}
	}
	if current := observe(multiHTTPInstance); !current.Stopped() || current.Generation != other.Generation {
		t.Fatal("ratio test changed the other person")
	}
	sourceAfter, e := fileInstallDocker(t.Context(), nil, "inspect", "--format", "{{.Id}} {{.State.Pid}} {{.State.StartedAt}}", sourceID)
	if e != nil || !bytes.Equal(sourceBefore, sourceAfter) {
		t.Fatal("source restart impersonated seeding stop")
	}
	_ = stop(running)
	proof["second_restart_preserved_settings_and_stopped_task"] = true
	t.Log("REAL_SEED_RATIO_RESTART_VERIFIED original_task=true original_files=true settings_retained=true managed_config_unchanged=true other_person_unchanged=true")
}
