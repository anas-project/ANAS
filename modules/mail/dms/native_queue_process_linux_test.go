//go:build linux

package dms

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
)

func TestNativePostfixProcessesExitRace(t *testing.T) {
	for _, disappearance := range []error{syscall.ENOENT, syscall.ESRCH} {
		t.Run(disappearance.Error(), func(t *testing.T) {
			root := t.TempDir()
			for pid, executable := range map[string]string{"11": "master", "12": "cleanup", "13": "smtpd", "14": "unrelated"} {
				dir := filepath.Join(root, pid)
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("/usr/lib/postfix/"+executable, filepath.Join(dir, "exe")); err != nil {
					t.Fatal(err)
				}
			}
			got, err := nativePostfixProcessesAt(root, func(path string) (string, error) {
				if filepath.Base(filepath.Dir(path)) == "14" {
					return "", &os.PathError{Op: "readlink", Path: path, Err: disappearance}
				}
				return os.Readlink(path)
			})
			want := map[int]string{11: "master", 12: "cleanup", 13: "smtpd"}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v, %v; want live Postfix processes %v", got, err, want)
			}
		})
	}
}

func TestNativePostfixProcessesUnknownReadError(t *testing.T) {
	for _, failure := range []error{syscall.EACCES, syscall.EIO} {
		t.Run(failure.Error(), func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "11"), 0700); err != nil {
				t.Fatal(err)
			}
			got, err := nativePostfixProcessesAt(root, func(path string) (string, error) {
				return "", &os.PathError{Op: "readlink", Path: path, Err: failure}
			})
			if !errors.Is(err, ErrNativeAdmission) || got != nil {
				t.Fatalf("unknown read error accepted: %v, %v", got, err)
			}
		})
	}
}
