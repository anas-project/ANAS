package privatefiles

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const personA = "00000000-0000-4000-8000-000000000001"
const personB = "00000000-0000-4000-8000-000000000002"

func proposal(t *testing.T, root, anchor, service string) *Declaration {
	t.Helper()
	id, err := Propose(root, anchor)
	if err != nil {
		t.Fatal(err)
	}
	return &Declaration{Schema: Schema, Grants: []Grant{{OwnerAnchor: anchor, StorageID: id, Directory: "downloads", Access: "write", Service: service, Target: "/downloads"}}}
}
func apply(t *testing.T, root, module string, d *Declaration) {
	t.Helper()
	if err := Apply(t.Context(), root, module, d, true); err != nil {
		t.Fatal(err)
	}
}

func TestProposalReadOnlyAndStableOwnership(t *testing.T) {
	root := t.TempDir()
	d := proposal(t, root, personA, "engine_a")
	if _, err := os.Stat(filepath.Join(root, "private")); !os.IsNotExist(err) {
		t.Fatal("render changed persistent state")
	}
	apply(t, root, "demo", d)
	path, err := Resolve(root, "demo", d.Grants[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(path, personA) || filepath.Base(filepath.Dir(path)) != d.Grants[0].StorageID {
		t.Fatal("identity projected into directory path")
	}
	for range 3 {
		id, err := Propose(root, personA)
		if err != nil || id != d.Grants[0].StorageID {
			t.Fatal("owner binding changed")
		}
		apply(t, root, "demo", d)
	}
	if _, err := Resolve(root, "other", d.Grants[0]); !errors.Is(err, ErrUnavailable) {
		t.Fatal("another module inherited grant")
	}
	if err := os.WriteFile(filepath.Join(path, "keep.bin"), []byte("retained-file"), 0600); err != nil {
		t.Fatal(err)
	}
	apply(t, root, "other", d)
	if err := Reconcile(t.Context(), root, "demo", &Declaration{Schema: Schema, Grants: []Grant{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root, "demo", d.Grants[0]); !errors.Is(err, ErrUnavailable) {
		t.Fatal("removed grant remains active")
	}
	if _, err := Resolve(root, "other", d.Grants[0]); err != nil {
		t.Fatal("unrelated module grant removed")
	}
	if b, err := os.ReadFile(filepath.Join(path, "keep.bin")); err != nil || string(b) != "retained-file" {
		t.Fatal("grant removal deleted file")
	}
	id, err := Propose(root, personA)
	if err != nil || id != d.Grants[0].StorageID {
		t.Fatal("grant removal deleted owner")
	}
}

func TestConcurrentProposalCannotRebindOwner(t *testing.T) {
	root := t.TempDir()
	var choices []*Declaration
	for range 12 {
		choices = append(choices, proposal(t, root, personA, "engine_a"))
	}
	var winners atomic.Int64
	var wg sync.WaitGroup
	for _, d := range choices {
		wg.Go(func() {
			if Apply(t.Context(), root, "demo", d, true) == nil {
				winners.Add(1)
			}
		})
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatalf("owner has %d successful proposals", winners.Load())
	}
	c, _, err := readCatalog(filepath.Join(root, "private"))
	if err != nil || len(c.Owners) != 1 {
		t.Fatal("catalog lost stable owner")
	}
	// A different user cannot claim the winning storage directory.
	var winner string
	for _, o := range c.Owners {
		winner = o.StorageID
	}
	d := &Declaration{Schema: Schema, Grants: []Grant{{personB, winner, "downloads", "write", "engine_b", "/downloads"}}}
	if err := Apply(t.Context(), root, "demo", d, true); err == nil {
		t.Fatal("another anchor claimed old directory")
	}
}

func TestMissingOwnershipAndSymlinksFailClosed(t *testing.T) {
	for _, kind := range []string{"missing_registry", "unknown_directory", "metadata_symlink", "root_symlink", "leaf_symlink", "parent_symlink", "broad_permissions"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			d := proposal(t, root, personA, "engine_a")
			apply(t, root, "demo", d)
			private := filepath.Join(root, "private")
			storage := filepath.Join(private, d.Grants[0].StorageID)
			leaf := filepath.Join(storage, "downloads")
			switch kind {
			case "missing_registry":
				os.Remove(filepath.Join(private, ".anas", "registry.json"))
			case "unknown_directory":
				os.Remove(filepath.Join(private, ".anas", "registry.json"))
				os.Mkdir(filepath.Join(private, strings.Repeat("f", 32)), 0700)
			case "metadata_symlink":
				os.Rename(filepath.Join(private, ".anas"), filepath.Join(root, "saved-meta"))
				os.Symlink(filepath.Join(root, "saved-meta"), filepath.Join(private, ".anas"))
			case "root_symlink":
				os.Rename(private, filepath.Join(root, "saved-private"))
				os.Symlink(filepath.Join(root, "saved-private"), private)
			case "leaf_symlink":
				os.Remove(leaf)
				os.Symlink(t.TempDir(), leaf)
			case "parent_symlink":
				os.Rename(storage, filepath.Join(root, "saved-storage"))
				os.Symlink(filepath.Join(root, "saved-storage"), storage)
			case "broad_permissions":
				os.Chmod(leaf, 0755)
			}
			if _, err := Resolve(root, "demo", d.Grants[0]); err == nil {
				t.Fatal("untrusted path authorized")
			}
			if err := Apply(t.Context(), root, "demo", d, true); err == nil {
				t.Fatal("untrusted ownership silently repaired")
			}
		})
	}
}

func TestPartialDirectoryCreationResumesSameRegisteredOwner(t *testing.T) {
	root := t.TempDir()
	d := proposal(t, root, personA, "engine_a")
	apply(t, root, "demo", d)
	leaf, _ := Resolve(root, "demo", d.Grants[0])
	os.Remove(leaf)
	os.WriteFile(leaf, []byte("obstruction"), 0600)
	if err := Apply(t.Context(), root, "demo", d, false); err == nil {
		t.Fatal("invalid directory accepted")
	}
	os.Remove(leaf)
	if err := Apply(t.Context(), root, "demo", d, false); err != nil {
		t.Fatal(err)
	}
	id, err := Propose(root, personA)
	if err != nil || id != d.Grants[0].StorageID {
		t.Fatal("partial failure changed owner")
	}
	if _, err := Resolve(root, "demo", d.Grants[0]); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreNeverBootstrapsMissingRegistry(t *testing.T) {
	root := t.TempDir()
	d := proposal(t, root, personA, "engine_a")
	if err := Apply(context.Background(), root, "demo", d, false); err == nil {
		t.Fatal("restored deployment recreated missing ownership")
	}
	if _, err := os.Stat(filepath.Join(root, "private")); !os.IsNotExist(err) {
		t.Fatal("failed restore mutated state")
	}
}
