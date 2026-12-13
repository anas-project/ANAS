package ingress

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"golang.org/x/net/dns/dnsmessage"
)

const publicDoHOrigin = "https://cloudflare-dns.com/dns-query"
const publicDNSQueryTimeout = 30 * time.Second
const publicDNSAttemptTimeout = 10 * time.Second
const publicDNSMaxRecords = 64
const publicDNSMaxBytes = 65535
const publicDNSMaxTTL = 604800

var ErrPublicObservation = errors.New("public ingress observation unavailable")

// publicDoHServer is one fixed public DoH resolver: a TLS name verified
// against the system roots and the literal address it is dialled at.
type publicDoHServer struct{ host, address string }

// The public check never uses the local resolver: when the mail domain is
// also the AD domain, the local zone has no public MX. Servers are tried in
// order; only a transport or HTTP failure moves to the next one, never a DNS
// answer the parser rejects.
var publicDoHServers = []publicDoHServer{
	{"cloudflare-dns.com", "1.1.1.1"}, {"cloudflare-dns.com", "1.0.0.1"},
	{"dns.google", "8.8.8.8"}, {"dns.google", "8.8.4.4"},
}

// With global.chinese_speedup the check uses AliDNS directly: the resolvers
// above are reset or time out from many mainland networks. AliDNS answers MX
// and the MX hosts' addresses correctly but rewrites some names such as
// *.workers.dev, which this check does not query.
var publicDoHSpeedupServers = []publicDoHServer{{"dns.alidns.com", "223.5.5.5"}, {"dns.alidns.com", "223.6.6.6"}}

func publicDoHServerList() []publicDoHServer {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("CHINESE_SPEEDUP")), "true") {
		return publicDoHSpeedupServers
	}
	return publicDoHServers
}

type publicDoHEndpoint struct {
	origin    string
	http      *http.Client
	transport *http.Transport
}

type publicDNS struct{ servers []publicDoHEndpoint }

func newPublicDNS(roots *x509.CertPool) *publicDNS {
	d := &publicDNS{}
	for _, server := range publicDoHServerList() {
		d.servers = append(d.servers, newPublicDoHEndpoint(roots, server))
	}
	return d
}

