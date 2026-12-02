package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/deploymentaudit"
	"github.com/anas-project/ANAS/internal/jobexecutor"
	"github.com/anas-project/ANAS/internal/terminalrelay"
)

// terminalService runs terminal anas commands for root and anas group
// members (docs/architecture/cli-via-anasd.md). Each command is a job: a
// changing one waits in the workspace queue and the executor runs it through
// Run; a read-only one runs at once in the request.
type terminalService struct {
	store         *consolejobs.Store
	audit         deploymentaudit.Sink
	notify        func(workspaceID string)
	workspaces    []terminalrelay.Workspace
	backupTargets []string
	executable    string
	logger        *log.Logger

	mu       sync.Mutex
	sessions map[string]*terminalSession
}

type terminalSession struct {
	request  terminalrelay.Request
	decision terminalrelay.Decision
	frames   *terminalrelay.FrameWriter
	input    chan inputFrame
	gone     chan struct{} // the caller disconnected
	started  chan struct{}
	finished chan struct{}
}

type inputFrame struct {
	kind    byte
	payload []byte
}

// terminalExecutable is the anas program installed next to anasd.
func terminalExecutable() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(self), "anas")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("anas is not installed next to anasd at %s", path)
	}
	return path, nil
}

func writeTerminalProblem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "code": code, "detail": detail})
}

func (s *terminalService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeTerminalProblem(w, http.StatusMethodNotAllowed, "method_not_allowed", "use POST")
		return
	}
	peer, ok := httpapi.LocalPeerFromContext(r.Context())
	if !ok || !peer.Allowed {
		writeTerminalProblem(w, http.StatusForbidden, "local_peer_forbidden", "only root and members of the anas group may use the anasd socket")
		return
	}
	var request terminalrelay.Request
	decoder := json.NewDecoder(io.LimitReader(r.Body, terminalrelay.MaxRequestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || request.Schema != terminalrelay.RequestSchema {
		writeTerminalProblem(w, http.StatusBadRequest, "invalid_request", "the terminal request is not valid")
		return
	}
	decision, err := terminalrelay.Check(request, s.workspaces, s.backupTargets, terminalrelay.ResolveExisting(filepath.EvalSymlinks))
	if errors.Is(err, terminalrelay.ErrNotRegistered) {
		writeTerminalProblem(w, http.StatusConflict, "workspace_not_registered", err.Error())
		return
	}
	if err != nil {
		writeTerminalProblem(w, http.StatusForbidden, "terminal_refused", strings.TrimPrefix(err.Error(), terminalrelay.ErrRefused.Error()+": "))
		return
	}
	job, err := s.createJob(r.Context(), peer, request, decision)
	if err != nil {
		writeTerminalProblem(w, http.StatusServiceUnavailable, "job_unavailable", "anasd could not record the command as a job: "+err.Error())
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		writeTerminalProblem(w, http.StatusInternalServerError, "hijack_unavailable", "the connection cannot carry a terminal")
		return
	}
	conn, buffered, err := hijacker.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Time{})
	if _, err := buffered.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: " + terminalrelay.Upgrade + "\r\nX-Anas-Job: " + job.ID + "\r\n\r\n"); err != nil {
		return
	}
	if err := buffered.Flush(); err != nil {
		return
	}
	session := &terminalSession{
		request: request, decision: decision, frames: terminalrelay.NewFrameWriter(conn),
		input: make(chan inputFrame, 256), gone: make(chan struct{}),
		started: make(chan struct{}), finished: make(chan struct{}),
	}
	go session.readInput(buffered.Reader)

	if !decision.Mutating {
		s.runReadOnly(job, session)
		return
	}
	s.mu.Lock()
	s.sessions[job.ID] = session
	s.mu.Unlock()
	s.notify(decision.Workspace.ID)
	notice := time.NewTimer(time.Second)
	defer notice.Stop()
	for {
		select {
		case <-session.started:
			<-session.finished
			return
		case <-notice.C:
			_ = session.frames.Write(terminalrelay.FrameStderr, []byte("anas: waiting for other changes to workspace "+decision.Workspace.ID+" to finish (job "+job.ID+")\n"))
		case <-session.gone:
			if s.take(job.ID) != nil {
				// Still queued: the caller left before it started.
				_, _ = s.store.CancelQueuedObserved(context.Background(), job.ID,
					consolejobs.TransitionInput{Error: &consolejobs.JobError{Code: "terminal_disconnected", Message: "the terminal disconnected before the command started"}},
					consolejobs.EventInput{Kind: "canceled", Data: map[string]any{"code": "terminal_disconnected"}},
					deploymentaudit.ObserveJobCommit(s.audit, deploymentaudit.Event{Stage: deploymentaudit.StageJobCanceledAuthorized}))
				return
			}
			<-session.finished
			return
		}
	}
}

