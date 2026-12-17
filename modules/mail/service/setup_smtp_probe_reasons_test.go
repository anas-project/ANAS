// TEST_CASES: MAILMOD-T-037
package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const r050Private = "private-diagnostic-token-never-return"

type r050Timeout struct{}

func (r050Timeout) Error() string   { return r050Private }
func (r050Timeout) Timeout() bool   { return true }
func (r050Timeout) Temporary() bool { return true }

func TestSMTPProbeR050WrappedReasons(t *testing.T) {
	for _, tc := range []struct {
		name           string
		err            error
		status, reason string
	}{
		{"network", &os.SyscallError{Syscall: r050Private, Err: syscall.ENETUNREACH}, "unknown", "network-unreachable"},
		{"host", &os.SyscallError{Syscall: r050Private, Err: syscall.EHOSTUNREACH}, "unknown", "host-unreachable"},
		{"deadline", context.DeadlineExceeded, "unknown", "timeout"},
		{"canceled", context.Canceled, "unknown", "canceled"},
		{"timeout-interface", r050Timeout{}, "unknown", "timeout"},
		{"connect", errors.New(r050Private), "unknown", "connect-failed"},
		{"refused", syscall.ECONNREFUSED, "refused", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			err := fmt.Errorf("%s: %w", r050Private, &net.OpError{Op: "dial", Net: "tcp", Err: tc.err})
			dial := func(context.Context, string, string) (net.Conn, error) { return nil, err }
			var progress smtpProbeProgress
			status, tlsStatus, reason := progress.observe(ctx, dial, netip.MustParseAddr("8.8.8.8"), "smtp.example.test", 25, "starttls", nil)
			if progress.TCP != tc.status || progress.Phase != "connect" {
				t.Fatalf("unexpected connection state %+v", progress)
			}
			if status != tc.status || tlsStatus != "" || reason != tc.reason {
				t.Fatalf("reason mismatch: %q %q %q", status, tlsStatus, reason)
			}
			wrappedStatus, wrappedTLS := smtpProbe(ctx, dial, netip.MustParseAddr("8.8.8.8"), "smtp.example.test", nil)
			if wrappedStatus != status || wrappedTLS != tlsStatus {
				t.Fatal("legacy Direct status/TLS semantics changed")
			}
			raw, _ := json.Marshal(smtpProbeAddress{Address: "8.8.8.8", Status: status, TLS: tlsStatus, Reason: reason})
			if strings.Contains(string(raw), r050Private) || strings.Contains(string(raw), "dial tcp") {
				t.Fatal("raw error exposed")
			}
		})
	}
	if got := smtpProbeFailureReason(t.Context(), errors.New(r050Private), r050Private); got != "connect-failed" {
		t.Fatal("fallback accepted an unlisted reason", got)
	}
}