func newPublicDoHEndpoint(roots *x509.CertPool, server publicDoHServer) publicDoHEndpoint {
	dialer := &net.Dialer{Timeout: publicDNSAttemptTimeout}
	transport := &http.Transport{
		Proxy: nil, DisableCompression: true, ForceAttemptHTTP2: false,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: server.host},
		TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 10 * time.Second,
		MaxResponseHeaderBytes: 32 << 10, IdleConnTimeout: 30 * time.Second,
	}
	target := server.host + ":443"
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != target || network != "tcp" {
			return nil, ErrPublicObservation
		}
		// No OS resolver, hosts file, proxy or caller-supplied endpoint.
		return dialer.DialContext(ctx, "tcp4", net.JoinHostPort(server.address, "443"))
	}
	return publicDoHEndpoint{origin: "https://" + server.host + "/dns-query", transport: transport,
		http: &http.Client{Transport: transport, Timeout: publicDNSAttemptTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (d *publicDNS) close() {
	if d == nil {
		return
	}
	for _, server := range d.servers {
		if server.transport != nil {
			server.transport.CloseIdleConnections()
		}
	}
}

type publicDNSAnswer struct {
	mx        []sourceproof.MXRecord
	addresses []sourceproof.AddressRecord
	ttl       uint32
	expiresAt time.Time // Absolute expiry of this actual DNS response; never renewed by a later query.
}

func publicDNSName(value dnsmessage.Name) (string, bool) {
	name := value.String()
	if !strings.HasSuffix(name, ".") {
		return "", false
	}
	name = strings.TrimSuffix(name, ".")
	return name, sourceproof.PublicHostname(name)
}

// parsePublicDNS accepts one exact question and a completely represented CNAME
// chain. It never obtains missing data from a default resolver or an additional
// unbounded lookup. Unknown RR shapes and any non-public address fail closed.
func parsePublicDNS(raw []byte, id uint16, host string, qtype dnsmessage.Type) (publicDNSAnswer, error) {
	var answer publicDNSAnswer
	if len(raw) < 12 || len(raw) > publicDNSMaxBytes || !sourceproof.PublicHostname(host) ||
		qtype != dnsmessage.TypeMX && qtype != dnsmessage.TypeA && qtype != dnsmessage.TypeAAAA {
		return answer, ErrPublicObservation
	}
	var message dnsmessage.Message
	if message.Unpack(raw) != nil || !publicDNSExactWire(raw) || message.ID != id || !message.Response || message.OpCode != 0 ||
		message.Truncated || message.RCode != dnsmessage.RCodeSuccess || !message.RecursionAvailable ||
		len(message.Questions) != 1 || len(message.Answers)+len(message.Authorities)+len(message.Additionals) > publicDNSMaxRecords {
		return answer, ErrPublicObservation
	}
	question := message.Questions[0]
	if question.Name.String() != host+"." || question.Type != qtype || question.Class != dnsmessage.ClassINET {
		return answer, ErrPublicObservation
	}
	cnames := map[string]string{}
	records := map[string][]dnsmessage.Resource{}
	seen := map[string]bool{}
	minimum := uint32(publicDNSMaxTTL)
	for _, rr := range message.Answers {
		name, ok := publicDNSName(rr.Header.Name)
		if !ok || rr.Header.Class != dnsmessage.ClassINET || rr.Header.TTL == 0 || rr.Header.TTL > publicDNSMaxTTL {
			return answer, ErrPublicObservation
		}
		if rr.Header.TTL < minimum {
			minimum = rr.Header.TTL
		}
		switch value := rr.Body.(type) {
		case *dnsmessage.CNAMEResource:
			target, valid := publicDNSName(value.CNAME)
			if rr.Header.Type != dnsmessage.TypeCNAME || !valid || cnames[name] != "" {
				return answer, ErrPublicObservation
			}
			cnames[name] = target
		case *dnsmessage.MXResource:
			if qtype != dnsmessage.TypeMX || rr.Header.Type != qtype {
				return answer, ErrPublicObservation
			}
			target, valid := publicDNSName(value.MX)
			if !valid || seen[name+"\x00"+target] {
				return answer, ErrPublicObservation
			}
			seen[name+"\x00"+target] = true
			records[name] = append(records[name], rr)
		case *dnsmessage.AResource:
			address := netip.AddrFrom4(value.A)
			if qtype != dnsmessage.TypeA || rr.Header.Type != qtype || !sourceproof.GloballyRoutable(address) ||
				seen[name+"\x00"+address.String()] {
				return answer, ErrPublicObservation
			}
			seen[name+"\x00"+address.String()] = true
			records[name] = append(records[name], rr)
		case *dnsmessage.AAAAResource:
			address := netip.AddrFrom16(value.AAAA)
			if qtype != dnsmessage.TypeAAAA || rr.Header.Type != qtype || !sourceproof.GloballyRoutable(address) ||
				seen[name+"\x00"+address.String()] {
				return answer, ErrPublicObservation
			}
			seen[name+"\x00"+address.String()] = true
			records[name] = append(records[name], rr)
		default:
			return answer, ErrPublicObservation
		}
	}
	// Authority/additional records are never used as target answers. Permit
	// only DNS authority data and bounded EDNS, rejecting hidden extra address
	// answers or caller-controlled alternate endpoints.
	for _, rr := range message.Authorities {
		if rr.Header.Class != dnsmessage.ClassINET || rr.Header.TTL > publicDNSMaxTTL {
			return answer, ErrPublicObservation
		}
		switch rr.Body.(type) {
		case *dnsmessage.SOAResource, *dnsmessage.NSResource:
		default:
			return answer, ErrPublicObservation
		}
	}
	for _, rr := range message.Additionals {
		if rr.Header.Type != dnsmessage.TypeOPT || rr.Header.Name.String() != "." || rr.Header.TTL != 0 {
			return answer, ErrPublicObservation
		}
		value, ok := rr.Body.(*dnsmessage.OPTResource)
		if !ok || len(value.Options) != 0 {
			return answer, ErrPublicObservation
		}
	}
	current := host
	visited := map[string]bool{}
	for {
		if visited[current] || len(visited) >= 9 {
			return answer, ErrPublicObservation
		}
		visited[current] = true
		next := cnames[current]
		if next == "" {
			break
		}
		if len(records[current]) != 0 {
			return answer, ErrPublicObservation
		}
		current = next
	}
	for name := range cnames {
		if !visited[name] {
			return answer, ErrPublicObservation
		}
	}
	for name := range records {
		if name != current {
			return answer, ErrPublicObservation
		}
	}
	if len(records[current]) == 0 {
		// A genuine NOERROR/NODATA family is allowed, but CNAME-only and
		// unrelated authority answers do not turn an incomplete chain positive.
		if len(cnames) > 0 {
			return answer, ErrPublicObservation
		}
		answer.ttl = minimum
		return answer, nil
	}
	for _, rr := range records[current] {
		switch value := rr.Body.(type) {
		case *dnsmessage.MXResource:
			name, _ := publicDNSName(value.MX)
			answer.mx = append(answer.mx, sourceproof.MXRecord{Host: name, Preference: value.Pref, TTL: minimum})
		case *dnsmessage.AResource:
			answer.addresses = append(answer.addresses, sourceproof.AddressRecord{Address: netip.AddrFrom4(value.A), TTL: minimum})
		case *dnsmessage.AAAAResource:
			answer.addresses = append(answer.addresses, sourceproof.AddressRecord{Address: netip.AddrFrom16(value.AAAA), TTL: minimum})
		}
	}
	answer.ttl = minimum
	return answer, nil
}

// dnsmessage.Unpack validates compression targets, but does not reject bytes
// after the declared sections. This independent bounded length walk rejects
// that suffix without demanding a particular DNS compression serialization.
func publicDNSExactWire(raw []byte) bool {
	if len(raw) < 12 {
		return false
	}
	offset := 12
	name := func() bool {
		for labels := 0; labels < 128; labels++ {
			if offset >= len(raw) {
				return false
			}
			length := int(raw[offset])
			offset++
			if length == 0 {
				return true
			}
			if length&0xc0 == 0xc0 {
				if offset >= len(raw) {
					return false
				}
				offset++
				return true
			}
			if length&0xc0 != 0 || length > 63 || offset+length > len(raw) {
				return false
			}
			offset += length
		}
		return false
	}
	questions := int(binary.BigEndian.Uint16(raw[4:6]))
	records := int(binary.BigEndian.Uint16(raw[6:8])) + int(binary.BigEndian.Uint16(raw[8:10])) + int(binary.BigEndian.Uint16(raw[10:12]))
	if questions != 1 || records > publicDNSMaxRecords {
		return false
	}
	for i := 0; i < questions; i++ {
		if !name() || offset+4 > len(raw) {
			return false
		}
		offset += 4
	}
	for i := 0; i < records; i++ {
		if !name() || offset+10 > len(raw) {
			return false
		}
		n := int(binary.BigEndian.Uint16(raw[offset+8 : offset+10]))
		offset += 10
		if offset+n > len(raw) {
			return false
		}
		offset += n
	}
	return offset == len(raw)
}

// exchange performs one DoH round trip. A failure here moves the query to the
// next server; it never reaches the DNS parser. The returned time is taken
// before the response body closes so a TTL never starts after the answer was read.
func (e publicDoHEndpoint) exchange(ctx context.Context, wire []byte) ([]byte, time.Time, error) {
	if e.http == nil {
		return nil, time.Time{}, ErrPublicObservation
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.origin, bytes.NewReader(wire))
	if err != nil {
		return nil, time.Time{}, ErrPublicObservation
	}
	request.Header.Set("Content-Type", "application/dns-message")
	request.Header.Set("Accept", "application/dns-message")
	response, err := e.http.Do(request)
	if err != nil {
		return nil, time.Time{}, ErrPublicObservation
	}
	defer response.Body.Close()
	media, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if response.StatusCode != http.StatusOK || err != nil || media != "application/dns-message" ||
		response.Header.Get("Content-Encoding") != "" || response.ContentLength > publicDNSMaxBytes {
		return nil, time.Time{}, ErrPublicObservation
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, publicDNSMaxBytes+1))
	if err != nil || len(raw) > publicDNSMaxBytes {
		return nil, time.Time{}, ErrPublicObservation
	}
	return raw, time.Now().UTC(), nil
}

func (d *publicDNS) query(ctx context.Context, host string, qtype dnsmessage.Type) (publicDNSAnswer, error) {
	if d == nil || len(d.servers) == 0 || !sourceproof.PublicHostname(host) {
		return publicDNSAnswer{}, ErrPublicObservation
	}
	queryCtx, cancel := context.WithTimeout(ctx, publicDNSQueryTimeout)
	defer cancel()
	var random [2]byte
	if _, err := rand.Read(random[:]); err != nil {
		return publicDNSAnswer{}, ErrPublicObservation
	}
	id := binary.BigEndian.Uint16(random[:])
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		return publicDNSAnswer{}, ErrPublicObservation
	}
	wire, err := (&dnsmessage.Message{Header: dnsmessage.Header{ID: id, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: name, Type: qtype, Class: dnsmessage.ClassINET}}}).Pack()
	if err != nil {
		return publicDNSAnswer{}, ErrPublicObservation
	}
	var raw []byte
	var checked time.Time
	for i, server := range d.servers {
		// Each server gets an equal share of the time left, so a server that
		// stalls (rather than refusing) cannot consume the whole query budget
		// and starve the fallbacks.
		serverCtx, stop := queryCtx, context.CancelFunc(func() {})
		if deadline, ok := queryCtx.Deadline(); ok {
			serverCtx, stop = context.WithTimeout(queryCtx, time.Until(deadline)/time.Duration(len(d.servers)-i))
		}
		raw, checked, err = server.exchange(serverCtx, wire)
		stop()
		if err == nil {
			break
		}
	}
	if err != nil {
		return publicDNSAnswer{}, ErrPublicObservation
	}
	answer, err := parsePublicDNS(raw, id, host, qtype)
	if err != nil {
		return publicDNSAnswer{}, err
	}
	answer.expiresAt = observedFact(checked, checked, answer.ttl).ExpiresAt
	return answer, nil
}

