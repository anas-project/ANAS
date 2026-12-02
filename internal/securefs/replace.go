package securefs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
)

// ReplaceFile atomically replaces one private file and syncs the containing
// directory. The caller must hold its store's process/file lock. A failed sync
// is an uncertain outcome: callers must fail closed instead of reporting a
// durable mutation. This helper never loosens existing permissions.
func ReplaceFile(dir, name string, body []byte) error {
	if name == "." || name == ".." || filepath.Base(name) != name {
		return errors.New("invalid private file name")
	}
	d, created, err := OpenDirectory(dir, "private state")
	if err != nil {
		return err
	}
	defer d.Close()
	if err := SyncCreatedDirectoryEntries(created); err != nil {
		return err
	}
	target := filepath.Join(dir, name)
	if info, err := os.Lstat(target); err == nil {
		if err := ValidateFileInfo(info, "private state file"); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".replace-"+hex.EncodeToString(random[:]))
	f, err := CreateExclusiveNamedFile(tmp, "private state temporary file")
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err := WriteAll(f, body); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := VerifyOpenDirectory(d, dir, "private state"); err != nil {
		return err
	}
	if err := os.Rename(tmp, target); err != nil {
		return err
	}
	if err := d.Sync(); err != nil {
		return err
	}
	return VerifyOpenDirectory(d, dir, "private state")
}
