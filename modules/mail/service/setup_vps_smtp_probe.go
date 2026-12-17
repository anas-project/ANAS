package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/textproto"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
)

// A probe is an explicit, bounded observation from this mail server. It is
// not a public-internet readiness check and never sends an SMTP transaction.
var vpsSMTPProbeSlot = make(chan struct{}, 1)

var probeExcluded = func() []netip.Prefix {
	values := []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20"}
	result := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		result = append(result, netip.MustParsePrefix(value))
	}
	return result
}()

func publicProbeIP(ip net.IP) (netip.Addr, bool) {
	address, ok := netip.AddrFromSlice(ip)
	if !ok {
		return netip.Addr{}, false
	}
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.Is6() && !netip.MustParsePrefix("2000::/3").Contains(address) {
		return address, false
	}
	for _, prefix := range probeExcluded {
		if prefix.Contains(address) {
			return address, false
		}
	}
	return address, true
}

type smtpProbeAddress struct {
	Address string `json:"address"`
	Status  string `json:"status"`
	TLS     string `json:"tls,omitempty"`
	Reason  string `json:"reason,omitempty"`
}
type smtpProbeFamily struct {
	Status    string             `json:"status"`
	Addresses []smtpProbeAddress `json:"addresses"`
	Reason    string             `json:"reason,omitempty"`
}

func smtpProbe(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), address netip.Addr, host string, roots *x509.CertPool) (string, string) {
	return smtpProbePort(ctx, dial, address, host, 25, "starttls", roots)
}

// Keep the status/TLS interface used by Direct readiness callers unchanged.
func smtpProbePort(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), address netip.Addr, host string, port int, mode string, roots *x509.CertPool) (string, string) {
	status, tlsStatus, _ := smtpProbePortWithReason(ctx, dial, address, host, port, mode, roots)
	return status, tlsStatus
}

// Only these reason codes cross the administrator API. No error strings,
// DNS diagnostics, remote greetings or TLS peer text are included.
const (
	smtpProbeReasonTimeout       = "timeout"
	smtpProbeReasonCanceled      = "canceled"
	smtpProbeReasonNetwork       = "network-unreachable"
	smtpProbeReasonHost          = "host-unreachable"
	smtpProbeReasonConnect       = "connect-failed"
	smtpProbeReasonDNS           = "dns-error"
	smtpProbeReasonDNSIncomplete = "dns-incomplete"
	smtpProbeReasonResponse      = "smtp-response-incomplete"
	smtpProbeReasonTLS           = "tls-handshake-incomplete"
)

func smtpProbeFailureReason(ctx context.Context, err error, fallback string) string {
	if errors.Is(err, context.Canceled) {
		return smtpProbeReasonCanceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return smtpProbeReasonTimeout
	}
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return smtpProbeReasonTimeout
	}
	if errors.Is(err, syscall.ENETUNREACH) {
		return smtpProbeReasonNetwork
	}
	if errors.Is(err, syscall.EHOSTUNREACH) {
		return smtpProbeReasonHost
	}
	// Closing the connection on context cancellation can return net.ErrClosed.
	if errors.Is(ctx.Err(), context.Canceled) {
		return smtpProbeReasonCanceled
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return smtpProbeReasonTimeout
	}
	switch fallback {
	case smtpProbeReasonConnect, smtpProbeReasonDNS, smtpProbeReasonDNSIncomplete, smtpProbeReasonResponse, smtpProbeReasonTLS:
		return fallback
	default:
		return smtpProbeReasonConnect
	}
}

// textproto.ReadResponse accepts a final line cut short by EOF or a read
// deadline. Only count complete SMTP replies within the shared byte budget.
func readSMTPProbeResponse(r *bufio.Reader, expected int) (int, bool, error) {
	advertised := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return 0, false, err
		}
		if len(line) < 6 || !strings.HasSuffix(line, "\r\n") || line[3] != ' ' && line[3] != '-' {
			return 0, false, textproto.ProtocolError("invalid SMTP reply line")
		}
		code, err := strconv.Atoi(line[:3])
		if err != nil || code < 100 || expected != 0 && code != expected {
			return 0, false, textproto.ProtocolError("unexpected SMTP reply code")
		}
		if code == 250 {
			fields := strings.Fields(line[4:])
			if len(fields) > 0 && strings.EqualFold(fields[0], "STARTTLS") {
				advertised = true
			}
		}
		if line[3] == ' ' {
			return code, advertised, nil
		}
		expected = code
	}
}

// Keep TCP establishment separate from progress through the SMTP exchange.
// A timeout waiting for the first reply is not a failed TCP connection.
type smtpProbeProgress struct {
	TCP   string `json:"tcp"`
	Phase string `json:"phase"`
}

