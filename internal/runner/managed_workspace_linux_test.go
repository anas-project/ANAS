//go:build linux

package runner

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TEST_CASES: GPD-T-006
func TestManagedRootReadsOnlyRegisteredControllerState(t *testing.T) {
	marker, _ := os.ReadFile("/run/anas-fileaccess-install/marker")
	if os.Geteuid() != 0 || string(marker) != "ANAS_DISPOSABLE_FILEACCESS_INSTALL_V1\n" {
		t.Skip("new isolated root VM required")
	}
	for _, mode := range []string{"valid", "wrong-owner", "shared-file", "hardlink", "symlink", "parent-link", "parent-shared", "replaced"} {
		t.Run(mode, func(t *testing.T) {
			workspace, err := os.MkdirTemp("/fixture", "registered-owner-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(workspace)
			for _, p := range []string{workspace, filepath.Join(workspace, ".anas"), filepath.Join(workspace, ".anas/state")} {
				if os.MkdirAll(p, 0700) != nil || os.Chown(p, 1000, 1000) != nil {
					t.Fatal("private fixture")
				}
			}
			path := filepath.Join(workspace, ".anas/state/lock")
			if os.WriteFile(path, nil, 0600) != nil || os.Chown(path, 1000, 1000) != nil {
				t.Fatal("lock")
			}
			if mode == "replaced" {
				f, err := openManagedWorkspaceFile(workspace, path)
				if err != nil {
					t.Fatal(err)
				}
				defer f.close()
				os.Rename(path, path+".old")
				os.WriteFile(path, nil, 0600)
				os.Chown(path, 1000, 1000)
				if f.verify() == nil {
					t.Fatal("same-owner replacement accepted")
				}
				return
			}
			switch mode {
			case "wrong-owner":
				os.Chown(path, 1001, 1001)
			case "shared-file":
				os.Chmod(path, 0640)
			case "hardlink":
				os.Link(path, path+".second")
			case "symlink":
				os.Rename(path, path+".old")
				os.Symlink(path+".old", path)
			case "parent-link":
				os.Rename(filepath.Dir(path), filepath.Dir(path)+".old")
				os.Symlink(filepath.Dir(path)+".old", filepath.Dir(path))
			case "parent-shared":
				os.Chmod(filepath.Dir(path), 0770)
			}
			unlock, verify, err := acquireManagedRuntimeLock(t.Context(), workspace)
			if mode != "valid" {
				if err == nil {
					unlock()
					t.Fatal("untrusted metadata accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer unlock()
			if verify() != nil {
				t.Fatal("new lock invalid")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
			defer cancel()
			if again, _, err := acquireManagedRuntimeLock(ctx, workspace); err == nil {
				again()
				t.Fatal("root ignored controller lock")
			}
			var st unix.Stat_t
			if unix.Lstat(path, &st) != nil || st.Uid != 1000 || st.Mode&0777 != 0600 {
				t.Fatal("root changed controller ownership")
			}
		})
	}
}
