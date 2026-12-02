// TEST_CASES: MAILMOD-T-115
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"io"
	"math/big"
	"net"
	"net/textproto"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func canarySMTPCertificate(t *testing.T, host string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal("test key")
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if e != nil {
		t.Fatal("test cert")
	}
	private, e := x509.MarshalPKCS8PrivateKey(key)
	if e != nil {
		t.Fatal("test key encode")
	}
	cert, e := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}))
	if e != nil {
		t.Fatal("test pair")
	}
	parsed, e := x509.ParseCertificate(der)
	if e != nil {
		t.Fatal("test cert parse")
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return cert, pool
}

type canarySMTPPeerResult struct {
	auth, mail, rcpt, data                              int
	tlsVerified, exactAuth, exactSender, exactRecipient bool
	raw                                                 []byte
	err                                                 error
}

func canarySMTPPeer(conn net.Conn, cert tls.Certificate, mode string, a *canarySMTPAttempt, done chan<- canarySMTPPeerResult) {
	out := canarySMTPPeerResult{}
	defer func() { _ = conn.Close(); done <- out }()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	reader := bufio.NewReader(conn)
	send := func(s string) bool { _, out.err = io.WriteString(conn, s); return out.err == nil }
	expect := func(prefix string) string {
		line, e := reader.ReadString('\n')
		out.err = e
		if e != nil {
			return ""
		}
		if !strings.HasPrefix(line, prefix) {
			out.err = errors.New("unexpected SMTP test stage")
			return ""
		}
		return strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	}
	if mode == "oversized-greeting" {
		send("220 " + strings.Repeat("x", (256<<10)+32) + "\r\n")
		return
	}
	if !send("220 native.example.test ESMTP\r\n") || expect("EHLO ") == "" {
		return
	}
	if mode == "no-starttls" {
		send("250 native.example.test\r\n")
		return
	}
	if !send("250-native.example.test\r\n250 STARTTLS\r\n") || expect("STARTTLS") == "" || !send("220 begin TLS\r\n") {
		return
	}
	secure := tls.Server(conn, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}})
	conn = secure
	if out.err = secure.Handshake(); out.err != nil {
		return
	}
	out.tlsVerified = secure.ConnectionState().HandshakeComplete
	reader = bufio.NewReader(conn)
	if expect("EHLO ") == "" {
		return
	}
	if mode == "no-xoauth2" {
		send("250-native.example.test\r\n250 AUTH PLAIN\r\n")
		return
	}
	if !send("250-native.example.test\r\n250 AUTH XOAUTH2\r\n") {
		return
	}
	line := expect("AUTH XOAUTH2 ")
	if line == "" {
		return
	}
	out.auth++
	decoded, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH XOAUTH2 "))
	if e != nil {
		out.err = errors.New("bad test auth")
		return
	}
	out.exactAuth = string(decoded) == "user="+a.user+"\x01auth=Bearer "+a.token+"\x01\x01"
	if mode == "auth-rejected" {
		send("535 5.7.8 private-credential-reply\r\n")
		expect("QUIT")
		send("221 bye\r\n")
		return
	}
	if !send("235 2.7.0 authenticated\r\n") {
		return
	}
	line = expect("MAIL FROM:")
	if line == "" {
		return
	}
	out.mail++
	out.exactSender = line == "MAIL FROM:<"+a.sender+">"
	if !send("250 2.1.0 sender\r\n") {
		return
	}
	line = expect("RCPT TO:")
	if line == "" {
		return
	}
	out.rcpt++
	out.exactRecipient = line == "RCPT TO:<"+a.recipient+">"
	if mode == "recipient-rejected" {
		send("550 5.1.1 private-recipient-reply\r\n")
		return
	}
	if !send("250 2.1.5 recipient\r\n") || expect("DATA") == "" || !send("354 data\r\n") {
		return
	}
	out.data++
	out.raw, out.err = textproto.NewReader(reader).ReadDotBytes()
	if out.err != nil {
		return
	}
	if mode == "lost-ack" {
		return
	}
	if mode == "data-rejected" {
		send("550 5.7.1 private-body-reply\r\n")
		return
	}
	send("250 2.0.0 queued\r\n")
}
func TestSetupVerificationCanarySMTPActualTLSAndOnce(t *testing.T) {
	for _, mode := range []string{"accepted", "no-starttls", "no-xoauth2", "wrong-hostname", "auth-rejected", "recipient-rejected", "data-rejected", "lost-ack", "oversized-greeting"} {
		t.Run(mode, func(t *testing.T) {
			name := "native.example.test"
			if mode == "wrong-hostname" {
				name = "wrong.example.test"
			}
			cert, pool := canarySMTPCertificate(t, name)
			client, e := newCanarySMTPClient(dms.ClientConfig{URL: "https://native.example.test:9443"}, &tls.Config{RootCAs: pool})
			if e != nil {
				t.Fatal("construct actual native client")
			}
			attempt := &canarySMTPAttempt{until: time.Now().Add(time.Minute), credentialExpires: time.Now().Add(90 * time.Second), sender: "sender@example.test", recipient: "recipient@example.test", user: "sub_test@" + dms.ProtocolRealm, token: "private-test-token", raw: []byte("From: sender@example.test\r\nTo: recipient@example.test\r\n\r\nActual DATA bytes.\r\n")}
			left, right := net.Pipe()
			defer left.Close()
			defer right.Close()
			done := make(chan canarySMTPPeerResult, 1)
			go canarySMTPPeer(right, cert, mode, attempt, done)
			var dials atomic.Int32
			client.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
				dials.Add(1)
				if network != "tcp" || address != "native.example.test:587" {
					return nil, errors.New("wrong native endpoint")
				}
				return left, nil
			}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			actual := client.submit(ctx, attempt)
			var peer canarySMTPPeerResult
			select {
			case peer = <-done:
			case <-time.After(4 * time.Second):
				t.Fatal("test peer did not stop")
			}
			want := "not-submitted"
			if mode == "accepted" {
				want = "accepted"
			}
			if mode == "auth-rejected" || mode == "recipient-rejected" || mode == "data-rejected" {
				want = "rejected"
			}
			if mode == "lost-ack" {
				want = "unknown"
			}
			if actual.State != want || actual.FinishedAt.IsZero() || actual.FinishedAt.Before(actual.StartedAt) || dials.Load() != 1 {
				t.Fatal("wrong native transaction outcome")
			}
			if mode == "accepted" || mode == "data-rejected" || mode == "lost-ack" {
				if peer.err != nil || !peer.tlsVerified || !peer.exactAuth || !peer.exactSender || !peer.exactRecipient || peer.auth != 1 || peer.mail != 1 || peer.rcpt != 1 || peer.data != 1 || !bytes.Equal(peer.raw, bytes.ReplaceAll(attempt.raw, []byte("\r\n"), []byte("\n"))) {
					t.Fatal("TLS/envelope/one actual DATA boundary differs")
				}
			}
			if want == "not-submitted" && peer.data != 0 {
				t.Fatal("failed TLS or auth attempted DATA")
			}
			raw, e := json.Marshal(actual)
			if e != nil || bytes.Contains(raw, []byte("private-")) || bytes.Contains(raw, []byte("delivered")) {
				t.Fatal("raw peer/credential or final-delivery claim exposed")
			}
			duplicate := client.submit(t.Context(), attempt)
			if duplicate.State != "not-submitted" || duplicate.Reason != "canary-dispatch-consumed" || dials.Load() != 1 {
				t.Fatal("consumed attempt reconnected")
			}
		})
	}
}
func TestSetupVerificationCanarySMTPBindingAndBoundedCancellation(t *testing.T) {
	_, pool := canarySMTPCertificate(t, "native.example.test")
	for _, endpoint := range []string{"http://native.example.test:9443", "https://foreign.example.test:587", "https://127.0.0.1:9443", "https://native.example.test:9443/", "https://native.example.test:9443?x=1", "https://u@native.example.test:9443"} {
		t.Run(endpoint, func(t *testing.T) {
			if c, e := newCanarySMTPClient(dms.ClientConfig{URL: endpoint}, &tls.Config{RootCAs: pool}); e == nil || c != nil {
				t.Fatal("untrusted endpoint shape accepted")
			}
		})
	}
	if c, e := newCanarySMTPClient(dms.ClientConfig{URL: "https://native.example.test:9443"}, &tls.Config{RootCAs: pool, InsecureSkipVerify: true}); e == nil || c != nil {
		t.Fatal("insecure trust accepted")
	}
	client, e := newCanarySMTPClient(dms.ClientConfig{URL: "https://native.example.test:9443"}, &tls.Config{RootCAs: pool})
	if e != nil {
		t.Fatal(e)
	}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	var dials atomic.Int32
	client.dial = func(context.Context, string, string) (net.Conn, error) { dials.Add(1); return left, nil }
	a := &canarySMTPAttempt{until: time.Now().Add(time.Minute), credentialExpires: time.Now().Add(90 * time.Second), raw: []byte("fixed")}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	out := client.submit(ctx, a)
	if time.Since(start) > time.Second || out.State != "not-submitted" || out.Stage != "greeting" || dials.Load() != 1 {
		t.Fatal("caller cancellation did not bound socket")
	}
	var one [1]byte
	_ = right.SetReadDeadline(time.Now().Add(time.Second))
	if _, e = right.Read(one[:]); e == nil {
		t.Fatal("cancelled socket still usable")
	}
}
