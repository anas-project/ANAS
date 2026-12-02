// TEST_CASES: MAILMOD-T-104
package dms

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/smtpconfig"
)

type recreateFixture struct {
	root, config, postfix, state, persistent, image string
}

func newRecreateFixture(t *testing.T) recreateFixture {
	t.Helper()
	root := t.TempDir()
	f := recreateFixture{root: root, config: filepath.Join(root, "config"),
		postfix: filepath.Join(root, "postfix"), state: filepath.Join(root, "state"),
		persistent: filepath.Join(root, "persistent"), image: filepath.Join(root, "image")}
	for _, path := range []string{f.config, f.postfix, f.persistent} {
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"active", "bounce", "corrupt", "defer", "deferred", "hold", "incoming", "maildrop"} {
		if err := os.Mkdir(filepath.Join(f.persistent, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(f.persistent, f.image); err != nil {
		t.Fatal(err)
	}
	if err := f.apply(smtpconfig.Config{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f.image); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{f.image, filepath.Join(f.image, "dev")} {
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
		// Reproduce the pinned image mode even under an owner-only test umask.
		if err := os.Chmod(path, 0755); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f recreateFixture) apply(c smtpconfig.Config) error {
	return prepareOutbound(c, f.config, f.postfix, f.state, []string{f.persistent, f.image})
}

func recreateSMTPRoute() smtpconfig.Config {
	return smtpconfig.Config{Default: "relay", Profiles: []smtpconfig.Profile{{
		ID: "relay", Provider: "smtp", Host: "smtp.example.test", Port: 587,
		TLS: "starttls", Username: "sender", Password: "synthetic-test-only",
	}}}
}

type recreateFile struct {
	Data []byte
	Mode os.FileMode
}

func (f recreateFixture) nativeSnapshot(t *testing.T) map[string]recreateFile {
	t.Helper()
	out := map[string]recreateFile{}
	for _, path := range []string{
		filepath.Join(f.postfix, "anas-relayhost"), filepath.Join(f.postfix, "anas-transport"),
		filepath.Join(f.postfix, "anas-sasl-password"), filepath.Join(f.config, "postfix-main.cf"),
		filepath.Join(f.postfix, "anas-intake-headers"), filepath.Join(f.postfix, "anas-intake-trusted-headers"),
		filepath.Join(f.config, "user-patches.sh"), filepath.Join(f.state, "public.json"),
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal("native snapshot unavailable")
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatal("native snapshot not regular")
		}
		out[path] = recreateFile{Data: data, Mode: info.Mode()}
	}
	return out
}

func TestOutboundRecreatedImageUsesOnlyProvenEmptyPersistentQueue(t *testing.T) {
	f := newRecreateFixture(t)
	if pending, err := queuePending([]string{f.persistent, f.image}); pending || !errors.Is(err, ErrUnavailable) {
		t.Fatal("fixture must retain the original dual-root rejection")
	}
	if !recreatedQueueEmpty(f.state, []string{f.persistent, f.image}) {
		t.Fatal("exact initial image with empty persisted queue was not proven")
	}
	route := recreateSMTPRoute()
	if err := f.apply(route); err != nil {
		t.Fatal("empty persisted queue blocked route change", err)
	}
	public, err := os.ReadFile(filepath.Join(f.state, "public.json"))
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(route.Public())
	if err != nil || !bytes.Equal(public, expected) || bytes.Contains(public, []byte(route.Profiles[0].Password)) {
		t.Fatal("public route state or private credential boundary changed")
	}
	for _, path := range []string{f.image, filepath.Join(f.image, "dev"), f.persistent} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatal("preparation modified spool roots")
		}
	}
	entries, err := os.ReadDir(f.image)
	if err != nil || len(entries) != 1 || entries[0].Name() != "dev" {
		t.Fatal("preparation initialized image queues")
	}
	entries, err = os.ReadDir(filepath.Join(f.image, "dev"))
	if err != nil || len(entries) != 0 {
		t.Fatal("preparation changed image dev")
	}
	if pending, err := queuePending([]string{f.persistent}); err != nil || pending {
		t.Fatal("persisted queue changed")
	}

	message := filepath.Join(f.persistent, "deferred", "controlled-item")
	content := []byte("retained queued item")
	if err := os.WriteFile(message, content, 0600); err != nil {
		t.Fatal(err)
	}
	route.Profiles[0].Password = "rotated-synthetic-test-only"
	if err := f.apply(route); err != nil {
		t.Fatal("unchanged route credential rotation blocked", err)
	}
	before := f.nativeSnapshot(t)
	route.Profiles[0].Host = "replacement.example.test"
	if err := f.apply(route); !errors.Is(err, ErrOutboundQueue) {
		t.Fatal("pending message changed delivery service", err)
	}
	after, err := os.ReadFile(message)
	if err != nil || !bytes.Equal(after, content) || !reflect.DeepEqual(before, f.nativeSnapshot(t)) {
		t.Fatal("blocked route change modified queue or native files")
	}
}

func TestOutboundRecreatedImageRejectsNonemptyMessageQueues(t *testing.T) {
	for _, name := range []string{"active", "corrupt", "deferred", "hold", "incoming", "maildrop", "saved"} {
		t.Run(name, func(t *testing.T) {
			f := newRecreateFixture(t)
			if err := os.MkdirAll(filepath.Join(f.persistent, name), 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(f.persistent, name, "controlled-item")
			content := []byte("retained queued item")
			if err := os.WriteFile(path, content, 0600); err != nil {
				t.Fatal(err)
			}
			before := f.nativeSnapshot(t)
			if recreatedQueueEmpty(f.state, []string{f.persistent, f.image}) {
				t.Fatal("nonempty queue qualified for exception")
			}
			if err := f.apply(recreateSMTPRoute()); !errors.Is(err, ErrOutboundQueue) {
				t.Fatal("nonempty queue allowed route change", err)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(after, content) || !reflect.DeepEqual(before, f.nativeSnapshot(t)) {
				t.Fatal("blocked nonempty queue changed state")
			}
		})
	}
}

func TestOutboundRecreatedImageRejectsUnknownOrUnreadableState(t *testing.T) {
	for _, mode := range []string{
		"persistent-missing", "persistent-partial", "persistent-link", "persistent-file",
		"queue-link", "queue-file", "persistent-unreadable", "queue-unreadable", "nested-queue-unreadable",
		"state-link", "state-unreadable", "image-empty", "image-partial", "image-extra-file", "image-extra-directory",
		"image-link", "image-file", "image-wrong-mode", "image-unreadable",
		"dev-link", "dev-file", "dev-nonempty-file", "dev-nonempty-directory", "dev-wrong-mode", "dev-unreadable",
	} {
		t.Run(mode, func(t *testing.T) {
			f := newRecreateFixture(t)
			before := f.nativeSnapshot(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			restore := func() {}
			switch mode {
			case "persistent-missing":
				must(os.RemoveAll(f.persistent))
			case "persistent-partial":
				must(os.Remove(filepath.Join(f.persistent, "deferred")))
			case "persistent-link":
				foreign := filepath.Join(f.root, "foreign")
				must(os.Rename(f.persistent, foreign))
				must(os.Symlink(foreign, f.persistent))
			case "persistent-file":
				must(os.RemoveAll(f.persistent))
				must(os.WriteFile(f.persistent, []byte("unknown"), 0600))
			case "queue-link":
				path := filepath.Join(f.persistent, "deferred")
				must(os.Remove(path))
				must(os.Symlink(filepath.Join(f.persistent, "active"), path))
			case "queue-file":
				path := filepath.Join(f.persistent, "deferred")
				must(os.Remove(path))
				must(os.WriteFile(path, []byte("unknown"), 0600))
			case "persistent-unreadable", "queue-unreadable", "nested-queue-unreadable":
				path := f.persistent
				if mode == "queue-unreadable" {
					path = filepath.Join(path, "deferred")
				}
				if mode == "nested-queue-unreadable" {
					path = filepath.Join(path, "deferred", "A")
					must(os.Mkdir(path, 0700))
				}
				must(os.Chmod(path, 0000))
				restore = func() { must(os.Chmod(path, 0700)) }
			case "state-link":
				other := filepath.Join(f.root, "old-state")
				must(os.Rename(f.state, other))
				must(os.Symlink(other, f.state))
			case "state-unreadable":
				must(os.Chmod(f.state, 0000))
				restore = func() { must(os.Chmod(f.state, 0700)) }
			case "image-empty":
				must(os.Remove(filepath.Join(f.image, "dev")))
			case "image-partial":
				must(os.Mkdir(filepath.Join(f.image, "active"), 0700))
			case "image-extra-file":
				must(os.WriteFile(filepath.Join(f.image, "unknown"), []byte("unknown"), 0600))
			case "image-extra-directory":
				must(os.Mkdir(filepath.Join(f.image, "unknown"), 0700))
			case "image-link":
				must(os.RemoveAll(f.image))
				must(os.Symlink(filepath.Join(f.root, "foreign-missing"), f.image))
			case "image-file":
				must(os.RemoveAll(f.image))
				must(os.WriteFile(f.image, []byte("unknown"), 0600))
			case "image-wrong-mode":
				must(os.Chmod(f.image, 0700))
			case "image-unreadable":
				must(os.Chmod(f.image, 0000))
				restore = func() { must(os.Chmod(f.image, 0755)) }
			case "dev-link":
				path := filepath.Join(f.image, "dev")
				must(os.Remove(path))
				must(os.Symlink(f.persistent, path))
			case "dev-file":
				path := filepath.Join(f.image, "dev")
				must(os.Remove(path))
				must(os.WriteFile(path, []byte("unknown"), 0600))
			case "dev-nonempty-file":
				must(os.WriteFile(filepath.Join(f.image, "dev", "unknown"), []byte("unknown"), 0600))
			case "dev-nonempty-directory":
				must(os.Mkdir(filepath.Join(f.image, "dev", "unknown"), 0700))
			case "dev-wrong-mode":
				must(os.Chmod(filepath.Join(f.image, "dev"), 0700))
			case "dev-unreadable":
				path := filepath.Join(f.image, "dev")
				must(os.Chmod(path, 0000))
				restore = func() { must(os.Chmod(path, 0755)) }
			}
			t.Cleanup(restore)
			if recreatedQueueEmpty(f.state, []string{f.persistent, f.image}) {
				t.Fatal("unknown or unreadable state qualified for exception")
			}
			err := f.apply(recreateSMTPRoute())
			restore()
			if !errors.Is(err, ErrUnavailable) {
				t.Fatal("unknown state allowed route change", err)
			}
			if !reflect.DeepEqual(before, f.nativeSnapshot(t)) {
				t.Fatal("rejected unknown state changed native files")
			}
		})
	}
}

func TestOutboundRecreatedImageRequiresPriorStateAndExactRoots(t *testing.T) {
	t.Run("no-prior-route", func(t *testing.T) {
		f := newRecreateFixture(t)
		path := filepath.Join(f.state, "public.json")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := f.apply(recreateSMTPRoute()); !errors.Is(err, ErrUnavailable) {
			t.Fatal("missing prior route accepted", err)
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("failed preparation created route state")
		}
	})
	t.Run("missing-state-directory", func(t *testing.T) {
		f := newRecreateFixture(t)
		if err := os.RemoveAll(f.state); err != nil {
			t.Fatal(err)
		}
		if recreatedQueueEmpty(f.state, []string{f.persistent, f.image}) {
			t.Fatal("missing state qualified for exception")
		}
		if err := f.apply(recreateSMTPRoute()); !errors.Is(err, ErrUnavailable) {
			t.Fatal("missing state accepted", err)
		}
	})
	t.Run("exact-two-distinct-roots", func(t *testing.T) {
		f := newRecreateFixture(t)
		for _, roots := range [][]string{nil, {f.persistent}, {f.persistent, f.persistent}, {f.persistent, f.image, f.root}} {
			if recreatedQueueEmpty(f.state, roots) {
				t.Fatal("unsupported root set qualified for exception")
			}
		}
	})
}

func TestOutboundRecreatedImageDoesNotRedefineMissingImageBehavior(t *testing.T) {
	f := newRecreateFixture(t)
	if err := os.RemoveAll(f.image); err != nil {
		t.Fatal(err)
	}
	if recreatedQueueEmpty(f.state, []string{f.persistent, f.image}) {
		t.Fatal("missing image qualified for new exception")
	}
	// This is the pre-existing queuePending behavior, outside the new exception:
	// a missing declared root is skipped if another complete root is known.
	if pending, err := queuePending([]string{f.persistent, f.image}); err != nil || pending {
		t.Fatal("original missing-image behavior changed", pending, err)
	}
	if err := f.apply(recreateSMTPRoute()); err != nil {
		t.Fatal("original path changed", err)
	}
}
