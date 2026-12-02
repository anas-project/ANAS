//go:build linux

package fileaccess

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureShareVolumeCreatesOnceAndRejectsUnsafeNames(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"", ".", "..", "Home", "a/b"} {
		if err := EnsureShareVolume(root, name); err == nil {
			t.Fatalf("unsafe name %q accepted", name)
		}
	}
	if err := EnsureShareVolume(root, "共享 Share"); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "共享 Share", "kept")
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureShareVolume(root, "共享 Share"); err != nil {
		t.Fatal("existing directory not accepted", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("existing contents changed", err)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureShareVolume(root, "file"); err == nil {
		t.Fatal("non-directory accepted")
	}
}
