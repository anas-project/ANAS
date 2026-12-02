package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadOnlyNamedFileHasNoWriteAccessAndRejectsLinks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "registry.json")
	if err := os.WriteFile(path, []byte("immutable capture"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := OpenExistingNamedFileReadOnly(path, "registry")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("changed")); err == nil {
		t.Fatal("read-only descriptor could write")
	}
	file.Close()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "immutable capture" {
		t.Fatal(string(data), err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if file, err := OpenExistingNamedFileReadOnly(link, "registry"); err == nil {
		file.Close()
		t.Fatal("symlink accepted")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, link); err != nil {
		t.Fatal(err)
	}
	if file, err := OpenExistingNamedFileReadOnly(path, "registry"); err == nil {
		file.Close()
		t.Fatal("second hard link accepted")
	}
}