func TestSMTPProbeR050CanceledConnection(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	client, server := net.Pipe()
	defer server.Close()
	connected := make(chan struct{})
	dial := func(context.Context, string, string) (net.Conn, error) {
		close(connected)
		return client, nil
	}
	done := make(chan [3]string, 1)
	go func() {
		status, tlsStatus, reason := smtpProbePortWithReason(ctx, dial, netip.MustParseAddr("8.8.8.8"), "smtp.example.test", 25, "starttls", nil)
		done <- [3]string{status, tlsStatus, reason}
	}()
	<-connected
	cancel()
	select {
	case result := <-done:
		if result != [3]string{"unknown", "", "canceled"} {
			t.Fatal("canceled connection not classified", result)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled probe did not close its connection")
	}
}

func TestSMTPProbeR050ProtocolReasons(t *testing.T) {
	for _, tc := range []struct {
		name, mode, status, tlsStatus, reason string
	}{
		{"malformed-greeting", "starttls", "unknown", "", "smtp-response-incomplete"},
		{"truncated-greeting", "starttls", "unknown", "", "smtp-response-incomplete"},
		{"partial-greeting-timeout", "starttls", "unknown", "", "timeout"},
		{"bare-lf-greeting", "starttls", "unknown", "", "smtp-response-incomplete"},
		{"unexpected-greeting", "starttls", "unexpected-banner", "", ""},
		{"malformed-ehlo", "starttls", "smtp-greeting", "unknown", "smtp-response-incomplete"},
		{"truncated-ehlo", "starttls", "smtp-greeting", "unknown", "smtp-response-incomplete"},
		{"mixed-code-ehlo", "starttls", "smtp-greeting", "unknown", "smtp-response-incomplete"},
		{"trailing-ehlo", "starttls", "smtp-greeting", "unknown", "smtp-response-incomplete"},
		{"over-budget-ehlo", "starttls", "smtp-greeting", "unknown", "smtp-response-incomplete"},
		{"complete-multiline", "starttls", "smtp-greeting", "not-advertised", ""},
		{"truncated-starttls", "starttls", "smtp-greeting", "unknown", "smtp-response-incomplete"},
		{"rejected-starttls", "starttls", "smtp-greeting", "unknown", "smtp-response-incomplete"},
		{"malformed-starttls-handshake", "starttls", "smtp-greeting", "unknown", "tls-handshake-incomplete"},
		{"malformed-implicit-handshake", "tls", "unknown", "unknown", "tls-handshake-incomplete"},
		{"greeting-timeout", "starttls", "unknown", "", "timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
			defer cancel()
			client, server := net.Pipe()
			done := make(chan []string, 1)
			go func() {
				defer server.Close()
				_ = server.SetDeadline(time.Now().Add(time.Second))
				var commands []string
				defer func() { done <- commands }()
				if tc.name == "greeting-timeout" {
					<-ctx.Done()
					return
				}
				if tc.mode != "tls" {
					switch tc.name {
					case "malformed-greeting":
						_, _ = io.WriteString(server, r050Private+"\r\n")
						return
					case "truncated-greeting", "partial-greeting-timeout":
						_, _ = io.WriteString(server, "220 "+r050Private)
						if tc.name == "partial-greeting-timeout" {
							<-ctx.Done()
						}
						return
					case "bare-lf-greeting":
						_, _ = io.WriteString(server, "220 "+r050Private+"\n")
						return
					case "unexpected-greeting":
						_, _ = io.WriteString(server, "421 "+r050Private+"\r\n")
						return
					case "complete-multiline":
						_, _ = io.WriteString(server, "220-test\r\n")
					}
					_, _ = io.WriteString(server, "220 "+r050Private+"\r\n")
					reader := bufio.NewReader(server)
					line, _ := reader.ReadString('\n')
					commands = append(commands, strings.TrimSpace(line))
					switch tc.name {
					case "malformed-ehlo":
						_, _ = io.WriteString(server, r050Private+"\r\n")
						return
					case "truncated-ehlo":
						_, _ = io.WriteString(server, "250-test\r\n250 "+r050Private)
						return
					case "mixed-code-ehlo":
						_, _ = io.WriteString(server, "250-test\r\n451 error\r\n250 OK\r\n")
						return
					case "trailing-ehlo":
						_, _ = io.WriteString(server, "250 OK\r\n421 closing\r\n")
						return
					case "over-budget-ehlo":
						_, _ = io.WriteString(server, "250 "+strings.Repeat("x", 8180)+"\r\n")
						return
					case "complete-multiline":
						_, _ = io.WriteString(server, "250-test\r\n250 OK\r\n")
						return
					}
					_, _ = io.WriteString(server, "250-test\r\n250 STARTTLS\r\n")
					line, _ = reader.ReadString('\n')
					commands = append(commands, strings.TrimSpace(line))
					if tc.name == "rejected-starttls" {
						_, _ = io.WriteString(server, "454 "+r050Private+"\r\n")
						return
					}
					if tc.name == "truncated-starttls" {
						_, _ = io.WriteString(server, "220 "+r050Private)
						return
					}
					_, _ = io.WriteString(server, "220 "+r050Private+"\r\n")
				}
				// Consume the ClientHello before supplying a malformed TLS record.
				// net.Pipe has no buffering; this avoids both peers writing at once.
				header := make([]byte, 5)
				if _, err := io.ReadFull(server, header); err != nil {
					return
				}
				if _, err := io.CopyN(io.Discard, server, int64(binary.BigEndian.Uint16(header[3:]))); err != nil {
					return
				}
				_, _ = io.WriteString(server, "not a TLS record "+r050Private)
			}()
			dial := func(context.Context, string, string) (net.Conn, error) { return client, nil }
			var progress smtpProbeProgress
			status, tlsStatus, reason := progress.observe(ctx, dial, netip.MustParseAddr("8.8.8.8"), "smtp.example.test", 25, tc.mode, nil)
			wantPhase := "greeting"
			switch tc.name {
			case "malformed-ehlo", "truncated-ehlo", "mixed-code-ehlo", "trailing-ehlo", "over-budget-ehlo", "complete-multiline":
				wantPhase = "ehlo"
			case "truncated-starttls", "rejected-starttls":
				wantPhase = "starttls"
			case "malformed-starttls-handshake", "malformed-implicit-handshake":
				wantPhase = "tls"
			}
			if progress.TCP != "connected" || progress.Phase != wantPhase {
				t.Fatalf("unexpected progress %+v, want phase %q", progress, wantPhase)
			}
			if status != tc.status || tlsStatus != tc.tlsStatus || reason != tc.reason {
				t.Fatalf("wrong protocol observation %q %q %q", status, tlsStatus, reason)
			}
			for _, command := range <-done {
				if command != "EHLO anas.invalid" && command != "STARTTLS" {
					t.Fatal("probe sent an SMTP transaction or credentials", command)
				}
			}
			raw, _ := json.Marshal(smtpProbeAddress{Address: "8.8.8.8", Status: status, TLS: tlsStatus, Reason: reason})
			if strings.Contains(string(raw), r050Private) {
				t.Fatal("peer text exposed")
			}
		})
	}
}