func (d *publicDNS) addresses(ctx context.Context, host string) ([]sourceproof.AddressRecord, time.Time, error) {
	type result struct {
		answer publicDNSAnswer
		err    error
	}
	results := make(chan result, 2)
	for _, kind := range []dnsmessage.Type{dnsmessage.TypeA, dnsmessage.TypeAAAA} {
		go func(kind dnsmessage.Type) { answer, err := d.query(ctx, host, kind); results <- result{answer, err} }(kind)
	}
	var records []sourceproof.AddressRecord
	var expiresAt time.Time
	failed := false
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err != nil {
			failed = true
			continue
		}
		records = append(records, r.answer.addresses...)
		if len(r.answer.addresses) > 0 {
			if r.answer.expiresAt.IsZero() {
				failed = true
			} else if expiresAt.IsZero() || r.answer.expiresAt.Before(expiresAt) {
				expiresAt = r.answer.expiresAt
			}
		}
	}
	if failed || len(records) == 0 || len(records) > publicDNSMaxRecords || !expiresAt.After(time.Now().UTC()) {
		return nil, time.Time{}, ErrPublicObservation
	}
	sort.Slice(records, func(i, j int) bool { return records[i].Address.Compare(records[j].Address) < 0 })
	for i := 1; i < len(records); i++ {
		if records[i].Address == records[i-1].Address {
			return nil, time.Time{}, ErrPublicObservation
		}
	}
	return records, expiresAt, nil
}

