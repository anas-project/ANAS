// TEST_CASES: MAILMOD-T-005 MAILMOD-T-115
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// Synthetic unit material. No DNS lookup, TLS dial, real account, provider,
// SMTP send or persisted acceptance observation is involved in these tests.
func receiverServiceFixture(t *testing.T) (store.SetupReceiverClaim, setupReceiverCredentials) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Microsecond).Add(-time.Second)
	nonce := strings.Repeat("a", 64)
	sender, to := "sender@example.net", "owned@receiver.example.net"
	raw := []byte("From: " + sender + "\r\nTo: " + to + "\r\nDate: " + now.Format(time.RFC1123Z) + "\r\nMessage-ID: <anas-verification." + nonce + "@example.net>\r\nSubject: ANAS mail verification\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=us-ascii\r\nContent-Transfer-Encoding: 7bit\r\n\r\nThis is one explicitly authorized ANAS mail verification message.\r\nVerification nonce: " + nonce + "\r\nNo action is required.\r\n")
	sum := sha256.Sum256(raw)
	host := ledgerHostResult()
	deadline := now.Add(2 * time.Minute)
	c := store.SetupReceiverClaim{Host: store.SetupVerificationClaim{RunID: "10000000-0000-4000-8000-000000000001", OperationID: "verify-" + strings.Repeat("a", 32), Version: 9, Action: "revalidate", Receipt: host.Receipt, Binding: host.Binding, BindingExpiresAt: &deadline}, PreparedAt: now, Deadline: deadline,
		Material: store.SetupVerificationCanaryMaterial{EffectID: "20000000-0000-4000-8000-000000000002", Sender: sender, Recipient: to, Nonce: nonce, CreatedAt: now, Raw: raw, SHA256: hex.EncodeToString(sum[:])}}
	if !store.ValidSetupVerificationCanaryMaterial(c.Material) {
		t.Fatal("invalid synthetic canary")
	}
	return c, setupReceiverCredentials{Host: "imap.receiver.example.net", Account: to, Mailbox: "INBOX", Authentication: "password", Password: "unit-only-password"}
}

func receiverPipeServer(conn net.Conn, claim store.SetupReceiverClaim, mode string, finished chan<- []string) {
	defer conn.Close()
	var commands []string
	defer func() { finished <- commands }()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.WriteString(conn, "* OK receiver fixture\r\n"); err != nil {
		return
	}
	r := bufio.NewReader(conn)
	validities := 0
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSuffix(line, "\r\n")
		tag, command, ok := strings.Cut(line, " ")
		if !ok {
			return
		}
		commands = append(commands, command)
		var reply string
		switch {
		case strings.HasPrefix(command, "LOGIN "):
			if mode == "authentication-failed" {
				reply = tag + " NO authentication rejected\r\n"
			} else {
				reply = tag + " OK authenticated\r\n"
			}
		case command == "AUTHENTICATE XOAUTH2":
			if _, err = io.WriteString(conn, "+ \r\n"); err != nil {
				return
			}
			if _, err = r.ReadString('\n'); err != nil {
				return
			}
			reply = tag + " OK authenticated\r\n"
		case command == `ID ("name" "ANAS Mail" "version" "1.0")`:
			reply = "* ID NIL\r\n" + tag + " OK identified\r\n"
		case command == `EXAMINE "INBOX"`:
			reply = "* 1 EXISTS\r\n" + tag + " OK [READ-ONLY] examined\r\n"
		case command == `STATUS "INBOX" (UIDVALIDITY)`:
			validities++
			validity := 11
			if mode == "uidvalidity-changed" && validities == 2 {
				validity = 12
			}
			reply = fmt.Sprintf("* STATUS INBOX (UIDVALIDITY %d)\r\n%s OK status\r\n", validity, tag)
		case command == `UID SEARCH HEADER Message-ID "<anas-verification.`+claim.Material.Nonce+`@example.net>"`:
			reply = "* SEARCH\r\n" + tag + " OK search\r\n"
			if mode == "conflict-126" {
				reply = "* SEARCH 28\r\n" + tag + " OK search\r\n"
			}
		case command == `UID SEARCH BODY "`+claim.Material.Nonce+`"`:
			reply = "* SEARCH 27\r\n" + tag + " OK search\r\n"
		case command == `UID SEARCH OR HEADER Message-ID "<anas-verification.`+claim.Material.Nonce+`@example.net>" BODY "`+claim.Material.Nonce+`"`:
			ids := "27"
			if mode == "duplicate-search" {
				ids = "27 28"
			}
			if mode == "empty-search" {
				ids = ""
			}
			reply = "* SEARCH " + ids + "\r\n" + tag + " OK search\r\n"
		case command == "UID FETCH 27 (UID FLAGS RFC822.SIZE BODY.PEEK[])":
			raw := append([]byte("Received: by receiver fixture\r\n"), claim.Material.Raw...)
			if mode == "complete-relay" || mode == "relay-wrong-nonce" {
				raw = bytes.Replace(raw, []byte("<anas-verification."+claim.Material.Nonce+"@example.net>"), []byte("<010601-test-000000@ap-northeast-1.amazonses.com>"), 1)
			}
			if mode == "relay-wrong-nonce" {
				raw = bytes.Replace(raw, []byte(claim.Material.Nonce), []byte(strings.Repeat("b", 64)), 1)
			}
			if mode == "different-body" {
				raw = bytes.Replace(raw, []byte("No action is required."), []byte("A changed complete body."), 1)
			}
			uid := "27"
			if mode == "wrong-fetch-uid" {
				uid = "28"
			}
			if mode == "duplicate-fetch-uid" {
				uid = "27 UID 28"
			}
			size := len(raw)
			if mode == "short-size" {
				size--
			}
			if mode == "oversized-literal" {
				reply = "* 1 FETCH (UID 27 RFC822.SIZE 65537 BODY[] {65537}\r\n"
				break
			}
			reply = fmt.Sprintf("* 1 FETCH (UID %s FLAGS () RFC822.SIZE %d BODY[] {%d}\r\n%s)\r\n%s OK fetch\r\n", uid, size, len(raw), raw, tag)
		case command == "LOGOUT":
			reply = "* BYE leaving\r\n" + tag + " OK logout\r\n"
		default:
			return
		}
		if _, err = io.WriteString(conn, reply); err != nil {
			return
		}
		if command == "LOGOUT" {
			return
		}
	}
}

