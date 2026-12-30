package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/deploymentaudit"
	"github.com/anas-project/ANAS/internal/terminalrelay"
)

// TERMINAL-R-015: the caller contributes only locale and terminal settings.
func TestTerminalEnvironment(t *testing.T) {
	env := terminalEnv(
		[]string{"PATH=/usr/bin", "ANAS_MODULE_CACHE=/var/cache/anas/modules", "LANG=C", "ANAS_WORKSPACE=/elsewhere", "ANAS_TERMINAL_RELAY=0"},
		map[string]string{"LANG": "zh_CN.UTF-8", "TERM": "xterm", "PATH": "/evil", "LD_PRELOAD": "/x.so", "ANAS_WORKSPACE": "/evil"},
		"/data/anas")
	want := []string{"ANAS_MODULE_CACHE=/var/cache/anas/modules", "ANAS_TERMINAL_RELAY=1", "ANAS_WORKSPACE=/data/anas", "LANG=zh_CN.UTF-8", "PATH=/usr/bin", "TERM=xterm"}
	if !slices.Equal(env, want) {
		t.Fatalf("env = %v", env)
	}
}

type terminalHTTPFixture struct {
	service   *terminalService
	workspace string
	store     *consolejobs.Store
	mu        sync.Mutex
	events    []deploymentaudit.Event
}

func newTerminalHTTPFixture(t *testing.T, script string) *terminalHTTPFixture {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(dir, "anas")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(dir, "workspace")
	if err := os.Mkdir(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := consolejobs.Open(filepath.Join(dir, "console"), consolejobs.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	fixture := &terminalHTTPFixture{workspace: workspace, store: store}
	fixture.service = &terminalService{
		store: store, executable: executable, sessions: map[string]*terminalSession{},
		workspaces: []terminalrelay.Workspace{{ID: "main", Path: workspace}},
		audit: deploymentaudit.SinkFunc(func(_ context.Context, event deploymentaudit.Event) error {
			fixture.mu.Lock()
			defer fixture.mu.Unlock()
			fixture.events = append(fixture.events, event)
			return nil
		}),
	}
	return fixture
}

func (f *terminalHTTPFixture) records(t *testing.T) ([]consolejobs.Job, []deploymentaudit.Event) {
	t.Helper()
	jobs, err := f.store.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return jobs, slices.Clone(f.events)
}

// request sends one command and, once it is accepted, reads it to its exit
// frame. exit is -1 when the connection ends without one.
func (f *terminalHTTPFixture) request(t *testing.T, peer httpapi.LocalPeer, argv ...string) (response *http.Response, stdout, stderr string, exit int) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.service.ServeHTTP(w, r.WithContext(httpapi.WithLocalPeer(r.Context(), peer)))
	}))
	defer server.Close()
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	body, err := json.Marshal(terminalrelay.Request{Schema: terminalrelay.RequestSchema, Argv: argv, Cwd: f.workspace})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, server.URL+terminalrelay.Path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if err := request.Write(conn); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	response, err = http.ReadResponse(reader, request)
	if err != nil {
		t.Fatal(err)
	}
	exit = -1
	if response.StatusCode != http.StatusSwitchingProtocols {
		_ = response.Body.Close()
		return response, "", "", exit
	}
	for {
		kind, payload, err := terminalrelay.ReadFrame(reader)
		if err != nil {
			return response, stdout, stderr, exit
		}
		switch kind {
		case terminalrelay.FrameStdout:
			stdout += string(payload)
		case terminalrelay.FrameStderr:
			stderr += string(payload)
		case terminalrelay.FrameExit:
			if exit, err = terminalrelay.ExitCode(payload); err != nil {
				t.Fatal(err)
			}
			return response, stdout, stderr, exit
		}
	}
}

var allowedTerminalPeer = httpapi.LocalPeer{UID: 1000, Name: "nan", Allowed: true}

