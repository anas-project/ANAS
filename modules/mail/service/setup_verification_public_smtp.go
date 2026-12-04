package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"io"
	"net"
	"net/netip"
	"net/smtp"
	"net/textproto"
	"sync/atomic"
	"time"
)

type publicSMTPClient struct {
	hello string
	dial  func(context.Context, string, string) (net.Conn, error)
	// Tests only: production keeps nil roots (system trust) and the default pause.
	roots          *x509.CertPool
	recipientPause time.Duration
}
type publicSMTPAttempt struct {
	used     atomic.Bool
	dispatch store.SetupVerificationPublicDispatch
}

func (*publicSMTPAttempt) String() string     { return "[private public MX one-use attempt]" }
func (x *publicSMTPAttempt) GoString() string { return x.String() }
func newPublicSMTPClient(hello string) (*publicSMTPClient, error) {
	if !sourceproof.PublicHostname(hello) {
		return nil, store.ErrSetupVerificationInvalid
	}
	return &publicSMTPClient{hello: hello, dial: (&net.Dialer{}).DialContext}, nil
}
func newPublicSMTPAttempt(d store.SetupVerificationPublicDispatch, now time.Time) (*publicSMTPAttempt, error) {
	if !store.ValidSetupVerificationPublicDispatch(d, now) {
		return nil, store.ErrSetupVerificationInvalid
	}
	d.Raw = append([]byte{}, d.Raw...)
	return &publicSMTPAttempt{dispatch: d}, nil
}
func publicSMTPFailure(out store.SetupVerificationPublicSMTPResult, e error, reason string, body bool) store.SetupVerificationPublicSMTPResult {
	out.State, out.Reason = "not-submitted", reason
	var protocol *textproto.Error
	if errors.As(e, &protocol) && protocol.Code >= 400 && protocol.Code <= 599 {
		out.State, out.Reason, out.SMTPCode = "rejected", "public-smtp-rejected", protocol.Code
	} else if body {
		out.State, out.Reason = "unknown", "public-smtp-outcome-unknown"
	}
	return out
}
func actualPublicPeer(connection net.Conn, want sourceproof.PublicPeer) bool {
	actual, ok := connection.RemoteAddr().(*net.TCPAddr)
	if !ok || actual.Port != sourceproof.PublicSMTPPort || actual.Zone != "" {
		return false
	}
	ip, ok := netip.AddrFromSlice(actual.IP)
	return ok && ip.Unmap() == want.Address && want.Validate() == nil
}

// Only the pre-observed public MX numeric address is dialed. There is no DNS
// resolution at connect, proxy, alternate MX, second recipient, AUTH, lab root,
// insecure TLS or fallback to cleartext. Each exchange+close is one 30s bound.
// A freshly written provider rule can take about a minute to reach the MX, so
// a recipient refusal (before DATA, nothing submitted) reconnects after a pause
// within InboundPublicRecipientWait; every other outcome ends the attempt. A
// retry also leaves a minute of the dispatch permission for the observation
// that follows acceptance.
func (c *publicSMTPClient) submit(ctx context.Context, a *publicSMTPAttempt) (out store.SetupVerificationPublicSMTPResult) {
	out = store.SetupVerificationPublicSMTPResult{State: "not-submitted", Reason: "canary-input-invalid", Stage: "validation", StartedAt: time.Now().UTC()}
	defer func() { out.FinishedAt = time.Now().UTC() }()
	if a == nil {
		return out
	}
	if !a.used.CompareAndSwap(false, true) {
		out.Reason = "canary-dispatch-consumed"
		return out
	}
	d := a.dispatch
	if c == nil || c.dial == nil || !sourceproof.PublicHostname(c.hello) || !store.ValidSetupVerificationPublicDispatch(d, out.StartedAt) {
		return out
	}
	last := out.StartedAt.Add(store.InboundPublicRecipientWait)
	for {
		result := c.exchange(ctx, d, out)
		pause := c.recipientPause
		if pause <= 0 {
			pause = 10 * time.Second
		}
		next := time.Now().Add(pause)
		if result.State != "rejected" || result.Stage != "recipient" || next.After(last) || !next.Add(store.InboundPublicSMTPTimeout + time.Minute).Before(d.Claim.Host.LeaseUntil) {
			return result
		}
		select {
		case <-ctx.Done():
			return result
		case <-time.After(pause):
		}
	}
}

