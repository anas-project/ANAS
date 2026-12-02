//go:build linux

package privatefiles

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/runtimequota"
	"golang.org/x/sys/unix"
)

func TestPrepareHostVolumeNativeBtrfs(t *testing.T) {
	base := os.Getenv("ANAS_HOST_RUNTIME_NATIVE_DIR")
	if base == "" {
		t.Skip("private Btrfs image required")
	}
	if os.Geteuid() != 0 || !regexp.MustCompile(`^/tmp/anas-gopeed-btrfs-[A-Za-z0-9]{6}/mnt$`).MatchString(base) {
		t.Fatal("private fixture required")
	}
	marker, err := os.ReadFile(filepath.Join(filepath.Dir(base), "fixture"))
	if err != nil || string(marker) != "anas private btrfs fixture v1\n" {
		t.Fatal("missing marker")
	}
	grant := Grant{OwnerAnchor: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", StorageID: strings.Repeat("a", 32), Directory: "downloads", Service: "engine", Target: "/downloads", Access: "write"}
	declaration := &Declaration{Schema: Schema, Grants: []Grant{grant}}
	for stage := 0; stage < 11; stage++ {
		root, err := os.MkdirTemp(base, "volume-open-")
		if err != nil {
			t.Fatal(err)
		}
		if Apply(t.Context(), root, "gopeed", declaration, true) != nil {
			t.Fatal("private fixture grant")
		}
		leaf := filepath.Join(root, "private", grant.StorageID, grant.Directory)
		data := filepath.Join(leaf, "preserve")
		if os.WriteFile(data, []byte("preserve private data"), 0600) != nil {
			t.Fatal("test data")
		}
		if PrepareHostVolume(t.Context(), root, "gopeed", grant, 0, 8<<20, func() error { return nil }) == nil {
			t.Fatal("nonempty directory was migrated")
		}
		body, err := os.ReadFile(data)
		if err != nil || string(body) != "preserve private data" {
			t.Fatal("existing data changed")
		}
		os.Remove(data)
		calls := 0
		injected := errors.New("fixture checkpoint interruption")
		check := func() error {
			calls++
			if stage > 0 && calls >= stage {
				return injected
			}
			return nil
		}
		err = PrepareHostVolume(t.Context(), root, "gopeed", grant, 0, 8<<20, check)
		if stage == 0 && err != nil {
			t.Fatal("first opening", err)
		}
		if err != nil {
			// A preparing record must block both reads and backup enumeration.
			privateRoot, _ := rootPath(root)
			catalog, _, e := readCatalog(privateRoot)
			if e != nil {
				t.Fatal(e)
			}
			policy := catalog.Owners[grant.OwnerAnchor].Volumes[grant.Directory]
			if policy.Preparing {
				if _, e := Resolve(root, "gopeed", grant); e == nil {
					t.Fatal("pending volume granted access")
				}
				if _, e := RegisteredVolumes(root); e == nil {
					t.Fatal("pending volume hidden from backup")
				}
			}
			if e := PrepareHostVolume(t.Context(), root, "gopeed", grant, 0, 8<<20, func() error { return nil }); e != nil {
				t.Fatal("same-intent recovery", stage, e)
			}
		}
		file, policy, err := OpenHostVolume(root, "gopeed", grant, 0)
		if err != nil || policy.Preparing || policy.Module != "gopeed" || policy.QuotaBytes != 8<<20 {
			t.Fatal("ready policy", stage, policy, err)
		}
		usage, err := runtimequota.VerifyLimit(file, 8<<20)
		file.Close()
		if err != nil || !usage.Enforced || usage.SubvolumeID < 256 {
			t.Fatal("kernel hard limit", stage, usage, err)
		}
		entries, err := RegisteredVolumes(root)
		if err != nil || len(entries) != 1 {
			t.Fatal("backup coverage", stage, entries, err)
		}
	}
	// Repeat the first-opening path with the actual non-root metadata owner.
	root, err := os.MkdirTemp(base, "volume-nonroot-")
	if err != nil {
		t.Fatal(err)
	}
	if Apply(t.Context(), root, "gopeed", declaration, true) != nil {
		t.Fatal("grant")
	}
	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chown(path, 12345, 12346)
	}); err != nil {
		t.Fatal(err)
	}
	if err := PrepareHostVolume(t.Context(), root, "gopeed", grant, 12345, 8<<20, func() error { return nil }); err != nil {
		t.Fatal("non-root owner opening", err)
	}
	file, policy, err := OpenHostVolume(root, "gopeed", grant, 12345)
	if err != nil || policy.Preparing {
		t.Fatal(policy, err)
	}
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Uid != 12345 || st.Gid != 12346 || st.Mode&07777 != 0700 {
		t.Fatal("volume owner changed")
	}
	file.Close()
	t.Log("empty-only conversion, real qgroup limit, pending read/backup denial, checkpoint resume, and non-root owner preservation passed")
}
