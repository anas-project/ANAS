package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/terminalrelay"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

type relayed struct {
	stdout, stderr string
	exit           int
	exited         bool
}

func (b *lockedBuffer) frames(t *testing.T) relayed {
	t.Helper()
	b.mu.Lock()
	reader := bytes.NewReader(b.buf.Bytes())
	b.mu.Unlock()
	var out relayed
	for reader.Len() > 0 {
		kind, payload, err := terminalrelay.ReadFrame(reader)
		if err != nil {
			t.Fatal(err)
		}
		switch kind {
		case terminalrelay.FrameStdout:
			out.stdout += string(payload)
		case terminalrelay.FrameStderr:
			out.stderr += string(payload)
		case terminalrelay.FrameExit:
			out.exit, _ = terminalrelay.ExitCode(payload)
			out.exited = true
		}
	}
	return out
}

func terminalFixture(t *testing.T, script string, tty bool) (*terminalService, *terminalSession, *lockedBuffer) {
	t.Helper()
	dir := t.TempDir()
	executable := filepath.Join(dir, "anas")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	output := &lockedBuffer{}
	session := &terminalSession{
		request:  terminalrelay.Request{Argv: []string{"status"}, TTY: tty, Rows: 24, Cols: 80},
		decision: terminalrelay.Decision{Workspace: terminalrelay.Workspace{ID: "w", Path: dir}, Dir: dir},
		frames:   terminalrelay.NewFrameWriter(output), input: make(chan inputFrame, 16),
		gone: make(chan struct{}), started: make(chan struct{}), finished: make(chan struct{}),
	}
	return &terminalService{executable: executable}, session, output
}

// TERMINAL-R-008: stdout, stderr and the exit status come back separately.
func TestTerminalRelaysOutputAndExitStatus(t *testing.T) {
	service, session, output := terminalFixture(t, `echo "out $1"; echo err >&2; echo "ws=$ANAS_WORKSPACE relay=$ANAS_TERMINAL_RELAY"; exit 3`, false)
	code, err := service.run(context.Background(), session)
	if err != nil || code != 3 {
		t.Fatalf("code %d err %v", code, err)
	}
	got := output.frames(t)
	if got.stdout != "out status\nws="+session.decision.Workspace.Path+" relay=1\n" || got.stderr != "err\n" || !got.exited || got.exit != 3 {
		t.Fatalf("relayed %#v", got)
	}
}

func TestTerminalRelaysInputUntilEOF(t *testing.T) {
	service, session, output := terminalFixture(t, `cat`, false)
	session.input <- inputFrame{terminalrelay.FrameStdin, []byte("hello\n")}
	session.input <- inputFrame{terminalrelay.FrameStdinEOF, nil}
	if code, err := service.run(context.Background(), session); err != nil || code != 0 {
		t.Fatalf("code %d err %v", code, err)
	}
	if got := output.frames(t); got.stdout != "hello\n" {
		t.Fatalf("relayed %#v", got)
	}
}

// TERMINAL-R-010: Ctrl-C and a vanished terminal both stop the command.
func TestTerminalInterruptAndDisconnectStopTheCommand(t *testing.T) {
	service, session, output := terminalFixture(t, `trap 'echo interrupted; exit 130' INT; sleep 30 & wait`, false)
	go func() {
		time.Sleep(300 * time.Millisecond)
		session.input <- inputFrame{terminalrelay.FrameInterrupt, nil}
	}()
	code, err := service.run(context.Background(), session)
	if err != nil || code != 130 || !strings.Contains(output.frames(t).stdout, "interrupted") {
		t.Fatalf("interrupt: code %d err %v %#v", code, err, output.frames(t))
	}

	service, session, _ = terminalFixture(t, `sleep 30`, false)
	go func() { time.Sleep(300 * time.Millisecond); close(session.gone) }()
	started := time.Now()
	code, _ = service.run(context.Background(), session)
	if code != 128+15 || time.Since(started) > 10*time.Second {
		t.Fatalf("disconnect: code %d after %s", code, time.Since(started))
	}
}

// TERMINAL-R-009: with a terminal on the caller's side the command gets one.
func TestTerminalGivesTheCommandAPseudoTerminal(t *testing.T) {
	service, session, output := terminalFixture(t, `test -t 0 && test -t 1 && echo tty; stty size`, true)
	if code, err := service.run(context.Background(), session); err != nil || code != 0 {
		t.Fatalf("code %d err %v %#v", code, err, output.frames(t))
	}
	if got := output.frames(t).stdout; !strings.Contains(got, "tty") || !strings.Contains(got, "24 80") {
		t.Fatalf("pty output %q", got)
	}
}
