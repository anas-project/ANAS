package client

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/anas-project/ANAS/modules/gopeed/control"
)

type nativeFixture struct {
	mu          sync.Mutex
	tasks       []any
	config      map[string]any
	raw         string
	version     string
	extensions  any
	calls       int
	puts        int
	ignoreWrite bool
}

func newNative(t *testing.T) (*Client, *nativeFixture) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "gpd-work-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	f := &nativeFixture{tasks: []any{}, version: "2.0.0-beta.4", extensions: nil, config: map[string]any{"webhook": map[string]any{"enable": false}, "script": map[string]any{"enable": false}, "archive": map[string]any{"autoExtract": false}, "autoTorrent": map[string]any{"enable": false}}}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls++
		if (r.Method != "GET" && !(r.Method == "PUT" && (r.URL.Path == "/api/v1/config" || r.URL.Path == "/api/v1/tasks/pause"))) || r.Header.Get("X-Api-Token") != strings.Repeat("a", 64) || r.Header.Get("Cookie") != "" {
			t.Error("native authority or method changed")
			w.WriteHeader(403)
			return
		}
		if f.raw != "" {
			w.Write([]byte(f.raw))
			return
		}
		var data any
		switch r.URL.Path {
		case "/api/v1/info":
			data = map[string]any{"version": f.version}
		case "/api/v1/config":
			if r.Method == "PUT" {
				var cfg map[string]any
				if json.NewDecoder(r.Body).Decode(&cfg) != nil {
					t.Error("bad config write")
				}
				f.puts++
				if !f.ignoreWrite {
					f.config = cfg
				}
			}
			data = f.config
		case "/api/v1/extensions":
			data = f.extensions
		case "/api/v1/tasks/pause":
			if r.Method != "PUT" || r.ContentLength != 0 || r.URL.RawQuery != "" {
				t.Error("invalid bulk pause")
			}
		case "/api/v1/tasks":
			data = f.tasks
		default:
			t.Error("unexpected native endpoint")
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "", "data": data})
	})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Shutdown(context.Background()) })
	c, err := New(socket, strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c, f
}
func task(status, protocol, extract string, upload bool) map[string]any {
	return map[string]any{"id": "task-1", "status": status, "protocol": protocol, "uploading": upload, "meta": map[string]any{"opts": map[string]any{"extra": nil}}, "progress": map[string]any{"extractStatus": extract, "speed": 0, "uploadSpeed": 0}}
}
func TestNativeObservationTracksQueuesExtractionAndZeroPeerSeeding(t *testing.T) {
	for _, test := range []struct {
		name, status, protocol, extract string
		upload                          bool
		want                            control.Work
	}{
		{name: "empty", want: control.Work{Known: true}},
		{name: "queued", status: "wait", protocol: "http", want: control.Work{Known: true, Queued: 1}},
		{name: "resolving", status: "running", protocol: "bt", want: control.Work{Known: true, Downloading: 1}},
		{name: "completed HTTP", status: "done", protocol: "http", want: control.Work{Known: true}},
		{name: "paused HTTP", status: "pause", protocol: "http", want: control.Work{Known: true}},
		{name: "zero peer seeding", status: "done", protocol: "bt", upload: true, want: control.Work{Known: true, SeedingRequired: true}},
		{name: "seed condition complete", status: "done", protocol: "bt", want: control.Work{Known: true}},
		{name: "extraction queue", status: "done", protocol: "http", extract: "queued", want: control.Work{Known: true, PostProcessing: 1}},
		{name: "multipart waiting", status: "done", protocol: "http", extract: "waitingParts", want: control.Work{Known: true, PostProcessing: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, f := newNative(t)
			if test.status != "" {
				f.mu.Lock()
				f.tasks = []any{task(test.status, test.protocol, test.extract, test.upload)}
				f.mu.Unlock()
			}
			got, err := c.Observe(t.Context())
			if err != nil || got != test.want {
				t.Fatal("incorrect native observation", got, err)
			}
		})
	}
}
func TestIncompleteOrHiddenWorkNeverBecomesIdle(t *testing.T) {
	for _, edit := range []func(*nativeFixture){
		func(f *nativeFixture) { f.version = "future" },
		func(f *nativeFixture) { f.raw = `{"code":0,"code":0,"msg":"","data":{}}` },
		func(f *nativeFixture) { f.raw = `{"code":0,"msg":"secret-marker","data":{}} {}` },
		func(f *nativeFixture) { f.raw = strings.Repeat("x", 65536) },
		func(f *nativeFixture) { f.tasks = []any{task("unknown", "http", "", false)} },
		func(f *nativeFixture) { f.tasks = []any{task("done", "unknown", "", false)} },
		func(f *nativeFixture) { f.tasks = []any{task("done", "http", "unknown", false)} },
		func(f *nativeFixture) {
			v := task("done", "http", "", false)
			delete(v, "uploading")
			f.tasks = []any{v}
		},
		func(f *nativeFixture) { f.extensions = []any{map[string]any{"disabled": false}} },
		func(f *nativeFixture) { f.config["script"] = map[string]any{"enable": true} },
		func(f *nativeFixture) {
			f.tasks = []any{task("done", "http", "", false)}
			f.tasks[0].(map[string]any)["meta"] = map[string]any{"opts": map[string]any{"extra": map[string]any{"autoExtract": true}}}
		},
	} {
		c, f := newNative(t)
		f.mu.Lock()
		edit(f)
		f.mu.Unlock()
		work, err := c.Observe(t.Context())
		if work.Known {
			t.Fatal("unobserved work reported idle", work)
		}
		if err != nil && strings.Contains(err.Error(), "secret-marker") {
			t.Fatal("native error reflected")
		}
	}
}
func TestNativeObserverRejectsCancellationAndRelativeSocket(t *testing.T) {
	c, _ := newNative(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if work, err := c.Observe(ctx); err == nil || work.Known {
		t.Fatal("canceled observation accepted")
	}
	if _, err := New("relative/socket", strings.Repeat("a", 64)); err == nil {
		t.Fatal("relative socket accepted")
	}
}

func TestNativeNullOptionsInheritDisabledGlobalFeatures(t *testing.T) {
	c, f := newNative(t)
	v := task("done", "http", "", false)
	v["meta"] = map[string]any{"opts": map[string]any{"extra": map[string]any{"connections": 16, "autoExtract": nil, "autoTorrent": nil}}}
	f.mu.Lock()
	f.tasks = []any{v}
	f.mu.Unlock()
	work, err := c.Observe(t.Context())
	if err != nil || !work.Known || work.OtherWork {
		t.Fatal("native inherited options became unknown", work, err)
	}
}

func TestPrepareAppliesNativeConcurrencyAndPreservesProtocolConfig(t *testing.T) {
	c, f := newNative(t)
	f.config["protocolConfig"] = map[string]any{"bt": map[string]any{"seedKeep": true}, "http": map[string]any{"connections": 4}}
	if err := c.Prepare(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	if f.config["maxRunning"] != float64(2) || f.config["downloadDir"] != "/downloads" || f.puts != 1 || f.config["protocolConfig"] == nil {
		t.Fatal("native policy not applied or settings lost")
	}
	f.mu.Unlock()
	if err := c.Prepare(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	if f.puts != 1 {
		t.Fatal("unchanged policy rewritten")
	}
	f.ignoreWrite = true
	f.mu.Unlock()
	if err := c.Prepare(t.Context(), 1); err == nil {
		t.Fatal("unapplied engine policy accepted")
	}
}

func TestSpeedPolicyAndMeasuredRates(t *testing.T) {
	c, f := newNative(t)
	if c.PrepareLimited(t.Context(), 2, Rates{1024, 512}) == nil {
		t.Fatal("missing limiter accepted")
	}
	f.mu.Lock()
	f.config["downloadSpeedLimit"] = 0
	f.config["uploadSpeedLimit"] = 0
	f.tasks = []any{
		map[string]any{"status": "running", "uploading": false, "progress": map[string]int{"speed": 42, "uploadSpeed": 3}},
		map[string]any{"status": "done", "uploading": true, "progress": map[string]int{"speed": 90, "uploadSpeed": 10}},
	}
	f.mu.Unlock()
	if err := c.PrepareLimited(t.Context(), 2, Rates{1024, 512}); err != nil {
		t.Fatal(err)
	}
	got, active, err := c.TransferSummary(t.Context())
	if err != nil || active != 1 || got != (Rates{42, 13}) {
		t.Fatal(got, err)
	}
	f.mu.Lock()
	f.ignoreWrite = true
	f.mu.Unlock()
	if c.PrepareLimited(t.Context(), 2, Rates{1024, 128}) == nil {
		t.Fatal("stale upload policy accepted")
	}
}

func TestPauseDownloadsDoesNotListTasks(t *testing.T) {
	c, f := newNative(t)
	if err := c.PauseDownloads(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.calls != 1 || f.puts != 0 {
		t.Fatal("unexpected calls", f.calls, f.puts)
	}
}