func (s *terminalService) createJob(ctx context.Context, peer httpapi.LocalPeer, request terminalrelay.Request, decision terminalrelay.Decision) (consolejobs.Job, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return consolejobs.Job{}, err
	}
	key := "terminal-" + hex.EncodeToString(nonce[:])
	digest := sha256.Sum256([]byte(key))
	// Only the command name is kept: argument values may hold secrets
	// (TERMINAL-R-013).
	result, err := s.store.CreateOrGetObserved(ctx, consolejobs.CreateSpec{
		Kind: jobexecutor.KindTerminalCommand, WorkspaceID: decision.Workspace.ID, Mutating: decision.Mutating,
		Request: map[string]any{"command": request.Argv[0], consolejobs.ConfirmationIdentitySourceRequestKey: httpapi.LocalPeerSource},
		Idempotency: consolejobs.IdempotencyInput{
			Principal: peer.PrincipalID(), Method: http.MethodPost, CanonicalPath: terminalrelay.Path,
			Key: key, RequestDigest: hex.EncodeToString(digest[:]),
		},
	}, deploymentaudit.ObserveJobCommit(s.audit, deploymentaudit.Event{Stage: deploymentaudit.StageJobCreateAuthorized}))
	return result.Job, err
}

func (s *terminalService) take(jobID string) *terminalSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.sessions[jobID]
	delete(s.sessions, jobID)
	return session
}

// Run is the executor's handler for a queued terminal command.
func (s *terminalService) Run(ctx context.Context, job consolejobs.Job, _ string) (map[string]any, error) {
	session := s.take(job.ID)
	if session == nil {
		return nil, &application.Error{Kind: application.ErrorKindFailedPrecondition, Code: "terminal_disconnected", Message: "the terminal that started the command is gone"}
	}
	close(session.started)
	defer close(session.finished)
	return commandResult(s.run(ctx, session))
}

func commandResult(code int, err error) (map[string]any, error) {
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, &application.Error{Kind: application.ErrorKindFailedPrecondition, Code: "command_failed", Message: fmt.Sprintf("the command exited with status %d", code)}
	}
	return map[string]any{"exit_code": code}, nil
}

func (s *terminalService) runReadOnly(job consolejobs.Job, session *terminalSession) {
	defer close(session.finished)
	ctx := context.Background()
	if _, err := s.store.StartObserved(ctx, job.ID, deploymentaudit.ObserveJobCommit(s.audit, deploymentaudit.Event{Stage: deploymentaudit.StageJobStartAuthorized})); err != nil {
		_ = session.frames.Write(terminalrelay.FrameStderr, []byte("anas: anasd could not start the command: "+err.Error()+"\n"))
		_ = session.frames.Exit(1)
		return
	}
	result, err := commandResult(s.run(ctx, session))
	if err != nil {
		jobError := &consolejobs.JobError{Code: "terminal_command_failed", Message: "terminal command failed"}
		if applicationError, ok := application.ErrorOf(err); ok && applicationError.Code != "" {
			jobError.Code = applicationError.Code
		}
		_, _ = s.store.TransitionObserved(ctx, job.ID, consolejobs.StatusFailed, consolejobs.TransitionInput{Error: jobError},
			deploymentaudit.ObserveJobCommit(s.audit, deploymentaudit.Event{Stage: deploymentaudit.StageJobFailedAuthorized, FailureCode: jobError.Code}))
		return
	}
	progress := 100
	_, _ = s.store.TransitionObserved(ctx, job.ID, consolejobs.StatusSucceeded, consolejobs.TransitionInput{Progress: &progress, Result: result},
		deploymentaudit.ObserveJobCommit(s.audit, deploymentaudit.Event{Stage: deploymentaudit.StageJobSucceededAuthorized}))
}

func (session *terminalSession) readInput(r *bufio.Reader) {
	defer close(session.gone)
	for {
		kind, payload, err := terminalrelay.ReadFrame(r)
		if err != nil {
			return
		}
		switch kind {
		case terminalrelay.FrameStdin, terminalrelay.FrameStdinEOF, terminalrelay.FrameResize, terminalrelay.FrameInterrupt:
			select {
			case session.input <- inputFrame{kind, payload}:
			case <-session.finished:
				return
			}
		default:
			return
		}
	}
}

// terminalEnv is anasd's own environment with the caller's locale and
// terminal settings (TERMINAL-R-015). ANAS_TERMINAL_RELAY stops the command
// from sending itself back to anasd.
func terminalEnv(base []string, caller map[string]string, workspace string) []string {
	var env []string
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if name == "ANAS_TERMINAL_RELAY" || terminalrelay.AllowedEnv(name) {
			continue
		}
		env = append(env, entry)
	}
	for name, value := range caller {
		if name != "ANAS_WORKSPACE" && terminalrelay.AllowedEnv(name) && !strings.ContainsRune(value, 0) {
			env = append(env, name+"="+value)
		}
	}
	env = append(env, "ANAS_WORKSPACE="+workspace, "ANAS_TERMINAL_RELAY=1")
	sort.Strings(env)
	return env
}

