// TEST_CASES: MAILMOD-T-119
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"net"
	"net/netip"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

type publicSMTPTestConn struct {
	net.Conn
	remote net.Addr
}

func (c publicSMTPTestConn) RemoteAddr() net.Addr { return c.remote }
func publicSMTPTestDispatch() store.SetupVerificationPublicDispatch {
	now := time.Now().UTC()
	scope := sourceproof.Scope{SourceID: "10000000-0000-4000-8000-000000000001", Generation: "20000000-0000-4000-8000-000000000002", MailboxID: "30000000-0000-4000-8000-000000000003", OwnerAnchor: "40000000-0000-4000-8000-000000000004", ClaimVersion: "50000000-0000-4000-8000-000000000005", Address: "one@example.com", Provider: "cloud-relay", Path: sourceproof.PathSelfManagedRelay}
	scope.BindingID = (store.IngressBinding{SourceID: scope.SourceID, Generation: scope.Generation, MailboxID: scope.MailboxID, OwnerAnchor: scope.OwnerAnchor, ClaimVersion: scope.ClaimVersion, Address: scope.Address}).Key()
	return store.SetupVerificationPublicDispatch{Claim: store.SetupVerificationInboundClaim{Action: "public-send", Mode: store.InboundAutomaticPublic, SourceID: scope.SourceID, Generation: scope.Generation, Target: store.SetupVerificationTarget{Address: scope.Address}, Host: store.SetupVerificationClaim{LeaseUntil: now.Add(time.Minute)}}, Scope: scope, Peer: sourceproof.PublicPeer{Host: "mx.example.com", Address: netip.MustParseAddr("8.8.8.8")}, StartedAt: now, Sender: scope.Address, Recipient: scope.Address, Raw: []byte("From: one@example.com\r\nTo: one@example.com\r\n\r\nprivate one-use body\r\n")}
}
func TestIngressActivationPublicSMTPNoProxyNoPrivateTrustOrReplay(t *testing.T) {
	for _, mode := range []string{"dial-failure", "actual-peer-changed", "no-starttls", "self-signed"} {
		t.Run(mode, func(t *testing.T) {
			d := publicSMTPTestDispatch()
			a, e := newPublicSMTPAttempt(d, d.StartedAt)
			if e != nil {
				t.Fatal(e)
			}
			d.Raw[0] = 'X'
			if a.dispatch.Raw[0] == 'X' {
				t.Fatal("caller mutated original send bytes")
			}
			calls := 0
			lines := make(chan []string, 1)
			client, _ := newPublicSMTPClient("mail.example.com")
			client.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
				calls++
				if network != "tcp" || address != "8.8.8.8:25" {
					t.Fatal("dial did not use exactly pre-observed numeric MX")
				}
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 30*time.Second {
					t.Fatal("public send unbounded")
				}
				if mode == "dial-failure" {
					return nil, errors.New("controlled transport")
				}
				left, right := net.Pipe()
				remote := &net.TCPAddr{IP: net.ParseIP("8.8.8.8"), Port: 25}
				if mode == "actual-peer-changed" {
					remote.IP = net.ParseIP("1.1.1.1")
				}
				cert, _ := canarySMTPCertificate(t, d.Peer.Host)
				go func() {
					defer right.Close()
					seen := []string{}
					defer func() { lines <- seen }()
					if mode == "actual-peer-changed" {
						return
					}
					_ = right.SetDeadline(time.Now().Add(5 * time.Second))
					if _, e := fmt.Fprint(right, "220 controlled peer\r\n"); e != nil {
						return
					}
					reader := bufio.NewReader(right)
					hello, e := reader.ReadString('\n')
					if e != nil {
						return
					}
					seen = append(seen, hello)
					if mode == "no-starttls" {
						_, _ = fmt.Fprint(right, "250 controlled\r\n")
						return
					}
					_, _ = fmt.Fprint(right, "250-controlled\r\n250 STARTTLS\r\n")
					start, e := reader.ReadString('\n')
					if e != nil {
						return
					}
					seen = append(seen, start)
					_, _ = fmt.Fprint(right, "220 proceed\r\n")
					tlsConn := tls.Server(right, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
					_ = tlsConn.Handshake()
				}()
				return publicSMTPTestConn{Conn: left, remote: remote}, nil
			}
			got := client.submit(t.Context(), a)
			if got.State != "not-submitted" || got.Bytes != 0 || got.SMTPCode != 0 {
				t.Fatal("failed identity/TLS advertised submission")
			}
			if mode == "self-signed" || mode == "no-starttls" {
				if got.Reason != "public-tls-unverified" {
					t.Fatal("private/absent TLS treated as verified")
				}
			}
			if mode != "dial-failure" {
				for _, line := range <-lines {
					for _, forbidden := range []string{"AUTH", "MAIL FROM", "RCPT TO", "DATA"} {
						if strings.HasPrefix(line, forbidden) {
							t.Fatal("private trust failure reached mail transfer")
						}
					}
				}
			}
			second := client.submit(t.Context(), a)
			if calls != 1 || second.Reason != "canary-dispatch-consumed" {
				t.Fatal("same dispatch dialed twice")
			}
		})
	}
	for _, hello := range []string{"localhost", "mail.example.test", "https://mail.example.com", "127.0.0.1"} {
		if _, e := newPublicSMTPClient(hello); e == nil {
			t.Fatal("non-public runtime hello accepted")
		}
	}
	for _, tc := range []struct {
		body  bool
		code  int
		state string
	}{{false, 0, "not-submitted"}, {true, 0, "unknown"}, {true, 451, "rejected"}, {true, 550, "rejected"}} {
		e := error(errors.New("untrusted SMTP text"))
		if tc.code > 0 {
			e = &textproto.Error{Code: tc.code, Msg: "untrusted SMTP text"}
		}
		r := publicSMTPFailure(store.SetupVerificationPublicSMTPResult{}, e, "public-smtp-unavailable", tc.body)
		if r.State != tc.state || strings.Contains(r.Reason, "untrusted") {
			t.Fatal("protocol ambiguity lost or raw reply exposed")
		}
	}
}

