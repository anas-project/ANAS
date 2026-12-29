package compose

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TEST_CASES: TEMP-T-003

func TestTemporaryMountEnvironmentDoesNotInheritOtherModules(t *testing.T) {
	c := CLI{endpoint: freezeEndpoint([]string{"HOME=/home/operator"})}
	actual := strings.Join(c.Environment([]string{"ANAS_TEMP_OTHER=/private/other", "ANAS_TEMP_DOCUMENTS=/stale"}, map[string]string{"ANAS_TEMP_DOCUMENTS": "/owned/documents"}), "\n")
	if strings.Contains(actual, "ANAS_TEMP_OTHER=") || strings.Contains(actual, "/stale") || !strings.Contains(actual, "ANAS_TEMP_DOCUMENTS=/owned/documents") {
		t.Fatalf("inherited another module's temporary mount: %s", actual)
	}
}

// Service calls hand over one complete environment. A dropped mount source
// makes Compose bind the project directory instead of the registered one.
func TestContextCommandsKeepTheModuleTemporaryMount(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "compose.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s' \"$ANAS_TEMP_DOCUMENTS $DOCKER_HOST\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	c := CLI{Bin: []string{script}, endpoint: freezeEndpoint([]string{"DOCKER_HOST=unix:///run/docker.sock"})}
	environment := []string{"PATH=" + os.Getenv("PATH"), "DOCKER_HOST=tcp://wrong", "ANAS_TEMP_DOCUMENTS=/owned/documents"}
	const want = "/owned/documents unix:///run/docker.sock"
	var run, input bytes.Buffer
	if err := c.RunFileContext(t.Context(), dir, "anas_demo", "", environment, &run, io.Discard, "up"); err != nil || run.String() != want {
		t.Fatalf("run: %q, %v", run.String(), err)
	}
	if err := c.RunFileInputContext(t.Context(), dir, "anas_demo", "-", environment, nil, &input, "up"); err != nil || input.String() != want {
		t.Fatalf("run with input: %q, %v", input.String(), err)
	}
	if out, err := c.OutputFileContext(t.Context(), dir, "anas_demo", "", environment, true, "config"); err != nil || out != want {
		t.Fatalf("output: %q, %v", out, err)
	}
}

func TestEndpointSelectionIsFrozenAndRejectsDeploymentOverrides(t *testing.T) {
	for _, base := range [][]string{{"HOME=/home/operator"}, {"HOME=/home/operator", "DOCKER_HOST=ssh://host"}, {"DOCKER_CONTEXT=rootless", "DOCKER_CONFIG=/private/config"}} {
		c := CLI{endpoint: freezeEndpoint(base)}
		actual := c.Environment([]string{"DOCKER_HOST=tcp://wrong", "HOME=/wrong", "MODULE_KEY=old"}, map[string]string{"DOCKER_HOST": "tcp://attacker", "DOCKER_CONTEXT": "attacker", "DOCKER_CONFIG": "/attacker", "MODULE_KEY": "new"})
		expected := c.Environment(base, map[string]string{"MODULE_KEY": "new"})
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("changed endpoint: %v != %v", actual, expected)
		}
		if !strings.Contains(strings.Join(actual, "\n"), "MODULE_KEY=new") {
			t.Fatal("lost business value")
		}
	}
}
