//go:build linux

package hostaction

// TEST_CASES: GPD-T-026
import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeScopeDistinguishesSealedArtifactAndMutableState(t *testing.T) {
	for _, expected := range []os.FileMode{0400, 0600} {
		for _, mode := range []os.FileMode{0000, 0200, 0400, 0440, 0444, 0500, 0600, 0640, 0644, 0700, 0777} {
			t.Run(expected.String()+"/"+mode.String(), func(t *testing.T) {
				dir := t.TempDir()
				path := filepath.Join(dir, "input")
				want := []byte("private-fixed-content")
				if err := os.WriteFile(path, want, 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(path, mode); err != nil {
					t.Fatal(err)
				}
				root, err := os.OpenRoot(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				s := runtimeScope{root: root, uid: uint32(os.Getuid())}
				got, err := s.read("input", 128, expected)
				if (err == nil) != (mode == expected) || err == nil && !bytes.Equal(got, want) {
					t.Fatalf("mode=%v expected=%v accepted=%v", mode, expected, err == nil)
				}
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != mode {
					t.Fatal("reader changed file mode", err)
				}
			})
		}
	}
}

func TestRuntimeSealedReadRetainsObjectAndOwnerGuards(t *testing.T) {
	for _, mode := range []string{"symlink", "hardlink", "foreign-owner", "oversize", "directory", "invalid-policy"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			original := filepath.Join(dir, "original")
			if err := os.WriteFile(original, []byte("private-fixed-content"), 0400); err != nil {
				t.Fatal(err)
			}
			path := "original"
			uid, limit, permission := uint32(os.Getuid()), int64(128), os.FileMode(0400)
			switch mode {
			case "symlink":
				path = "alias"
				if err := os.Symlink("original", filepath.Join(dir, path)); err != nil {
					t.Fatal(err)
				}
			case "hardlink":
				if err := os.Link(original, filepath.Join(dir, "alias")); err != nil {
					t.Fatal(err)
				}
			case "foreign-owner":
				uid++
			case "oversize":
				limit = 1
			case "directory":
				path = "."
			case "invalid-policy":
				permission = 0444
			}
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			s := runtimeScope{root: root, uid: uid}
			if _, err := s.read(path, limit, permission); err == nil {
				t.Fatal("unsafe sealed input accepted", mode)
			}
		})
	}
}
