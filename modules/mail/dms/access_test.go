// TEST_CASES: MAILACCESS-T-011
package dms

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateContentCannotSelectPathsOwnersOrCommands(t *testing.T) {
	a, req := fixture(t)
	if _, err := a.Apply(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	in := AccessRequest{MailboxID: req.Projection.Mailbox.ID, OwnerAnchor: req.Projection.Mailbox.OwnerAnchor, GUID: "native-guid"}
	a.accessCommand = func(ctx context.Context, name string, args ...string) (string, error) {
		if name != "/usr/bin/doveadm" || strings.Contains(strings.Join(args, " "), "../") {
			t.Fatal("untrusted command")
		}
		return `[{"guid":"native-guid","storageid":"native-guid"}]`, nil
	}
	a.accessMailRoot = t.TempDir()
	root := filepath.Join(a.accessMailRoot, req.Projection.Mailbox.StorageRef)
	if err := os.MkdirAll(filepath.Join(root, "new"), 0700); err != nil {
		t.Fatal(err)
	}
	const original = "From: alice@example.test\r\n\r\ncomplete original\x00\xff"
	if err := os.WriteFile(filepath.Join(root, "new", "native-guid"), []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := a.OpenAccessMessage(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	r.Close()
	if err != nil || string(raw) != original {
		t.Fatal("raw bytes changed", err)
	}
	in.ExpectedSHA256 = proofDigest([]byte(original))
	verified, err := a.OpenAccessMessage(t.Context(), in)
	if err != nil {
		t.Fatal("sealed source content unavailable", err)
	}
	verified.Close()
	if err := os.WriteFile(filepath.Join(root, "new", "native-guid"), []byte("changed bytes under the same native GUID"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenAccessMessage(t.Context(), in); !errors.Is(err, ErrConflict) {
		t.Fatal("sealed address fact admitted different source bytes", err)
	}
	if err := os.WriteFile(filepath.Join(root, "new", "native-guid"), []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	for _, guid := range []string{"../escape", "--option", "a/b", "a\nb", "*"} {
		bad := in
		bad.GUID = guid
		if _, err := a.OpenAccessMessage(t.Context(), bad); !errors.Is(err, ErrConflict) {
			t.Fatal("unsafe identifier accepted")
		}
	}
	bad := in
	bad.OwnerAnchor = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	if _, err := a.OpenAccessMessage(t.Context(), bad); !errors.Is(err, ErrConflict) {
		t.Fatal("wrong owner accepted")
	}
	if err := os.Remove(filepath.Join(root, "new", "native-guid")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "outside"), filepath.Join(root, "new", "native-guid")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.OpenAccessMessage(t.Context(), in); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("symlink considered a message", err)
	}
}
func TestNativeUIDNumbersAndHeaderHintsDoNotGrantAddresses(t *testing.T) {
	a, req := fixture(t)
	if _, err := a.Apply(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	a.accessCommand = func(_ context.Context, _ string, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "mailbox status") {
			return `[{"guid":"11111111111111111111111111111111","uidvalidity":12,"uidnext":2}]`, nil
		}
		return `[{"guid":"native-guid","uid":"1","date.received.unixtime":"1730000000","size.physical":"99","hdr.X-ANAS-Ingress-Key":"` + strings.Repeat("a", 64) + `"}]`, nil
	}
	in := AccessRequest{MailboxID: req.Projection.Mailbox.ID, OwnerAnchor: req.Projection.Mailbox.OwnerAnchor}
	folders, err := a.AccessFolders(t.Context(), in)
	if err != nil || len(folders) != 1 || folders[0].UIDNext != 2 {
		t.Fatal("catalogue", err)
	}
	in.FolderGUID = folders[0].GUID
	in.FirstUID = 1
	in.LastUID = 1
	messages, err := a.AccessMessages(t.Context(), in)
	if err != nil || len(messages) != 1 || messages[0].AddressFactsKnown || len(messages[0].Addresses) != 0 {
		b, _ := json.Marshal(messages)
		t.Fatal("header manufactured address authority", err, string(b))
	}
	in.LastUID = 201
	if _, err := a.AccessMessages(t.Context(), in); !errors.Is(err, ErrConflict) {
		t.Fatal("unbounded native page accepted")
	}
}
