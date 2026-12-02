package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func withoutAnasdSocket(t *testing.T, installed bool) {
	t.Helper()
	oldSocket, oldInstalled := anasdSocket, anasdInstalled
	anasdSocket = filepath.Join(t.TempDir(), "missing.sock")
	anasdInstalled = func() bool { return installed }
	t.Cleanup(func() { anasdSocket, anasdInstalled = oldSocket, oldInstalled })
}

// TERMINAL-R-007: local commands never leave this process.
func TestLocalCommandsAreNotForwarded(t *testing.T) {
	withoutAnasdSocket(t, true)
	for _, command := range []string{"init", "console", "host", "doctor", "version", "help"} {
		if forwarded, err := forwardToAnasd([]string{command}); forwarded || err != nil {
			t.Fatalf("%s: forwarded %v err %v", command, forwarded, err)
		}
	}
}

// TERMINAL-R-016 to R-018: what happens when anasd does not answer.
func TestWithoutAnasdTheCommandRunsDirectlyOnlyWhenSafe(t *testing.T) {
	withoutAnasdSocket(t, false)
	if forwarded, err := forwardToAnasd([]string{"status"}); forwarded || err != nil {
		t.Fatalf("CLI-only host: forwarded %v err %v", forwarded, err)
	}
	withoutAnasdSocket(t, true)
	forwarded, err := forwardToAnasd([]string{"status"})
	if os.Geteuid() == 0 {
		if forwarded || err != nil {
			t.Fatalf("root: forwarded %v err %v", forwarded, err)
		}
		return
	}
	if !forwarded || err == nil || ExitCode(err) != exitPrecondition {
		t.Fatalf("non-root with anasd installed: forwarded %v err %v", forwarded, err)
	}
	t.Setenv("ANAS_TERMINAL_RELAY", "1")
	if forwarded, err := forwardToAnasd([]string{"status"}); forwarded || err != nil {
		t.Fatalf("inside anasd: forwarded %v err %v", forwarded, err)
	}
}