func smtpProbePortWithReason(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), address netip.Addr, host string, port int, mode string, roots *x509.CertPool) (string, string, string) {
	var progress smtpProbeProgress
	return progress.observe(ctx, dial, address, host, port, mode, roots)
}

func (p *smtpProbeProgress) observe(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), address netip.Addr, host string, port int, mode string, roots *x509.CertPool) (string, string, string) {
	p.TCP, p.Phase = "unknown", "connect"
	conn, err := dial(ctx, "tcp", net.JoinHostPort(address.String(), strconv.Itoa(port)))
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			p.TCP = "refused"
			return "refused", "", ""
		}
		return "unknown", "", smtpProbeFailureReason(ctx, err, smtpProbeReasonConnect)
	}
	defer conn.Close()
	p.TCP = "connected"
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, ok := ctx.Deadline()
	if !ok {
		return "unknown", "", smtpProbeReasonConnect
	}
	if err = conn.SetDeadline(deadline); err != nil {
		return "unknown", "", smtpProbeFailureReason(ctx, err, smtpProbeReasonConnect)
	}
	wire := conn
	if mode == "tls" {
		p.Phase = "tls"
		secure := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host, RootCAs: roots})
		if err = secure.HandshakeContext(ctx); err != nil {
			var certificate *tls.CertificateVerificationError
			if errors.As(err, &certificate) {
				return "unknown", "invalid-certificate", ""
			}
			return "unknown", "unknown", smtpProbeFailureReason(ctx, err, smtpProbeReasonTLS)
		}
		wire = secure
	}
	// Limit even malformed or multiline greetings, and never expose banner text.
	p.Phase = "greeting"
	buffer := bufio.NewReader(io.LimitReader(wire, 8192))
	code, _, err := readSMTPProbeResponse(buffer, 0)
	if err != nil {
		return "unknown", "", smtpProbeFailureReason(ctx, err, smtpProbeReasonResponse)
	}
	if code != 220 {
		return "unexpected-banner", "", ""
	}
	if mode == "tls" {
		return "smtp-greeting", "verified", ""
	}
	// Send no sender, recipient or message. A greeting remains an observation
	// even when a later TLS exchange is incomplete or rejected.
	if host == "" || buffer.Buffered() != 0 {
		return "smtp-greeting", "unknown", smtpProbeReasonResponse
	}
	p.Phase = "ehlo"
	if _, err = io.WriteString(conn, "EHLO anas.invalid\r\n"); err != nil {
		return "smtp-greeting", "unknown", smtpProbeFailureReason(ctx, err, smtpProbeReasonResponse)
	}
	_, advertised, err := readSMTPProbeResponse(buffer, 250)
	if err != nil || buffer.Buffered() != 0 {
		return "smtp-greeting", "unknown", smtpProbeFailureReason(ctx, err, smtpProbeReasonResponse)
	}
	if !advertised {
		return "smtp-greeting", "not-advertised", ""
	}
	p.Phase = "starttls"
	if _, err = io.WriteString(conn, "STARTTLS\r\n"); err != nil {
		return "smtp-greeting", "unknown", smtpProbeFailureReason(ctx, err, smtpProbeReasonResponse)
	}
	if _, _, err = readSMTPProbeResponse(buffer, 220); err != nil || buffer.Buffered() != 0 {
		return "smtp-greeting", "unknown", smtpProbeFailureReason(ctx, err, smtpProbeReasonResponse)
	}
	p.Phase = "tls"
	tlsConn := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS12, ServerName: host, RootCAs: roots})
	if err = tlsConn.HandshakeContext(ctx); err != nil {
		var certificate *tls.CertificateVerificationError
		if errors.As(err, &certificate) {
			return "smtp-greeting", "invalid-certificate", ""
		}
		return "smtp-greeting", "unknown", smtpProbeFailureReason(ctx, err, smtpProbeReasonTLS)
	}
	return "smtp-greeting", "verified", ""
}

func (s *loginHandler) setupVPSSMTPProbe(w http.ResponseWriter, r *http.Request) {
	s.setupSMTPProbe(w, r, false)
}

func (s *loginHandler) setupOutboundSMTPProbe(w http.ResponseWriter, r *http.Request) {
	s.setupSMTPProbe(w, r, true)
}

