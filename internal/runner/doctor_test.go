package runner

import (
	"os"
	"testing"
)

func TestColorFollowsNoColorAndTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	if colorEnabled(os.Stderr) || styledLabel(os.Stderr, levelWarning) != "warning:" {
		t.Fatal("NO_COLOR must disable colour")
	}
	t.Setenv("NO_COLOR", "")
	file, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if colorEnabled(file) || emphasize(file, "x") != "x" {
		t.Fatal("a regular file is not a terminal")
	}
}
