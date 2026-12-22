//go:build linux

package fileaccess

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

type linuxPreparationFixture struct {
	config    PreparationConfig
	preparer  *DirectoryPreparer
	candidate Candidate
}

func newLinuxPreparationFixture(t *testing.T) linuxPreparationFixture {
	t.Helper()
	if os.Geteuid() != 0 || os.Getegid() != 0 {
		t.Skip("real directory preparation tests require a root helper in an isolated Linux filesystem")
	}
	mapping, err := readMappingObservation()
	if err != nil || mapping.Validate() != nil {
		t.Skip("real directory preparation tests require the supported identity user-namespace mapping")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	config := PreparationConfig{DataRoot: filepath.Join(base, "userdata"), StateRoot: filepath.Join(base, "state"), HostRoot: "/srv/test-userdata"}
	if err := os.Mkdir(config.DataRoot, 0755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(config.DataRoot)
	if err != nil {
		t.Fatal(err)
	}
	_, xattrErr := unix.Flistxattr(int(file.Fd()), nil)
	probe, openErr := unix.Openat2(int(file.Fd()), ".", &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_BENEATH | unix.RESOLVE_NO_SYMLINKS | unix.RESOLVE_NO_XDEV,
	})
	_ = file.Close()
	if openErr == nil {
		_ = unix.Close(probe)
	}
	if xattrErr != nil || openErr != nil {
		t.Skipf("test filesystem lacks required xattr/openat2 support: %v / %v", xattrErr, openErr)
	}
	preparer, err := NewDirectoryPreparer(config)
	if err != nil {
		t.Fatal(err)
	}
	return linuxPreparationFixture{
		config: config, preparer: preparer,
		candidate: Candidate{Identity: identityFixture(), Mapping: mapping, AccountName: "alice", HomeRelative: "Home/alice"},
	}
}

func (f linuxPreparationFixture) home() string {
	return filepath.Join(f.config.DataRoot, "Home", "alice")
}

func linuxPreparationStat(t *testing.T, name string) unix.Stat_t {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Lstat(name, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func assertPreparedPrivate(t *testing.T, name string, candidate Candidate) {
	t.Helper()
	st := linuxPreparationStat(t, name)
	if st.Uid != candidate.Identity.UID || st.Gid != candidate.Identity.GID || st.Mode&07777 != 0700 {
		t.Fatalf("unexpected owner/mode: %d:%d %#o", st.Uid, st.Gid, st.Mode)
	}
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationIsOnDemandAndDoesNotRewriteExistingFiles(t *testing.T) {
	f := newLinuxPreparationFixture(t)
	ctx := context.Background()
	home, err := f.preparer.EnsureHome(ctx, f.candidate)
	if err != nil {
		t.Fatal(err)
	}
	assertPreparedPrivate(t, f.home(), f.candidate)
	if home.Relative != "Home/alice" || home.Source != "/srv/test-userdata/Home/alice" || home.Inode == 0 || home.ACLDigest == "" {
		t.Fatalf("incomplete Home observation: %+v", home)
	}
	entries, err := os.ReadDir(f.home())
	if err != nil || len(entries) != 0 {
		t.Fatalf("Home-only preparation created purposes: %v / %v", entries, err)
	}
	first, err := f.preparer.EnsurePersonal(ctx, f.candidate, "downloads")
	if err != nil {
		t.Fatal(err)
	}
	assertPreparedPrivate(t, filepath.Join(f.home(), "Downloads"), f.candidate)
	child := filepath.Join(f.home(), "Downloads", "existing.txt")
	if err := os.WriteFile(child, []byte("retained bytes"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(child, 45001, 45002); err != nil {
		t.Fatal(err)
	}
	before := linuxPreparationStat(t, child)
	again, err := f.preparer.EnsurePersonal(ctx, f.candidate, "downloads")
	if err != nil || first != again {
		t.Fatalf("repeat preparation changed its observation: %+v / %+v / %v", first, again, err)
	}
	after := linuxPreparationStat(t, child)
	if before.Uid != after.Uid || before.Gid != after.Gid || before.Mode != after.Mode || before.Ino != after.Ino {
		t.Fatal("repeat preparation changed an existing file")
	}
	for _, name := range []string{"Documents", "Media"} {
		if _, err := os.Lstat(filepath.Join(f.home(), name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unused purpose %s was created", name)
		}
	}
	state, _ := os.ReadFile(filepath.Join(f.config.StateRoot, preparationStoreName))
	if got, err := f.preparer.InspectPersonal(ctx, f.candidate, "downloads"); err != nil || got != first {
		t.Fatalf("actual inspection disagrees: %+v / %v", got, err)
	}
	if _, err := f.preparer.InspectPersonal(ctx, f.candidate, "documents"); err == nil {
		t.Fatal("inspection prepared a missing purpose")
	}
	unchanged, _ := os.ReadFile(filepath.Join(f.config.StateRoot, preparationStoreName))
	if !bytes.Equal(state, unchanged) {
		t.Fatal("read-only inspection changed the ownership store")
	}
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationInspectNeverCreatesRootsOrLocks(t *testing.T) {
	f := newLinuxPreparationFixture(t)
	for _, inspect := range []func() error{
		func() error { _, err := f.preparer.InspectHome(context.Background(), f.candidate); return err },
		func() error {
			_, err := f.preparer.InspectPersonal(context.Background(), f.candidate, "downloads")
			return err
		},
	} {
		if err := inspect(); err == nil {
			t.Fatal("unprepared Home was inspected as prepared")
		}
	}
	for _, name := range []string{f.config.StateRoot, filepath.Join(f.config.DataRoot, "Home")} {
		if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("inspection created %s", name)
		}
	}
	if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(f.config.StateRoot, "store.lock")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if _, err := f.preparer.InspectHome(context.Background(), f.candidate); err == nil {
		t.Fatal("inspection accepted a missing lock")
	}
	if _, err := os.Lstat(lock); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("inspection recreated its lock")
	}
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationNeverAdoptsOldHomeOrReusesAnIdentity(t *testing.T) {
	t.Run("unclaimed existing Home", func(t *testing.T) {
		f := newLinuxPreparationFixture(t)
		if err := os.Mkdir(filepath.Dir(f.home()), 0711); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(f.home(), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chown(f.home(), int(f.candidate.Identity.UID), int(f.candidate.Identity.GID)); err != nil {
			t.Fatal(err)
		}
		before := linuxPreparationStat(t, f.home())
		if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err == nil {
			t.Fatal("matching UID was used to adopt an unclaimed Home")
		}
		after := linuxPreparationStat(t, f.home())
		if before.Mode != after.Mode || before.Uid != after.Uid || before.Gid != after.Gid || before.Ino != after.Ino {
			t.Fatal("unclaimed Home was changed")
		}
	})
	for name, mutate := range map[string]func(*Candidate){
		"same name new anchor": func(c *Candidate) { c.Identity.Anchor = "22222222-2222-4222-8222-222222222222" },
		"new account SID":      func(c *Candidate) { c.Identity.Principal += "-99" },
		"new domain same UID":  func(c *Candidate) { c.Identity.Authority += "-99" },
		"UID remapped":         func(c *Candidate) { c.Identity.UID++ },
		"primary GID changed":  func(c *Candidate) { c.Identity.GID++ },
		"renamed account":      func(c *Candidate) { c.AccountName = "bob"; c.HomeRelative = "Home/bob" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newLinuxPreparationFixture(t)
			if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err != nil {
				t.Fatal(err)
			}
			candidate := f.candidate
			mutate(&candidate)
			if _, err := f.preparer.EnsureHome(context.Background(), candidate); err == nil {
				t.Fatal("changed identity reused a recorded Home")
			}
			if _, err := os.Lstat(filepath.Join(f.config.DataRoot, "Home", "bob")); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("rename silently created a second Home")
			}
		})
	}
	t.Run("record survives missing directory", func(t *testing.T) {
		f := newLinuxPreparationFixture(t)
		if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(f.home()); err != nil {
			t.Fatal(err)
		}
		if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err == nil {
			t.Fatal("missing recorded Home was silently recreated")
		}
	})
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationRejectsLinksReplacementAndUnsafeRecords(t *testing.T) {
	for name, mutate := range map[string]func(*testing.T, linuxPreparationFixture){
		"Home symlink": func(t *testing.T, f linuxPreparationFixture) {
			moved := f.home() + "-original"
			if err := os.Rename(f.home(), moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(moved, f.home()); err != nil {
				t.Fatal(err)
			}
		},
		"replaced Home inode": func(t *testing.T, f linuxPreparationFixture) {
			if err := os.Rename(f.home(), f.home()+"-original"); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(f.home(), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chown(f.home(), int(f.candidate.Identity.UID), int(f.candidate.Identity.GID)); err != nil {
				t.Fatal(err)
			}
		},
		"data root symlink": func(t *testing.T, f linuxPreparationFixture) {
			moved := f.config.DataRoot + "-original"
			if err := os.Rename(f.config.DataRoot, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(moved, f.config.DataRoot); err != nil {
				t.Fatal(err)
			}
		},
		"state root symlink": func(t *testing.T, f linuxPreparationFixture) {
			moved := f.config.StateRoot + "-original"
			if err := os.Rename(f.config.StateRoot, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(moved, f.config.StateRoot); err != nil {
				t.Fatal(err)
			}
		},
		"record hard link": func(t *testing.T, f linuxPreparationFixture) {
			name := filepath.Join(f.config.StateRoot, preparationStoreName)
			if err := os.Link(name, name+".other"); err != nil {
				t.Fatal(err)
			}
		},
		"lock hard link": func(t *testing.T, f linuxPreparationFixture) {
			name := filepath.Join(f.config.StateRoot, "store.lock")
			if err := os.Link(name, name+".other"); err != nil {
				t.Fatal(err)
			}
		},
		"record FIFO": func(t *testing.T, f linuxPreparationFixture) {
			name := filepath.Join(f.config.StateRoot, preparationStoreName)
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			if err := unix.Mkfifo(name, 0600); err != nil {
				t.Fatal(err)
			}
		},
		"widened Home": func(t *testing.T, f linuxPreparationFixture) {
			if err := os.Chmod(f.home(), 0755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newLinuxPreparationFixture(t)
			if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err != nil {
				t.Fatal(err)
			}
			mutate(t, f)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if _, err := f.preparer.EnsureHome(ctx, f.candidate); err == nil {
				t.Fatal("unsafe filesystem or record was accepted")
			}
		})
	}
	t.Run("purpose symlink", func(t *testing.T) {
		f := newLinuxPreparationFixture(t)
		if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(filepath.Dir(f.config.DataRoot), "outside")
		if err := os.Mkdir(outside, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(f.home(), "Downloads")); err != nil {
			t.Fatal(err)
		}
		before := linuxPreparationStat(t, outside)
		if _, err := f.preparer.EnsurePersonal(context.Background(), f.candidate, "downloads"); err == nil {
			t.Fatal("purpose symlink was accepted")
		}
		after := linuxPreparationStat(t, outside)
		if before.Uid != after.Uid || before.Gid != after.Gid || before.Mode != after.Mode {
			t.Fatal("purpose symlink target was modified")
		}
	})
}

func linuxPendingHome(t *testing.T, f linuxPreparationFixture) {
	t.Helper()
	s, err := f.preparer.openSession(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	store, err := s.loadStore(true)
	if err != nil {
		t.Fatal(err)
	}
	home, err := createPreparationDirectory(s.homes, f.candidate.AccountName, 0700)
	if err != nil {
		t.Fatal(err)
	}
	defer home.Close()
	object, err := preparationObjectOf(home)
	if err != nil {
		t.Fatal(err)
	}
	id := f.candidate.Identity
	store.catalog.Homes[id.Anchor] = preparationHome{
		Claim: HomeClaim{Anchor: id.Anchor, Authority: id.Authority, Principal: id.Principal,
			UID: id.UID, GID: id.GID, Relative: f.candidate.HomeRelative, Device: object.Device, Inode: object.Inode},
		Phase: "pending", Pending: map[string]pendingPersonalDirectory{},
	}
	if err := s.saveStore(context.Background(), store); err != nil {
		t.Fatal(err)
	}
}

func linuxPendingPurpose(t *testing.T, f linuxPreparationFixture, published bool) preparationObject {
	t.Helper()
	s, err := f.preparer.openSession(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	store, err := s.loadStore(false)
	if err != nil {
		t.Fatal(err)
	}
	name, err := preparationRandomName(preparationStageName)
	if err != nil {
		t.Fatal(err)
	}
	staged, err := createPreparationDirectory(s.homes, name, 0700)
	if err != nil {
		t.Fatal(err)
	}
	defer staged.Close()
	object, err := preparationObjectOf(staged)
	if err != nil {
		t.Fatal(err)
	}
	record := store.catalog.Homes[f.candidate.Identity.Anchor]
	record.Pending["Downloads"] = pendingPersonalDirectory{Object: object, Staging: name}
	store.catalog.Homes[f.candidate.Identity.Anchor] = record
	if err := s.saveStore(context.Background(), store); err != nil {
		t.Fatal(err)
	}
	if published {
		home, err := openPreparationDirectory(s.homes, "alice")
		if err != nil {
			t.Fatal(err)
		}
		defer home.Close()
		if err := unix.Renameat2(int(s.homes.Fd()), name, int(home.Fd()), "Downloads", unix.RENAME_NOREPLACE); err != nil {
			t.Fatal(err)
		}
		if home.Sync() != nil || s.homes.Sync() != nil {
			t.Fatal("fixture publication sync failed")
		}
	}
	return object
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationResumesOnlyRecordedPendingObjects(t *testing.T) {
	t.Run("Home pending", func(t *testing.T) {
		f := newLinuxPreparationFixture(t)
		linuxPendingHome(t, f)
		before := linuxPreparationStat(t, f.home())
		if before.Uid != 0 {
			t.Fatal("uncommitted Home was given to the user")
		}
		if _, err := f.preparer.InspectHome(context.Background(), f.candidate); err == nil {
			t.Fatal("pending Home was reported as prepared")
		}
		observed, err := f.preparer.EnsureHome(context.Background(), f.candidate)
		if err != nil || observed.Inode != before.Ino {
			t.Fatalf("pending Home was not resumed: %v", err)
		}
		assertPreparedPrivate(t, f.home(), f.candidate)
	})
	for _, published := range []bool{false, true} {
		name := "before rename"
		if published {
			name = "after rename"
		}
		t.Run(name, func(t *testing.T) {
			f := newLinuxPreparationFixture(t)
			if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err != nil {
				t.Fatal(err)
			}
			object := linuxPendingPurpose(t, f, published)
			if _, err := f.preparer.InspectPersonal(context.Background(), f.candidate, "downloads"); err == nil {
				t.Fatal("pending purpose was reported as prepared")
			}
			observed, err := f.preparer.EnsurePersonal(context.Background(), f.candidate, "downloads")
			if err != nil || observed.Device != object.Device || observed.Inode != object.Inode {
				t.Fatalf("pending object was replaced or not resumed: %+v / %v", observed, err)
			}
			assertPreparedPrivate(t, filepath.Join(f.home(), "Downloads"), f.candidate)
			body, err := os.ReadFile(filepath.Join(f.config.StateRoot, preparationStoreName))
			if err != nil {
				t.Fatal(err)
			}
			var catalog preparationCatalog
			if json.Unmarshal(body, &catalog) != nil || len(catalog.Homes[f.candidate.Identity.Anchor].Pending) != 0 {
				t.Fatal("completed purpose retained a separate ownership catalog")
			}
		})
	}
	t.Run("nonempty root-owned pending Home", func(t *testing.T) {
		f := newLinuxPreparationFixture(t)
		linuxPendingHome(t, f)
		marker := filepath.Join(f.home(), "unrelated-root-file")
		if err := os.WriteFile(marker, []byte("not to be transferred"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err == nil {
			t.Fatal("nonempty root-owned directory was transferred")
		}
		if linuxPreparationStat(t, f.home()).Uid != 0 || linuxPreparationStat(t, marker).Uid != 0 {
			t.Fatal("blocked pending objects changed ownership")
		}
	})
	t.Run("destination occupied", func(t *testing.T) {
		f := newLinuxPreparationFixture(t)
		if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err != nil {
			t.Fatal(err)
		}
		linuxPendingPurpose(t, f, false)
		destination := filepath.Join(f.home(), "Downloads")
		if err := os.Mkdir(destination, 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := f.preparer.EnsurePersonal(context.Background(), f.candidate, "downloads"); err == nil {
			t.Fatal("staging replaced or adopted an occupied destination")
		}
		if linuxPreparationStat(t, destination).Uid != 0 {
			t.Fatal("unrecorded destination was chowned")
		}
	})
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationSerializesHomeAndConsumerAndCancelsLockWait(t *testing.T) {
	f := newLinuxPreparationFixture(t)
	var wait sync.WaitGroup
	results := make(chan error, 2)
	for _, homeOnly := range []bool{true, false} {
		wait.Add(1)
		go func(homeOnly bool) {
			defer wait.Done()
			var err error
			if homeOnly {
				_, err = f.preparer.EnsureHome(context.Background(), f.candidate)
			} else {
				_, err = f.preparer.EnsurePersonal(context.Background(), f.candidate, "downloads")
			}
			results <- err
		}(homeOnly)
	}
	wait.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := f.preparer.openSession(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := f.preparer.EnsurePersonal(ctx, f.candidate, "media"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lock wait did not cancel: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(f.home(), "Media")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("cancelled preparation created its purpose")
	}
}

func linuxACL(entries ...[3]uint32) []byte {
	value := make([]byte, 4+len(entries)*8)
	binary.LittleEndian.PutUint32(value, 2)
	for i, entry := range entries {
		at := value[4+i*8:]
		binary.LittleEndian.PutUint16(at, uint16(entry[0]))
		binary.LittleEndian.PutUint16(at[2:], uint16(entry[1]))
		binary.LittleEndian.PutUint32(at[4:], entry[2])
	}
	return value
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationReadsActualACLAndRejectsUnverifiedProfiles(t *testing.T) {
	for _, kind := range []string{"minimal default", "wider default", "named user masked off", "Windows metadata", "empty Windows metadata", "Samba inheritance metadata"} {
		t.Run(kind, func(t *testing.T) {
			f := newLinuxPreparationFixture(t)
			if _, err := f.preparer.EnsureHome(context.Background(), f.candidate); err != nil {
				t.Fatal(err)
			}
			const noID = ^uint32(0)
			name := "system.posix_acl_default"
			value := linuxACL([3]uint32{1, 7, noID}, [3]uint32{4, 0, noID}, [3]uint32{32, 0, noID})
			switch kind {
			case "wider default":
				value = linuxACL([3]uint32{1, 7, noID}, [3]uint32{4, 5, noID}, [3]uint32{32, 0, noID})
			case "named user masked off":
				name = "system.posix_acl_access"
				value = linuxACL([3]uint32{1, 7, noID}, [3]uint32{2, 7, 45001}, [3]uint32{4, 0, noID}, [3]uint32{16, 0, noID}, [3]uint32{32, 0, noID})
			case "Windows metadata":
				name, value = "user.NTACL", []byte("unverified Windows ACL")
			case "empty Windows metadata":
				name, value = "user.NTACL", []byte{}
			case "Samba inheritance metadata":
				name, value = "user.SAMBA_PAI", []byte("unverified inheritance")
			}
			if err := unix.Setxattr(f.home(), name, value, 0); err != nil {
				if errors.Is(err, unix.ENOTSUP) {
					t.Skip("test filesystem cannot install this ACL profile")
				}
				t.Fatal(err)
			}
			before := linuxPreparationStat(t, f.home())
			_, err := f.preparer.EnsureHome(context.Background(), f.candidate)
			if (kind == "minimal default") != (err == nil) {
				t.Fatalf("wrong result for actual ACL %s: %v", kind, err)
			}
			after := linuxPreparationStat(t, f.home())
			if before.Mode != after.Mode || before.Uid != after.Uid || before.Gid != after.Gid {
				t.Fatal("ACL inspection rewrote the existing directory")
			}
		})
	}
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationStoreRequiresExplicitCanonicalFields(t *testing.T) {
	f := newLinuxPreparationFixture(t)
	s, err := f.preparer.openSession(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	id := f.candidate.Identity
	catalog := preparationCatalog{Version: 1, Homes: map[string]preparationHome{
		id.Anchor: {
			Claim: HomeClaim{Anchor: id.Anchor, Authority: id.Authority, Principal: id.Principal,
				UID: id.UID, GID: id.GID, Relative: "Home/alice", Device: 0, Inode: 123},
			Phase: "prepared", Pending: map[string]pendingPersonalDirectory{},
		},
	}}
	canonical, err := canonicalPreparationCatalog(catalog)
	if err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(f.config.StateRoot, preparationStoreName)
	if err := os.WriteFile(name, canonical, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadStore(false); err != nil {
		t.Fatalf("explicit device zero rejected as missing: %v", err)
	}
	for _, body := range [][]byte{
		bytes.Replace(canonical, []byte(`"device":0,`), nil, 1),
		bytes.Replace(canonical, []byte(`"version":1`), []byte(`"version":1,"version":1`), 1),
		append(append([]byte{}, canonical...), []byte("{}")...),
	} {
		if err := os.WriteFile(name, body, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.loadStore(false); err == nil {
			t.Fatal("missing, duplicate or trailing state fields were accepted")
		}
	}
}

// TEST_CASES: FILEACCESS-T-011
func TestDirectoryPreparationCreatesAsOwnerWithoutChangingExistingObjects(t *testing.T) {
	f := newLinuxPreparationFixture(t)
	ctx := t.Context()
	if _, err := f.preparer.EnsureHome(ctx, f.candidate); err != nil {
		t.Fatal(err)
	}
	home, err := os.Open(f.home())
	if err != nil {
		t.Fatal(err)
	}
	defer home.Close()
	id := f.candidate.Identity
	leaf, err := createPersonalAsOwner(ctx, home, "Downloads", id.UID, id.GID)
	if err != nil {
		t.Fatal(err)
	}
	leaf.Close()
	target := filepath.Join(f.home(), "Downloads")
	assertPreparedPrivate(t, target, f.candidate)
	before := linuxPreparationStat(t, target)
	got, err := f.preparer.EnsurePersonal(ctx, f.candidate, "downloads")
	if err != nil || got.Inode != before.Ino || got.Device != uint64(before.Dev) {
		t.Fatal("retry changed the existing directory", err)
	}
	existing := filepath.Join(f.home(), "Media")
	if err := os.Mkdir(existing, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("Media", filepath.Join(f.home(), "Documents")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Media", "Documents", "../escape", "Downloads"} {
		if file, e := createPersonalAsOwner(ctx, home, name, id.UID, id.GID); e == nil {
			file.Close()
			t.Fatal("accepted existing or invalid directory", name)
		}
	}
	if st := linuxPreparationStat(t, existing); st.Uid != 0 || st.Gid != 0 || st.Mode&07777 != 0700 {
		t.Fatal("existing root-owned directory changed")
	}
}

// TEST_CASES: FILEACCESS-T-011
func TestReconcileHome(t *testing.T) {
	for _, mode := range []string{"rename", "before-move", "after-move", "occupied", "symlink", "replaced", "sid", "domain", "gid", "uid", "anchor", "unrecorded"} {
		t.Run(mode, func(t *testing.T) {
			f := newLinuxPreparationFixture(t)
			ctx := context.Background()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err := f.preparer.EnsurePersonal(ctx, f.candidate, "downloads")
			must(err)
			old := f.home()
			before := linuxPreparationStat(t, old)
			file := filepath.Join("Downloads", "marker")
			must(os.WriteFile(filepath.Join(old, file), []byte("retained"), 0600))
			c := f.candidate
			c.AccountName, c.HomeRelative = "renamed", "Home/renamed"
			dest := filepath.Join(f.config.DataRoot, c.HomeRelative)
			if _, err := f.preparer.EnsureHome(ctx, c); err == nil {
				t.Fatal("ordinary ensure moved Home")
			}
			switch mode {
			case "before-move", "after-move":
				s, err := f.preparer.openSession(ctx, false)
				must(err)
				store, err := s.loadStore(false)
				must(err)
				r := store.catalog.Homes[c.Identity.Anchor]
				r.RenameTo = c.HomeRelative
				store.catalog.Homes[c.Identity.Anchor] = r
				must(s.saveStore(ctx, store))
				s.close()
				if mode == "after-move" {
					must(os.Rename(old, dest))
				}
				for _, candidate := range []Candidate{f.candidate, c} {
					if _, err := f.preparer.EnsureHome(ctx, candidate); err == nil {
						t.Fatal("ordinary ensure accepted pending Home")
					}
					candidate.Identity.Anchor = "22345678-1234-5678-9abc-def012345678"
					if _, err := f.preparer.EnsureHome(ctx, candidate); err == nil {
						t.Fatal("new owner claimed pending Home")
					}
				}
			case "occupied":
				must(os.Mkdir(dest, 0700))
			case "symlink":
				must(os.Symlink(old, dest))
			case "replaced":
				must(os.Rename(old, old+".prior"))
				must(os.Mkdir(old, 0700))
				must(os.Chown(old, int(c.Identity.UID), int(c.Identity.GID)))
			case "unrecorded":
				must(os.Rename(old, dest))
			case "sid":
				c.Identity.Principal = testDomain + "-1101"
			case "domain":
				c.Identity.Authority = testDomain + "1"
			case "gid":
				c.Identity.GID++
			case "uid":
				c.Identity.UID++
			case "anchor":
				c.Identity.Anchor = "22345678-1234-5678-9abc-def012345678"
			}
			err = f.preparer.ReconcileHome(ctx, c)
			if mode != "rename" && mode != "before-move" && mode != "after-move" {
				if err == nil {
					t.Fatal("unsafe rename succeeded")
				}
				if mode != "unrecorded" {
					linuxPreparationStat(t, old)
				}
				return
			}
			must(err)
			must(f.preparer.ReconcileHome(ctx, c))
			_, err = f.preparer.EnsurePersonal(ctx, c, "downloads")
			must(err)
			after := linuxPreparationStat(t, dest)
			data, err := os.ReadFile(filepath.Join(dest, file))
			must(err)
			if string(data) != "retained" || before.Dev != after.Dev || before.Ino != after.Ino {
				t.Fatal("Home object or data changed")
			}
			if _, err := os.Lstat(old); !os.IsNotExist(err) {
				t.Fatal("old name retained")
			}
		})
	}
}
