package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUserDataCoverageRejectsMissingInventoryMountsAndEscapingLinks(t *testing.T) {
	for _, mode := range []string{"ordinary", "internal link", "external link", "broken link", "nested mount", "prefix sibling mount", "empty inventory", "unrelated inventory", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			root, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(root, "file")
			if err := os.WriteFile(file, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			mounts := []mountEntry{{MountPoint: "/"}}
			ctx := context.Background()
			wantError := false
			switch mode {
			case "internal link":
				if err := os.Symlink("file", filepath.Join(root, "link")); err != nil {
					t.Fatal(err)
				}
			case "external link":
				if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err != nil {
					t.Fatal(err)
				}
				wantError = true
			case "broken link":
				if err := os.Symlink("missing", filepath.Join(root, "link")); err != nil {
					t.Fatal(err)
				}
				wantError = true
			case "nested mount":
				mounts = append(mounts, mountEntry{MountPoint: filepath.Join(root, "private", "nested")})
				wantError = true
			case "prefix sibling mount":
				mounts = append(mounts, mountEntry{MountPoint: root + "-elsewhere"})
			case "empty inventory":
				mounts = nil
				wantError = true
			case "unrelated inventory":
				mounts = []mountEntry{{MountPoint: root + "-other"}}
				wantError = true
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				wantError = true
			}
			err = checkSnapshotUserDataCoverage(ctx, root, mounts)
			if (err != nil) != wantError {
				t.Fatalf("coverage err=%v wantError=%v", err, wantError)
			}
			if mode == "canceled" && !errors.Is(err, context.Canceled) {
				t.Fatal("cancellation lost", err)
			}
		})
	}
}

func TestSnapshotUserDataCoverageFailurePrecedesCaptureAndExclusionStillWorks(t *testing.T) {
	fakeBtrfs(t)
	workspace, _ := newSnapshotWorkspace(t)
	if err := os.MkdirAll(userDataDir(workspace), 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := errors.New("nested Btrfs downloads subvolume")
	checks := 0
	snapshotUserDataCoverageCheck = func(context.Context, string) error { checks++; return sentinel }
	command := btrfsCommand
	captures := 0
	btrfsCommand = func(args ...string) error {
		if len(args) > 1 && args[1] == "snapshot" {
			captures++
		}
		return command(args...)
	}
	_, err := createSnapshot(workspace, snapshotOptions{includeUserData: true})
	failure, ok := err.(*CLIError)
	if !ok || failure.Code != "userdata_snapshot_coverage_incomplete" || checks != 1 || captures != 0 {
		t.Fatalf("incomplete capture accepted or too late: %v checks=%d captures=%d", err, checks, captures)
	}
	meta, err := createSnapshot(workspace, snapshotOptions{kind: snapshotKindManual, reason: snapshotReasonManual})
	if err != nil || meta.capturedTree(snapshotTreeUserData) || checks != 1 || captures != 1 {
		t.Fatalf("deployment-only snapshot changed: meta=%+v err=%v", meta, err)
	}
}

func TestSnapshotUserDataCoveragePreservesCancellation(t *testing.T) {
	fakeBtrfs(t)
	workspace, _ := newSnapshotWorkspace(t)
	if err := os.MkdirAll(userDataDir(workspace), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	snapshotUserDataCoverageCheck = func(ctx context.Context, _ string) error { return ctx.Err() }
	_, err := createSnapshot(workspace, snapshotOptions{includeUserData: true, ctx: ctx})
	if !errors.Is(err, context.Canceled) {
		t.Fatal("snapshot changed cancellation into failure", err)
	}
}