func TestSetupReceiverFiniteIMAPRequiresUniqueFullReadonlyMessage(t *testing.T) {
	for _, mode := range []string{"complete-password", "complete-126", "conflict-126", "complete-oauth", "complete-relay", "relay-wrong-nonce", "authentication-failed", "duplicate-search", "empty-search", "wrong-fetch-uid", "duplicate-fetch-uid", "short-size", "oversized-literal", "different-body", "uidvalidity-changed"} {
		t.Run(mode, func(t *testing.T) {
			claim, credentials := receiverServiceFixture(t)
			wantCommands := 7
			if strings.HasSuffix(mode, "-126") {
				credentials.Host = "imap.126.com"
				wantCommands += 2
			}
			if mode == "complete-oauth" {
				credentials.Authentication = "XOAUTH2"
				credentials.Password = ""
				credentials.AccessToken = "unit-only-oauth"
			}
			client, server := net.Pipe()
			defer client.Close()
			finished := make(chan []string, 1)
			go receiverPipeServer(server, claim, mode, finished)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			start := time.Now().UTC()
			observation, err := captureSetupReceiverIMAP(ctx, client, start.Add(time.Second), credentials, claim, netip.MustParseAddr("1.1.1.1"), start)
			_ = client.Close()
			commands := <-finished
			want := strings.HasPrefix(mode, "complete-")
			if (err == nil) != want {
				t.Fatal("bounded IMAP result", mode, err)
			}
			if want && (observation.UID != 27 || observation.UIDValidity != 11 || !store.SetupReceiverMessageMatches(claim.Material, observation.Raw) || len(commands) != wantCommands || mode == "complete-126" && !strings.HasPrefix(commands[1], "ID ")) {
				t.Fatal("incomplete receiver proof")
			}
			for _, command := range commands {
				for _, forbidden := range []string{"SELECT ", "STORE ", "APPEND ", "EXPUNGE", "DELETE ", "COPY ", "MOVE ", "BODY[]"} {
					if strings.Contains(command, forbidden) {
						t.Fatal("receiver command changed mailbox", forbidden)
					}
				}
			}
		})
	}
}

func TestSetupReceiverCancellationClosesOriginalSocket(t *testing.T) {
	claim, credentials := receiverServiceFixture(t)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now().UTC()
	if _, err := captureSetupReceiverIMAP(ctx, client, started.Add(time.Second), credentials, claim, netip.MustParseAddr("1.1.1.1"), started); err == nil || time.Since(started) > time.Second {
		t.Fatal("cancelled receiver continued or retried")
	}
}

func TestSetupReceiverCommandRejectsReportsAndUnsafePrivateFiles(t *testing.T) {
	claim, credentials := receiverServiceFixture(t)
	input := setupReceiverCommandInput{OperationID: claim.Host.OperationID, Version: claim.Host.Version, Session: "unit-only-session", Receiver: credentials}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"owned-private", "world-readable", "duplicate-operation", "duplicate-receiver-host", "report-import", "symlink", "hardlink", "relative"} {
		t.Run(mode, func(t *testing.T) {
			file := filepath.Join(dir, mode+".json")
			body := append([]byte(nil), raw...)
			switch mode {
			case "duplicate-operation":
				body = append([]byte(`{"operation_id":"verify-`+strings.Repeat("b", 32)+`",`), raw[1:]...)
			case "duplicate-receiver-host":
				body = bytes.Replace(body, []byte(`"receiver":{`), []byte(`"receiver":{"host":"other.example.net",`), 1)
			case "report-import":
				body = append([]byte(`{"receiver_result":{"state":"passed"},`), raw[1:]...)
			}
			if err = os.WriteFile(file, body, 0600); err != nil {
				t.Fatal(err)
			}
			// A restrictive umask would otherwise turn the unsafe fixture into a valid file.
			if mode == "world-readable" {
				if err := os.Chmod(file, 0644); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "symlink" {
				link := file + ".link"
				if os.Symlink(file, link) != nil {
					t.Fatal("create fixture symlink")
				}
				file = link
			}
			if mode == "hardlink" {
				if os.Link(file, file+".link") != nil {
					t.Fatal("create fixture hardlink")
				}
			}
			if mode == "relative" {
				file = filepath.Base(file)
			}
			_, err := readSetupReceiverCommand(file)
			if (err == nil) != (mode == "owned-private") {
				t.Fatal("private file authority boundary", mode)
			}
		})
	}
	for _, v := range []any{input, credentials} {
		printed := fmt.Sprintf("%#v %v", v, v)
		if strings.Contains(printed, credentials.Password) || strings.Contains(printed, input.Session) {
			t.Fatal("private command formatter exposed authorization")
		}
	}
}
