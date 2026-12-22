package runner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPublishRegisteredTreeNoReplace(t *testing.T) {
	root := t.TempDir()
	stage, target := filepath.Join(root, ".anas-restore-data"), filepath.Join(root, "data")
	for _, p := range []string{stage, target} {
		if err := os.Mkdir(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	original, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if err = publishRegisteredTree(stage, target); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing target: %v", err)
	}
	after, err := os.Stat(target)
	if err != nil || !os.SameFile(original, after) {
		t.Fatal("target replaced", err)
	}
	if err = publishRegisteredTree(stage, filepath.Join(root, "fresh")); err != nil {
		t.Fatal(err)
	}
}
