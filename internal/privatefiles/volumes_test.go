package privatefiles

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVolumeRecoveryPolicySurvivesRevokedGrantsWithoutGrantingAccess(t *testing.T) {
	root := t.TempDir()
	d := proposal(t, root, personA, "engine")
	apply(t, root, "demo", d)
	if err := RecordVolume(t.Context(), root, "demo", d.Grants[0], 8<<20); err != nil {
		t.Fatal(err)
	}
	volumes, err := RegisteredVolumes(root)
	if err != nil || len(volumes) != 1 || volumes[0].OwnerAnchor != personA || volumes[0].Policy.QuotaBytes != 8<<20 {
		t.Fatal(volumes, err)
	}
	if err := Reconcile(t.Context(), root, "demo", &Declaration{Schema: Schema, Grants: []Grant{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root, "demo", d.Grants[0]); err == nil {
		t.Fatal("retained volume restored revoked grant")
	}
	again, err := RegisteredVolumes(root)
	if err != nil || len(again) != 1 || again[0] != volumes[0] {
		t.Fatal("retired data lost backup coverage", again, err)
	}
	id, known, err := LookupOwner(root, personA)
	if err != nil || !known || id != d.Grants[0].StorageID {
		t.Fatal("retained ownership changed", err)
	}
}

func TestVolumePolicyRegistrationRequiresExistingOwnerAndWriteGrant(t *testing.T) {
	root := t.TempDir()
	d := proposal(t, root, personA, "engine")
	apply(t, root, "demo", d)
	for _, mutate := range []func(*Grant){func(g *Grant) { g.OwnerAnchor = personB }, func(g *Grant) { g.StorageID = "ffffffffffffffffffffffffffffffff" }, func(g *Grant) { g.Directory = "../outside" }, func(g *Grant) { g.Access = "read" }} {
		g := d.Grants[0]
		mutate(&g)
		if RecordVolume(t.Context(), root, "demo", g, 1024) == nil {
			t.Fatal("invalid registration accepted", g)
		}
	}
	if RecordVolume(t.Context(), root, "other", d.Grants[0], 1024) == nil || RecordVolume(t.Context(), root, "demo", d.Grants[0], -1) == nil {
		t.Fatal("invalid policy accepted")
	}
	if err := RecordVolume(t.Context(), root, "demo", d.Grants[0], 1024); err != nil {
		t.Fatal(err)
	}
	apply(t, root, "other", d)
	if RecordVolume(t.Context(), root, "other", d.Grants[0], 1024) == nil {
		t.Fatal("another consumer took over recovery policy")
	}
	if err := RecordVolume(t.Context(), root, "demo", d.Grants[0], 0); err != nil {
		t.Fatal(err)
	}
	if err := Apply(t.Context(), root, "demo", d, false); err != nil {
		t.Fatal(err)
	}
	got, err := RegisteredVolumes(root)
	if err != nil || len(got) != 1 || got[0].Policy.QuotaBytes != 0 {
		t.Fatal("apply lost explicit zero policy", got, err)
	}
	if err := os.Remove(filepath.Join(root, "private", ".anas", "registry.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := RegisteredVolumes(root); err == nil {
		t.Fatal("missing ownership inferred from directory")
	}
}

func TestVolumeEnumerationDoesNotAdoptOrdinaryPrivateDirectory(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "private"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "private", "ordinary.txt"), []byte("not platform state"), 0600); err != nil {
		t.Fatal(err)
	}
	volumes, err := RegisteredVolumes(root)
	if err != nil || len(volumes) != 0 {
		t.Fatal("ordinary data treated as managed volumes", volumes, err)
	}
	if _, _, err := LookupOwner(root, personA); err == nil {
		t.Fatal("volume enumeration adopted unknown ownership")
	}
}
