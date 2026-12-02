// TEST_CASES: MAILMOD-T-053
package cloudrelay

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/smtp"
	"net/textproto"
	"reflect"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	serversmtp "github.com/emersion/go-smtp"
	"golang.org/x/sys/unix"
)

func TestSMTPBoundaryCandidate(t *testing.T) {
	ledger, store, _ := originalFixture(t, routeMax+10000)
	certPEM, keyPEM := runtimeCertificate(t)
	cert, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(certPEM)) {
		t.Fatal("test CA")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := serversmtp.NewServer(smtpBackend{store: store})
	server.Domain = "relay.example.test"
	server.MaxMessageBytes = dms.IntakeMaxBytes
	server.MaxRecipients = 100
	server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	t.Cleanup(func() { server.Close(); <-done })
	connect := func() *smtp.Client {
		t.Helper()
		c, e := smtp.Dial(listener.Addr().String())
		if e != nil {
			t.Fatal(e)
		}
		if e = c.StartTLS(&tls.Config{MinVersion: tls.VersionTLS12, ServerName: "127.0.0.1", RootCAs: roots}); e != nil {
			t.Fatal(e)
		}
		return c
	}
	client := connect()
	defer client.Close()
	if err = client.Mail("sender@example.net"); err != nil {
		t.Fatal(err)
	}
	if err = client.Rcpt("no-one@example.test"); err == nil {
		t.Fatal("unknown recipient accepted")
	}
	if err = client.Rcpt("ALIAS@EXAMPLE.TEST"); err != nil {
		t.Fatal(err)
	}
	if err = client.Rcpt("alias@example.test"); err != nil {
		t.Fatal(err)
	}
	writer, err := client.Data()
	if err != nil {
		t.Fatal(err)
	}
	body := "From: sender@example.net\r\nTo: forged@example.test\r\n\r\nfirst\r\n"
	if _, err = io.WriteString(writer, body); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatalf("store must precede 250: %v", err)
	}
	disk, err := ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
	if err != nil || len(disk.Reservations) != 1 || disk.Reservations[0].State != "ready" || len(disk.Reservations[0].Recipients) != 1 || disk.Reservations[0].Recipients[0].Route != routeFixture("alias@example.test") {
		t.Fatalf("accepted envelope: %+v %v", disk.Reservations, err)
	}
	_, stored, err := store.Read(disk.Reservations[0].ID)
	if err != nil || string(stored) != body {
		t.Fatalf("stored bytes %q: %v", stored, err)
	}
	newRoute := routeFixture("alias@example.test")
	newRoute.OwnerAnchor, newRoute.MailboxID, newRoute.ClaimVersion = routeOp2, routeOp3, routeOp1
	if err = client.Mail(""); err != nil {
		t.Fatal(err)
	}
	if err = client.Rcpt("alias@example.test"); err != nil {
		t.Fatal(err)
	}
	writer, err = client.Data()
	if err != nil {
		t.Fatal(err)
	}
	// RCPT fixes the former binding. Changing its owner before DATA must
	// reject this transaction instead of redirecting it to the new owner.
	if _, err = ledger.Replace(1, routeOp2, []ingress.Route{routeFixture("alice@example.test"), newRoute}); err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(writer, body); err != nil {
		t.Fatal(err)
	}
	err = writer.Close()
	var smtpErr *textproto.Error
	if !errors.As(err, &smtpErr) || smtpErr.Code != 451 {
		t.Fatalf("changed binding must retry: %v", err)
	}
	disk, err = ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
	if err != nil || len(disk.Reservations) != 1 || disk.Reservations[0].Recipients[0].Route != routeFixture("alias@example.test") {
		t.Fatalf("rejected transfer changed original reservation: %+v %v", disk.Reservations, err)
	}
	if err = client.Mail(""); err != nil {
		t.Fatal(err)
	}
	if err = client.Rcpt("alias@example.test"); err != nil {
		t.Fatal(err)
	}
	writer, err = client.Data()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(writer, body); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	disk, err = ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
	if err != nil || len(disk.Reservations) != 2 || disk.Reservations[1].Recipients[0].Route != newRoute {
		t.Fatalf("fresh RCPT did not select the new owner: %+v %v", disk.Reservations, err)
	}
	if err = client.Mail("sender@example.net"); err != nil {
		t.Fatal(err)
	}
	if err = client.Rcpt("alice@example.test"); err != nil {
		t.Fatal(err)
	}
	writer, err = client.Data()
	if err != nil {
		t.Fatal(err)
	}
	dir, err := ledger.openDir()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := unix.Openat(dir, "routes.lock", unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	unix.Close(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(lock)
	if err = unix.Flock(lock, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(writer, body); err != nil {
		t.Fatal(err)
	}
	err = writer.Close()
	unix.Flock(lock, unix.LOCK_UN)
	if !errors.As(err, &smtpErr) || smtpErr.Code != 451 || strings.Contains(err.Error(), "sender@example.net") {
		t.Fatalf("storage failure must be temporary and private: %v", err)
	}
	disk, err = ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
	if err != nil || len(disk.Reservations) != 2 {
		t.Fatalf("failed transaction recorded: %v", err)
	}

	if err = client.Mail("sender@example.net"); err != nil {
		t.Fatal(err)
	}
	if err = client.Rcpt("alice@example.test"); err != nil {
		t.Fatal(err)
	}
	writer, err = client.Data()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ledger.Replace(2, routeOp3, []ingress.Route{newRoute}); err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(writer, body); err != nil {
		t.Fatal(err)
	}
	err = writer.Close()
	if !errors.As(err, &smtpErr) || smtpErr.Code != 451 {
		t.Fatalf("removed route must not receive data: %v", err)
	}
	disk, err = ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
	if err != nil || len(disk.Reservations) != 2 {
		t.Fatalf("removed recipient recorded: %v", err)
	}
}

type failingSMTPReader struct{ err error }

func (r failingSMTPReader) Read([]byte) (int, error) { return 0, r.err }

func TestSMTPDataReadErrorsDoNotStore(t *testing.T) {
	ledger, store, _ := originalFixture(t, routeMax+1000)
	s := &smtpSession{store: store}
	if err := s.Rcpt("alice@example.test", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Data(failingSMTPReader{serversmtp.ErrDataTooLarge}); err != smtpOversize {
		t.Fatalf("oversized message: %v", err)
	}
	if err := s.Data(failingSMTPReader{io.ErrUnexpectedEOF}); err != smtpTemporary {
		t.Fatalf("incomplete message: %v", err)
	}
	disk, err := ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
	if err != nil || len(disk.Reservations) != 0 {
		t.Fatalf("failed reads stored data: %v", err)
	}
}

// TestSMTPRecipientBindingIsolation covers the RCPT-to-DATA ownership window.
// It is an SMTP boundary regression, not a complete address-transfer proof.
func TestSMTPRecipientBindingIsolation(t *testing.T) {
	for _, withOrigin := range []bool{false, true} {
		name := "without-entry-capability"
		if withOrigin {
			name = "with-entry-capability"
		}
		t.Run(name, func(t *testing.T) {
			ledger, store, _ := originalFixture(t, routeMax+10000)
			session, err := (smtpBackend{store: store}).NewSession(nil)
			if err != nil {
				t.Fatal(err)
			}
			s := session.(*smtpSession)
			if withOrigin {
				// Exercise the private-capability branch. The socket entry itself
				// is covered by TestSMTPBoundaryCandidate.
				s.entry = realSMTPEntry
			}
			addresses := []string{"alice@example.test", "alias@example.test"}
			body := []byte("From: sender@example.net\r\n\r\nbinding boundary\r\n")
			begin := func() []ingress.RouteBinding {
				t.Helper()
				if err := s.Mail("", nil); err != nil {
					t.Fatal(err)
				}
				for _, address := range addresses {
					if err := s.Rcpt(address, nil); err != nil {
						t.Fatal(err)
					}
				}
				return append([]ingress.RouteBinding(nil), s.recipients...)
			}
			read := func() routeDisk {
				t.Helper()
				disk, err := ledger.locked(func(_ int, d routeDisk) (routeDisk, error) { return d, nil })
				if err != nil {
					t.Fatal(err)
				}
				return disk
			}
			originalPins := begin()
			if err = s.Rcpt(addresses[0], nil); err != nil || len(s.recipients) != 2 {
				t.Fatalf("duplicate RCPT: %v", err)
			}
			if err = s.Data(strings.NewReader(string(body))); err != nil {
				t.Fatalf("unchanged bindings: %v", err)
			}
			first := read()
			if len(first.Reservations) != 1 || len(first.Reservations[0].Recipients) != 2 {
				t.Fatalf("normal recipients: %+v", first.Reservations)
			}
			accepted := first.Reservations[0]
			for _, recipient := range accepted.Recipients {
				if recipient.Route != routeFixture(recipient.Route.Address) || (recipient.Origin != nil) != withOrigin {
					t.Fatalf("normal recipient changed: %+v", recipient)
				}
			}
			var entry *smtpOriginEntry
			if withOrigin {
				origin := accepted.Recipients[0].Origin
				entry = &smtpOriginEntry{capability: realSMTPEntry, eventID: accepted.ID, observedAt: origin.ObservedAt}
			}
			begin()
			changed := routeFixture(addresses[0])
			changed.MailboxID, changed.OwnerAnchor, changed.ClaimVersion = routeOp3, routeOp2, routeOp1
			if _, err = ledger.Replace(1, routeOp2, []ingress.Route{changed, routeFixture(addresses[1])}); err != nil {
				t.Fatal(err)
			}
			if err = s.Rcpt(addresses[0], nil); err != nil || !reflect.DeepEqual(s.recipients, originalPins) {
				t.Fatalf("duplicate RCPT refreshed the owner: %v", err)
			}
			if err = s.Data(strings.NewReader(string(body))); err != smtpTemporary {
				t.Fatalf("changed binding must fail temporarily: %v", err)
			}
			current := read()
			if current.State.Sequence != first.State.Sequence || !reflect.DeepEqual(current.Reservations, first.Reservations) {
				t.Fatal("a rejected multi-recipient DATA changed reservations or sequence")
			}
			// An existing reservation may still resume its original closed binding.
			replayed, err := store.storeWithBindingsCheckpoint(accepted.ID, "", addresses, body, entry, originalPins, nil)
			if err != nil || !reflect.DeepEqual(replayed, accepted) {
				t.Fatalf("original pinned replay changed: %v", err)
			}
			replayed, err = store.Store(accepted.ID, "", addresses, body)
			if err != nil || !reflect.DeepEqual(replayed, accepted) {
				t.Fatalf("ordinary Store replay changed: %v", err)
			}
			newPins := begin()
			if _, err = store.storeWithBindingsCheckpoint(accepted.ID, "", addresses, body, entry, newPins, nil); !errors.Is(err, ErrEnvelopeConflict) {
				t.Fatalf("existing reservation accepted the new owner's pin: %v", err)
			}
			if err = s.Data(strings.NewReader(string(body))); err != nil {
				t.Fatalf("fresh RCPT after transfer: %v", err)
			}
			current = read()
			if len(current.Reservations) != 2 || len(current.Reservations[1].Recipients) != 2 {
				t.Fatalf("fresh transaction: %+v", current.Reservations)
			}
			for _, recipient := range current.Reservations[1].Recipients {
				expected := routeFixture(recipient.Route.Address)
				if recipient.Route.Address == changed.Address {
					expected = changed
				}
				if recipient.Route != expected {
					t.Fatalf("fresh transaction selected another owner: %+v", recipient)
				}
			}
			begin()
			if _, err = ledger.Replace(2, routeOp3, []ingress.Route{routeFixture(addresses[1])}); err != nil {
				t.Fatal(err)
			}
			if err = s.Data(strings.NewReader(string(body))); err != smtpTemporary {
				t.Fatalf("closed binding must fail temporarily: %v", err)
			}
			closed := read()
			if closed.State.Sequence != current.State.Sequence || !reflect.DeepEqual(closed.Reservations, current.Reservations) {
				t.Fatal("closed recipient partially accepted a multi-recipient transaction")
			}
		})
	}
}
