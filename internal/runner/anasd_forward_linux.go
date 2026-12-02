package runner

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/hostsetup"
	"github.com/anas-project/ANAS/internal/terminalrelay"
	"golang.org/x/sys/unix"
)

// anasdInstalled reports whether this host runs anasd; tests replace it.
var anasdInstalled = func() bool { _, err := os.Stat(hostsetup.AnasdUnit); return err == nil }

// forwardToAnasd sends a command to anasd when this host has one
// (docs/architecture/cli-via-anasd.md). It reports whether it handled the
// command; otherwise the caller runs it here.
func forwardToAnasd(args []string) (bool, error) {
	if len(args) == 0 || !terminalrelay.IsForwarded(args[0]) || os.Getenv("ANAS_TERMINAL_RELAY") == "1" {
		return false, nil
	}
	conn, err := net.DialTimeout("unix", anasdSocket, 5*time.Second)
	if err != nil {
		if errors.Is(err, syscall.EACCES) {
			return true, anasdForbidden()
		}
		return directWithoutAnasd()
	}
	defer conn.Close()
	return relayCommand(conn, args)
}

// directWithoutAnasd is the fallback when anasd does not answer
// (TERMINAL-R-016 to R-018).
func directWithoutAnasd() (bool, error) {
	if !anasdInstalled() {
		return false, nil
	}
	if os.Geteuid() == 0 {
		fmt.Fprintln(os.Stderr, "anas: anasd is not answering; running the command directly as root")
		return false, nil
	}
	return true, preconditionErrorf("anasd_unavailable",
		"anasd is installed but not answering on %s, and running directly would leave files owned by you in a workspace anasd also writes; start it with `sudo systemctl start anasd`, or run the command with sudo", anasdSocket)
}

func relayCommand(conn net.Conn, args []string) (bool, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return true, failuref("cwd_unavailable", "determine current directory: %v", err)
	}
	tty := isTerminal(os.Stdin.Fd()) && isTerminal(os.Stdout.Fd())
	request := terminalrelay.Request{Schema: terminalrelay.RequestSchema, Argv: args, Cwd: cwd, TTY: tty, Env: map[string]string{}}
	for _, entry := range os.Environ() {
		name, value, _ := bytes.Cut([]byte(entry), []byte("="))
		if terminalrelay.AllowedEnv(string(name)) {
			request.Env[string(name)] = string(value)
		}
	}
	if tty {
		if size, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ); err == nil {
			request.Rows, request.Cols = size.Row, size.Col
		}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return true, err
	}
	httpRequest, _ := http.NewRequest(http.MethodPost, "http://"+terminalSocketHost+terminalrelay.Path, bytes.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/json")
	if err := httpRequest.Write(conn); err != nil {
		return directWithoutAnasd()
	}
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, httpRequest)
	if err != nil {
		return directWithoutAnasd()
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		defer response.Body.Close()
		var problem struct{ Code, Detail string }
		_ = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&problem)
		switch problem.Code {
		case "workspace_not_registered":
			return false, nil // anasd does not write there; run as the caller
		case "local_peer_forbidden":
			return true, anasdForbidden()
		case "":
			problem.Code, problem.Detail = "anasd_request_failed", response.Status
		}
		return true, preconditionErrorf(problem.Code, "anasd refused the command: %s", problem.Detail)
	}
	return true, streamCommand(conn, reader, tty)
}

// terminalSocketHost matches httpapi.LocalSocketHost.
const terminalSocketHost = "anasd"

func streamCommand(conn net.Conn, reader *bufio.Reader, tty bool) error {
	frames := terminalrelay.NewFrameWriter(conn)
	signals := make(chan os.Signal, 4)
	if tty {
		restore, err := makeRaw(int(os.Stdin.Fd()))
		if err == nil {
			defer restore()
		}
		signal.Notify(signals, syscall.SIGWINCH)
	} else {
		signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	}
	defer signal.Stop(signals)
	go func() {
		for sig := range signals {
			if sig == syscall.SIGWINCH {
				if size, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ); err == nil {
					_ = frames.Resize(size.Row, size.Col)
				}
				continue
			}
			_ = frames.Write(terminalrelay.FrameInterrupt, nil)
		}
	}()
	go func() {
		buffer := make([]byte, 32<<10)
		for {
			n, err := os.Stdin.Read(buffer)
			if n > 0 && frames.Write(terminalrelay.FrameStdin, buffer[:n]) != nil {
				return
			}
			if err != nil {
				_ = frames.Write(terminalrelay.FrameStdinEOF, nil)
				return
			}
		}
	}()
	for {
		kind, payload, err := terminalrelay.ReadFrame(reader)
		if err != nil {
			return failuref("anasd_disconnected", "anasd closed the connection before the command finished")
		}
		switch kind {
		case terminalrelay.FrameStdout:
			_, _ = os.Stdout.Write(payload)
		case terminalrelay.FrameStderr:
			_, _ = os.Stderr.Write(payload)
		case terminalrelay.FrameExit:
			code, err := terminalrelay.ExitCode(payload)
			if err != nil {
				return failuref("anasd_disconnected", "%v", err)
			}
			if code == 0 {
				return nil
			}
			// The command printed its own error or JSON document already.
			return &CLIError{Code: "forwarded", Exit: code, Reported: true}
		}
	}
}

// makeRaw passes every key to the remote terminal, including Ctrl-C, which
// the command's own terminal turns into SIGINT.
func makeRaw(fd int) (func(), error) {
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return nil, err
	}
	raw := *old
	raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	raw.Oflag &^= unix.OPOST
	raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Cflag &^= unix.CSIZE | unix.PARENB
	raw.Cflag |= unix.CS8
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 1, 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &raw); err != nil {
		return nil, err
	}
	return func() { _ = unix.IoctlSetTermios(fd, unix.TCSETS, old) }, nil
}
