// TEST_CASES: MAILMOD-T-119
package cloudrelay

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/smtp"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	serversmtp "github.com/emersion/go-smtp"
)

func TestRelayActualSMTPOriginThroughAuthenticatedSource(t *testing.T) {
	ledger, store, _ := originalFixture(t, routeMax+10000)
	certPEM, keyPEM := runtimeCertificate(t)
	cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(certPEM)) {
		t.Fatal("local test certificate")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := serversmtp.NewServer(smtpBackend{store: store})
	server.Domain = "relay.example.test"
	server.MaxMessageBytes = dms.IntakeMaxBytes
	server.MaxRecipients = 100
	server.ReadTimeout = 10 * time.Second
	server.WriteTimeout = 10 * time.Second
	server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	t.Cleanup(func() { server.Close(); <-done })
	connection, err := net.DialTimeout("tcp", listener.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	connection.SetDeadline(time.Now().Add(10 * time.Second))
	client, err := smtp.NewClient(connection, "127.0.0.1")
	if err != nil {
		connection.Close()
		t.Fatal(err)
	}
	defer client.Close()
	if client.StartTLS(&tls.Config{MinVersion: tls.VersionTLS12, ServerName: "127.0.0.1", RootCAs: roots}) != nil {
		t.Fatal("verified SMTP TLS")
	}
	if client.Mail("sender@example.net") != nil || client.Rcpt("alice@example.test") != nil {
		t.Fatal("SMTP envelope")
	}
	body := []byte("From: forged@elsewhere.test\r\nX-Source-Origin: caller-proof\r\n\r\nexact original\r\n")
	writer, err := client.Data()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.Write(body); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal("durable SMTP acceptance", err)
	}
	client.Quit()
	disk, err := ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
	if err != nil || len(disk.Reservations) != 1 {
		t.Fatal("one actual reservation")
	}
	reservation := disk.Reservations[0]
	if reservation.State != "ready" || len(reservation.Recipients) != 1 {
		t.Fatal("SMTP acceptance before durable ready")
	}
	recipient := reservation.Recipients[0]
	origin := recipient.Origin
	if origin == nil || origin.Kind != sourceproof.RelaySMTPKind || origin.EventID != reservation.ID ||
		origin.RouteRevision != disk.State.Revision || origin.RouteFingerprint != disk.State.Fingerprint ||
		origin.ValidateBinding(recipient.BindingID, reservation.ReceivedAt) != nil {
		t.Fatal("actual SMTP origin missing or unbound")
	}
	source, _, _ := sourceHTTPFixture(t, store)
	page, err := source.List(t.Context(), "")
	if err != nil || len(page.Messages) != 1 || page.Messages[0].Origin == nil || !page.Messages[0].Origin.Equal(*origin) {
		t.Fatal("authenticated list lost exact origin")
	}
	message, err := source.Message(t.Context(), page.Messages[0].Metadata.MessageID, page.Messages[0].Metadata.MailboxID)
	if err != nil || message.Origin == nil || !message.Origin.Equal(*origin) {
		t.Fatal("exact metadata lost origin")
	}
	var raw bytes.Buffer
	digest, err := source.Download(t.Context(), message, &raw)
	if err != nil || !bytes.Equal(raw.Bytes(), body) || digest != reservation.SHA256 {
		t.Fatal("origin/raw binding changed")
	}
	if message.Delivery != nil {
		t.Fatal("SMTP origin fabricated native delivery")
	}
}