// run executes the command and relays its input and output. It returns the
// exit status; a signal ends it with 128 plus the signal number.
func (s *terminalService) run(ctx context.Context, session *terminalSession) (int, error) {
	request := session.request
	cmd := exec.Command(s.executable, request.Argv...)
	cmd.Dir = session.decision.Dir
	cmd.Env = terminalEnv(os.Environ(), request.Env, session.decision.Workspace.Path)
	cmd.SysProcAttr = terminalSysProcAttr(request.TTY)

	var copies sync.WaitGroup
	relay := func(kind byte, from io.Reader) {
		defer copies.Done()
		buffer := make([]byte, 32<<10)
		for {
			n, err := from.Read(buffer)
			if n > 0 {
				if session.frames.Write(kind, buffer[:n]) != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	var writeInput func([]byte) error
	var closeInput func()
	var resize func(rows, cols uint16)
	var cleanup []io.Closer
	defer func() {
		for _, c := range cleanup {
			c.Close()
		}
	}()
	if request.TTY {
		master, slave, err := openPTY()
		if err != nil {
			return 0, err
		}
		cleanup = append(cleanup, master)
		_ = setWindowSize(master, request.Rows, request.Cols)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
		if err := cmd.Start(); err != nil {
			slave.Close()
			return 0, err
		}
		slave.Close()
		copies.Add(1)
		go relay(terminalrelay.FrameStdout, master)
		writeInput = func(b []byte) error { _, err := master.Write(b); return err }
		closeInput = func() { _, _ = master.Write([]byte{4}) } // ^D
		resize = func(rows, cols uint16) { _ = setWindowSize(master, rows, cols) }
	} else {
		stdinRead, stdinWrite, err := os.Pipe()
		if err != nil {
			return 0, err
		}
		stdoutRead, stdoutWrite, err := os.Pipe()
		if err != nil {
			stdinRead.Close()
			stdinWrite.Close()
			return 0, err
		}
		stderrRead, stderrWrite, err := os.Pipe()
		if err != nil {
			stdinRead.Close()
			stdinWrite.Close()
			stdoutRead.Close()
			stdoutWrite.Close()
			return 0, err
		}
		cleanup = append(cleanup, stdinWrite, stdoutRead, stderrRead)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = stdinRead, stdoutWrite, stderrWrite
		startErr := cmd.Start()
		stdinRead.Close()
		stdoutWrite.Close()
		stderrWrite.Close()
		if startErr != nil {
			return 0, startErr
		}
		copies.Add(2)
		go relay(terminalrelay.FrameStdout, stdoutRead)
		go relay(terminalrelay.FrameStderr, stderrRead)
		writeInput = func(b []byte) error { _, err := stdinWrite.Write(b); return err }
		var once sync.Once
		closeInput = func() { once.Do(func() { stdinWrite.Close() }) }
		resize = func(uint16, uint16) {}
	}

	group := -cmd.Process.Pid
	waited := make(chan error, 1)
	exited := make(chan struct{})
	go func() { waited <- cmd.Wait(); close(exited) }()
	stopping := false
	stop := func() {
		if stopping {
			return
		}
		stopping = true
		_ = syscall.Kill(group, syscall.SIGTERM)
		go func() {
			select {
			case <-exited:
			case <-time.After(5 * time.Second):
				_ = syscall.Kill(group, syscall.SIGKILL)
			}
		}()
	}
	var waitErr error
	gone := session.gone
	done := ctx.Done()
wait:
	for {
		select {
		case waitErr = <-waited:
			break wait
		case frame := <-session.input:
			switch frame.kind {
			case terminalrelay.FrameStdin:
				_ = writeInput(frame.payload)
			case terminalrelay.FrameStdinEOF:
				closeInput()
			case terminalrelay.FrameResize:
				if rows, cols, err := terminalrelay.WindowSize(frame.payload); err == nil {
					resize(rows, cols)
				}
			case terminalrelay.FrameInterrupt:
				_ = syscall.Kill(group, syscall.SIGINT)
			}
		case <-gone:
			gone = nil
			stop()
		case <-done:
			done = nil
			stop()
		}
	}
	// Output written just before exit is still in the pipe or pty.
	copied := make(chan struct{})
	go func() { copies.Wait(); close(copied) }()
	select {
	case <-copied:
	case <-time.After(2 * time.Second):
	}
	code := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(waitErr, &exitErr) {
			return 0, waitErr
		}
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			code = 128 + int(status.Signal())
		} else {
			code = exitErr.ExitCode()
		}
	}
	_ = session.frames.Exit(code)
	if ctx.Err() != nil {
		return code, ctx.Err()
	}
	return code, nil
}
