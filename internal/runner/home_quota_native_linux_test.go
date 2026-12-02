//go:build linux

package runner

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
)

// homeQuotaFixture returns the mount point of a private, marked, loop-mounted
// Btrfs image. Turning quotas on or off affects a whole filesystem, so this
// test refuses anything that is not that exact private loop mount.
func homeQuotaFixture(t *testing.T) string {
	t.Helper()
	base := os.Getenv("ANAS_HOME_QUOTA_FIXTURE")
	if base == "" {
		t.Skip("private loop-mounted Btrfs fixture not provided")
	}
	if !regexp.MustCompile(`^/tmp/anas-home-quota-[A-Za-z0-9]{6}$`).MatchString(base) || os.Geteuid() != 0 {
		t.Fatal("invalid isolated fixture")
	}
	if marker, err := os.ReadFile(filepath.Join(base, "fixture")); err != nil || string(marker) != "anas private home quota fixture v1\n" {
		t.Fatal("missing isolated fixture marker")
	}
	mnt := filepath.Join(base, "mnt")
	mounts, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	defer mounts.Close()
	loop := false
	scanner := bufio.NewScanner(mounts)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		for i, f := range fields {
			if f == "-" && len(fields) > i+2 && fields[4] == mnt && fields[i+1] == "btrfs" && strings.HasPrefix(fields[i+2], "/dev/loop") {
				loop = true
			}
		}
	}
	if scanner.Err() != nil || !loop {
		t.Fatal("fixture is not a private loop-mounted Btrfs image")
	}
	return mnt
}

func btrfsCLI(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("/usr/bin/btrfs", args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatal("btrfs", args, err, string(raw))
	}
}

