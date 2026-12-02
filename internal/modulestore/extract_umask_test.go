//go:build unix

package modulestore

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// anasd runs with UMask=0077; extracted Module files must keep the archive's
// permission bits because the content digest covers them.
func TestExtractBundleKeepsModesUnderARestrictiveUmask(t *testing.T) {
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	for _, f := range []struct {
		name string
		mode int64
		dir  bool
	}{{"hooks", 0755, true}, {"module.yml", 0644, false}, {"hooks/run", 0755, false}} {
		header := &tar.Header{Name: f.name, Mode: f.mode, Typeflag: tar.TypeReg, Size: 1}
		if f.dir {
			header = &tar.Header{Name: f.name + "/", Mode: f.mode, Typeflag: tar.TypeDir}
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if !f.dir {
			tw.Write([]byte("x"))
		}
	}
	tw.Close()
	gz.Close()

	old := syscall.Umask(0077)
	defer syscall.Umask(old)
	root := t.TempDir()
	if err := extractBundle(archive.Bytes(), root); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]os.FileMode{"hooks": 0755, "module.yml": 0644, "hooks/run": 0755} {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Fatalf("%s mode = %o, want %o", name, info.Mode().Perm(), want)
		}
	}
}