// TERMINAL-R-013: a read-only command runs without a job or an audit event.
func TestTerminalReadOnlyCommandsLeaveNoJobOrAuditEvent(t *testing.T) {
	fixture := newTerminalHTTPFixture(t, `echo "out $1"; echo err >&2; exit 3`)
	for _, argv := range [][]string{{"status"}, {"deployments", "list"}, {"issues"}, {"plan"}} {
		response, stdout, stderr, exit := fixture.request(t, allowedTerminalPeer, argv...)
		if response.StatusCode != http.StatusSwitchingProtocols || stdout != "out "+argv[0]+"\n" || stderr != "err\n" || exit != 3 {
			t.Fatalf("%v: status %d stdout %q stderr %q exit %d", argv, response.StatusCode, stdout, stderr, exit)
		}
		if values := response.Header.Values("X-Anas-Job"); len(values) != 0 {
			t.Fatalf("%v: X-Anas-Job = %q", argv, values)
		}
	}
	if jobs, events := fixture.records(t); len(jobs) != 0 || len(events) != 0 {
		t.Fatalf("jobs %#v events %#v", jobs, events)
	}
}

// Skipping the job does not skip the checks before it.
func TestTerminalReadOnlyCommandsAreStillAuthorized(t *testing.T) {
	fixture := newTerminalHTTPFixture(t, `echo ran >"$ANAS_WORKSPACE/ran"`)
	for name, test := range map[string]struct {
		peer   httpapi.LocalPeer
		argv   []string
		status int
	}{
		"outsider":         {httpapi.LocalPeer{UID: 1001, Name: "outsider"}, []string{"status"}, http.StatusForbidden},
		"refused option":   {allowedTerminalPeer, []string{"plan", "--root", "/tmp"}, http.StatusForbidden},
		"other workspace":  {allowedTerminalPeer, []string{"status", "-w", "/"}, http.StatusConflict},
		"unlisted command": {allowedTerminalPeer, []string{"host"}, http.StatusForbidden},
	} {
		if response, _, _, _ := fixture.request(t, test.peer, test.argv...); response.StatusCode != test.status {
			t.Errorf("%s: status %d, want %d", name, response.StatusCode, test.status)
		}
	}
	if _, err := os.Stat(filepath.Join(fixture.workspace, "ran")); !os.IsNotExist(err) {
		t.Fatalf("a refused command ran: %v", err)
	}
}

// With no job to record it, the caller learns why the command did not run.
func TestTerminalReadOnlyCommandReportsThatItCouldNotRun(t *testing.T) {
	fixture := newTerminalHTTPFixture(t, `exit 0`)
	fixture.service.executable = filepath.Join(fixture.workspace, "missing")
	_, _, stderr, exit := fixture.request(t, allowedTerminalPeer, "status")
	if exit != 1 || !strings.Contains(stderr, "anasd could not run the command") {
		t.Fatalf("stderr %q exit %d", stderr, exit)
	}
}

// TERMINAL-R-004 and TERMINAL-R-013: commands that may change the workspace,
// including the read-only subcommands of such groups, stay recorded jobs.
func TestTerminalChangingCommandsAreAuditedJobs(t *testing.T) {
	fixture := newTerminalHTTPFixture(t, `echo "out $1"`)
	fixture.service.notify = func(string) {
		jobs, err := fixture.store.List(context.Background())
		if err != nil {
			t.Error(err)
			return
		}
		for _, job := range jobs {
			go func() { _, _ = fixture.service.Run(context.Background(), job, "") }()
		}
	}
	response, stdout, _, exit := fixture.request(t, allowedTerminalPeer, "config", "get", "secret-argument")
	if response.StatusCode != http.StatusSwitchingProtocols || stdout != "out config\n" || exit != 0 {
		t.Fatalf("status %d stdout %q exit %d", response.StatusCode, stdout, exit)
	}
	jobs, events := fixture.records(t)
	if len(jobs) != 1 || !jobs[0].Mutating || response.Header.Get("X-Anas-Job") != jobs[0].ID {
		t.Fatalf("header %q jobs %#v", response.Header.Get("X-Anas-Job"), jobs)
	}
	if encoded, err := json.Marshal(jobs[0]); err != nil || strings.Contains(string(encoded), "secret-argument") {
		t.Fatalf("job %s err %v", encoded, err)
	}
	if len(events) != 1 || events[0].Stage != deploymentaudit.StageJobCreateAuthorized || events[0].Action != deploymentaudit.ActionTerminalCommand ||
		events[0].Actor != "local:1000/nan" || events[0].IdentitySource != httpapi.LocalPeerSource || events[0].JobID != jobs[0].ID {
		t.Fatalf("events %#v", events)
	}
}
