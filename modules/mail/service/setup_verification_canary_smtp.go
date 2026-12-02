package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/smtp"
	"net/textproto"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

// The native hostname comes from the actual private DMS binding that the host
// receipt observes. It is the same host:587/STARTTLS endpoint used by Roundcube,
// not a browser draft, recipient MX, supplied URL or a direct-relay shortcut.
type canarySMTPClient struct {
	host, endpoint string
	trust          *tls.Config
	dial           func(context.Context, string, string) (net.Conn, error)
}

func newCanarySMTPClient(cfg dms.ClientConfig, trust *tls.Config) (*canarySMTPClient, error) {
	u, e := url.Parse(cfg.URL)
	if e != nil || u.Scheme != "https" || u.Port() != "9443" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(cfg.URL, "\x00\r\n") || trust == nil || trust.InsecureSkipVerify || trust.RootCAs == nil {
		return nil, store.ErrSetupVerificationInvalid
	}
	host, e := directorymail.Domain(u.Hostname(), "")
	if e != nil || host != u.Hostname() || net.ParseIP(host) != nil || !strings.Contains(host, ".") || u.Host != net.JoinHostPort(host, "9443") {
		return nil, store.ErrSetupVerificationInvalid
	}
	min := trust.MinVersion
	if min < tls.VersionTLS12 {
		min = tls.VersionTLS12
	}
	if trust.MaxVersion != 0 && trust.MaxVersion < min {
		return nil, store.ErrSetupVerificationInvalid
	}
	// Use the prepared trust roots with ordinary verification, never optional
	// callback verifiers, client certificates, session caches or insecure flags.
	secure := &tls.Config{MinVersion: min, MaxVersion: trust.MaxVersion, RootCAs: trust.RootCAs.Clone(), ServerName: host}
	return &canarySMTPClient{host: host, endpoint: net.JoinHostPort(host, "587"), trust: secure, dial: (&net.Dialer{}).DialContext}, nil
}

type canarySMTPAttempt struct {
	used                           atomic.Bool
	until                          time.Time
	credentialExpires              time.Time
	sender, recipient, user, token string
	raw                            []byte
}

func (*canarySMTPAttempt) String() string     { return "[private single-use SMTP attempt]" }
func (v *canarySMTPAttempt) GoString() string { return v.String() }
func newCanarySMTPAttempt(d store.SetupVerificationCanaryDispatch, now time.Time) (*canarySMTPAttempt, error) {
	if !store.ValidSetupVerificationCanaryDispatch(d, now) {
		return nil, store.ErrSetupVerificationInvalid
	}
	return &canarySMTPAttempt{until: d.Effect.LeaseUntil, credentialExpires: d.CredentialExpires, sender: d.Material.Sender, recipient: d.Material.Recipient, user: d.SMTPUsername + "@" + dms.ProtocolRealm, token: d.SMTPToken, raw: append([]byte(nil), d.Material.Raw...)}, nil
}

var errCanarySMTPReadLimit = errors.New("native SMTP response limit")
var errCanarySMTPAuth = errors.New("native SMTP authentication unavailable")

type canaryReadBoundConn struct {
	net.Conn
	remaining int64
}

func (c *canaryReadBoundConn) Read(p []byte) (int, error) {
	if c.remaining <= 0 {
		return 0, errCanarySMTPReadLimit
	}
	if int64(len(p)) > c.remaining {
		p = p[:c.remaining]
	}
	n, e := c.Conn.Read(p)
	c.remaining -= int64(n)
	return n, e
}

type canaryXOAUTH2 struct{ host, user, token string }

func (a canaryXOAUTH2) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS || s.Name != a.host {
		return "", nil, errCanarySMTPAuth
	}
	found := false
	for _, mechanism := range s.Auth {
		if mechanism == "XOAUTH2" {
			found = true
		}
	}
	if !found {
		return "", nil, errCanarySMTPAuth
	}
	return "XOAUTH2", []byte("user=" + a.user + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}
func (canaryXOAUTH2) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errCanarySMTPAuth
	}
	return nil, nil
}
func canarySMTPFailure(result store.SetupVerificationCanarySMTPResult, e error, reason string, bodyStarted bool) store.SetupVerificationCanarySMTPResult {
	result.State, result.Reason = "not-submitted", reason
	var protocol *textproto.Error
	if errors.As(e, &protocol) && protocol.Code >= 400 && protocol.Code <= 599 {
		result.State, result.Reason, result.SMTPCode = "rejected", "native-smtp-rejected", protocol.Code
	} else if bodyStarted {
		result.State, result.Reason = "unknown", "native-smtp-outcome-unknown"
	}
	return result
}

