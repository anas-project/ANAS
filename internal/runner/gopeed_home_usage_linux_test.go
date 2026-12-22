//go:build linux

// TEST_CASES: GPD-T-037
package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"github.com/anas-project/ANAS/internal/userinstance"
)

func gopeedHomeFixture() bool { return os.Getenv("ANAS_RELEASE_HOME") == "1" }

// Called only after the PID 1, private Docker, kernel marker and new workspace
// checks. The image is an empty, checksum-verified file in the disposable VM.
func mountGopeedVolume(t *testing.T, root string) {
	t.Helper()
	image := "/inputs/home.btrfs"
	if root == dockerFileFixture+"/empty-restore" {
		image = "/inputs/restore.btrfs"
	} else if root != dockerFileFixture+"/workspace/userdata" {
		t.Fatal("invalid fixture path")
	}
	st, err := os.Lstat(image)
	if err != nil || !st.Mode().IsRegular() || st.Size() != 1<<30 || !publicReleaseFixture() || os.Getenv("ANAS_RELEASE_COPY") != "1" {
		t.Fatal("expected fresh Home fixture")
	}

	if out, e := exec.Command("mount", "-t", "btrfs", "-o", "loop,nodev,nosuid,nodiscard", image, root).CombinedOutput(); e != nil {
		t.Fatalf("mount Home fixture: %s %v", out, e)
	}
	t.Cleanup(func() {
		if e := exec.Command("umount", root).Run(); e != nil {
			t.Error("unmount Home fixture", e)
		}
	})
	dir, e := os.Open(root)
	if e != nil {
		t.Fatal(e)
	}
	defer dir.Close()
	if e := runtimequota.SetQuota(dir, true); e != nil {
		t.Fatal(e)
	}
	waitQuotaReady(t, dir)
}

func gopeedShareLimit(t *testing.T, workspace string, set bool) {
	t.Helper()
	dir, e := os.Open(filepath.Join(workspace, gopeedFixtureData(), "CollectiveDownloads"))
	if e != nil {
		t.Fatal(e)
	}
	defer dir.Close()
	const limit = 192 << 20
	if set {
		if _, e := runtimequota.SetLimit(dir, limit); e != nil {
			t.Fatal("set Share limit", e)
		}
	}
	v, e := runtimequota.VerifyLimit(dir, limit)
	if e != nil || v.ReferencedBytes == 0 {
		t.Fatal("Share limit unavailable", e)
	}
	t.Logf("SHARE_QGROUP used=%d limit=%d", v.ReferencedBytes, v.LimitBytes)
}

func gopeedHomeReading(t *testing.T, workspace string, i int, set bool) userinstance.HomeUsage {
	t.Helper()
	dir, e := os.Open(filepath.Join(workspace, gopeedFixtureData(), "Home", []string{"alice", "bob"}[i]))
	if e != nil {
		t.Fatal(e)
	}
	defer dir.Close()
	limit := int64(256+i*64) << 20
	if set {
		if _, e := runtimequota.SetLimit(dir, limit); e != nil {
			t.Fatal(e)
		}
	}
	v, e := runtimequota.Inspect(dir)
	if e != nil || !v.UsageKnown || !v.HasLimit || v.LimitBytes != uint64(limit) || v.ReferencedBytes == 0 {
		t.Fatal("invalid Home fixture accounting", v, e)
	}
	t.Logf("HOME_QGROUP owner=%d used=%d limit=%d", i, v.ReferencedBytes, v.LimitBytes)
	return userinstance.HomeUsage{Known: true, UsedBytes: v.ReferencedBytes, HasLimit: true, LimitBytes: v.LimitBytes}
}