func openDir(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func waitQuotaReady(t *testing.T, dir *os.File) runtimequota.QuotaState {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		state, err := runtimequota.QuotaStatus(dir)
		if err != nil {
			t.Fatal(err)
		}
		if state.Enabled && !state.Rescanning && !state.Inconsistent {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatal("quota rescan did not finish", state)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func fillUntilQuota(t *testing.T, path string, max int64) error {
	t.Helper()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	block := make([]byte, 128<<10)
	for i := range block {
		block[i] = byte(i * 7)
	}
	var written int64
	for written < max {
		n, err := file.Write(block)
		written += int64(n)
		if err != nil {
			return err
		}
	}
	return file.Sync()
}

// TEST_CASES: FILEACCESS-T-033
func TestHomeQuotaToggleLimitAndNestedBackupNative(t *testing.T) {
	mnt := homeQuotaFixture(t)
	ctx := context.Background()
	ws := filepath.Join(mnt, "ws")
	user := userDataDir(ws)
	if err := os.MkdirAll(ws, 0755); err != nil {
		t.Fatal(err)
	}
	btrfsCLI(t, "subvolume", "create", user)
	if err := os.MkdirAll(filepath.Join(user, "samba_fs", "Home"), 0755); err != nil {
		t.Fatal(err)
	}
	// The same unprivileged helper samba_fs uses for each new Home and Share.
	homes := openDir(t, filepath.Join(user, "samba_fs", "Home"))
	for _, name := range []string{"alice", "bob"} {
		if err := runtimequota.CreatePlainSubvolume(homes, name); err != nil {
			t.Fatal("Home subvolume", name, err)
		}
	}
	if err := runtimequota.CreatePlainSubvolume(openDir(t, filepath.Join(user, "samba_fs")), "Share"); err != nil {
		t.Fatal("Share subvolume", err)
	}
	alice := filepath.Join(user, "samba_fs", "Home", "alice")
	if err := os.WriteFile(filepath.Join(alice, "note.txt"), []byte("alice home"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(user, "samba_fs", "Share", "shared.txt"), []byte("shared"), 0644); err != nil {
		t.Fatal(err)
	}

	// Usage limits off, then on (the administrator switch).
	root := openDir(t, mnt)
	// Some mkfs versions turn quotas on; start from the "off" switch position.
	if state, err := runtimequota.QuotaStatus(root); err != nil || !state.Btrfs {
		t.Fatal("fixture quota state", state, err)
	} else if state.Enabled {
		if err := runtimequota.SetQuota(root, false); err != nil {
			t.Fatal("initial quota disable", err)
		}
	}
	if state, err := runtimequota.QuotaStatus(root); err != nil || state.Enabled {
		t.Fatal("quotas still on", state, err)
	}
	if err := runtimequota.SetQuota(root, true); err != nil {
		t.Fatal("quota enable", err)
	}
	waitQuotaReady(t, root)
	home := openDir(t, alice)
	if _, err := runtimequota.SetLimit(home, 8<<20); err != nil {
		t.Fatal("Home limit", err)
	}
	err := fillUntilQuota(t, filepath.Join(alice, "big.bin"), 16<<20)
	if !errors.Is(err, unix.EDQUOT) {
		t.Fatal("kernel did not stop writes at the Home limit", err)
	}
	usage, err := runtimequota.Inspect(home)
	if err != nil || !usage.HasLimit || usage.LimitBytes != 8<<20 || usage.ReferencedBytes == 0 {
		t.Fatal("Home usage readback", usage, err)
	}
	if _, err := runtimequota.SetLimit(home, 1<<20); !errors.Is(err, runtimequota.ErrLimit) {
		t.Fatal("limit below usage accepted", err)
	}
	if err := os.Remove(filepath.Join(alice, "big.bin")); err != nil {
		t.Fatal(err)
	}

	// Off is quota disable: limits disappear; on again needs them rewritten.
	if err := runtimequota.SetQuota(root, false); err != nil {
		t.Fatal("quota disable", err)
	}
	if state, err := runtimequota.QuotaStatus(root); err != nil || state.Enabled {
		t.Fatal("quota still on", state, err)
	}
	if off, err := runtimequota.Inspect(home); err != nil || off.Backend != "none" {
		t.Fatal("limit reported while quotas are off", off, err)
	}
	if err := fillUntilQuota(t, filepath.Join(alice, "free.bin"), 12<<20); err != nil {
		t.Fatal("write blocked after quotas were turned off", err)
	}
	if err := os.Remove(filepath.Join(alice, "free.bin")); err != nil {
		t.Fatal(err)
	}
	if err := runtimequota.SetQuota(root, true); err != nil {
		t.Fatal("quota re-enable", err)
	}
	waitQuotaReady(t, root)
	if again, err := runtimequota.Inspect(home); err != nil || again.HasLimit {
		t.Fatal("old limit survived quota disable", again, err)
	}
	if _, err := runtimequota.SetLimit(home, 8<<20); err != nil {
		t.Fatal("recorded limit could not be written again", err)
	}

	// Snapshot capture finds every nested subvolume and restore recreates them.
	volumes, err := snapshotVolumes(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, v := range volumes {
		paths[v.Path] = true
	}
	for _, want := range []string{"samba_fs/Home/alice", "samba_fs/Home/bob", "samba_fs/Share"} {
		if !paths[want] {
			t.Fatal("nested subvolume not discovered", want, volumes)
		}
	}
	if err := checkSnapshotUserDataCoverageWithVolumes(ctx, user, readMounts(), volumes); err != nil {
		t.Fatal("coverage check refused discovered subvolumes", err)
	}
	source := filepath.Join(mnt, "snapshot")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	btrfsCLI(t, "subvolume", "snapshot", "-r", user, snapshotUserDataPath(source))
	captured, err := captureUserVolumes(snapshotOptions{ctx: ctx}, source, user, volumes)
	if err != nil {
		t.Fatal("capture", err)
	}
	if err := verifyCapturedUserVolumes(ctx, source, captured); err != nil {
		t.Fatal("captured volumes", err)
	}
	if err := os.WriteFile(filepath.Join(alice, "note.txt"), []byte("changed after snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := restoreUserVolumes(source, ws, user, captured); err != nil {
		t.Fatal("restore", err)
	}
	body, err := os.ReadFile(filepath.Join(alice, "note.txt"))
	if err != nil || string(body) != "alice home" {
		t.Fatal("restored Home content", string(body), err)
	}
	for _, rel := range []string{"samba_fs/Home/alice", "samba_fs/Home/bob", "samba_fs/Share"} {
		info, err := os.Stat(filepath.Join(user, filepath.FromSlash(rel)))
		if err != nil || info.Sys().(*syscall.Stat_t).Ino != btrfsSubvolumeRootInode {
			t.Fatal("restored path is not a subvolume", rel, err)
		}
	}
	// A restored Home is a new subvolume. Core writes the recorded limit
	// again on read; writing it here must succeed whatever the snapshot kept.
	restored := openDir(t, alice)
	waitQuotaReady(t, root)
	if _, err := runtimequota.SetLimit(restored, 8<<20); err != nil {
		t.Fatal("limit on restored Home", err)
	}
	if after, err := runtimequota.Inspect(restored); err != nil || !after.HasLimit || after.LimitBytes != 8<<20 {
		t.Fatal("restored Home limit readback", after, err)
	}
	// The old userdata and all its nested subvolumes are removed, so a later
	// restore is not blocked by a leftover copy.
	if _, err := os.Lstat(user + ".restoring-previous-volumes"); !os.IsNotExist(err) {
		t.Fatal("old userdata copy left behind", err)
	}
	t.Log("Home/Share subvolumes, quota on/off, EDQUOT at the limit, limits dropped by disable and rewritten, nested capture and restore verified")
}