// One invocation consumes its local object before validation or network work.
// Durable cross-process once-only permission comes from BeginCanary's committed
// effect/credential transaction, not this additional in-memory replay guard.
// The entire exchange and connection shutdown share one20s deadline. There is
// no reconnect, credential refresh, fallback, second recipient or queue action.
func (c *canarySMTPClient) submit(ctx context.Context, a *canarySMTPAttempt) (out store.SetupVerificationCanarySMTPResult) {
	out = store.SetupVerificationCanarySMTPResult{State: "not-submitted", Reason: "canary-input-invalid", Stage: "validation", StartedAt: time.Now().UTC()}
	defer func() { out.FinishedAt = time.Now().UTC() }()
	if a == nil {
		return out
	}
	if !a.used.CompareAndSwap(false, true) {
		out.Reason = "canary-dispatch-consumed"
		return out
	}
	if c == nil || c.trust == nil || c.dial == nil || c.trust.InsecureSkipVerify || c.trust.RootCAs == nil || c.trust.MinVersion < tls.VersionTLS12 || len(a.raw) == 0 || len(a.raw) > store.SetupVerificationCanaryMaxBytes || !out.StartedAt.Before(a.until) || !out.StartedAt.Before(a.credentialExpires) {
		return out
	}
	deadline := out.StartedAt.Add(store.SetupVerificationCanarySMTPTimeout)
	if a.until.Before(deadline) {
		deadline = a.until
	}
	if a.credentialExpires.Before(deadline) {
		deadline = a.credentialExpires
	}
	work, done := context.WithDeadline(ctx, deadline)
	defer done()
	out.Stage = "connect"
	connection, e := c.dial(work, "tcp", c.endpoint)
	if e != nil {
		return canarySMTPFailure(out, e, "native-smtp-unavailable", false)
	}
	defer connection.Close()
	stop := context.AfterFunc(work, func() { _ = connection.Close() })
	defer stop()
	if e = connection.SetDeadline(deadline); e != nil {
		return canarySMTPFailure(out, e, "native-smtp-unavailable", false)
	}
	// Includes SMTP and TLS records. Oversized or endless responses fail closed
	// without buffering arbitrary peer output or returning its raw error text.
	bounded := &canaryReadBoundConn{Conn: connection, remaining: 256 << 10}
	out.Stage = "greeting"
	client, e := smtp.NewClient(bounded, c.host)
	if e != nil {
		return canarySMTPFailure(out, e, "native-smtp-unavailable", false)
	}
	defer client.Close()
	out.Stage = "hello"
	if e = client.Hello("anas-mail-verification"); e != nil {
		return canarySMTPFailure(out, e, "native-smtp-unavailable", false)
	}
	out.Stage = "starttls"
	if available, _ := client.Extension("STARTTLS"); !available {
		return canarySMTPFailure(out, errCanarySMTPAuth, "native-tls-unverified", false)
	}
	if e = client.StartTLS(c.trust.Clone()); e != nil {
		return canarySMTPFailure(out, e, "native-tls-unverified", false)
	}
	state, ok := client.TLSConnectionState()
	if !ok || !state.HandshakeComplete || state.Version < tls.VersionTLS12 || len(state.VerifiedChains) == 0 {
		return canarySMTPFailure(out, errCanarySMTPAuth, "native-tls-unverified", false)
	}
	out.Stage = "authentication"
	if available, methods := client.Extension("AUTH"); !available || !containsCanaryMechanism(methods, "XOAUTH2") {
		return canarySMTPFailure(out, errCanarySMTPAuth, "native-auth-unavailable", false)
	}
	if e = client.Auth(canaryXOAUTH2{host: c.host, user: a.user, token: a.token}); e != nil {
		return canarySMTPFailure(out, e, "native-auth-unavailable", false)
	}
	out.Stage = "sender"
	if e = client.Mail(a.sender); e != nil {
		return canarySMTPFailure(out, e, "native-smtp-unavailable", false)
	}
	out.Stage = "recipient"
	if e = client.Rcpt(a.recipient); e != nil {
		return canarySMTPFailure(out, e, "native-smtp-unavailable", false)
	}
	out.Stage = "data"
	writer, e := client.Data()
	if e != nil {
		return canarySMTPFailure(out, e, "native-smtp-unavailable", false)
	}
	out.Stage = "body"
	n, e := writer.Write(a.raw)
	out.Bytes = int64(n)
	if e != nil || n != len(a.raw) {
		if e == nil {
			e = io.ErrShortWrite
		}
		return canarySMTPFailure(out, e, "native-smtp-outcome-unknown", true)
	}
	out.Stage = "ack"
	if e = writer.Close(); e != nil {
		return canarySMTPFailure(out, e, "native-smtp-outcome-unknown", true)
	}
	// A successful DATA response proves only this local SMTP observation.
	// R074's credential-linked native occurrence/recipient facts are separate.
	out.State, out.Reason, out.SMTPCode = "accepted", "native-smtp-accepted", 250
	return out
}
func containsCanaryMechanism(list, want string) bool {
	for _, item := range strings.Fields(list) {
		if item == want {
			return true
		}
	}
	return false
}