func (c *publicSMTPClient) exchange(ctx context.Context, d store.SetupVerificationPublicDispatch, out store.SetupVerificationPublicSMTPResult) store.SetupVerificationPublicSMTPResult {
	until := time.Now().Add(store.InboundPublicSMTPTimeout)
	if d.Claim.Host.LeaseUntil.Before(until) {
		until = d.Claim.Host.LeaseUntil
	}
	work, done := context.WithDeadline(ctx, until)
	defer done()
	out.Stage = "connect"
	connection, e := c.dial(work, "tcp", net.JoinHostPort(d.Peer.Address.String(), "25"))
	if e != nil {
		return publicSMTPFailure(out, e, "public-smtp-unavailable", false)
	}
	defer connection.Close()
	stop := context.AfterFunc(work, func() { _ = connection.Close() })
	defer stop()
	if !actualPublicPeer(connection, d.Peer) {
		return publicSMTPFailure(out, store.ErrIngressChanged, "public-peer-changed", false)
	}
	if e = connection.SetDeadline(until); e != nil {
		return publicSMTPFailure(out, e, "public-smtp-unavailable", false)
	}
	bounded := &canaryReadBoundConn{Conn: connection, remaining: 256 << 10}
	out.Stage = "greeting"
	client, e := smtp.NewClient(bounded, d.Peer.Host)
	if e != nil {
		return publicSMTPFailure(out, e, "public-smtp-unavailable", false)
	}
	defer client.Close()
	out.Stage = "hello"
	if e = client.Hello(c.hello); e != nil {
		return publicSMTPFailure(out, e, "public-smtp-unavailable", false)
	}
	out.Stage = "starttls"
	if available, _ := client.Extension("STARTTLS"); !available {
		return publicSMTPFailure(out, store.ErrIngressChanged, "public-tls-unverified", false)
	}
	// nil roots is intentional system trust, separate from all managed private
	// source/DMS trust. ServerName is the same actually observed MX hostname.
	secure := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: d.Peer.Host, RootCAs: c.roots}
	if e = client.StartTLS(secure); e != nil {
		return publicSMTPFailure(out, e, "public-tls-unverified", false)
	}
	state, ok := client.TLSConnectionState()
	if !ok || !state.HandshakeComplete || state.Version < tls.VersionTLS12 || len(state.VerifiedChains) == 0 {
		return publicSMTPFailure(out, store.ErrIngressChanged, "public-tls-unverified", false)
	}
	out.Stage = "sender"
	if e = client.Mail(d.Sender); e != nil {
		return publicSMTPFailure(out, e, "public-smtp-unavailable", false)
	}
	out.Stage = "recipient"
	if e = client.Rcpt(d.Recipient); e != nil {
		return publicSMTPFailure(out, e, "public-smtp-unavailable", false)
	}
	out.Stage = "data"
	writer, e := client.Data()
	if e != nil {
		return publicSMTPFailure(out, e, "public-smtp-unavailable", false)
	}
	out.Stage = "body"
	n, e := writer.Write(d.Raw)
	out.Bytes = int64(n)
	if e != nil || n != len(d.Raw) {
		if e == nil {
			e = io.ErrShortWrite
		}
		return publicSMTPFailure(out, e, "public-smtp-outcome-unknown", true)
	}
	out.Stage = "ack"
	if e = writer.Close(); e != nil {
		return publicSMTPFailure(out, e, "public-smtp-outcome-unknown", true)
	}
	out.State, out.Reason, out.SMTPCode = "accepted", "public-mx-accepted", 250
	return out
}