func (s *loginHandler) setupSMTPProbe(w http.ResponseWriter, r *http.Request, outbound bool) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != s.origin.String() {
		loginError(w, 403, "invalid-origin")
		return
	}
	person, group, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		loginError(w, 400, "invalid-request")
		return
	}
	var input struct {
		Host string `json:"host"`
		Port int    `json:"port"`
		TLS  string `json:"tls"`
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	fields := "host"
	if outbound {
		fields = "host port tls"
	}
	if err != nil || !uniqueInstallJSON(raw, fields) || json.Unmarshal(raw, &input) != nil || outbound && (input.Port < 1 || input.Port > 65535 || input.TLS != "tls" && input.TLS != "starttls") {
		loginError(w, 400, "invalid-request")
		return
	}
	if !outbound {
		input.Port, input.TLS = 25, "starttls"
	}
	host, err := directorymail.Domain(input.Host, "")
	if err != nil || host != input.Host || !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		loginError(w, 400, "invalid-host")
		return
	}
	select {
	case vpsSMTPProbeSlot <- struct{}{}:
		defer func() { <-vpsSMTPProbeSlot }()
	default:
		loginError(w, 429, "probe-busy")
		return
	}
	lookup := s.lookupIP
	if lookup == nil {
		lookup = net.DefaultResolver.LookupIP
	}
	dial := s.probeDial
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	type familyResult struct {
		family string
		value  smtpProbeFamily
	}
	results := make(chan familyResult, 2)
	for _, family := range []string{"ip4", "ip6"} {
		go func(family string) {
			value := smtpProbeFamily{Status: "unknown", Addresses: []smtpProbeAddress{}, Reason: smtpProbeReasonDNSIncomplete}
			ips, e := lookup(ctx, family, host)
			var dnsErr *net.DNSError
			if errors.As(e, &dnsErr) && dnsErr.IsNotFound && !dnsErr.IsTimeout && !dnsErr.IsTemporary {
				value.Status, value.Reason = "not-found", ""
			} else if e != nil {
				value.Reason = smtpProbeFailureReason(ctx, e, smtpProbeReasonDNS)
			} else if e == nil && len(ips) > 0 && len(ips) <= 8 {
				seen := map[netip.Addr]bool{}
				for _, ip := range ips {
					address, allowed := publicProbeIP(ip)
					if !address.IsValid() || (family == "ip4") != address.Is4() {
						value.Addresses = []smtpProbeAddress{}
						results <- familyResult{family, value}
						return
					}
					if !seen[address] {
						seen[address] = true
						status := "non-public"
						if allowed {
							status = "pending"
						}
						value.Addresses = append(value.Addresses, smtpProbeAddress{Address: address.String(), Status: status})
					}
				}
				value.Reason = ""
				sort.Slice(value.Addresses, func(i, j int) bool { return value.Addresses[i].Address < value.Addresses[j].Address })
				out := make(chan struct {
					index  int
					status string
					tls    string
					reason string
				}, len(value.Addresses))
				pending := 0
				for i, item := range value.Addresses {
					if item.Status != "pending" {
						continue
					}
					pending++
					go func(i int, address string) {
						probeCtx, stopProbe := context.WithTimeout(ctx, 3*time.Second)
						defer stopProbe()
						status, tlsStatus, reason := smtpProbePortWithReason(probeCtx, dial, netip.MustParseAddr(address), host, input.Port, input.TLS, nil)
						out <- struct {
							index  int
							status string
							tls    string
							reason string
						}{i, status, tlsStatus, reason}
					}(i, item.Address)
				}
				for pending > 0 {
					select {
					case response := <-out:
						value.Addresses[response.index].Status = response.status
						value.Addresses[response.index].TLS = response.tls
						value.Addresses[response.index].Reason = response.reason
						pending--
					case <-ctx.Done():
						pending = 0
					}
				}
				for i := range value.Addresses {
					if value.Addresses[i].Status == "pending" {
						value.Addresses[i].Status = "unknown"
						value.Addresses[i].Reason = smtpProbeFailureReason(ctx, ctx.Err(), smtpProbeReasonConnect)
					}
				}
				value.Status = "observed"
			}
			results <- familyResult{family, value}
		}(family)
	}
	families := map[string]smtpProbeFamily{"ip4": {Status: "unknown", Addresses: []smtpProbeAddress{}, Reason: smtpProbeReasonDNSIncomplete}, "ip6": {Status: "unknown", Addresses: []smtpProbeAddress{}, Reason: smtpProbeReasonDNSIncomplete}}
	received := map[string]bool{}
	for pending := 2; pending > 0; {
		select {
		case value := <-results:
			families[value.family] = value.value
			received[value.family] = true
			pending--
		case <-ctx.Done():
			pending = 0
		}
	}
	for family, value := range families {
		if !received[family] {
			value.Reason = smtpProbeFailureReason(ctx, ctx.Err(), smtpProbeReasonDNSIncomplete)
			families[family] = value
		}
	}
	current, currentGroup, ok := s.setupAccess(w, r)
	if !ok {
		return
	}
	if current.Anchor != person.Anchor || currentGroup != group {
		loginError(w, 403, "administrator-required")
		return
	}
	response := map[string]any{"host": host, "ipv4": families["ip4"], "ipv6": families["ip6"], "checked_at": time.Now().UTC().Format(time.RFC3339)}
	if outbound {
		response["port"], response["tls"] = input.Port, input.TLS
	}
	reply(w, 200, response)
}
