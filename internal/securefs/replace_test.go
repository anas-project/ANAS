package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceFilePreservesPrivateModeAndRejectsAliasedDestination(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := ReplaceFile(dir, "state.json", []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceFile(dir, "state.json", []byte("second")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "state.json")
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private file mode changed")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "second" {
		t.Fatal("replacement not visible")
	}
	os.Remove(path)
	outside := filepath.Join(t.TempDir(), "untouched")
	os.WriteFile(outside, []byte("outside"), 0600)
	os.Symlink(outside, path)
	if err := ReplaceFile(dir, "state.json", []byte("bad")); err == nil {
		t.Fatal("symlink destination accepted")
	}
	if b, _ := os.ReadFile(outside); string(b) != "outside" {
		t.Fatal("outside file changed")
	}
	if err := ReplaceFile(dir, "../outside", nil); err == nil {
		t.Fatal("parent destination accepted")
	}
}
