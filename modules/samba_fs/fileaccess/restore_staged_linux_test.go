//go:build linux

package fileaccess

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRebindStaged(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root in an isolated Linux fixture")
	}
	data, users := t.TempDir(), t.TempDir()
	state := filepath.Join(data, "samba_fs/var/anas-file-access")
	home := filepath.Join(users, "samba_fs/Home/alice")
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.MkdirAll(state, 0700))
	must(os.MkdirAll(filepath.Dir(home), 0711))
	must(os.WriteFile(filepath.Join(state, "store.lock"), nil, 0600))
	claim := HomeClaim{Anchor: "11111111-1111-4111-8111-111111111111", Authority: "S-1-5-21-11-22-33", Principal: "S-1-5-21-11-22-33-1101", UID: 21101, GID: 20513, Relative: "Home/alice", Device: 1, Inode: 1}
	raw, e := canonicalPreparationCatalog(preparationCatalog{Version: 1, Homes: map[string]preparationHome{
		claim.Anchor: {Claim: claim, Phase: "prepared", Pending: map[string]pendingPersonalDirectory{}},
	}})
	must(e)
	store := filepath.Join(state, preparationStoreName)
	must(os.WriteFile(store, raw, 0600))
	d, e := os.Open(data)
	must(e)
	defer d.Close()
	u, e := os.Open(users)
	must(e)
	defer u.Close()
	run := func() (int, error) { return RebindStaged(t.Context(), int(d.Fd()), int(u.Fd())) }
	reject := func(reason string) {
		t.Helper()
		if _, e := run(); e == nil {
			t.Fatal("accepted", reason)
		}
		got, e := os.ReadFile(store)
		must(e)
		if !bytes.Equal(got, raw) {
			t.Fatal("modified store", reason)
		}
	}
	reject("missing Home")
	must(os.Mkdir(home, 0700))
	reject("wrong owner")
	must(os.Chown(home, 21101, 20513))
	must(os.Rename(home, home+".original"))
	must(os.Symlink("alice.original", home))
	reject("symlink to correct owner")
	must(os.Remove(home))
	must(os.Rename(home+".original", home))
	root := filepath.Join(users, "samba_fs")
	must(os.Rename(root, root+".original"))
	must(os.Symlink("samba_fs.original", root))
	reject("symlinked root")
	must(os.Remove(root))
	must(os.Rename(root+".original", root))
	for _, want := range []int{1, 0} {
		n, e := run()
		must(e)
		if n != want {
			t.Fatal("changed", n, "expected", want)
		}
	}
	got, e := os.ReadFile(store)
	must(e)
	var catalog preparationCatalog
	must(json.Unmarshal(got, &catalog))
	claim.Device, claim.Inode = objectOf(t, home)
	if catalog.Homes[claim.Anchor].Claim != claim {
		t.Fatal("restored identity mismatch")
	}
}
