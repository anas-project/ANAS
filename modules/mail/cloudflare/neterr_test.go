package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"syscall"
	"testing"
)

func TestFailureCauseNamesStageWithoutText(t *testing.T) {
	wrap := func(err error) error { return &url.Error{Op: "Get", URL: "https://secret.example/x", Err: err} }
	for want, err := range map[string]error{
		"network/dns-not-found":      wrap(&net.OpError{Op: "dial", Err: &net.DNSError{Name: "secret.example", IsNotFound: true}}),
		"network/connection-reset":   wrap(&net.OpError{Op: "read", Err: os.NewSyscallError("read", syscall.ECONNRESET)}),
		"network/connection-refused": wrap(&net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}),
		"network/closed-by-peer":     wrap(io.EOF),
		"timeout/dial":               wrap(&net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}),
		"network/proxy":              wrap(errors.New("proxyconnect tcp: 198.18.0.1 refused")),
		"timeout/tls-handshake":      wrap(timeoutErr("net/http: TLS handshake timeout")),
		"canceled":                   wrap(context.Canceled),
	} {
		if got := FailureCause(err); got != want {
			t.Errorf("%v: got %q want %q", err, got, want)
		}
	}
	if got := FailureCause(fmt.Errorf("x: %w", errors.New("secret.example 1.2.3.4"))); got != "network/*errors.errorString" {
		t.Fatalf("unknown error leaked or misnamed: %q", got)
	}
}

type timeoutErr string

func (e timeoutErr) Error() string { return string(e) }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }
