package cloudflare

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"syscall"
)

// FailureCause names why a request failed, for logs, e.g. "timeout/dial",
// "network/dns-not-found", "network/connection-reset". It never includes the
// error text, so no address, host, token or provider message reaches a log.
func FailureCause(err error) string {
	if err == nil {
		return ""
	}
	kind := "network"
	var netErr net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		kind = "timeout"
	}
	return kind + "/" + failureDetail(err)
}

func failureDetail(err error) string {
	var dnsErr *net.DNSError
	var opErr *net.OpError
	var certErr *tls.CertificateVerificationError
	var unknownCA x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var recordErr tls.RecordHeaderError
	switch {
	case errors.As(err, &dnsErr):
		if dnsErr.IsNotFound {
			return "dns-not-found"
		}
		if dnsErr.IsTimeout {
			return "dns-timeout"
		}
		return "dns-error"
	case errors.As(err, &certErr), errors.As(err, &unknownCA), errors.As(err, &hostErr):
		return "tls-certificate"
	case errors.As(err, &recordErr):
		return "tls-not-tls"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection-refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection-reset"
	case errors.Is(err, syscall.EPIPE):
		return "broken-pipe"
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
		return "unreachable"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "closed-by-peer"
	}
	text := err.Error()
	// net/http reports these stages only in its message text.
	for _, m := range []struct{ needle, name string }{
		{"TLS handshake timeout", "tls-handshake"},
		{"timeout awaiting response headers", "response-headers"},
		{"proxyconnect", "proxy"},
		{"tls:", "tls-handshake"},
		{"server closed idle connection", "closed-idle"},
		{"Client.Timeout exceeded while awaiting headers", "response-headers"},
		{"Client.Timeout or context cancellation while reading body", "read-body"},
	} {
		if strings.Contains(text, m.needle) {
			return m.name
		}
	}
	if errors.As(err, &opErr) && opErr.Op != "" {
		return opErr.Op
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline"
	}
	return fmt.Sprintf("%T", innermost(err))
}

func innermost(err error) error {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err
		}
		err = next
	}
}
