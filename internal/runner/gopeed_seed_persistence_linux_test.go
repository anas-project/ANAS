//go:build linux

package runner

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

// TEST_CASES: GPD-T-018
// An independent small-VM engine test, not a substitute for the full
// AD/IAM/Core/hostd/browser test. Both identities are synthetic here. The
// current pinned executable, actual BT bytes and reopened Bolt state are real.
func TestGopeedInstalledSeedPersistence(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_SEED_PERSISTENCE") != "1" {
		t.Skip("new isolated native seed-persistence guest required")
	}
	marker, err := os.ReadFile("/run/anas-fileaccess-install/marker")
	cmdline, kernelErr := os.ReadFile("/proc/cmdline")
	cloud, cloudErr := os.ReadFile("/var/lib/cloud/data/instance-id")
	if os.Geteuid() != 0 || os.Getppid() != 1 || err != nil || kernelErr != nil || cloudErr != nil ||
		string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" ||
		!strings.Contains(string(cmdline), "anas_fileaccess_fixture=1") || !strings.HasPrefix(string(cloud), "anas-fa-native-") {
		t.Fatal("not a disposable native guest")
	}
	info, err := fileInstallDocker(t.Context(), nil, "info", "--format", "{{.DockerRootDir}}")
	if err != nil || strings.TrimSpace(string(info)) != "/fixture/docker" {
		t.Fatal("not the dedicated daemon")
	}
	const root = "/fixture/seed-persistence"
	if os.Mkdir(root, 0755) != nil {
		t.Fatal("fixture must be new")
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	const image, network = "anas-seed-persistence:fixture", "anas-seed-persistence-fixture"
	const source, engine = "anas-seed-persistence-source", "anas-seed-persistence-engine"
	t.Cleanup(func() {
		for _, name := range []string{source, engine} {
			if t.Failed() {
				body, _ := fileInstallDocker(context.Background(), nil, "logs", "--tail", "80", name)
				_ = os.WriteFile("/fixture/logs/"+name+"-private.log", body, 0600)
			}
			_, _ = fileInstallDocker(context.Background(), nil, "rm", "-f", name)
		}
		if body, err := os.ReadFile(filepath.Join(root, "source/requests.jsonl")); err == nil {
			_ = os.WriteFile("/fixture/logs/seed-persistence-peer.jsonl", body, 0600)
		}
		_, _ = fileInstallDocker(context.Background(), nil, "network", "rm", network)
		_, _ = fileInstallDocker(context.Background(), nil, "image", "rm", image)
	})
	run := func(args ...string) []byte {
		t.Helper()
		body, err := fileInstallDocker(t.Context(), nil, args...)
		if err != nil {
			t.Fatalf("owned Docker operation %s failed: %v", args[0], err)
		}
		return body
	}
	archiveFile, err := os.CreateTemp(root, "image-*.tar")
	if err != nil {
		t.Fatal(err)
	}
	defer archiveFile.Close()
	archive := tar.NewWriter(archiveFile)
	for name, path := range map[string]string{"fixture-test": os.Args[0], "gopeed": "/inputs/bin/gopeed"} {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() || archive.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: st.Size()}) != nil {
			f.Close()
			t.Fatal("fixed binary archive")
		}
		_, err = io.Copy(archive, f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if archive.Close() != nil {
		t.Fatal("archive completion")
	}
	if _, err := archiveFile.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := fileInstallDocker(t.Context(), archiveFile, "import", "-", image); err != nil {
		t.Fatal("fixed image import", err)
	}
	for _, name := range []string{"source", "state", "downloads", "ipc", "config"} {
		path := filepath.Join(root, name)
		uid, gid := 20001, 20000
		if name == "source" {
			uid, gid = 1000, 1000
		}
		if os.Mkdir(path, 0700) != nil || os.Chown(path, uid, gid) != nil {
			t.Fatal("fixed private fixture paths")
		}
	}
	if os.WriteFile(filepath.Join(root, "source/release"), nil, 0400) != nil {
		t.Fatal("fixed peer marker")
	}
	run("network", "create", "--internal", "--subnet=11.254.91.0/24", network)
	if strings.TrimSpace(string(run("network", "inspect", "--format", "{{.Internal}}", network))) != "true" {
		t.Fatal("source network is not isolated")
	}
	common := []string{"run", "-d", "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges:true", "--pids-limit=128", "--cpus=1", "--network", network}
	sourceArgs := append(append([]string{}, common...), "--name", source, "--user=1000:1000", "--memory=64m", "--ip=11.254.91.2",
		"--mount", "type=bind,src="+filepath.Join(root, "source")+",dst=/bt-source", "--env=ANAS_GOPEED_BT_SEEDING=1", "--entrypoint=/fixture-test",
		image, "-test.run=^TestGopeedAdmissionHTTPSource$")
	run(sourceArgs...)
	// docker run may emit a network warning alongside the ID; inspect the
	// exact fixture name rather than treating combined diagnostics as an ID.
	sourceID := strings.TrimSpace(string(run("inspect", "--format", "{{.Id}}", source)))
	if !managedContainerID.MatchString(sourceID) {
		t.Fatal("source identity")
	}
	config := map[string]any{"storageDir": "/state", "whiteDownloadDirs": []string{"/downloads"}, "apiToken": admissionToken,
		"downloadConfig": map[string]any{"maxRunning": 2, "downloadDir": "/downloads",
			"protocolConfig": map[string]any{
				"http": map[string]any{"connections": 16, "userAgent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/116.0.0.0 Safari/537.36", "useServerCtime": false},
				"bt":   map[string]any{"seedKeep": true, "seedRatio": 1, "seedTime": 30, "trackers": []string{}},
			}, "autoTorrent": map[string]any{"enable": false}, "archive": map[string]any{"autoExtract": false},
		}}
	raw, err := json.Marshal(config)
	configPath := filepath.Join(root, "config/config.json")
	if err != nil || os.WriteFile(configPath, raw, 0400) != nil || os.Chown(configPath, 20001, 20000) != nil {
		t.Fatal("private fixture configuration")
	}
	args := append(append([]string{}, common...), "--name", engine, "--user=20001:20000", "--memory=256m", "--ip=11.254.91.3",
		"--tmpfs=/tmp:rw,nosuid,nodev,size=33554432", "--env=HOME=/state", "--env=TMPDIR=/tmp", "--entrypoint=/gopeed")
	for name, target := range map[string]string{"state": "/state", "downloads": "/downloads", "ipc": "/run/gopeed", "config": "/config"} {
		mount := "type=bind,src=" + filepath.Join(root, name) + ",dst=" + target
		if name == "config" {
			mount += ",readonly"
		}
		args = append(args, "--mount", mount)
	}
	args = append(args, image, "-c", "/config/config.json")
	run(args...)
	engineID := strings.TrimSpace(string(run("inspect", "--format", "{{.Id}}", engine)))
	if !managedContainerID.MatchString(engineID) {
		t.Fatal("engine identity")
	}
	socket := filepath.Join(root, "ipc/api.sock")
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", socket)
	}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	call := func(method, path string, body any, target any) error {
		var payload []byte
		if body != nil {
			var err error
			payload, err = json.Marshal(body)
			if err != nil {
				return err
			}
		}
		request, err := http.NewRequestWithContext(t.Context(), method, "http://fixture/api/v1/"+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		request.Header.Set("X-Api-Token", admissionToken)
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		bodyBytes, err := io.ReadAll(io.LimitReader(response.Body, 65537))
		var envelope struct {
			Code int
			Data json.RawMessage
		}
		if err != nil || len(bodyBytes) > 65536 || response.StatusCode != 200 || json.Unmarshal(bodyBytes, &envelope) != nil || envelope.Code != 0 {
			return fmt.Errorf("bounded native API rejected operation")
		}
		if target != nil {
			return json.Unmarshal(envelope.Data, target)
		}
		return nil
	}
	ready := func() {
		t.Helper()
		adRecoveryWait(t, "native engine readiness", 30*time.Second, func() bool {
			var info struct{ Version string }
			return call("GET", "info", nil, &info) == nil && info.Version == "2.0.0-beta.4"
		})
	}
	ready()
	var task string
	if err := call("POST", "tasks", map[string]any{"req": map[string]any{"url": btFixtureURL(btFixtureNames[0], false)},
		"opts": map[string]any{"name": btFixtureNames[0], "path": "/downloads"}}, &task); err != nil || !regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`).MatchString(task) {
		t.Fatal("real torrent creation", err)
	}
	type taskState struct {
		ID, Status string
		Uploading  bool
		Progress   struct{ Downloaded int64 }
	}
	state := func(want bool) bool {
		var result taskState
		return call("GET", "tasks/"+task, nil, &result) == nil && result.ID == task && result.Status == "done" && result.Uploading == want && result.Progress.Downloaded == btFixtureSize
	}
	adRecoveryWait(t, "actual BT completion", 45*time.Second, func() bool { return state(true) })
	path := filepath.Join(root, "downloads", btFixtureNames[0])
	before, err := os.Stat(path)
	content, readErr := os.ReadFile(path)
	if err != nil || readErr != nil || before.Mode().Perm() != 0600 || before.Sys().(*syscall.Stat_t).Uid != 20001 || !bytes.Equal(content, btFixtureContent(btFixtureNames[0])) {
		t.Fatal("completed native file")
	}
	observer, err := native.New(socket, admissionToken)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	work, err := observer.Observe(t.Context())
	if err != nil || !work.Known || !work.SeedingRequired || control.EvaluateIdle(time.Now(), time.Second, control.Activity{LastAuthenticatedRequest: time.Now().Add(-time.Hour), Work: work}).Stop {
		t.Fatal("completed seed work was classified idle", err)
	}
	received := func() (int, bool) {
		body, err := os.ReadFile(filepath.Join(root, "source/requests.jsonl"))
		if err != nil {
			return 0, false
		}
		total := 0
		for _, line := range bytes.Split(body, []byte{'\n'}) {
			if len(line) == 0 {
				continue
			}
			var row struct {
				Kind, File string
				Length     int
			}
			if json.Unmarshal(line, &row) != nil || row.Kind == "invalid-upload" {
				return 0, false
			}
			if row.Kind == "received-upload" {
				if row.File != btFixtureNames[0] || row.Length != 16384 {
					return 0, false
				}
				total += row.Length
			}
		}
		return total, true
	}
	if n, ok := received(); !ok || n != 0 {
		t.Fatal("zero-peer control was not quiet")
	}
	if os.WriteFile(filepath.Join(root, "source/leech"), nil, 0400) != nil {
		t.Fatal("test-owned leecher marker")
	}
	adRecoveryWait(t, "real engine uploaded no verified data", 45*time.Second, func() bool { n, ok := received(); return ok && n >= 256<<10 })
	first, _ := received()
	t.Logf("SEED_ENGINE_ACTUAL_UPLOAD bytes=%d", first)
	restart := func() {
		t.Helper()
		run("stop", "--time=15", engineID)
		if strings.TrimSpace(string(run("inspect", "--format", "{{.State.Pid}} {{.State.ExitCode}}", engineID))) != "0 0" {
			t.Fatal("native engine did not stop cleanly")
		}
		transport.CloseIdleConnections()
		observer.Close()
		run("start", engineID)
		ready()
	}
	restart()
	if !state(true) {
		t.Fatal("ordinary process stop lost persisted seed intent")
	}
	adRecoveryWait(t, "persisted seed did not upload after reopen", 45*time.Second, func() bool { n, ok := received(); return ok && n >= first+(256<<10) })
	t.Log("SEED_ENGINE_PROCESS_RESTART_RETAINED_INTENT")
	if call("PUT", "tasks/absent-fixed-id/pause", nil, nil) == nil || !state(true) {
		t.Fatal("wrong task changed seed")
	}
	if err := call("PUT", "tasks/"+task+"/pause", nil, nil); err != nil {
		t.Fatal("actual manual seed stop", err)
	}
	adRecoveryWait(t, "manual stop not observable", 10*time.Second, func() bool { return state(false) })
	time.Sleep(time.Second)
	quiet, ok := received()
	if !ok {
		t.Fatal("upload evidence corrupted")
	}
	time.Sleep(3 * time.Second)
	if n, ok := received(); !ok || n != quiet {
		t.Fatal("manual stop left peer transfer active")
	}
	restart()
	if !state(false) {
		t.Fatal("manually stopped seed restarted after native storage reopen")
	}
	time.Sleep(5 * time.Second)
	if n, ok := received(); !ok || n != quiet {
		t.Fatal("reopened manually stopped task uploaded")
	}
	work, err = observer.Observe(t.Context())
	if err != nil || !work.Known || work.SeedingRequired || !control.EvaluateIdle(time.Now(), time.Second, control.Activity{LastAuthenticatedRequest: time.Now().Add(-time.Hour), Work: work}).Stop {
		t.Fatal("persisted manual stop cannot become idle", err)
	}
	after, err := os.Stat(path)
	content, readErr = os.ReadFile(path)
	if err != nil || readErr != nil || !os.SameFile(before, after) || after.Mode().Perm() != 0600 || after.Sys().(*syscall.Stat_t).Uid != 20001 || after.Sys().(*syscall.Stat_t).Gid != 20000 || !bytes.Equal(content, btFixtureContent(btFixtureNames[0])) {
		t.Fatal("persistence test changed original data")
	}
	if strings.TrimSpace(string(run("inspect", "--format", "{{.Id}} {{.State.Running}}", sourceID))) != sourceID+" true" {
		t.Fatal("source was replaced or stopped")
	}
	t.Logf("SEED_ENGINE_MANUAL_STOP_PERSISTED bytes=%d same_task=true same_inode=true mode=0600 verified_upload=%d", len(content), quiet)
}
