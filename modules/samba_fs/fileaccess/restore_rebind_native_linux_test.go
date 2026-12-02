//go:build linux

package fileaccess

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
)

func rebindFixture(t *testing.T) string {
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
	return filepath.Join(base, "mnt")
}

func rebindBtrfs(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("/usr/bin/btrfs", args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatal("btrfs", args, err, string(raw))
	}
}

func objectOf(t *testing.T, path string) (uint64, uint64) {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		t.Fatal(err)
	}
	return uint64(st.Dev), st.Ino
}

// TEST_CASES: FILEACCESS-T-034
func TestRebindRestoredHomeOwnershipNative(t *testing.T) {
	mnt := rebindFixture(t)
	data, state := filepath.Join(mnt, "rebind", "userdata"), filepath.Join(mnt, "rebind", "state")
	for _, dir := range []string{filepath.Join(mnt, "rebind"), data, state} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(state, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(data, "Home"), 0711); err != nil {
		t.Fatal(err)
	}
	homes, err := os.Open(filepath.Join(data, "Home"))
	if err != nil {
		t.Fatal(err)
	}
	defer homes.Close()
	for _, name := range []string{"alice", "mallory"} {
		if err := runtimequota.CreatePlainSubvolume(homes, name); err != nil {
			t.Fatal(err)
		}
	}
	alice, mallory := filepath.Join(data, "Home", "alice"), filepath.Join(data, "Home", "mallory")
	for _, p := range []string{alice, mallory} {
		if err := os.Chown(p, 21101, 20513); err != nil || os.Chmod(p, 0700) != nil {
			t.Fatal(err)
		}
	}
	claim := func(anchor, principal, rel string, path string) preparationHome {
		dev, ino := objectOf(t, path)
		return preparationHome{Claim: HomeClaim{Anchor: anchor, Authority: "S-1-5-21-11-22-33", Principal: principal, UID: 21101, GID: 20513, Relative: rel, Device: dev, Inode: ino},
			Phase: "prepared", Pending: map[string]pendingPersonalDirectory{}}
	}
	catalog := preparationCatalog{Version: 1, Homes: map[string]preparationHome{
		"11111111-1111-4111-8111-111111111111": claim("11111111-1111-4111-8111-111111111111", "S-1-5-21-11-22-33-1101", "Home/alice", alice),
		"22222222-2222-4222-8222-222222222222": claim("22222222-2222-4222-8222-222222222222", "S-1-5-21-11-22-33-1102", "Home/mallory", mallory),
	}}
	body, err := canonicalPreparationCatalog(catalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, preparationStoreName), body, 0600); err != nil || os.WriteFile(filepath.Join(state, "store.lock"), nil, 0600) != nil {
		t.Fatal(err)
	}
	oldDev, _ := objectOf(t, alice)

	// Simulate a restore: the Home comes back as a new subvolume.
	if err := os.WriteFile(filepath.Join(alice, "kept.txt"), []byte("kept"), 0600); err != nil {
		t.Fatal(err)
	}
	rebindBtrfs(t, "subvolume", "snapshot", "-r", alice, filepath.Join(mnt, "rebind", "alice-backup"))
	rebindBtrfs(t, "subvolume", "delete", alice)
	// Btrfs hands the freed device number to the next subvolume; take it so
	// the restored Home gets a different one, as after a real restore.
	rebindBtrfs(t, "subvolume", "create", filepath.Join(mnt, "rebind", "filler"))
	rebindBtrfs(t, "subvolume", "snapshot", filepath.Join(mnt, "rebind", "alice-backup"), alice)
	newDev, newIno := objectOf(t, alice)
	if newDev == oldDev {
		t.Fatal("simulated restore kept the device number")
	}
	// A restored Home with a different owner is refused, nothing is changed.
	if err := os.Chown(mallory, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := RebindRestored(context.Background(), data, state); err == nil {
		t.Fatal("Home with a changed owner was rebound")
	}
	if current, _ := os.ReadFile(filepath.Join(state, preparationStoreName)); string(current) != string(body) {
		t.Fatal("refused rebind changed the record")
	}
	if err := os.Chown(mallory, 21101, 20513); err != nil {
		t.Fatal(err)
	}
	changed, err := RebindRestored(context.Background(), data, state)
	if err != nil || changed != 1 {
		t.Fatal("rebind", changed, err)
	}
	var updated preparationCatalog
	raw, _ := os.ReadFile(filepath.Join(state, preparationStoreName))
	if json.Unmarshal(raw, &updated) != nil {
		t.Fatal("record unreadable")
	}
	got := updated.Homes["11111111-1111-4111-8111-111111111111"].Claim
	want := catalog.Homes["11111111-1111-4111-8111-111111111111"].Claim
	want.Device, want.Inode = newDev, newIno
	if got != want {
		t.Fatal("only the restored identity may change", got, want)
	}
	if updated.Homes["22222222-2222-4222-8222-222222222222"].Claim != catalog.Homes["22222222-2222-4222-8222-222222222222"].Claim {
		t.Fatal("an unchanged Home was rewritten")
	}
	if again, err := RebindRestored(context.Background(), data, state); err != nil || again != 0 {
		t.Fatal("second rebind not idempotent", again, err)
	}
	t.Log("restored Home rebound after device change; changed owner refused without writing; unchanged Home kept; idempotent")
}