func observedFact(start, now time.Time, ttl uint32) sourceproof.Fact {
	age := sourceproof.PublicObservationMaxAge
	if duration := time.Duration(ttl) * time.Second; duration < age {
		age = duration
	}
	return sourceproof.Fact{State: "observed", StartedAt: start, CheckedAt: now, ExpiresAt: now.Add(age)}
}
func unavailableFact(start time.Time, state, reason string) sourceproof.Fact {
	return sourceproof.Fact{State: state, Reason: reason, StartedAt: start, CheckedAt: time.Now().UTC()}
}

func (d *publicDNS) observe(ctx context.Context, domain, requiredHost string, expected *sourceproof.PublicPeer) (sourceproof.DNSObservation, sourceproof.PublicPeer, error) {
	start := time.Now().UTC()
	result := sourceproof.DNSObservation{Domain: domain, Fact: unavailableFact(start, "unknown", "public-dns-unconfirmed")}
	mx, err := d.query(ctx, domain, dnsmessage.TypeMX)
	if err != nil || len(mx.mx) == 0 {
		return result, sourceproof.PublicPeer{}, ErrPublicObservation
	}
	result.MX = mx.mx
	sort.Slice(result.MX, func(i, j int) bool {
		if result.MX[i].Preference != result.MX[j].Preference {
			return result.MX[i].Preference < result.MX[j].Preference
		}
		return result.MX[i].Host < result.MX[j].Host
	})
	host := result.MX[0].Host
	if expected != nil {
		if expected.Validate() != nil {
			return result, sourceproof.PublicPeer{}, ErrPublicObservation
		}
		host = expected.Host
	}
	found := false
	for _, record := range result.MX {
		if record.Host == host {
			found = true
		}
		// Self-managed/forward relay identities are protected configuration,
		// not inferred from the source HTTP API hostname.
		if requiredHost != "" && record.Host != requiredHost {
			result.Fact = unavailableFact(start, "conflict", "public-peer-changed")
			return result, sourceproof.PublicPeer{}, ErrPublicObservation
		}
	}
	if !found || requiredHost != "" && host != requiredHost {
		result.Fact = unavailableFact(start, "conflict", "public-peer-changed")
		return result, sourceproof.PublicPeer{}, ErrPublicObservation
	}
	result.AddressHost = host
	addresses, expiresAt, err := d.addresses(ctx, host)
	if err != nil {
		result.Fact = unavailableFact(start, "unknown", "public-address-unavailable")
		return result, sourceproof.PublicPeer{}, ErrPublicObservation
	}
	result.Addresses = addresses
	peer := sourceproof.PublicPeer{Host: host, Address: addresses[0].Address}
	if expected != nil {
		found = false
		for _, address := range addresses {
			if address.Address == expected.Address {
				found = true
			}
		}
		if !found {
			result.Fact = unavailableFact(start, "conflict", "public-peer-changed")
			return result, sourceproof.PublicPeer{}, ErrPublicObservation
		}
		peer = *expected
	}
	// MX and each address family retain their own observed expiry. Waiting
	// for a later response cannot renew the authority of an earlier answer.
	if mx.expiresAt.Before(expiresAt) {
		expiresAt = mx.expiresAt
	}
	now := time.Now().UTC()
	result.Fact = sourceproof.Fact{State: "observed", StartedAt: start, CheckedAt: now, ExpiresAt: expiresAt}
	if !result.Fact.FreshAt(now) {
		result.Fact = unavailableFact(start, "unknown", "public-dns-unconfirmed")
		return result, sourceproof.PublicPeer{}, ErrPublicObservation
	}
	return result, peer, nil
}
