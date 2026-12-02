// TEST_CASES: MAILMOD-T-015
package dms

import (
	"errors"
	"strings"
	"testing"
)

func TestNativePostfixVersionAbsoluteCommandWarning(t *testing.T) {
	stdout := []byte(nativePostfixGrammarVersion + "\n")
	if version, err := nativeVersionFromOutput(stdout, []byte(nativePostconfAbsoluteVersionWarning), nil); err != nil || version != nativePostfixGrammarVersion {
		t.Fatalf("observed absolute command warning rejected: %q %v", version, err)
	}
	for _, warning := range []string{
		"/other/" + nativePostconfVersionWarning,
		nativePostconfAbsoluteVersionWarning + "postconf: warning: other\n",
		strings.Replace(nativePostconfAbsoluteVersionWarning, "11332", "11333", 1),
	} {
		if _, err := nativeVersionFromOutput(stdout, []byte(warning), nil); err == nil {
			t.Fatalf("unreviewed warning accepted: %q", warning)
		}
	}
}

// Controlled command outputs test only stream separation and strict parsing.
// This does not execute postconf or establish an installed runtime version.
func TestNativePostfixVersionSeparatedOutput(t *testing.T) {
	for _, mode := range []string{"clean", "known-warning", "unknown-stderr", "mixed-streams", "different-release", "extra-stdout", "failed-command"} {
		t.Run(mode, func(t *testing.T) {
			stdout, stderr := []byte(nativePostfixGrammarVersion+"\n"), []byte(nil)
			var runError error
			switch mode {
			case "known-warning":
				stderr = []byte(nativePostconfVersionWarning)
			case "unknown-stderr":
				stderr = []byte("postconf: warning: unknown configuration\n")
			case "mixed-streams":
				stdout = append([]byte(nativePostconfVersionWarning), stdout...)
			case "different-release":
				stdout = []byte("3.10.0\n")
			case "extra-stdout":
				stdout = append(stdout, []byte("additional output\n")...)
			case "failed-command":
				runError = errors.New("original command failed")
			}
			version, err := nativeVersionFromOutput(stdout, stderr, runError)
			if mode == "clean" || mode == "known-warning" {
				if err != nil || version != nativePostfixGrammarVersion {
					t.Fatal("exact stdout rejected", err)
				}
			} else if err == nil || version != "" {
				t.Fatal("unreviewed output promoted", mode)
			}
		})
	}
	var bounded nativeVersionCapture
	if _, err := bounded.Write(make([]byte, 4097)); err == nil || len(bounded.body) != 0 {
		t.Fatal("unbounded diagnostic accepted")
	}
}
