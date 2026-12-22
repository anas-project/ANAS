package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/userinstance"
)

func TestUserInstanceDeletePrivateData(t *testing.T) {
	w := t.TempDir()
	id := "u-" + strings.Repeat("1", 32)
	other := "u-" + strings.Repeat("2", 32)
	tokenDir := filepath.Join(dataDir(w), ".user-instances", "gopeed", "tokens")
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, v := range []string{id, other} {
		for _, dir := range instanceRoots(w, "gopeed", v) {
			write(filepath.Join(dir, "nested", "state"))
		}
	}
	downloads := filepath.Join(dataDir(w), "Downloads", "keep")
	write(downloads)
	write(filepath.Join(tokenDir, other+".json"))
	token := filepath.Join(tokenDir, id+".json")
	if err := os.Symlink(downloads, token); err != nil {
		t.Fatal(err)
	}
	remove := func() error { return removePrivateInstance(w, "gopeed", id) }
	if remove() == nil {
		t.Fatal("accepted linked token")
	}
	roots := instanceRoots(w, "gopeed", id)
	if _, err := os.Stat(roots[0]); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(token); err != nil {
		t.Fatal(err)
	}
	if _, err := userinstance.EnsureToken(tokenDir, "gopeed", "11111111-1111-1111-1111-111111111111", id); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := remove(); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range append(roots[:], token) {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	for _, path := range []string{downloads, filepath.Join(tokenDir, other+".json"), filepath.Join(instanceRoots(w, "gopeed", other)[0], "nested", "state")} {
		if b, err := os.ReadFile(path); err != nil || string(b) != "keep" {
			t.Fatal(path, err)
		}
	}
}
