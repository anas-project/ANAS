package client

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type seedFixture struct {
	mu                                  sync.Mutex
	config                              map[string]any
	tasks                               map[string]map[string]any
	puts, pauses, calls                 int
	ignoreWrite, failWrite, ignorePause bool
	version                             string
}

func seedClient(t *testing.T) (*Client, *seedFixture) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "gpd-seed-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	f := &seedFixture{version: "2.0.0-beta.4", tasks: map[string]map[string]any{}, config: map[string]any{
		"maxRunning": float64(2), "downloadDir": "/downloads", "webhook": map[string]any{"enable": false},
		"protocolConfig": map[string]any{"http": map[string]any{"connections": float64(16)}, "bt": map[string]any{"seedKeep": true, "seedRatio": float64(1), "seedTime": float64(7200), "listenPort": float64(0), "trackers": []any{"fixed-tracker"}}},
		"proxy":          map[string]any{"secret": "not-browser-data"},
	}}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls++
		if r.Header.Get("X-Api-Token") != strings.Repeat("a", 64) || r.Header.Get("Cookie") != "" || r.URL.RawQuery != "" {
			t.Error("unexpected native authority")
			w.WriteHeader(403)
			return
		}
		var data any
		code := 0
		switch {
		case r.URL.Path == "/api/v1/info" && r.Method == "GET":
			data = map[string]any{"version": f.version}
		case r.URL.Path == "/api/v1/config":
			if r.Method == "PUT" {
				f.puts++
				var v map[string]any
				if json.NewDecoder(r.Body).Decode(&v) != nil {
					t.Error("invalid config payload")
				}
				if f.failWrite {
					code = 1000
				} else if !f.ignoreWrite {
					f.config = v
				}
			}
			data = f.config
		case r.URL.Path == "/api/v1/tasks" && r.Method == "GET":
			v := []any{}
			for _, task := range f.tasks {
				v = append(v, task)
			}
			data = v
		case strings.HasPrefix(r.URL.Path, "/api/v1/tasks/"):
			id := strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/")
			pause := strings.HasSuffix(id, "/pause")
			if pause {
				id = strings.TrimSuffix(id, "/pause")
			}
			task, ok := f.tasks[id]
			if !ok {
				code = 1001
				break
			}
			if pause && r.Method == "PUT" {
				f.pauses++
				if !f.ignorePause {
					task["uploading"] = false
				}
				data = nil
			} else if !pause && r.Method == "GET" {
				data = task
			} else {
				t.Error("unexpected task operation")
				w.WriteHeader(405)
				return
			}
		default:
			t.Error("unexpected native endpoint", r.Method, r.URL.Path)
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "msg": "private-native-diagnostic", "data": data})
	})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	c, err := New(socket, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, f
}
func completedSeed(id, protocol string, upload bool) map[string]any {
	return map[string]any{"id": id, "protocol": protocol, "status": "done", "uploading": upload, "meta": map[string]any{"opts": map[string]any{"name": "<img src=x onerror=alert(1)>"}}, "progress": map[string]any{"downloaded": 2097152, "extractStatus": ""}}
}

// TEST_CASES: GPD-T-019
func TestSeedingSettingsExactKeysAndConditions(t *testing.T) {
	for _, raw := range []string{`{"keep":true,"ratio":0,"seconds":0}`, `{"keep":false,"ratio":1.5,"seconds":0}`, `{"keep":false,"ratio":0,"seconds":60}`} {
		if _, err := ParseSeedingSettings([]byte(raw)); err != nil {
			t.Fatal(raw, err)
		}
	}
	for _, raw := range []string{`{}`, `null`, `{"keep":true,"ratio":1}`, `{"keep":null,"ratio":1,"seconds":60}`, `{"Keep":true,"ratio":1,"seconds":60}`, `{"keep":true,"keep":false,"ratio":1,"seconds":60}`, `{"keep":false,"ratio":0,"seconds":0}`, `{"keep":true,"ratio":-1,"seconds":0}`, `{"keep":false,"ratio":1e400,"seconds":0}`, `{"keep":true,"ratio":1,"seconds":1.5}`, `{"keep":true,"ratio":1,"seconds":9007199254740992}`, `{"keep":true,"ratio":1,"seconds":60,"maxRunning":99}`, `{"keep":true,"ratio":1,"seconds":60,"trackers":[]}`, `{"keep":true,"ratio":1,"seconds":60,"anchor":"other"}`, `{"keep":true,"ratio":1,"seconds":60} {}`, strings.Repeat("x", 1025)} {
		if _, err := ParseSeedingSettings([]byte(raw)); err == nil {
			t.Fatal("untrusted settings accepted", raw)
		}
	}
}

