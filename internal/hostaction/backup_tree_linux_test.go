package hostaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/internal/consoleconfig"
	"golang.org/x/sys/unix"
)

func TestBackupTreeBoundaries(t *testing.T) {
	src, dst := t.TempDir(), t.TempDir()
	a, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := os.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	copyEntry := func(ctx context.Context, name string) error {
		return copyBackupEntry(ctx, int(a.Fd()), int(b.Fd()), name, 0, false, nil)
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(os.Mkdir(filepath.Join(src, "data"), 0700))
	original := filepath.Join(src, "data", "task")
	must(os.WriteFile(original, []byte("payload"), 0600))
	must(copyEntry(t.Context(), "data"))
	saved := filepath.Join(dst, "data", "task")
	got, e := os.ReadFile(saved)
	must(e)
	info, e := os.Stat(saved)
	must(e)
	if string(got) != "payload" || info.Mode().Perm() != 0600 {
		t.Fatal("copy lost content or permissions")
	}
	const length = 32 << 20
	must(os.Mkdir(filepath.Join(src, "downloads"), 0700))
	part, err := os.Create(filepath.Join(src, "downloads", "partial"))
	must(err)
	for _, offset := range []int64{4096, length / 2} {
		_, err = part.WriteAt([]byte("data"), offset)
		must(err)
	}
	must(part.Truncate(length))
	must(part.Sync())
	first, seekErr := unix.Seek(int(part.Fd()), 0, unix.SEEK_DATA)
	must(part.Close())
	must(copyEntry(t.Context(), "downloads"))
	var stat unix.Stat_t
	sparse := filepath.Join(dst, "downloads", "partial")
	must(unix.Stat(sparse, &stat))
	if stat.Size != length || (seekErr == nil && first > 0 && stat.Blocks*512 >= length) {
		t.Fatalf("sparse copy size=%d blocks=%d", stat.Size, stat.Blocks)
	}
	got, err = os.ReadFile(sparse)
	must(err)
	want := make([]byte, length)
	copy(want[4096:], "data")
	copy(want[length/2:], "data")
	if !bytes.Equal(got, want) {
		t.Fatal("sparse contents changed")
	}
	must(os.Symlink(original, filepath.Join(src, "link")))
	must(os.Link(original, filepath.Join(src, "hard")))
	must(unix.Mkfifo(filepath.Join(src, "fifo"), 0600))
	for _, name := range []string{"data", "link", "hard", "fifo", "..", "data/task"} {
		if copyEntry(t.Context(), name) == nil {
			t.Fatal("accepted", name)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(copyEntry(ctx, "data"), context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}

func TestBackupTreeRegisteredRoundTrip(t *testing.T) {
	base := t.TempDir()
	ws, restore, dest := filepath.Join(base, "main"), filepath.Join(base, "new"), filepath.Join(base, "backup")
	id := "20261220T010203Z-12345678"
	stage := filepath.Join(restore, ".anas-restore-data")
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	for _, path := range []string{filepath.Join(ws, "data"), stage, filepath.Join(dest, ".tmp-"+id)} {
		must(os.MkdirAll(path, 0700))
	}
	src := filepath.Join(ws, "data", "task")
	must(os.WriteFile(src, []byte("verified"), 0600))
	// Linux ACL v2: owner rwx, named UID 12345 r--, mask r--, group/others ---.
	acl, err := hex.DecodeString("0200000001000700ffffffff020004003930000004000000ffffffff10000400ffffffff20000000ffffffff")
	must(err)
	for _, key := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		must(unix.Setxattr(filepath.Dir(src), key, acl, 0))
	}
	prev := runtimeServiceConfig
	t.Cleanup(func() { runtimeServiceConfig = prev })
	runtimeServiceConfig = func() (consoleconfig.Config, error) {
		return consoleconfig.Config{HostActions: true, Workspaces: []consoleconfig.Workspace{{ID: "main", Path: ws}, {ID: "new", Path: restore}}, BackupTargets: []consoleconfig.BackupTarget{{ID: "usb", Path: dest}}}, nil
	}
	peer := Peer{uid: uint32(os.Geteuid()), verified: true}
	p := BackupCopyParameters{Schema: BackupCopySchema, WorkspaceID: "main", TargetID: "usb", BackupID: id, Tree: "data", Direction: "save"}
	if executeBackupCopy(t.Context(), Peer{uid: peer.uid + 1, verified: true}, p) == nil {
		t.Fatal("wrong peer")
	}
	must(executeBackupCopy(t.Context(), peer, p))
	must(os.Rename(filepath.Join(dest, ".tmp-"+id), filepath.Join(dest, id)))
	p.WorkspaceID, p.Direction = "new", "restore"
	must(executeBackupCopy(t.Context(), peer, p))
	data, e := os.ReadFile(filepath.Join(stage, "task"))
	must(e)
	for _, key := range []string{"system.posix_acl_access", "system.posix_acl_default"} {
		got := make([]byte, len(acl))
		n, e := unix.Getxattr(stage, key, got)
		must(e)
		if n != len(got) || !bytes.Equal(got, acl) {
			t.Fatal("ACL changed", key)
		}
	}
	if string(data) != "verified" {
		t.Fatal("wrong content")
	}
	if executeBackupCopy(t.Context(), peer, p) == nil {
		t.Fatal("overwrote existing tree")
	}
	// On Linux changing the parent of a directory needs write access
	// to that directory. Publishing a sibling needs only the parent.
	must(os.Chmod(stage, 0500))
	if os.Geteuid() != 0 {
		other := filepath.Join(restore, "elsewhere")
		must(os.Mkdir(other, 0700))
		if !errors.Is(os.Rename(stage, filepath.Join(other, "data")), unix.EACCES) {
			t.Fatal("expected cross-parent denial")
		}
	}
	final := filepath.Join(restore, "data")
	must(os.Rename(stage, final))
	must(os.Chmod(final, 0700))
}

func TestBackupVolumeIndexRejectsAlteration(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root-owned index in isolated Linux fixture")
	}
	base := t.TempDir()
	dir, e := os.Open(base)
	if e != nil {
		t.Fatal(e)
	}
	defer dir.Close()
	fd := int(dir.Fd())
	const id = "20261220T010203Z-12345678"
	v := backupVolumes{Schema: volumeSchema, ID: id, Limits: map[string]uint64{strings.Repeat("a", 64): 1 << 20}}
	if e = writeBackupVolumes(fd, &v); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(base, BackupVolumeFile)
	body, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(body))
	got, e := readBackupVolumes(fd, id, digest)
	if e != nil || !got.restoring || len(got.Limits) != 1 {
		t.Fatal("missing index", e)
	}
	var fs unix.Statfs_t
	if unix.Fstatfs(fd, &fs) != nil {
		t.Fatal("target filesystem")
	}
	if fs.Type != unix.BTRFS_SUPER_MAGIC && got.checkTarget(fd) == nil {
		t.Fatal("accepted unsupported target")
	}
	if _, e = readBackupVolumes(fd, id, strings.Repeat("0", 64)); e == nil {
		t.Fatal("wrong digest accepted")
	}
	if _, e = readBackupVolumes(fd, "20261220T010203Z-aaaaaaaa", digest); e == nil {
		t.Fatal("wrong backup accepted")
	}
	if e = writeBackupVolumes(fd, &v); e == nil {
		t.Fatal("overwrote index")
	}
	if e = os.Chmod(path, 0644); e != nil {
		t.Fatal(e)
	}
	if _, e = readBackupVolumes(fd, id, digest); e == nil {
		t.Fatal("writable index accepted")
	}
}
