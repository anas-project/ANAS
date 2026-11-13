// TEST_CASES: MAILMOD-T-007
package dms

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// This is deliberately a separate, explicitly enabled real-container test.
// It kills the actual Go proof owner while native Postfix/Rspamd/Dovecot keep
// running. No process-kill option exists in the production executable.
func TestDMSNativeProofProcessCrash(t *testing.T) {
	if os.Getenv("MAIL_DMS_PROOF_CRASH") != "1" || os.Getenv("MAIL_DMS_NATIVE_CONFIG") != "/input/native.json" {
		t.Skip("explicit isolated native proof crash fixture required")
	}
	var cfg struct {
		Host, Token, CertFile, KeyFile string
		CapacityBytes                  int64
	}
	raw, err := os.ReadFile("/input/dms.json")
	if err != nil || json.Unmarshal(raw, &cfg) != nil {
		t.Fatal("private crash configuration unavailable")
	}
	phase := os.Getenv("MAIL_DMS_PROOF_CRASH_CHILD")
	if phase != "" {
		a := &Adapter{StateDir: "/var/mail-state/anas-control", ConfigDir: "/tmp/docker-mailserver", CapacityBytes: cfg.CapacityBytes}
		closeProof, e := a.StartNativeProof(t.Context())
		if e != nil {
			t.Fatal(e)
		}
		defer closeProof()
		signal := os.NewFile(3, "checkpoint")
		a.nativeProof.checkpoint = func(name string) {
			if name == phase {
				fmt.Fprintln(signal, name)
				select {}
			}
		}
		server := &http.Server{Addr: ":9443", Handler: Handler{Adapter: a, Token: cfg.Token, Host: cfg.Host}, ReadHeaderTimeout: 3 * time.Second}
		identity, e := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
		if e != nil {
			t.Fatal(e)
		}
		listener, e := tls.Listen("tcp", ":9443", &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{identity}})
		if e != nil {
			t.Fatal(e)
		}
		go func() {
			if e := server.Serve(listener); e != nil {
				os.Exit(74)
			}
		}()
		for until := time.Now().Add(30 * time.Second); !a.nativeProof.ready(); {
			if time.Now().After(until) {
				os.Exit(75)
			}
			time.Sleep(25 * time.Millisecond)
		}
		fmt.Fprintln(signal, "ready")
		<-t.Context().Done()
		return
	}
	roots := x509.NewCertPool()
	pem, e := os.ReadFile(cfg.CertFile)
	if e != nil || !roots.AppendCertsFromPEM(pem) {
		t.Fatal("crash trust unavailable")
	}
	client, e := NewClient(ClientConfig{URL: "https://mail.mailtest.invalid:9443", ServiceToken: cfg.Token}, &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots})
	if e != nil {
		t.Fatal(e)
	}
	_, in := fixture(t)
	in.Projection.Mailbox.ID = "c0c0c0c0-c0c0-40c0-80c0-c0c0c0c0c0c0"
	in.Projection.Mailbox.OwnerAnchor = "c1c1c1c1-c1c1-41c1-81c1-c1c1c1c1c1c1"
	in.Projection.Mailbox.ProtocolLogin = "mbx_" + strings.Repeat("6", 32)
	in.Projection.Mailbox.StorageRef = "store_" + strings.Repeat("7", 32)
	in.Projection.Mailbox.RoundcubeKey = "webmail_" + strings.Repeat("8", 32)
	in.Projection.Mailbox.DefaultAddress = "proof-crash@example.test"
	in.Projection.Resource.ID, in.Projection.Resource.OwnerAnchor = in.Projection.Mailbox.ID, in.Projection.Mailbox.OwnerAnchor
	in.Projection.Resource.DefaultAddress = in.Projection.Mailbox.DefaultAddress
	in.Projection.Resource.Addresses[0].Address = in.Projection.Mailbox.DefaultAddress
	in.Projection.Fingerprint, _, e = store.ProjectionFingerprint(in.Projection.Resource)
	if e != nil {
		t.Fatal(e)
	}
	for until := time.Now().Add(75 * time.Second); ; {
		if _, e = client.Apply(t.Context(), in); e == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("crash target apply failed", e)
		}
		time.Sleep(time.Second)
	}
	user := in.Projection.Mailbox.ProtocolLogin + "@" + ProtocolRealm
	supervisor := func(action string) {
		t.Helper()
		if _, e := commandWithin(t.Context(), 20*time.Second, "/usr/bin/supervisorctl", "-c", "/etc/supervisor/supervisord.conf", action, "anas-mail-dms"); e != nil {
			t.Fatal("own proof supervisor action failed", action, e)
		}
	}
	t.Cleanup(func() {
		commandWithin(context.Background(), 20*time.Second, "/usr/bin/supervisorctl", "-c", "/etc/supervisor/supervisord.conf", "start", "anas-mail-dms")
	})
	runID, e := newIntakeDeliveryToken()
	if e != nil {
		t.Fatal(e)
	}
	phases := []string{}
	for _, name := range []string{"intent.json", "input.eml", "filtered.eml", "ready.json", "delivery.eml", "started.json", "native-attempt-started", "native-attempt-complete", "completed.json", "stored.json"} {
		for _, edge := range []string{"before_commit", "after_commit", "durable"} {
			phases = append(phases, name+"."+edge)
		}
	}
	phases = append(phases, "before_native", "after_native", "before_response")
	for number, phase := range phases {
		t.Run(phase, func(t *testing.T) {
			queue, e := command(t.Context(), "/usr/sbin/postqueue", "-j")
			if e != nil || strings.TrimSpace(queue) != "" {
				t.Fatal("crash fixture requires empty native queue before each case")
			}
			supervisor("stop")
			reader, writer, e := os.Pipe()
			if e != nil {
				t.Fatal(e)
			}
			defer reader.Close()
			child := exec.Command(os.Args[0], "-test.run", "^TestDMSNativeProofProcessCrash$", "-test.timeout", "120s")
			child.Env = append(os.Environ(), "MAIL_DMS_PROOF_CRASH_CHILD="+phase)
			child.ExtraFiles = []*os.File{writer}
			var childLog bytes.Buffer
			child.Stdout = &childLog
			child.Stderr = &childLog
			if e = child.Start(); e != nil {
				t.Fatal(e)
			}
			writer.Close()
			killed := false
			defer func() {
				if !killed {
					child.Process.Kill()
					child.Wait()
				}
			}()
			lines := make(chan string, 4)
			go func() {
				s := bufio.NewScanner(reader)
				for s.Scan() {
					lines <- s.Text()
				}
				close(lines)
			}()
			expect := func(want string) {
				t.Helper()
				select {
				case got := <-lines:
					if got != want {
						t.Fatalf("child checkpoint mismatch: got %q want %q", got, want)
					}
				case <-time.After(45 * time.Second):
					t.Fatal("actual child did not reach checkpoint", want)
				}
			}
			expect("ready")
			original := fmt.Sprintf("From: probe@example.test\r\nTo: forged@foreign.example\r\nDate: Thu, 01 Jan 2026 00:00:00 +0000\r\nMessage-ID: <proof-crash-%d@example.test>\r\nSubject: crash-%d\r\n\r\nComplete synthetic payload %d.\r\n", number, number, number)
			metadata := IntakeMetadata{SourceID: "c2c2c2c2-c2c2-42c2-82c2-c2c2c2c2c2c2", MessageID: fmt.Sprintf("proof-crash-%s-%d", runID[:16], number), MailboxID: in.Projection.Mailbox.ID, OwnerAnchor: in.Projection.Mailbox.OwnerAnchor, AcceptedAddress: in.Projection.Mailbox.DefaultAddress, ClaimVersion: in.Projection.Resource.Version, SHA256: proofDigest([]byte(original))}
			requestCtx, stopRequest := context.WithCancel(t.Context())
			defer stopRequest()
			requestDone := make(chan struct{})
			go func() {
				defer close(requestDone)
				client.Intake(requestCtx, metadata, strings.NewReader(original))
				for {
					select {
					case <-requestCtx.Done():
						return
					default:
					}
					client.IntakeStatus(requestCtx, metadata.Key())
					time.Sleep(25 * time.Millisecond)
				}
			}()
			expect(phase)
			oldPID := child.Process.Pid
			if e = child.Process.Kill(); e != nil {
				t.Fatal(e)
			}
			e = child.Wait()
			killed = true
			if e == nil || child.ProcessState.Success() {
				t.Fatal("proof owner was not actually killed")
			}
			stopRequest()
			select {
			case <-requestDone:
			case <-time.After(5 * time.Second):
				t.Fatal("cancelled crash request did not stop")
			}
			// Stop the status poll before restarting the production proof owner.
			// It carries no delivery request and cannot resubmit an uncertain message.
			supervisor("start")
			for until := time.Now().Add(30 * time.Second); ; {
				if _, e = client.Read(t.Context(), in.Projection.Mailbox.ID); e == nil {
					break
				}
				if time.Now().After(until) {
					t.Fatal("production owner not ready after restart", e)
				}
				time.Sleep(100 * time.Millisecond)
			}
			pid, e := command(t.Context(), "/usr/bin/supervisorctl", "-c", "/etc/supervisor/supervisord.conf", "pid", "anas-mail-dms")
			if e != nil || strings.TrimSpace(pid) == "0" || strings.TrimSpace(pid) == fmt.Sprint(oldPID) {
				t.Fatal("production owner did not actually restart")
			}

			dir := filepath.Join("/var/mail-state/anas-control/intake", metadata.Key())
			record, e := loadIntake(dir)
			if e != nil || record.Metadata != metadata {
				t.Fatal("same private intake did not survive process death")
			}
			proofDir := filepath.Join("/var/mail-state/anas-control/delivery-proof", record.DeliveryToken)
			// Flush only queues whose headers carry this synthetic message's exact token.
			ownQueues := func() []string {
				t.Helper()
				out, e := command(t.Context(), "/usr/sbin/postqueue", "-j")
				if e != nil {
					t.Fatal(e)
				}
				ids := []string{}
				for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
					if line == "" {
						continue
					}
					var q struct {
						QueueID string `json:"queue_id"`
					}
					if json.Unmarshal([]byte(line), &q) != nil || !postfixQueueID.MatchString(q.QueueID) {
						t.Fatal("invalid native queue inventory")
					}
					headers, e := command(t.Context(), "/usr/sbin/postcat", "-h", "-q", q.QueueID)
					if e == nil && strings.Contains(headers, intakeHeader+": "+record.DeliveryToken) {
						ids = append(ids, q.QueueID)
					} else if e == nil {
						t.Fatal("unexpected unrelated queue in dedicated crash fixture")
					}
				}
				return ids
			}
			defer func() {
				for _, id := range ownQueues() {
					if _, err := command(t.Context(), "/usr/sbin/postsuper", "-d", id); err != nil {
						t.Error("own synthetic deferred queue cleanup failed")
					}
				}
			}()
			ids := ownQueues()
			for _, id := range ids {
				command(t.Context(), "/usr/sbin/postqueue", "-i", id)
			}
			time.Sleep(600 * time.Millisecond)
			// Replay four concurrent actual LMTP clients as the Postfix UID. Their
			// content is the verified filter result, not the archived pre-filter input.
			filtered, e := os.ReadFile(filepath.Join(proofDir, "filtered.eml"))
			if e == nil {
				incoming := append([]byte("Received: by isolated native replay\r\n"), filtered...)
				const replay = `import os,pwd,smtplib,sys
raw=sys.stdin.buffer.read();p=pwd.getpwnam('postfix');os.setgroups([]);os.setgid(p.pw_gid);os.setuid(p.pw_uid)
try:
 with smtplib.LMTP('/var/spool/postfix/private/anas-intake-lmtp.sock',timeout=15) as c:
  try:c.sendmail('',[sys.argv[1]],raw);print('250')
  except smtplib.SMTPResponseException as e:
   if e.smtp_code!=451:raise
   print('451')
except smtplib.SMTPServerDisconnected:
 # The production listener deliberately bounds concurrent sessions to two.
 # Excess sessions may close before greeting; record that transport outcome.
 print('bounded-transport-close')
`
				var wg sync.WaitGroup
				failed := make(chan error, 4)
				for range 4 {
					wg.Add(1)
					go func() {
						defer wg.Done()
						c := exec.CommandContext(t.Context(), "python3", "-c", replay, user)
						c.Stdin = bytes.NewReader(incoming)
						out, e := c.Output()
						if e == nil && string(out) != "250\n" && string(out) != "451\n" && string(out) != "bounded-transport-close\n" {
							e = fmt.Errorf("invalid fixed replay outcome")
						}
						failed <- e
					}()
				}
				wg.Wait()
				close(failed)
				for e := range failed {
					if e != nil {
						t.Fatal("actual concurrent LMTP replay failed", e)
					}
				}
			} else if !errors.Is(e, os.ErrNotExist) {
				t.Fatal(e)
			}
			out, e := command(t.Context(), "/usr/bin/doveadm", "-f", "json", "fetch", "-u", user, "guid text", "HEADER", intakeHeader, record.DeliveryToken)
			var copies []struct{ GUID, Text string }
			if e != nil || json.Unmarshal([]byte(out), &copies) != nil || len(copies) > 1 {
				t.Fatal("actual process crash duplicated native mail", e, len(copies))
			}
			if len(copies) == 1 {
				delivered, e := os.ReadFile(filepath.Join(proofDir, "delivery.eml"))
				if e != nil || !storedProofMatches([]byte(copies[0].Text), delivered, user) {
					t.Fatal("surviving native copy differs from complete private delivery bytes", e)
				}
			}
			var complete proofCompletion
			completeErr := readProofJSON(proofDir, "completed.json", &complete)
			receipt, receiptErr := client.IntakeStatus(t.Context(), metadata.Key())
			if completeErr != nil && (receiptErr == nil || receipt.State == "stored" || receipt.State == "processed") {
				t.Fatal("uncertain crash was falsely confirmed", receipt.State)
			}
			if completeErr == nil && (receiptErr != nil || receipt.State != "stored" || len(copies) != 1) {
				t.Fatal("complete durable proof did not recover exactly one stored message", receipt.State, receiptErr)
			}
			if saved, e := os.ReadFile(filepath.Join(dir, "raw.eml")); e != nil || string(saved) != original {
				t.Fatal("unacknowledged source original lost after crash")
			}
			for _, id := range ownQueues() {
				if _, e = command(t.Context(), "/usr/sbin/postsuper", "-d", id); e != nil {
					t.Fatal("own synthetic deferred queue cleanup failed")
				}
			}
			t.Logf("SIGKILL old_pid=%d native_copies=%d durable_completion=%t", oldPID, len(copies), completeErr == nil)
		})
	}
}
