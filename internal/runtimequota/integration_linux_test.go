//go:build linux

package runtimequota

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// This opt-in test can mutate ONLY the explicitly marked private image
// fixture. It never selects /data, a device, an existing workspace or a global
// quota enable operation. The fixture is prepared by the external test script.
func TestBtrfsKernelHardLimit(t *testing.T) {
	base := os.Getenv("ANAS_BTRFS_QUOTA_FIXTURE")
	if base == "" {
		t.Skip("private Btrfs image fixture not provided")
	}
	if !regexp.MustCompile(`^/tmp/anas-gopeed-btrfs-[A-Za-z0-9]{6}$`).MatchString(base) || os.Geteuid() != 0 {
		t.Fatal("invalid isolated fixture")
	}
	marker, err := os.ReadFile(filepath.Join(base, "fixture"))
	if err != nil || string(marker) != "anas private btrfs fixture v1\n" {
		t.Fatal("missing isolated fixture marker")
	}
	dirpath := filepath.Join(base, "mnt", "downloads")
	dir, err := os.Open(dirpath)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	baseline, err := Inspect(dir)
	if err != nil || !baseline.Enforced || baseline.Backend != "btrfs_qgroup" {
		t.Fatal("unprepared quota fixture", baseline, err)
	}
	if _, err := SetLimit(dir, 8<<20); err != nil {
		t.Fatal(err)
	}
	payload := make([]byte, 128<<10)
	if _, err := rand.Read(payload); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dirpath, "payload.bin")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	written := int64(0)
	var writeErr error
	for written < 12<<20 {
		n, err := file.Write(payload)
		written += int64(n)
		if err != nil {
			writeErr = err
			break
		}
	}
	syncErr := file.Sync()
	file.Close()
	if !errors.Is(writeErr, unix.EDQUOT) && !errors.Is(syncErr, unix.EDQUOT) {
		t.Fatal("kernel did not enforce directory quota", written, writeErr, syncErr)
	}
	// Real committed qgroup accounting, rather than task-declared sizes.
	v, err := openVolume(dir)
	if err != nil || v.sync() != nil {
		t.Fatal("cannot commit observed usage", err)
	}
	limited, err := Inspect(dir)
	if err != nil || !limited.HasLimit || limited.LimitBytes != 8<<20 || limited.ReferencedBytes == 0 {
		t.Fatal("wrong installed limit", limited, err)
	}
	if _, err := SetLimit(dir, 1); !errors.Is(err, ErrLimit) {
		t.Fatal("quota lowered below live usage", err)
	}
	unchanged, err := Inspect(dir)
	if err != nil || unchanged.LimitBytes != 8<<20 {
		t.Fatal("rejected decrease changed kernel limit", unchanged, err)
	}
	// A snapshot shares extents; reference accounting still charges the source.
	snap := filepath.Join(base, "mnt", "history")
	command := exec.Command("/usr/bin/btrfs", "subvolume", "snapshot", "-r", dirpath, snap)
	command.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	if raw, err := command.CombinedOutput(); err != nil {
		t.Fatal("private snapshot failed", err, string(raw))
	}
	if v.sync() != nil {
		t.Fatal("private snapshot commit failed")
	}
	shared, err := Inspect(dir)
	if err != nil || shared.ReferencedBytes < limited.ReferencedBytes || shared.ExclusiveBytes >= shared.ReferencedBytes {
		t.Fatal("shared extent accounting wrong", shared, err)
	}
	if _, err := SetLimit(dir, 32<<20); err != nil {
		t.Fatal("raising quota failed", err)
	}
	appendFile, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		t.Fatal(err)
	}
	n, err := io.CopyN(appendFile, strings.NewReader(strings.Repeat("resume-block", 1<<20)), 2<<20)
	if err != nil || n != 2<<20 || appendFile.Sync() != nil {
		appendFile.Close()
		t.Fatal("quota raise did not resume allocation", n, err)
	}
	appendFile.Close()
	if _, err := SetLimit(dir, 0); err != nil {
		t.Fatal("explicit unlimited failed", err)
	}
	unlimited, err := Inspect(dir)
	if err != nil || unlimited.HasLimit {
		t.Fatal("qgroup limit not removed", unlimited, err)
	}
	t.Logf("written_before_quota=%d referenced=%d exclusive_after_snapshot=%d limit_raise=33554432", written, limited.ReferencedBytes, shared.ExclusiveBytes)
}