// TEST_CASES: GPD-T-019
func TestPersonalSeedingPreservesManagedConfigAndUsesNativeReadback(t *testing.T) {
	c, f := seedClient(t)
	f.tasks["own-seed"] = completedSeed("own-seed", "bt", true)
	f.tasks["http-task"] = completedSeed("http-task", "http", false)
	before, _ := json.Marshal(f.config)
	want := SeedingSettings{Keep: false, Ratio: 2.5, Seconds: 120}
	if err := c.SetSeeding(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	bt := f.config["protocolConfig"].(map[string]any)["bt"].(map[string]any)
	if bt["seedKeep"] != false || bt["seedRatio"] != 2.5 || bt["seedTime"] != float64(120) || f.puts != 1 {
		t.Fatal("not saved")
	}
	bt["seedKeep"], bt["seedRatio"], bt["seedTime"] = true, float64(1), float64(7200)
	after, _ := json.Marshal(f.config)
	bt["seedKeep"], bt["seedRatio"], bt["seedTime"] = false, 2.5, float64(120)
	f.mu.Unlock()
	if string(before) != string(after) {
		t.Fatal("unrelated configuration was changed")
	}
	if err := c.SetSeeding(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	state, err := c.Seeding(t.Context())
	if err != nil || state.Settings != want || len(state.Tasks) != 1 || state.Tasks[0].ID != "own-seed" || !state.Tasks[0].Uploading {
		t.Fatal("bounded native projection", state, err)
	}
	raw, _ := json.Marshal(state)
	if strings.Contains(string(raw), "not-browser-data") || strings.Contains(string(raw), "private-native-diagnostic") || strings.Contains(string(raw), "downloadDir") || f.puts != 1 {
		t.Fatal("private configuration exposed or unchanged settings rewritten")
	}
}

// TEST_CASES: GPD-T-019
func TestSeedingFailureUnknownStateNeverReportsSuccess(t *testing.T) {
	for _, mode := range []string{"failed-put", "ignored-put", "wrong-version", "missing-config", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			c, f := seedClient(t)
			ctx := t.Context()
			switch mode {
			case "failed-put":
				f.failWrite = true
			case "ignored-put":
				f.ignoreWrite = true
			case "wrong-version":
				f.version = "future"
			case "missing-config":
				delete(f.config, "protocolConfig")
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			err := c.SetSeeding(ctx, SeedingSettings{Ratio: 2, Seconds: 60})
			if err == nil || strings.Contains(err.Error(), "private-native-diagnostic") {
				t.Fatal("unconfirmed write accepted or error leaked", err)
			}
			if mode != "failed-put" && mode != "ignored-put" && f.puts != 0 {
				t.Fatal("unverified state written")
			}
		})
	}
}

// TEST_CASES: GPD-T-019
func TestSeedStopOnlyTargetsOriginalCompletedBT(t *testing.T) {
	c, f := seedClient(t)
	f.tasks["mine"] = completedSeed("mine", "bt", true)
	f.tasks["other"] = completedSeed("other", "bt", true)
	f.tasks["http"] = completedSeed("http", "http", false)
	f.tasks["running"] = completedSeed("running", "bt", true)
	f.tasks["running"]["status"] = "running"
	for _, id := range []string{"", "../other", "mine?force=true", "foreign", "http", "running"} {
		if err := c.StopSeed(t.Context(), id); err == nil {
			t.Fatal("invalid target accepted", id)
		}
	}
	if f.pauses != 0 {
		t.Fatal("invalid target reached pause")
	}
	original, _ := json.Marshal(f.tasks["mine"])
	if err := c.StopSeed(t.Context(), "mine"); err != nil {
		t.Fatal(err)
	}
	if err := c.StopSeed(t.Context(), "mine"); err != nil {
		t.Fatal(err)
	}
	if f.pauses != 1 || f.tasks["mine"]["uploading"] != false || f.tasks["other"]["uploading"] != true {
		t.Fatal("wrong or repeated task stopped")
	}
	var retained map[string]any
	json.Unmarshal(original, &retained)
	retained["uploading"] = false
	after, _ := json.Marshal(f.tasks["mine"])
	want, _ := json.Marshal(retained)
	if !reflect.DeepEqual(after, want) {
		t.Fatal("task state changed beyond uploading")
	}
	f.ignorePause = true
	if c.StopSeed(t.Context(), "other") == nil {
		t.Fatal("unconfirmed pause accepted")
	}
}

// TEST_CASES: GPD-T-019
func TestSeedingWriteAndAdministratorPrepareShareSerialization(t *testing.T) {
	c, f := seedClient(t)
	var workers sync.WaitGroup
	for i := 0; i < 8; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			var err error
			if i%2 == 0 {
				err = c.Prepare(t.Context(), 3)
			} else {
				err = c.SetSeeding(t.Context(), SeedingSettings{Ratio: float64(i + 1), Seconds: 60})
			}
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	workers.Wait()
	state, err := c.Seeding(t.Context())
	if err != nil || state.Settings.Keep || state.Settings.Seconds != 60 {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.config["maxRunning"] != float64(3) || f.config["downloadDir"] != "/downloads" || f.config["proxy"].(map[string]any)["secret"] != "not-browser-data" {
		t.Fatal("concurrent configuration fields lost")
	}
}
