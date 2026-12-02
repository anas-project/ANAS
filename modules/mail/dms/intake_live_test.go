// TEST_CASES: MAILMOD-T-007 MAILMOD-T-021
package dms

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/anas-project/ANAS/modules/mail/store"
	"io"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The actual private HTTP adapter, native SMTP queue, Dovecot storage/Sieve and
// hard quota. Cloud, IAM and source authorization are not part of this fixture.
func TestDMSNativeIntake(t *testing.T) {
	file := os.Getenv("MAIL_DMS_NATIVE_CONFIG")
	if file == "" {
		t.Skip("explicit native DMS fixture required; no real-host pass")
	}
	var cfg struct {
		Token, CAFile string
		IntakeQuota   bool
	}
	raw, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		t.Fatal("native intake config unavailable")
	}
	pem, err := os.ReadFile(cfg.CAFile)
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		t.Fatal("native trust unavailable")
	}
	client, err := NewClient(ClientConfig{URL: "https://mail.mailtest.invalid:9443", ServiceToken: cfg.Token}, &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots})
	if err != nil {
		t.Fatal(err)
	}
	_, in := fixture(t)
	id := "f0f0f0f0-f0f0-40f0-80f0-f0f0f0f0f0f0"
	owner := "f1f1f1f1-f1f1-41f1-81f1-f1f1f1f1f1f1"
	in.Projection.Mailbox.ID = id
	in.Projection.Mailbox.OwnerAnchor = owner
	in.Projection.Mailbox.ProtocolLogin = "mbx_" + strings.Repeat("d", 32)
	in.Projection.Mailbox.StorageRef = "store_" + strings.Repeat("e", 32)
	in.Projection.Mailbox.RoundcubeKey = "webmail_" + strings.Repeat("f", 32)
	in.Projection.Resource.ID = id
	in.Projection.Resource.OwnerAnchor = owner
	in.Projection.Resource.DefaultAddress = "native-intake@example.test"
	in.Projection.Mailbox.DefaultAddress = in.Projection.Resource.DefaultAddress
	in.Projection.Resource.Addresses[0].Address = in.Projection.Resource.DefaultAddress
	in.Projection.Fingerprint, _, err = store.ProjectionFingerprint(in.Projection.Resource)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(75 * time.Second)
	for {
		if _, err = client.Apply(t.Context(), in); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("native intake target not applied", err)
		}
		time.Sleep(time.Second)
	}
	user := in.Projection.Mailbox.ProtocolLogin + "@" + ProtocolRealm
	limit, err := command(t.Context(), "/usr/sbin/postconf", "-h", "message_size_limit")
	if err != nil || strings.TrimSpace(limit) != "27262976" {
		t.Fatal("native message size is below the fixed 25 MiB intake plus transport headers")
	}
	metadata := func(label, body string) IntakeMetadata {
		sum := sha256.Sum256([]byte(body))
		return IntakeMetadata{SourceID: "f2f2f2f2-f2f2-42f2-82f2-f2f2f2f2f2f2", MessageID: label, MailboxID: id, OwnerAnchor: owner, AcceptedAddress: in.Projection.Resource.DefaultAddress, ClaimVersion: in.Projection.Resource.Version, EnvelopeFrom: "sender@mail.mailtest.invalid", SHA256: hex.EncodeToString(sum[:])}
	}
	message := func(subject string) string {
		return "From: sender@mail.mailtest.invalid\r\nTo: forged@foreign.example\r\nX-ANAS-Ingress-Key: forged\r\n folded-forgery\r\nMessage-ID: <same-message-id@example.net>\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=intake\r\n\r\n--intake\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n实际收件正文\r\n--intake\r\nContent-Type: application/octet-stream\r\nContent-Transfer-Encoding: base64\r\n\r\nAAECA/8=\r\n--intake--\r\n"
	}
	wait := func(t *testing.T, m IntakeMetadata) IntakeReceipt {
		t.Helper()
		deadline := time.Now().Add(45 * time.Second)
		var receipt IntakeReceipt
		var err error
		for time.Now().Before(deadline) {
			receipt, err = client.IntakeStatus(t.Context(), m.Key())
			if err == nil {
				return receipt
			}
			if receipt.State == "retryable" || receipt.State == "rejected" {
				t.Fatal("native SMTP submission did not accept the fixture", receipt.State, receipt.Check, receipt.SMTPCode)
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatal("native intake delivery unconfirmed", receipt.State, receipt.Check, receipt.SMTPCode, err)
		return receipt
	}
	fetch := func(t *testing.T, m IntakeMetadata) []struct{ Mailbox, Text string } {
		t.Helper()
		record, e := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
		if e != nil || !intakeID.MatchString(record.DeliveryToken) {
			return nil
		}
		out, err := command(t.Context(), "/usr/bin/doveadm", "-f", "json", "fetch", "-u", user, "mailbox text", "HEADER", intakeHeader, record.DeliveryToken)
		var messages []struct{ Mailbox, Text string }
		if err != nil || json.Unmarshal([]byte(out), &messages) != nil {
			t.Fatal("native intake mailbox readback unavailable", err)
		}
		return messages
	}
	if os.Getenv("MAIL_DMS_PROOF_ENOSPC") == "1" {
		t.Run("full proof filesystem recovers without losing or duplicating source", func(t *testing.T) {
			const proofRoot = "/var/mail-state/anas-control/delivery-proof"
			kind, e := command(t.Context(), "/usr/bin/stat", "-f", "-c", "%T", proofRoot)
			geometry, e2 := command(t.Context(), "/usr/bin/stat", "-f", "-c", "%b:%S", proofRoot)
			if e != nil || e2 != nil || strings.TrimSpace(kind) != "tmpfs" || strings.TrimSpace(geometry) != "16:4096" {
				t.Fatal("explicit isolated 64 KiB proof tmpfs required")
			}
			fill := filepath.Join(proofRoot, ".capacity-fixture")
			f, e := os.OpenFile(fill, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				t.Fatal(e)
			}
			defer os.Remove(fill)
			exhausted := false
			for range 32 {
				_, e = f.Write(make([]byte, 4096))
				if errors.Is(e, syscall.ENOSPC) {
					exhausted = true
					break
				}
				if e != nil {
					t.Fatal(e)
				}
			}
			f.Close()
			if !exhausted {
				t.Fatal("actual proof filesystem did not report ENOSPC")
			}
			body := message("native proof filesystem full")
			m := metadata("proof-enospc", body)
			result, e := client.Intake(t.Context(), m, strings.NewReader(body))
			if e == nil || result.State == "stored" || result.State == "processed" {
				t.Fatal("full proof filesystem falsely completed")
			}
			record, e := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
			if e != nil || record.State != "retryable" || record.QueueID != "" {
				t.Fatal("proof filesystem failure not recoverable before submission", e)
			}
			if len(fetch(t, m)) != 0 {
				t.Fatal("unproven mail reached native storage")
			}
			if _, e = os.Lstat(filepath.Join(proofRoot, record.DeliveryToken, "ready.json")); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("ENOSPC published filter readiness", e)
			}
			if saved, e := os.ReadFile(filepath.Join("/var/mail-state/anas-control/intake", m.Key(), "raw.eml")); e != nil || string(saved) != body {
				t.Fatal("ENOSPC lost original")
			}
			if e = os.Remove(fill); e != nil {
				t.Fatal(e)
			}
			if _, e = client.Intake(t.Context(), m, strings.NewReader(body)); e != nil && !errors.Is(e, ErrUnavailable) && !errors.Is(e, ErrIntakePending) {
				t.Fatal(e)
			}
			if got := wait(t, m); got.State != "stored" {
				t.Fatal("same source did not recover after freeing capacity", got.State)
			}
			for range 4 {
				if _, e = client.Intake(t.Context(), m, strings.NewReader(body)); e != nil {
					t.Fatal(e)
				}
			}
			if len(fetch(t, m)) != 1 {
				t.Fatal("capacity recovery lost or duplicated source")
			}
		})
	}
	t.Run("missing protection blocks submission and receipt confirmation", func(t *testing.T) {
		if !nativeIntakeProtected(t.Context()) {
			t.Fatal("native SMTP protection not configured")
		}
		const path = "/etc/postfix/anas-intake-trusted-headers"
		const held = path + ".native-test-held"
		if _, err := os.Lstat(held); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("native protection fault fixture already exists")
		}
		if err := os.Rename(path, held); err != nil {
			t.Fatal("cannot inject missing native protection", err)
		}
		defer func() {
			if err := os.Rename(held, path); err != nil {
				t.Error("native protection fixture could not be restored", err)
			}
		}()
		m := metadata("missing-protection", message("missing protection"))
		r := intakeRecord{Metadata: m, State: "queued"}
		got, e := client.Intake(t.Context(), m, strings.NewReader(message("missing protection")))
		if !errors.Is(e, ErrUnavailable) || got.State == "stored" || got.State == "processed" {
			t.Fatal("missing protection allowed cloud submission", got.State)
		}
		record, e := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
		if e != nil || record.State != "retryable" || record.QueueID != "" || record.Check != "native-delivery" {
			t.Fatal("missing protection did not retain a known unsubmitted retry", e)
		}
		if _, e = os.Lstat(filepath.Join("/var/mail-state/anas-control/delivery-proof", record.DeliveryToken)); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("missing protection reached native proof preparation", e)
		}
		if saved, e := os.ReadFile(filepath.Join("/var/mail-state/anas-control/intake", m.Key(), "raw.eml")); e != nil || string(saved) != message("missing protection") {
			t.Fatal("unsubmitted source original lost")
		}

		if state, _ := nativeIntakeObserve(t.Context(), r, user); state != "unknown" {
			t.Fatal("missing protection allowed a receipt confirmation", state)
		}
	})
	t.Run("filter outage defers intake without storing mail and recovery succeeds", func(t *testing.T) {
		const key = "127.0.0.1:2525/inet/smtpd_milters"
		original, err := command(t.Context(), "/usr/sbin/postconf", "-h", "smtpd_milters")
		if err != nil || strings.TrimSpace(original) == "" || !nativeIntakeProtected(t.Context()) {
			t.Fatal("native filtering protection unavailable")
		}
		expanded, err := command(t.Context(), "/usr/sbin/postconf", "-xh", "smtpd_milters")
		if err != nil {
			t.Fatal("filter configuration unavailable")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		endpoint := "inet:" + listener.Addr().String()
		// Keep the port occupied but close every accepted connection before the
		// Milter handshake, avoiding dependence on an unrelated unused port.
		go func() {
			for {
				c, e := listener.Accept()
				if e != nil {
					return
				}
				c.Close()
			}
		}()
		defer listener.Close()
		restore := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			for _, args := range [][]string{{"/usr/sbin/postconf", "-e", "smtpd_milters=" + strings.TrimSpace(original)}, {"/usr/sbin/postconf", "-e", "anas_intake_native_milters=" + strings.TrimSpace(expanded)}, {"/usr/sbin/postconf", "-P", key + "=unix:" + proofMilterSocket}, {"/usr/sbin/postfix", "reload"}} {
				if _, err := command(ctx, args[0], args[1:]...); err != nil {
					t.Error("filter restoration failed", err)
				}
			}
		}
		defer restore()
		for _, args := range [][]string{{"/usr/sbin/postconf", "-e", "smtpd_milters=$anas_intake_native_milters"}, {"/usr/sbin/postconf", "-e", "anas_intake_native_milters=" + endpoint}, {"/usr/sbin/postfix", "reload"}} {
			if _, err := command(t.Context(), args[0], args[1:]...); err != nil {
				t.Fatal("cannot inject isolated filter failure", err)
			}
		}
		raw := message("temporary filter failure")
		m := metadata("native-filter-outage", raw)
		result, _ := client.Intake(t.Context(), m, strings.NewReader(raw))
		if result.State != "retryable" || result.SMTPCode < 400 || result.SMTPCode >= 500 {
			t.Fatal("filter outage did not produce an explicit temporary refusal", result.State, result.Check, result.SMTPCode)
		}
		if len(fetch(t, m)) != 0 {
			t.Fatal("unfiltered message reached mailbox")
		}
		restore()
		if !nativeIntakeProtected(t.Context()) {
			t.Fatal("filter protection not restored")
		}
		m = metadata("native-filter-recovered", raw)
		if _, err := client.Intake(t.Context(), m, strings.NewReader(raw)); err != nil && !errors.Is(err, ErrUnavailable) && !errors.Is(err, ErrIntakePending) {
			t.Fatal(err)
		}
		if receipt := wait(t, m); receipt.State != "stored" {
			t.Fatal("recovered filter did not deliver", receipt.State)
		}
		if len(fetch(t, m)) != 1 {
			t.Fatal("recovered filter message missing or duplicated")
		}
	})
	t.Run("external SMTP cannot forge a cloud intake receipt", func(t *testing.T) {
		original := message("never submitted cloud original")
		m := metadata("forged-trace-test", original)
		spoof := "From: attacker@external.example.test\r\nTo: " + in.Projection.Resource.DefaultAddress + "\r\nX-ANAS-Ingress-Key: " + m.Key() + "\r\nx-anas-ingress-key: " + m.Key() + "\r\n folded-forgery\r\nSubject: forged trace\r\n\r\nUntrusted SMTP content.\r\n"
		// Exercise the ordinary SMTP listener without automatic STARTTLS: the
		// isolated Postfix certificate does not name its loopback IP. This also
		// models a remote sender that chooses not to negotiate opportunistic TLS.
		smtpClient, err := smtp.Dial("127.0.0.1:25")
		if err != nil {
			t.Fatal("isolated public SMTP connection failed", err)
		}
		defer smtpClient.Close()
		if err = smtpClient.Hello("attacker.external.example.test"); err != nil {
			t.Fatal("isolated public SMTP greeting failed", err)
		}
		// A null reverse path is valid external SMTP (for example, a DSN) and
		// avoids relying on public DNS inside the isolated network.
		if err = smtpClient.Mail(""); err == nil {
			err = smtpClient.Rcpt(in.Projection.Resource.DefaultAddress)
		}
		if err != nil {
			t.Fatal("isolated public SMTP envelope failed", err)
		}
		data, err := smtpClient.Data()
		if err != nil {
			t.Fatal("isolated public SMTP DATA failed", err)
		}
		if _, err = io.WriteString(data, spoof); err == nil {
			err = data.Close()
		}
		if err != nil {
			t.Fatal("isolated public SMTP submission failed", err)
		}
		// Observe the spoof itself in the mailbox before checking the receipt;
		// an empty queue or delayed index is not proof of safety.
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			found, err := command(t.Context(), "/usr/bin/doveadm", "search", "-u", user, "HEADER", "Subject", "forged trace")
			if err == nil && strings.TrimSpace(found) != "" {
				reserved, err := command(t.Context(), "/usr/bin/doveadm", "search", "-u", user, "HEADER", intakeHeader, m.Key())
				if err != nil || strings.TrimSpace(reserved) != "" {
					t.Fatal("untrusted reserved headers survived SMTP cleanup")
				}
				state, _ := nativeIntakeObserve(t.Context(), intakeRecord{Metadata: m}, user)
				if state == "stored" || state == "processed" {
					t.Fatal("untrusted SMTP message forged a cloud intake receipt")
				}
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatal("isolated public SMTP processing did not complete")
	})
	t.Run("normal delivery keeps trusted target original MIME and attachment", func(t *testing.T) {
		body := message("ANAS normal intake")
		m := metadata("normal-1", body)
		if _, err := client.Intake(t.Context(), m, strings.NewReader(body)); err != nil && !errors.Is(err, ErrUnavailable) && !errors.Is(err, ErrIntakePending) {
			t.Fatal(err)
		}
		if r := wait(t, m); r.State != "stored" {
			t.Fatal("ordinary native delivery lacks stored proof", r.State)
		}
		messages := fetch(t, m)
		if len(messages) != 1 || messages[0].Mailbox != "INBOX" && messages[0].Mailbox != "Junk" {
			t.Fatal("trusted target did not receive one message under native classification")
		}
		original, _ := mail.ReadMessage(strings.NewReader(body))
		delivered, err := mail.ReadMessage(strings.NewReader(messages[0].Text))
		if err != nil {
			t.Fatal("stored MIME invalid")
		}
		left, _ := io.ReadAll(original.Body)
		right, _ := io.ReadAll(delivered.Body)
		normalize := func(b []byte) string { return strings.ReplaceAll(string(b), "\r\n", "\n") }
		journal, e := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
		if e != nil || normalize(left) != normalize(right) || delivered.Header.Get(intakeHeader) != journal.DeliveryToken || strings.Contains(messages[0].Text, "folded-forgery") {
			t.Fatal("payload or trusted trace changed")
		}
		saved, err := os.ReadFile(filepath.Join("/var/mail-state/anas-control/intake", m.Key(), "raw.eml"))
		if err != nil || string(saved) != body {
			t.Fatal("archived original was modified")
		}
		intentDir := filepath.Join("/var/mail-state/anas-control/intake", m.Key())
		journal, err = loadIntake(intentDir)
		if err != nil || journal.Metadata != m || !intakeID.MatchString(journal.DeliveryToken) {
			t.Fatal("native delivery intent not persisted", err)
		}
		token := journal.DeliveryToken
		assertNativeProofAddressFact(t, client, m, token)
		intentInfo, err := os.Lstat(filepath.Join(intentDir, "delivery-intent.json"))
		if err != nil || !intentInfo.Mode().IsRegular() || intentInfo.Mode().Perm() != 0600 {
			t.Fatal("native delivery intent is not private", err)
		}
		var wg sync.WaitGroup
		failures := make(chan error, 8)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := client.Intake(t.Context(), m, strings.NewReader(body))
				failures <- err
			}()
		}
		wg.Wait()
		close(failures)
		for err := range failures {
			if err != nil {
				t.Fatal("concurrent duplicate intake", err)
			}
		}
		if len(fetch(t, m)) != 1 {
			t.Fatal("duplicate cloud fetch made another mailbox copy")
		}
		before, err := command(t.Context(), "/usr/bin/supervisorctl", "-c", "/etc/supervisor/supervisord.conf", "pid", "anas-mail-dms")
		if err != nil || strings.TrimSpace(before) == "" {
			t.Fatal("native adapter PID unavailable")
		}
		if _, err = command(t.Context(), "/usr/bin/supervisorctl", "-c", "/etc/supervisor/supervisord.conf", "restart", "anas-mail-dms"); err != nil {
			t.Fatal("native adapter restart failed", err)
		}
		after, err := command(t.Context(), "/usr/bin/supervisorctl", "-c", "/etc/supervisor/supervisord.conf", "pid", "anas-mail-dms")
		if err != nil || strings.TrimSpace(after) == strings.TrimSpace(before) {
			t.Fatal("native adapter did not actually restart")
		}
		journal, err = loadIntake(intentDir)
		if err != nil || journal.Metadata != m || journal.DeliveryToken != token {
			t.Fatal("native restart did not preserve the same private delivery intent", err)
		}
		wait(t, m)
		if _, err = client.Intake(t.Context(), m, strings.NewReader(body)); err != nil || len(fetch(t, m)) != 1 {
			t.Fatal("native restart lost the intake receipt or repeated delivery", err)
		}
		confirmed := wait(t, m)
		for range 2 {
			released, e := client.ReleaseIntake(t.Context(), confirmed)
			if e != nil || !released.RawReleased {
				t.Fatal("native redundant original release failed", e)
			}
		}
		if _, e := os.Lstat(filepath.Join("/var/mail-state/anas-control/intake", m.Key(), "raw.eml")); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("redundant raw remained", e)
		}
		if _, e := client.Intake(t.Context(), m, strings.NewReader(body)); e != nil || len(fetch(t, m)) != 1 {
			t.Fatal("cleanup changed mailbox or deduplication", e)
		}
		assertNativeProofAddressFact(t, client, m, token)
	})
	t.Run("native filter rejects GTUBE without final receipt", func(t *testing.T) {
		body := "From: sender@mail.mailtest.invalid\r\nTo: forged@foreign.example\r\nSubject: native GTUBE rejection\r\n\r\nXJS*C4JDBQADN1.NSBN3*2IDNEN*GTUBE-STANDARD-ANTI-UBE-TEST-EMAIL*C.34X\r\n"
		m := metadata("native-gtube", body)
		result, e := client.Intake(t.Context(), m, strings.NewReader(body))
		if e == nil || result.State == "stored" || result.State == "processed" || result.SMTPCode < 400 {
			t.Fatal("native GTUBE filter did not reject before delivery", result.State, result.Check, result.SMTPCode)
		}
		if len(fetch(t, m)) != 0 {
			t.Fatal("rejected GTUBE reached a native mailbox")
		}
		record, e := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = os.Lstat(filepath.Join("/var/mail-state/anas-control/delivery-proof", record.DeliveryToken, "ready.json")); !errors.Is(e, os.ErrNotExist) {
			t.Fatal("rejected GTUBE created final filter proof")
		}
		if saved, e := os.ReadFile(filepath.Join("/var/mail-state/anas-control/intake", m.Key(), "raw.eml")); e != nil || string(saved) != body {
			t.Fatal("rejected original lost")
		}
	})
	t.Run("full native proof above twenty MiB", func(t *testing.T) {
		if cfg.IntakeQuota || os.Getenv("MAIL_DMS_PROOF_LARGE") != "1" {
			t.Skip("explicit full-size native proof fixture required")
		}
		body := "From: sender@mail.mailtest.invalid\r\nTo: forged@foreign.example\r\nSubject: full native proof large\r\nContent-Type: text/plain\r\n\r\n" + strings.Repeat(strings.Repeat("x", 70)+"\r\n", 300000)
		m := metadata("native-large-proof", body)
		if len(body) <= 20<<20 {
			t.Fatal("large native fixture too small")
		}
		if _, e := client.Intake(t.Context(), m, strings.NewReader(body)); e != nil && !errors.Is(e, ErrUnavailable) && !errors.Is(e, ErrIntakePending) {
			t.Fatal(e)
		}
		if r := wait(t, m); r.State != "stored" {
			t.Fatal("large native proof did not establish full stored receipt", r.State)
		}
		record, e := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
		if e != nil {
			t.Fatal(e)
		}
		assertNativeProofAddressFact(t, client, m, record.DeliveryToken)
		if saved, e := os.ReadFile(filepath.Join("/var/mail-state/anas-control/intake", m.Key(), "raw.eml")); e != nil || string(saved) != body {
			t.Fatal("large native original was truncated")
		}
	})
	const config = "/etc/dovecot/conf.d/98-anas-intake-test.conf"
	const script = "/var/mail-state/anas-intake-test.sieve"
	for _, path := range []string{config, script} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("native filter fixture conflicts with existing file")
		}
	}
	t.Cleanup(func() {
		os.Remove(config)
		os.Remove(script)
		command(context.Background(), "/usr/sbin/dovecot", "reload")
	})
	if err := os.WriteFile(script, []byte(`require ["fileinto"]; if header :is "Subject" "ANAS filter intake" { fileinto "IngressFiltered"; stop; } if header :is "Subject" "ANAS discard intake" { discard; stop; }`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(script, 5000, 5000); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("sieve_script anas_intake_test {\n type = before\n path = "+script+"\n}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"/usr/bin/doveadm", "mailbox", "create", "-u", user, "IngressFiltered"}, {"/usr/bin/doveconf", "-n"}, {"/usr/sbin/dovecot", "reload"}} {
		if _, err := command(t.Context(), args[0], args[1:]...); err != nil {
			t.Fatal("native filter configuration failed", err)
		}
	}
	time.Sleep(500 * time.Millisecond)
	if os.Getenv("MAIL_DMS_FILTER_EDITS") == "1" {
		t.Run("real filter edits remain bound through Postfix and Sieve", func(t *testing.T) {
			originalFilter, e := command(t.Context(), "/usr/sbin/postconf", "-xh", "smtpd_milters")
			if e != nil || !nativeRspamdEndpoint.MatchString(strings.TrimSpace(originalFilter)) {
				t.Fatal("fixed original filter unavailable")
			}
			restore := func() {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				command(ctx, "/usr/sbin/postconf", "-e", "anas_intake_native_milters="+strings.TrimSpace(originalFilter))
				command(ctx, "/usr/sbin/postfix", "reload")
			}
			defer restore()
			for _, mode := range []string{"modify", "unsupported"} {
				t.Run(mode, func(t *testing.T) {
					proxy := exec.CommandContext(t.Context(), "python3", "/input/filter_edits.py", mode)
					stdout, e := proxy.StdoutPipe()
					if e != nil {
						t.Fatal(e)
					}
					if e = proxy.Start(); e != nil {
						t.Fatal(e)
					}
					defer func() { proxy.Process.Kill(); proxy.Wait() }()
					portText, e := bufio.NewReader(stdout).ReadString('\n')
					port, e2 := strconv.Atoi(strings.TrimSpace(portText))
					if e != nil || e2 != nil || port < 1 || port > 65535 {
						t.Fatal("isolated filter edit fixture did not start")
					}
					if _, e = command(t.Context(), "/usr/sbin/postconf", "-e", "anas_intake_native_milters=inet:127.0.0.1:"+strconv.Itoa(port)); e != nil {
						t.Fatal(e)
					}
					if _, e = command(t.Context(), "/usr/sbin/postfix", "reload"); e != nil {
						t.Fatal(e)
					}
					body := "From: sender@mail.mailtest.invalid\r\nTo: forged@foreign.example\r\nSubject: before filter change\r\nX-Repeat: first\r\n folded first\r\nX-Repeat: second\r\n\r\nOriginal body\r\n"
					m := metadata("actual-product-filter-"+mode, body)
					result, e := client.Intake(t.Context(), m, strings.NewReader(body))
					if mode == "unsupported" {
						if e == nil || result.SMTPCode < 400 || result.SMTPCode >= 500 || len(fetch(t, m)) != 0 {
							t.Fatal("unsupported filter operation did not defer before delivery", result.State, result.SMTPCode)
						}
						record, e := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
						if e != nil {
							t.Fatal(e)
						}
						if _, e = os.Lstat(filepath.Join("/var/mail-state/anas-control/delivery-proof", record.DeliveryToken, "ready.json")); !errors.Is(e, os.ErrNotExist) {
							t.Fatal("unsupported filter operation published proof")
						}
						return
					}
					if e != nil && !errors.Is(e, ErrUnavailable) {
						t.Fatal(e)
					}
					if result := wait(t, m); result.State != "stored" {
						t.Fatal("actual filter transformation lost exact proof", result.State)
					}
					rows := fetch(t, m)
					if len(rows) != 1 || rows[0].Mailbox != "IngressFiltered" {
						t.Fatal("filtered subject did not reach actual Sieve")
					}
					parsed, e := mail.ReadMessage(strings.NewReader(rows[0].Text))
					if e != nil {
						t.Fatal(e)
					}
					if parsed.Header.Get("Subject") != "ANAS filter intake" || parsed.Header.Get("X-Proof-Filtered") != "yes" || len(parsed.Header["X-Repeat"]) != 1 || parsed.Header.Get("X-Repeat") != "second" {
						t.Fatal("native header edits differ from expected full proof")
					}
					filteredBody, e := io.ReadAll(parsed.Body)
					if e != nil || strings.ReplaceAll(string(filteredBody), "\r\n", "\n") != "Complete replacement body\n.dot after filtering\n" {
						t.Fatal("native body replacement differs from full proof")
					}
					record, e := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
					if e != nil {
						t.Fatal(e)
					}
					assertNativeProofAddressFact(t, client, m, record.DeliveryToken)
					if saved, e := os.ReadFile(filepath.Join("/var/mail-state/anas-control/intake", m.Key(), "raw.eml")); e != nil || string(saved) != body {
						t.Fatal("filter edits changed archived original")
					}
				})
			}
		})
	}
	t.Run("native Sieve stores in selected folder", func(t *testing.T) {
		body := message("ANAS filter intake")
		m := metadata("filter-1", body)
		client.Intake(t.Context(), m, strings.NewReader(body))
		wait(t, m)
		rows := fetch(t, m)
		if len(rows) != 1 || rows[0].Mailbox != "IngressFiltered" {
			t.Fatal("native Sieve was bypassed")
		}
	})
	t.Run("native discard is processed without claiming inbox storage", func(t *testing.T) {
		body := message("ANAS discard intake")
		m := metadata("discard-1", body)
		client.Intake(t.Context(), m, strings.NewReader(body))
		if r := wait(t, m); r.State != "processed" {
			t.Fatal("discard was falsely called mailbox storage")
		}
		if len(fetch(t, m)) != 0 {
			t.Fatal("native discard was bypassed")
		}
	})
	if cfg.IntakeQuota {
		t.Run("native hard quota preserves source as unconfirmed", func(t *testing.T) {
			// Keep SMTP lines below 998 bytes. A multi-megabyte single line is
			// folded by Postfix and rejected by the content proof before the
			// native mailbox quota can be exercised.
			body := "From: sender@mail.mailtest.invalid\r\nTo: forged@foreign.example\r\nSubject: ANAS over quota\r\n\r\n" + strings.Repeat("quota-test-body \r\n", 140000)
			m := metadata("quota-1", body)
			receipt, err := client.Intake(t.Context(), m, strings.NewReader(body))
			if err == nil || receipt.State == "stored" || receipt.State == "processed" {
				t.Fatal("over-quota mail marked delivered")
			}
			deadline := time.Now().Add(25 * time.Second)
			found := false
			for time.Now().Before(deadline) {
				q, _ := command(t.Context(), "/usr/sbin/postqueue", "-j")
				if strings.Contains(strings.ToLower(q), "quota") || strings.Contains(strings.ToLower(q), "mailbox is full") {
					found = true
					break
				}
				// Native policy may bounce an oversized message permanently.
				// This still cannot acknowledge the cloud source as delivered.
				journal, _ := loadIntake(filepath.Join("/var/mail-state/anas-control/intake", m.Key()))
				for _, line := range strings.Split(intakeLogs(), "\n") {
					if journal.QueueID != "" && strings.Contains(line, "]: "+journal.QueueID+": ") && (strings.Contains(strings.ToLower(line), "quota") || strings.Contains(strings.ToLower(line), "mailbox is full")) {
						found = true
					}
				}
				if found {
					break
				}
				time.Sleep(250 * time.Millisecond)
			}
			if !found {
				t.Fatal("native quota failure not observed in the managed queue")
			}
			// IntakeStatus derives native-quota from the durable nativeFailure
			// record bound to this exact intake and target, not from queue text.
			final, statusErr := client.IntakeStatus(t.Context(), m.Key())
			if statusErr == nil || final.Check != "native-quota" || final.SMTPCode < 400 || final.SMTPCode > 599 || final.State == "stored" || final.State == "processed" {
				t.Fatal("durable native quota refusal missing", final.State, final.Check, final.SMTPCode)
			}
			if saved, err := os.ReadFile(filepath.Join("/var/mail-state/anas-control/intake", m.Key(), "raw.eml")); err != nil || string(saved) != body {
				t.Fatal("quota refusal lost or changed the source original")
			}
			if len(fetch(t, m)) != 0 {
				t.Fatal("quota failed to prevent storage")
			}
		})
	}
}

func assertNativeProofAddressFact(t *testing.T, client *Client, m IntakeMetadata, token string) {
	t.Helper()
	var stored proofStored
	if readProofJSON(filepath.Join("/var/mail-state/anas-control/delivery-proof", token), "stored.json", &stored) != nil {
		t.Fatal("actual GUID/content proof was not sealed")
	}
	in := AccessRequest{MailboxID: m.MailboxID, OwnerAnchor: m.OwnerAnchor}
	folders, err := client.AccessFolders(t.Context(), in)
	if err != nil {
		t.Fatal("native proof folder observation failed", err)
	}
	found := false
	for _, folder := range folders {
		for first := uint64(1); first < folder.UIDNext; first += 200 {
			in.FolderGUID, in.FirstUID, in.LastUID = folder.GUID, first, min(first+199, folder.UIDNext-1)
			messages, err := client.AccessMessages(t.Context(), in)
			if err != nil {
				t.Fatal("native proof message observation failed", err)
			}
			for _, message := range messages {
				if message.GUID != stored.GUID {
					continue
				}
				if !message.AddressFactsKnown || len(message.Addresses) != 1 || message.Addresses[0] != m.AcceptedAddress || message.SHA256 != stored.NativeSHA256 {
					t.Fatal("trusted envelope fact or content witness missing")
				}
				found = true
			}
		}
	}
	if !found {
		t.Fatal("sealed native GUID not observed")
	}
	in.GUID, in.ExpectedSHA256 = stored.GUID, stored.NativeSHA256
	raw, err := client.OpenAccessMessage(t.Context(), in)
	if err != nil {
		t.Fatal("sealed full original unavailable", err)
	}
	h := sha256.New()
	size, err := io.Copy(h, raw)
	raw.Close()
	if err != nil || size != stored.NativeSize || hex.EncodeToString(h.Sum(nil)) != stored.NativeSHA256 {
		t.Fatal("actual original does not match the sealed native digest")
	}
	in.ExpectedSHA256 = strings.Repeat("f", 64)
	if raw, err := client.OpenAccessMessage(t.Context(), in); !errors.Is(err, ErrConflict) {
		if raw != nil {
			raw.Close()
		}
		t.Fatal("wrong source witness was accepted", err)
	}
}