func TestRelaySourceOriginUnknownEntryAndRecovery(t *testing.T) {
	t.Run("ordinary-store-cannot-mint", func(t *testing.T) {
		_, store, _ := originalFixture(t, routeMax+1000)
		value, err := store.Store(routeOp2, "", []string{"alice@example.test"}, []byte("X-Source-Origin: forged\r\n\r\nbody\r\n"))
		if err != nil || value.Recipients[0].Origin != nil {
			t.Fatal("plain Store manufactured origin")
		}
		raw, _ := json.Marshal(value)
		if strings.Contains(string(raw), `"origin"`) {
			t.Fatal("legacy canonical absence changed")
		}
	})
	for _, mode := range []string{"nil-connection", "empty-connection"} {
		t.Run(mode, func(t *testing.T) {
			ledger, store, _ := originalFixture(t, routeMax+1000)
			var conn *serversmtp.Conn
			if mode == "empty-connection" {
				conn = &serversmtp.Conn{}
			}
			session, err := (smtpBackend{store: store}).NewSession(conn)
			if err != nil {
				t.Fatal(err)
			}
			if session.Mail("", nil) != nil || session.Rcpt("alice@example.test", nil) != nil || session.Data(strings.NewReader("body")) != nil {
				t.Fatal("legacy in-process session rejected")
			}
			disk, err := ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
			if err != nil || len(disk.Reservations) != 1 || disk.Reservations[0].Recipients[0].Origin != nil {
				t.Fatal("non-connection origin minted")
			}
		})
	}
	t.Run("lost-ready-and-restart-preserve-origin", func(t *testing.T) {
		ledger, store, dir := originalFixture(t, routeMax+1000)
		entry := &smtpOriginEntry{capability: realSMTPEntry, eventID: routeOp2, observedAt: time.Now().UTC()}
		body := []byte("exact retained original")
		interrupted := false
		func() {
			defer func() {
				if value := recover(); value != nil {
					if value != "controlled interruption" {
						panic(value)
					}
					interrupted = true
				}
			}()
			store.storeWithOriginCheckpoint(routeOp2, "", []string{"alice@example.test"}, body, entry, func(phase string) {
				if phase == "published" {
					panic("controlled interruption")
				}
			})
		}()
		if !interrupted {
			t.Fatal("checkpoint did not interrupt")
		}
		disk, err := ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
		if err != nil || len(disk.Reservations) != 1 || disk.Reservations[0].State != "pending" {
			t.Fatal("missing durable pending origin")
		}
		original := *disk.Reservations[0].Recipients[0].Origin
		reopenedLedger, err := OpenRouteLedger(dir, routeSource, routeGeneration, []string{"example.test"})
		if err != nil {
			t.Fatal(err)
		}
		reopened, err := OpenOriginalStore(reopenedLedger, routeMax+1000, 7)
		if err != nil {
			t.Fatal(err)
		}
		// The ordinary recovery path may preserve an existing trusted entry,
		// but cannot manufacture one from its current clock.
		ready, err := reopened.Store(routeOp2, "", []string{"alice@example.test"}, body)
		if err != nil || ready.State != "ready" || !ready.Recipients[0].Origin.Equal(original) {
			t.Fatal("recovery replaced first origin")
		}
		_, raw, err := reopened.Read(routeOp2)
		if err != nil || !bytes.Equal(raw, body) {
			t.Fatal("recovery changed original")
		}
		wrong := *entry
		wrong.observedAt = wrong.observedAt.Add(time.Second)
		if _, err = reopened.storeSMTP(routeOp2, "", []string{"alice@example.test"}, body, &wrong); !errors.Is(err, ErrEnvelopeConflict) {
			t.Fatal("same event accepted a changed entry")
		}
	})
}
func TestRelaySourceOriginRejectsCorruptionWithoutChangingCapacity(t *testing.T) {
	ledger, store, _ := originalFixture(t, routeMax+1000)
	entry := &smtpOriginEntry{capability: realSMTPEntry, eventID: routeOp2, observedAt: time.Now().UTC()}
	first, err := store.storeSMTP(routeOp2, "", []string{"alice@example.test"}, []byte("raw"), entry)
	if err != nil {
		t.Fatal(err)
	}
	disk, err := ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
	if err != nil {
		t.Fatal(err)
	}
	original, _ := json.Marshal(disk)
	for _, name := range []string{"binding", "revision", "fingerprint", "event", "time", "kind", "capability"} {
		t.Run(name, func(t *testing.T) {
			var copy routeDisk
			if json.Unmarshal(original, &copy) != nil {
				t.Fatal("test copy")
			}
			o := copy.Reservations[0].Recipients[0].Origin
			switch name {
			case "binding":
				o.BindingID = strings.Repeat("f", 64)
			case "revision":
				o.RouteRevision = copy.State.Revision + 1
			case "fingerprint":
				o.RouteFingerprint = "caller"
			case "event":
				o.EventID = routeOp3
			case "time":
				o.ObservedAt = copy.Reservations[0].ReceivedAt.Add(time.Second)
			case "kind":
				o.Kind = sourceproof.WorkerEmailKind
				o.EntryVersion = sourceproof.WorkerEmailVersion
			case "capability":
				fake := *entry
				fake.capability = &smtpEntryCapability{marker: 1}
				if _, err := store.storeSMTP(routeOp2, "", []string{"alice@example.test"}, []byte("raw"), &fake); err == nil {
					t.Fatal("forged capability accepted")
				}
				return
			}
			if ledger.validDisk(copy) {
				t.Fatal("corrupt persisted origin accepted")
			}
		})
	}
	again, raw, err := store.Read(routeOp2)
	if err != nil || !reflect.DeepEqual(first, again) || string(raw) != "raw" {
		t.Fatal("negative check altered real stored state")
	}
	if _, err = store.Store(routeOp3, "", []string{"alice@example.test"}, bytes.Repeat([]byte("x"), 1001)); !errors.Is(err, ErrOriginalCapacity) {
		t.Fatal("origin changed original raw capacity")
	}
}