// A new provider rule reaches the MX after a delay; until then the MX refuses
// the recipient before DATA. Only that refusal reconnects, within the bound.
func TestIngressActivationPublicSMTPRecipientWaitsForRulePropagation(t *testing.T) {
	for _, tc := range []struct {
		name               string
		refusals, mailCode int
		lease              time.Duration
		dials              int
		state              string
	}{
		{"propagates", 2, 0, 5 * time.Minute, 3, "accepted"},
		{"sender-refused", 0, 550, 5 * time.Minute, 1, "rejected"},
		{"lease-too-short", 2, 0, time.Minute, 1, "rejected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := publicSMTPTestDispatch()
			d.Claim.Host.LeaseUntil = d.StartedAt.Add(tc.lease)
			a, e := newPublicSMTPAttempt(d, d.StartedAt)
			if e != nil {
				t.Fatal(e)
			}
			cert, roots := canarySMTPCertificate(t, d.Peer.Host)
			client, _ := newPublicSMTPClient("mail.example.com")
			client.roots, client.recipientPause = roots, time.Millisecond
			dials, data := 0, 0
			client.dial = func(context.Context, string, string) (net.Conn, error) {
				dials++
				refuse := dials <= tc.refusals
				left, right := net.Pipe()
				go func() {
					defer right.Close()
					_ = right.SetDeadline(time.Now().Add(5 * time.Second))
					fmt.Fprint(right, "220 controlled\r\n")
					r := bufio.NewReader(right)
					r.ReadString('\n')
					fmt.Fprint(right, "250-controlled\r\n250 STARTTLS\r\n")
					r.ReadString('\n')
					fmt.Fprint(right, "220 proceed\r\n")
					s := tls.Server(right, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
					if s.Handshake() != nil {
						return
					}
					text := textproto.NewConn(s)
					for {
						line, e := text.ReadLine()
						if e != nil {
							return
						}
						switch {
						case strings.HasPrefix(line, "EHLO"):
							text.PrintfLine("250 controlled")
						case strings.HasPrefix(line, "MAIL"):
							if tc.mailCode != 0 {
								text.PrintfLine("%d refused", tc.mailCode)
							} else {
								text.PrintfLine("250 ok")
							}
						case strings.HasPrefix(line, "RCPT"):
							if refuse {
								text.PrintfLine("550 5.1.1 Address does not exist")
							} else {
								text.PrintfLine("250 ok")
							}
						case line == "DATA":
							data++
							text.PrintfLine("354 go")
							text.ReadDotLines()
							text.PrintfLine("250 queued")
						default:
							text.PrintfLine("221 bye")
							return
						}
					}
				}()
				return publicSMTPTestConn{Conn: left, remote: &net.TCPAddr{IP: net.ParseIP("8.8.8.8"), Port: 25}}, nil
			}
			got := client.submit(t.Context(), a)
			if got.State != tc.state || dials != tc.dials || data > 1 || (tc.state == "accepted") != (data == 1) {
				t.Fatal("wrong recipient retry", got.State, got.Stage, dials, data)
			}
		})
	}
}
