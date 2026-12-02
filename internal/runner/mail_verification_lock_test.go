// TEST_CASES: MAILMOD-T-111
package runner

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
)

func bindingLayoutSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	rows := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		value := info.Mode().String()
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			value += fmt.Sprintf("/%x", sha256.Sum256(raw))
		} else if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			value += "/" + target
		}
		rows[relative] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestMailVerificationReadLockNeverInitializesOrRepairs(t *testing.T) {
	for _, name := range []string{"existing", "missing-lock", "lock-mode", "lock-symlink", "lock-hardlink", "lock-directory", "base-mode", "state-mode", "missing-state", "missing-base"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			base := filepath.Join(root, ".anas")
			path := filepath.Join(base, "state", "lock")
			bindingWrite(t, path, []byte("existing lock bytes"))
			var err error
			switch name {
			case "missing-lock":
				err = os.Remove(path)
			case "lock-mode":
				err = os.Chmod(path, 0644)
			case "lock-symlink":
				if err = os.Rename(path, path+".original"); err == nil {
					err = os.Symlink(path+".original", path)
				}
			case "lock-hardlink":
				err = os.Link(path, path+".second")
			case "lock-directory":
				if err = os.Remove(path); err == nil {
					err = os.Mkdir(path, 0700)
				}
			case "base-mode":
				err = os.Chmod(base, 0750)
			case "state-mode":
				err = os.Chmod(filepath.Dir(path), 0750)
			case "missing-state":
				err = os.RemoveAll(filepath.Dir(path))
			case "missing-base":
				err = os.RemoveAll(base)
			}
			if err != nil {
				t.Fatal(err)
			}
			before := bindingLayoutSnapshot(t, root)
			unlock, err := acquireMailBindingReadLock(t.Context(), base)
			if (err == nil) != (name == "existing") {
				t.Fatal("invalid existing-lock admission")
			}
			if unlock != nil {
				unlock()
			}
			if !reflect.DeepEqual(before, bindingLayoutSnapshot(t, root)) {
				t.Fatal("read lock created, repaired or rewrote filesystem state")
			}
		})
	}
}

func TestMailVerificationReadLockSharesAndCancelsWithoutRecovery(t *testing.T) {
	base := filepath.Join(t.TempDir(), ".anas")
	path := filepath.Join(base, "state", "lock")
	bindingWrite(t, path, nil)
	first, err := acquireMailBindingReadLock(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	second, err := acquireMailBindingReadLock(t.Context(), base)
	if err != nil {
		first()
		t.Fatal("shared readers excluded each other")
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		first()
		second()
		t.Fatal(err)
	}
	defer file.Close()
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	first()
	second()
	if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
		t.Fatal("read did not retain the lifecycle shared lock")
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal("read lock leaked after release")
	}
	defer syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	started := time.Now()
	if unlock, err := acquireMailBindingReadLock(ctx, base); !errors.Is(err, context.DeadlineExceeded) || unlock != nil {
		t.Fatal("canceled shared read was admitted")
	}
	if time.Since(started) > time.Second {
		t.Fatal("read lock did not honor its context deadline")
	}
}
