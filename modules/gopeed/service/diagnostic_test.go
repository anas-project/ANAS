package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
)

// TEST_CASES: GPD-T-006
func TestStartupDiagnosticHasOnlyFixedStage(t *testing.T) {
	command := exec.Command(os.Args[0], "-test.run=^TestStartupDiagnosticChild$")
	command.Env = append(os.Environ(), "ANAS_GOPEED_DIAGNOSTIC_TEST=1")
	body, err := command.CombinedOutput()
	if err != nil || !bytes.Contains(body, []byte("Gopeed service unavailable: stage=configuration\n")) || bytes.Contains(body, []byte("PRIVATE_CONFIGURATION_SENTINEL")) {
		t.Fatal("unsafe or absent startup diagnostic")
	}
}
func TestStartupDiagnosticChild(t *testing.T) {
	if os.Getenv("ANAS_GOPEED_DIAGNOSTIC_TEST") != "1" {
		return
	}
	if run(context.Background(), []string{"PRIVATE_CONFIGURATION_SENTINEL", "extra"}) == nil {
		t.Fatal("invalid arguments accepted")
	}
}
