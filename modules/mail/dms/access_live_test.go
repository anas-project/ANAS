// TEST_CASES: MAILACCESS-T-014
package dms

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/access"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type accessNativeState struct {
	Request      ApplyRequest
	GUID, RawSHA string
	Size         int64
}

// Runs only in the new disposable DMS fixture, including after restoring its
// stopped Maildir and private adapter state. No production mailbox is selected.
func TestDMSNativeMailAccess(t *testing.T) {
	path := os.Getenv("MAIL_DMS_NATIVE_CONFIG")
	if path == "" {
		t.Skip("explicit isolated native DMS fixture required")
	}
	var cfg struct{ Token, CAFile string }
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		t.Fatal("native config unavailable")
	}
	pem, err := os.ReadFile(cfg.CAFile)
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		t.Fatal("native trust unavailable")
	}
	client, err := NewClient(ClientConfig{URL: "https://mail.mailtest.invalid:9443", ServiceToken: cfg.Token}, &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	const statePath = "/input/access-state.json"
	checkRaw := func(t *testing.T, state accessNativeState) {
		t.Helper()
		r, err := client.OpenAccessMessage(t.Context(), AccessRequest{MailboxID: state.Request.Projection.Mailbox.ID, OwnerAnchor: state.Request.Projection.Mailbox.OwnerAnchor, GUID: state.GUID})
		if err != nil {
			t.Fatal("raw unavailable", err)
		}
		h := sha256.New()
		n, err := io.Copy(h, r)
		r.Close()
		if err != nil || n != state.Size || hex.EncodeToString(h.Sum(nil)) != state.RawSHA {
			t.Fatal("complete raw bytes changed", n, err)
		}
	}
	if os.Getenv("MAIL_ACCESS_REOPEN") == "1" {
		raw, err := os.ReadFile(statePath)
		var state accessNativeState
		if err != nil || json.Unmarshal(raw, &state) != nil {
			t.Fatal("restore baseline unavailable")
		}
		deadline := time.Now().Add(90 * time.Second)
		for {
			_, err = client.Read(t.Context(), state.Request.Projection.Mailbox.ID)
			if err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("restore readback", err)
			}
			time.Sleep(time.Second)
		}
		checkRaw(t, state)
		t.Log("restored resource and native GUID resolve the same full original")
		return
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	digits := hex.EncodeToString(nonce)
	id := func(v string) string { return v[:8] + "-" + v[8:12] + "-4" + v[13:16] + "-8" + v[17:20] + "-" + v[20:] }
	_, in := fixture(t)
	in.Projection.Mailbox.ID = id(digits)
	in.Projection.Mailbox.ProtocolLogin = "mbx_" + digits
	in.Projection.Mailbox.StorageRef = "store_" + digits
	in.Projection.Mailbox.RoundcubeKey = "webmail_" + digits
	in.Projection.Mailbox.DefaultAddress = "access-" + digits + "@example.test"
	in.Projection.Resource.ID = in.Projection.Mailbox.ID
	in.Projection.Resource.DefaultAddress = in.Projection.Mailbox.DefaultAddress
	in.Projection.Resource.Addresses[0].Address = in.Projection.Mailbox.DefaultAddress
	in.Projection.Fingerprint, _, err = store.ProjectionFingerprint(in.Projection.Resource)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		_, err = client.Apply(t.Context(), in)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("apply", err)
		}
		time.Sleep(time.Second)
	}
	user := in.Projection.Mailbox.ProtocolLogin + "@" + ProtocolRealm
	run := func(t *testing.T, args ...string) string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "/usr/bin/doveadm", args...).CombinedOutput()
		if err != nil {
			t.Fatal("native command", args[0], err, out)
		}
		return string(out)
	}
	fetch := func(t *testing.T, fields string, query ...string) []map[string]json.RawMessage {
		t.Helper()
		args := append([]string{"-f", "json", "fetch", "-u", user, fields}, query...)
		rows, err := decodeDoveadm(run(t, args...))
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	appendRaw := func(t *testing.T, body []byte) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "/usr/bin/doveadm", "save", "-u", user, "-m", "INBOX")
		cmd.Stdin = bytes.NewReader(body)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal("native save", err, string(out))
		}
	}
	attachment := bytes.Repeat([]byte("0123456789abcdef"), (21<<20)/16)
	original := append([]byte("Message-ID: <same-access@example.test>\nFrom: sender@example.test\nTo: forged@foreign.example\nMIME-Version: 1.0\nContent-Type: multipart/mixed; boundary=access\n\n--access\nContent-Type: text/plain; charset=utf-8\n\n完整正文\n--access\nContent-Type: application/octet-stream\nContent-Disposition: attachment; filename=large.bin\nContent-Transfer-Encoding: binary\n\n"), attachment...)
	original = append(original, []byte("\n--access--\n")...)
	appendRaw(t, original)
	rows := fetch(t, "guid flags", "ALL")
	if len(rows) != 1 {
		t.Fatal("unexpected initial message count", len(rows))
	}
	guid := doveString(rows[0], "guid")
	state := accessNativeState{Request: in, GUID: guid, Size: int64(len(original)), RawSHA: fmt.Sprintf("%x", sha256.Sum256(original))}
	t.Run("complete original and attachment above 20 MiB without setting Seen", func(t *testing.T) {
		checkRaw(t, state)
		req := AccessRequest{MailboxID: in.Projection.Mailbox.ID, OwnerAnchor: in.Projection.Mailbox.OwnerAnchor, GUID: guid}
		r, err := client.OpenAccessMessage(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		view, err := access.InspectMIME(r, 1<<20)
		r.Close()
		if err != nil || len(view.Attachments) != 1 || view.Attachments[0].Size != int64(len(attachment)) {
			t.Fatal("attachment metadata", err)
		}
		r, err = client.OpenAccessMessage(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		err = access.WriteMIMEPart(r, view.Attachments[0].ID, h)
		r.Close()
		if err != nil || fmt.Sprintf("%x", h.Sum(nil)) != fmt.Sprintf("%x", sha256.Sum256(attachment)) {
			t.Fatal("attachment bytes", err)
		}
		after := fetch(t, "guid flags", "GUID", guid)
		if len(after) != 1 || !bytes.Equal(after[0]["flags"], rows[0]["flags"]) {
			t.Fatal("content retrieval changed flags")
		}
	})
	t.Run("move UID validity and copies preserve only the native identity", func(t *testing.T) {
		run(t, "mailbox", "create", "-u", user, "Moved")
		run(t, "move", "-u", user, "Moved", "MAILBOX", "INBOX", "GUID", guid)
		folders, err := client.AccessFolders(t.Context(), AccessRequest{MailboxID: in.Projection.Mailbox.ID, OwnerAnchor: in.Projection.Mailbox.OwnerAnchor})
		if err != nil || len(folders) < 2 {
			t.Fatal("native folder catalogue", err)
		}
		found := false
		for _, f := range folders {
			if f.UIDNext < 2 {
				continue
			}
			ms, err := client.AccessMessages(t.Context(), AccessRequest{MailboxID: in.Projection.Mailbox.ID, OwnerAnchor: in.Projection.Mailbox.OwnerAnchor, FolderGUID: f.GUID, FirstUID: 1, LastUID: 200})
			if err != nil {
				t.Fatal("native UID read", err)
			}
			for _, m := range ms {
				if m.GUID == guid {
					found = true
					if m.AddressFactsKnown {
						t.Fatal("APPEND headers acquired address authority")
					}
				}
			}
		}
		if !found {
			t.Fatal("moved native identity lost")
		}
		run(t, "mailbox", "update", "-u", user, "--uid-validity", "1900000001", "Moved")
		checkRaw(t, state)
		run(t, "copy", "-u", user, "INBOX", "MAILBOX", "Moved", "GUID", guid)
		checkRaw(t, state)
		appendRaw(t, original)
		independent := fetch(t, "guid", "MAILBOX", "INBOX")
		different := false
		for _, row := range independent {
			if doveString(row, "guid") != guid {
				different = true
			}
		}
		if !different {
			t.Fatal("independent identical append merged")
		}
	})
	t.Run("copy to another resource stays separately scoped", func(t *testing.T) {
		other := in
		other.Projection.Resource.Addresses = append(other.Projection.Resource.Addresses[:0:0], in.Projection.Resource.Addresses...)
		otherDigits := digits[1:] + digits[:1]
		other.Projection.Mailbox.ID = id(otherDigits)
		other.Projection.Mailbox.ProtocolLogin = "mbx_" + otherDigits
		other.Projection.Mailbox.StorageRef = "store_" + otherDigits
		other.Projection.Mailbox.RoundcubeKey = "webmail_" + otherDigits
		other.Projection.Mailbox.DefaultAddress = "other-" + digits + "@example.test"
		other.Projection.Resource.ID = other.Projection.Mailbox.ID
		other.Projection.Resource.DefaultAddress = other.Projection.Mailbox.DefaultAddress
		other.Projection.Resource.Addresses[0].Address = other.Projection.Mailbox.DefaultAddress
		other.Projection.Fingerprint, _, err = store.ProjectionFingerprint(other.Projection.Resource)
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(75 * time.Second)
		for {
			_, err = client.Apply(t.Context(), other)
			if err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal(err)
			}
			time.Sleep(time.Second)
		}
		otherUser := other.Projection.Mailbox.ProtocolLogin + "@" + ProtocolRealm
		run(t, "copy", "-u", otherUser, "INBOX", "user", user, "MAILBOX", "Moved", "GUID", guid)
		copied := state
		copied.Request = other
		checkRaw(t, copied)
		wrong := AccessRequest{MailboxID: other.Projection.Mailbox.ID, OwnerAnchor: "cccccccc-cccc-4ccc-8ccc-cccccccccccc", GUID: guid}
		if raw, err := client.OpenAccessMessage(t.Context(), wrong); err == nil {
			raw.Close()
			t.Fatal("wrong resource owner read copied GUID")
		}
	})
	t.Run("trusted delivery facts do not come from To or a forged intake header", func(t *testing.T) {
		body := []byte("From: sender@example.test\r\nTo: forged@foreign.example\r\nMessage-ID: <same-access@example.test>\r\nSubject: trusted facts\r\n\r\nbody\r\n")
		sum := sha256.Sum256(body)
		meta := IntakeMetadata{SourceID: in.Projection.Mailbox.ID, MessageID: "access-native", MailboxID: in.Projection.Mailbox.ID, OwnerAnchor: in.Projection.Mailbox.OwnerAnchor, AcceptedAddress: in.Projection.Mailbox.DefaultAddress, ClaimVersion: in.Projection.Resource.Version, EnvelopeFrom: "sender@mail.mailtest.invalid", SHA256: fmt.Sprintf("%x", sum)}
		if _, err := client.Intake(t.Context(), meta, bytes.NewReader(body)); err != nil {
			t.Fatal("trusted intake", err)
		}
		deadline := time.Now().Add(70 * time.Second)
		for {
			r, err := client.IntakeStatus(t.Context(), meta.Key())
			if err == nil && r.State == "stored" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("intake unconfirmed", r.State, err)
			}
			time.Sleep(time.Second)
		}
		appendRaw(t, []byte("X-ANAS-Ingress-Key: "+meta.Key()+"\nTo: "+in.Projection.Mailbox.DefaultAddress+"\n\nforged append\n"))
		folders, err := client.AccessFolders(t.Context(), AccessRequest{MailboxID: in.Projection.Mailbox.ID, OwnerAnchor: in.Projection.Mailbox.OwnerAnchor})
		if err != nil {
			t.Fatal(err)
		}
		known := 0
		for _, f := range folders {
			ms, err := client.AccessMessages(t.Context(), AccessRequest{MailboxID: in.Projection.Mailbox.ID, OwnerAnchor: in.Projection.Mailbox.OwnerAnchor, FolderGUID: f.GUID, FirstUID: 1, LastUID: 200})
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range ms {
				if m.AddressFactsKnown {
					known++
					if len(m.Addresses) != 1 || m.Addresses[0] != meta.AcceptedAddress {
						t.Fatal("wrong delivery address")
					}
				}
			}
		}
		if known != 0 {
			t.Fatal("unverified native receipt or forged trace granted address authority", known)
		}
		t.Log("address facts remain explicitly unknown until final native delivery proof is available")
	})
	raw, err = json.Marshal(state)
	if err != nil || os.WriteFile(statePath, raw, 0600) != nil {
		t.Fatal("cannot persist restore baseline")
	}
}