func TestSMTPProbeR050HTTPReasons(t *testing.T) {
	for _, endpoint := range []string{"vps", "outbound"} {
		for _, mode := range []string{"mixed", "dns-error", "dns-timeout", "dns-temporary", "dns-not-found", "dns-empty", "dns-excess", "dns-invalid", "dns-wrong-family", "dns-partial-error"} {
			t.Run(endpoint+"/"+mode, func(t *testing.T) {
				h, login, _, directory := loginFixture(t)
				h.store = &setupHTTPStore{httpStore: login}
				h.directory = &setupHTTPDirectory{httpDirectory: directory, admin: true}
				var mu sync.Mutex
				var calls []string
				h.lookupIP = func(ctx context.Context, family, _ string) ([]net.IP, error) {
					deadline, ok := ctx.Deadline()
					if !ok || time.Until(deadline) > 8*time.Second {
						t.Error("overall probe budget changed")
					}
					switch mode {
					case "dns-error":
						return nil, fmt.Errorf("%s: %w", r050Private, &net.DNSError{Err: r050Private})
					case "dns-timeout":
						return nil, &net.DNSError{Err: r050Private, IsNotFound: true, IsTimeout: true}
					case "dns-temporary":
						return nil, &net.DNSError{Err: r050Private, IsNotFound: true, IsTemporary: true}
					case "dns-not-found":
						return nil, &net.DNSError{Err: r050Private, IsNotFound: true}
					case "dns-empty":
						return nil, nil
					case "dns-excess":
						return make([]net.IP, 9), nil
					case "dns-invalid":
						return []net.IP{{1, 2, 3}}, nil
					case "dns-wrong-family":
						if family == "ip4" {
							return []net.IP{net.ParseIP("2001:4860:4860::8888")}, nil
						}
						return []net.IP{net.ParseIP("8.8.8.8")}, nil
					case "dns-partial-error":
						return []net.IP{net.ParseIP("8.8.8.8")}, errors.New(r050Private)
					}
					if family == "ip6" {
						return []net.IP{net.ParseIP("2001:4860:4860::8888"), net.ParseIP("2606:4700:4700::1111")}, nil
					}
					return []net.IP{net.ParseIP("8.8.8.8"), net.ParseIP("1.1.1.1"), net.ParseIP("9.9.9.9"), net.ParseIP("10.0.0.1"), net.ParseIP("8.8.8.8")}, nil
				}
				h.probeDial = func(ctx context.Context, _, target string) (net.Conn, error) {
					mu.Lock()
					calls = append(calls, target)
					mu.Unlock()
					deadline, ok := ctx.Deadline()
					if !ok || time.Until(deadline) > 3*time.Second {
						t.Error("per-address probe budget changed")
					}
					host, _, _ := net.SplitHostPort(target)
					switch host {
					case "1.1.1.1":
						return nil, fmt.Errorf("%s: %w", r050Private, &net.OpError{Op: "dial", Err: syscall.EHOSTUNREACH})
					case "9.9.9.9":
						return nil, fmt.Errorf("%s: %w", r050Private, r050Timeout{})
					case "2001:4860:4860::8888":
						return nil, fmt.Errorf("%s: %w", r050Private, syscall.ENETUNREACH)
					case "2606:4700:4700::1111":
						return nil, syscall.ECONNREFUSED
					}
					client, server := net.Pipe()
					go func() {
						defer server.Close()
						_ = server.SetDeadline(time.Now().Add(time.Second))
						_, _ = io.WriteString(server, "220 "+r050Private+"\r\n")
						command, _ := bufio.NewReader(server).ReadString('\n')
						if command != "EHLO anas.invalid\r\n" {
							t.Error("unexpected SMTP command", command)
						}
						_, _ = io.WriteString(server, "250 test\r\n")
					}()
					return client, nil
				}
				body := "{\"host\":\"smtp.example.test\"}"
				if endpoint == "outbound" {
					body = "{\"host\":\"smtp.example.test\",\"port\":587,\"tls\":\"starttls\"}"
				}
				r := httptest.NewRequest("POST", "https://mail.example.test/api/setup/"+endpoint+"-smtp-probe", strings.NewReader(body))
				r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
				r.Header.Set("Origin", "https://mail.example.test")
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				var result struct {
					Host    string          `json:"host"`
					IPv4    smtpProbeFamily `json:"ipv4"`
					IPv6    smtpProbeFamily `json:"ipv6"`
					Checked string          `json:"checked_at"`
				}
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
					t.Fatal("probe failed", w.Code, w.Body.String())
				}
				if result.Host != "smtp.example.test" {
					t.Fatal("target echo lost")
				}
				if _, err := time.Parse(time.RFC3339, result.Checked); err != nil {
					t.Fatal("observation time missing")
				}
				for _, forbidden := range []string{r050Private, "session-secret", "dial tcp", "public_ready", "can_enable"} {
					if strings.Contains(w.Body.String(), forbidden) {
						t.Fatal("private detail or readiness leaked", forbidden)
					}
				}
				if mode != "mixed" {
					expectedStatus, expectedReason := "unknown", "dns-incomplete"
					switch mode {
					case "dns-not-found":
						expectedStatus, expectedReason = "not-found", ""
					case "dns-timeout":
						expectedReason = "timeout"
					case "dns-error", "dns-temporary", "dns-partial-error":
						expectedReason = "dns-error"
					}
					for _, family := range []smtpProbeFamily{result.IPv4, result.IPv6} {
						if family.Status != expectedStatus || family.Reason != expectedReason || len(family.Addresses) != 0 {
							t.Fatal("DNS reason mismatch", family)
						}
					}
					if len(calls) != 0 {
						t.Fatal("incomplete DNS triggered a connection")
					}
					return
				}
				if len(calls) != 5 || result.IPv4.Status != "observed" || result.IPv6.Status != "observed" || result.IPv4.Reason != "" || result.IPv6.Reason != "" {
					t.Fatal("not all public family addresses retained", len(calls), result)
				}
				got := map[string][3]string{}
				for _, family := range []smtpProbeFamily{result.IPv4, result.IPv6} {
					for _, address := range family.Addresses {
						got[address.Address] = [3]string{address.Status, address.TLS, address.Reason}
					}
				}
				want := map[string][3]string{
					"8.8.8.8":              {"smtp-greeting", "not-advertised", ""},
					"1.1.1.1":              {"unknown", "", "host-unreachable"},
					"9.9.9.9":              {"unknown", "", "timeout"},
					"10.0.0.1":             {"non-public", "", ""},
					"2001:4860:4860::8888": {"unknown", "", "network-unreachable"},
					"2606:4700:4700::1111": {"refused", "", ""},
				}
				if len(got) != len(want) {
					t.Fatal("mixed results omitted addresses", got)
				}
				for address, expected := range want {
					if got[address] != expected {
						t.Fatal("mixed result mismatch", address, got[address], expected)
					}
				}
			})
		}
	}
}

func TestSMTPProbeR050HTTPDeadline(t *testing.T) {
	h, login, _, directory := loginFixture(t)
	h.store = &setupHTTPStore{httpStore: login}
	h.directory = &setupHTTPDirectory{httpDirectory: directory, admin: true}
	h.lookupIP = func(ctx context.Context, _, _ string) ([]net.IP, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
	defer cancel()
	r := httptest.NewRequest("POST", "https://mail.example.test/api/setup/vps-smtp-probe", strings.NewReader("{\"host\":\"smtp.example.test\"}")).WithContext(ctx)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
	r.Header.Set("Origin", "https://mail.example.test")
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var result struct{ IPv4, IPv6 smtpProbeFamily }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.IPv4.Reason != "timeout" || result.IPv6.Reason != "timeout" {
		t.Fatal("unfinished family lost deadline reason", w.Code, w.Body.String())
	}
}
