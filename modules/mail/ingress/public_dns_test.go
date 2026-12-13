// TEST_CASES: MAILMOD-T-119
package ingress

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func dnsName(t *testing.T, host string) dnsmessage.Name {
	t.Helper()
	name, err := dnsmessage.NewName(host + ".")
	if err != nil {
		t.Fatal(err)
	}
	return name
}
func dnsWireFixture(t *testing.T, id uint16, host string, kind dnsmessage.Type) dnsmessage.Message {
	t.Helper()
	name := dnsName(t, host)
	result := dnsmessage.Message{Header: dnsmessage.Header{ID: id, Response: true, RecursionAvailable: true, RecursionDesired: true},
		Questions: []dnsmessage.Question{{Name: name, Type: kind, Class: dnsmessage.ClassINET}}}
	header := dnsmessage.ResourceHeader{Name: name, Type: kind, Class: dnsmessage.ClassINET, TTL: 60}
	switch kind {
	case dnsmessage.TypeMX:
		result.Answers = []dnsmessage.Resource{{Header: header, Body: &dnsmessage.MXResource{Pref: 10, MX: dnsName(t, "mx.example.net")}}}
	case dnsmessage.TypeA:
		result.Answers = []dnsmessage.Resource{{Header: header, Body: &dnsmessage.AResource{A: [4]byte{8, 8, 8, 8}}}}
	case dnsmessage.TypeAAAA:
		result.Answers = []dnsmessage.Resource{{Header: header, Body: &dnsmessage.AAAAResource{AAAA: netip.MustParseAddr("2606:4700:4700::1111").As16()}}}
	}
	return result
}
func TestPublicDNSStrictWireAndSamePeer(t *testing.T) {
	for _, kind := range []dnsmessage.Type{dnsmessage.TypeMX, dnsmessage.TypeA, dnsmessage.TypeAAAA} {
		msg := dnsWireFixture(t, 123, "example.net", kind)
		raw, err := msg.Pack()
		if err != nil {
			t.Fatal(err)
		}
		result, err := parsePublicDNS(raw, 123, "example.net", kind)
		if err != nil || result.ttl != 60 {
			t.Fatal("complete public answer rejected")
		}
	}
	cases := map[string]func(*dnsmessage.Message){
		"wrong-id":         func(m *dnsmessage.Message) { m.ID++ },
		"not-response":     func(m *dnsmessage.Message) { m.Response = false },
		"truncated":        func(m *dnsmessage.Message) { m.Truncated = true },
		"wrong-question":   func(m *dnsmessage.Message) { m.Questions[0].Name = dnsName(t, "other.example.net") },
		"wrong-type":       func(m *dnsmessage.Message) { m.Questions[0].Type = dnsmessage.TypeAAAA },
		"extra-question":   func(m *dnsmessage.Message) { m.Questions = append(m.Questions, m.Questions[0]) },
		"bad-rcode":        func(m *dnsmessage.Message) { m.RCode = dnsmessage.RCodeNameError },
		"private-address":  func(m *dnsmessage.Message) { m.Answers[0].Body = &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}} },
		"zero-ttl":         func(m *dnsmessage.Message) { m.Answers[0].Header.TTL = 0 },
		"large-ttl":        func(m *dnsmessage.Message) { m.Answers[0].Header.TTL = publicDNSMaxTTL + 1 },
		"duplicate":        func(m *dnsmessage.Message) { m.Answers = append(m.Answers, m.Answers[0]) },
		"unrelated-answer": func(m *dnsmessage.Message) { m.Answers[0].Header.Name = dnsName(t, "other.example.net") },
		"hidden-address":   func(m *dnsmessage.Message) { m.Additionals = append(m.Additionals, m.Answers[0]) },
		"wrong-class":      func(m *dnsmessage.Message) { m.Answers[0].Header.Class = dnsmessage.ClassANY },
		"cname-only": func(m *dnsmessage.Message) {
			m.Answers[0] = dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: dnsName(t, "example.net"), Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET, TTL: 20}, Body: &dnsmessage.CNAMEResource{CNAME: dnsName(t, "next.example.net")}}
		},
		"cname-loop": func(m *dnsmessage.Message) {
			m.Answers[0] = dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: dnsName(t, "example.net"), Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET, TTL: 20}, Body: &dnsmessage.CNAMEResource{CNAME: dnsName(t, "example.net")}}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			message := dnsWireFixture(t, 123, "example.net", dnsmessage.TypeA)
			mutate(&message)
			raw, err := message.Pack()
			if err != nil {
				t.Fatal("test packet")
			}
			if _, err = parsePublicDNS(raw, 123, "example.net", dnsmessage.TypeA); err == nil {
				t.Fatal("unconfirmed DNS accepted")
			}
		})
	}
	t.Run("trailing-wire", func(t *testing.T) {
		m := dnsWireFixture(t, 123, "example.net", dnsmessage.TypeA)
		raw, _ := m.Pack()
		raw = append(raw, 0)
		if _, err := parsePublicDNS(raw, 123, "example.net", dnsmessage.TypeA); err == nil {
			t.Fatal("wire suffix accepted")
		}
	})
	t.Run("complete-cname", func(t *testing.T) {
		m := dnsWireFixture(t, 123, "example.net", dnsmessage.TypeA)
		m.Answers[0].Header.Name = dnsName(t, "next.example.net")
		m.Answers = append([]dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: dnsName(t, "example.net"), Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET, TTL: 20},
			Body: &dnsmessage.CNAMEResource{CNAME: dnsName(t, "next.example.net")}}}, m.Answers...)
		raw, _ := m.Pack()
		result, err := parsePublicDNS(raw, 123, "example.net", dnsmessage.TypeA)
		if err != nil || result.ttl != 20 || len(result.addresses) != 1 {
			t.Fatal("exact bounded CNAME chain rejected")
		}
	})
	t.Run("nodata-family", func(t *testing.T) {
		m := dnsWireFixture(t, 123, "example.net", dnsmessage.TypeAAAA)
		m.Answers = nil
		raw, _ := m.Pack()
		result, err := parsePublicDNS(raw, 123, "example.net", dnsmessage.TypeAAAA)
		if err != nil || len(result.addresses) != 0 {
			t.Fatal("negative family invented addresses")
		}
	})
}

func publicDNSTestCertificate(t *testing.T, host string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true, IsCA: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	cert, err := tls.X509KeyPair(certPEM, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certPEM) {
		t.Fatal("test root")
	}
	return cert, roots
}
func TestPublicDNSVerifiedLocalTLSAndNoRedirect(t *testing.T) {
	for _, mode := range []string{"verified", "wrong-hostname", "wrong-root", "redirect", "wrong-content", "nonpublic-answer"} {
		t.Run(mode, func(t *testing.T) {
			host := "cloudflare-dns.com"
			if mode == "wrong-hostname" {
				host = "other.example.net"
			}
			cert, roots := publicDNSTestCertificate(t, host)
			if mode == "wrong-root" {
				_, roots = publicDNSTestCertificate(t, host)
			}
			var calls atomic.Int32
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodPost || r.URL.Path != "/dns-query" || r.Host != "cloudflare-dns.com" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("fixed DoH request changed")
				}
				if mode == "redirect" {
					w.Header().Set("Location", "https://unrequested.example.net/")
					w.WriteHeader(302)
					return
				}
				raw, err := io.ReadAll(io.LimitReader(r.Body, 4096))
				if err != nil {
					t.Error("query read")
					return
				}
				var query dnsmessage.Message
				if query.Unpack(raw) != nil || len(query.Questions) != 1 {
					t.Error("query shape")
					return
				}
				message := dnsWireFixture(t, query.ID, "example.net", dnsmessage.TypeA)
				if mode == "nonpublic-answer" {
					message.Answers[0].Body = &dnsmessage.AResource{A: [4]byte{10, 0, 0, 1}}
				}
				body, _ := message.Pack()
				w.Header().Set("Content-Type", "application/dns-message")
				if mode == "wrong-content" {
					w.Header().Set("Content-Type", "application/json")
				}
				w.Write(body)
			}))
			server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
			server.StartTLS()
			defer server.Close()
			dns := newPublicDNS(roots)
			defer dns.close()
			dns.servers = dns.servers[:1]
			first := dns.servers[0]
			if first.transport.Proxy != nil || first.transport.TLSClientConfig.InsecureSkipVerify || first.transport.TLSClientConfig.ServerName != "cloudflare-dns.com" || first.http.Timeout != publicDNSAttemptTimeout || first.origin != publicDoHOrigin {
				t.Fatal("production DNS trust boundary changed")
			}
			address := server.Listener.Addr().String()
			first.transport.DialContext = func(ctx context.Context, network, target string) (net.Conn, error) {
				if target != "cloudflare-dns.com:443" {
					t.Error("redirect or arbitrary DoH endpoint")
				}
				return (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", address)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			answer, err := dns.query(ctx, "example.net", dnsmessage.TypeA)
			if mode == "verified" {
				if err != nil || len(answer.addresses) != 1 {
					t.Fatal("verified local TLS query failed")
				}
			} else if err == nil {
				t.Fatal("untrusted DoH result accepted")
			}
			if mode == "wrong-hostname" || mode == "wrong-root" {
				if calls.Load() != 0 {
					t.Fatal("HTTP before TLS trust")
				}
			} else if calls.Load() != 1 {
				t.Fatal("unexpected redirect/retry count")
			}
		})
	}
}

type publicTestRoundTrip func(*http.Request) (*http.Response, error)

func publicTestDNS(client *http.Client) *publicDNS {
	return &publicDNS{servers: []publicDoHEndpoint{{origin: publicDoHOrigin, http: client}}}
}

func (f publicTestRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func publicTestResponse(code int, kind string, body []byte) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": []string{kind}}, ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}
}
func publicMockDNS(t *testing.T, change func(string, dnsmessage.Type, *dnsmessage.Message)) *publicDNS {
	t.Helper()
	return publicTestDNS(&http.Client{Transport: publicTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPost || r.URL.String() != publicDoHOrigin {
			t.Error("nonfixed DNS path")
			return nil, ErrPublicObservation
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		var query dnsmessage.Message
		if query.Unpack(raw) != nil || len(query.Questions) != 1 {
			return nil, ErrPublicObservation
		}
		host := strings.TrimSuffix(query.Questions[0].Name.String(), ".")
		kind := query.Questions[0].Type
		answer := dnsWireFixture(t, query.ID, host, kind)
		if change != nil {
			change(host, kind, &answer)
		}
		body, err := answer.Pack()
		if err != nil {
			return nil, err
		}
		return publicTestResponse(200, "application/dns-message", body), nil
	})})
}

func TestPublicDoHServerListFollowsChineseSpeedup(t *testing.T) {
	t.Setenv("CHINESE_SPEEDUP", "")
	if got := publicDoHServerList(); len(got) == 0 || got[0].host != "cloudflare-dns.com" {
		t.Fatalf("default list = %v", got)
	}
	t.Setenv("CHINESE_SPEEDUP", "true")
	for _, server := range publicDoHServerList() {
		if server.host != "dns.alidns.com" {
			t.Fatalf("speedup list includes %v", server)
		}
	}
}

// A first server that stalls must leave time for the next one.
func TestPublicDNSStalledServerFallsBack(t *testing.T) {
	stalled := &http.Client{Transport: publicTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	working := &http.Client{Transport: publicTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		body, _ := io.ReadAll(r.Body)
		var q dnsmessage.Message
		if err := q.Unpack(body); err != nil {
			t.Fatal(err)
		}
		msg := dnsWireFixture(t, q.ID, "example.net", dnsmessage.TypeMX)
		raw, err := msg.Pack()
		if err != nil {
			t.Fatal(err)
		}
		return publicTestResponse(200, "application/dns-message", raw), nil
	})}
	d := &publicDNS{servers: []publicDoHEndpoint{{origin: publicDoHOrigin, http: stalled}, {origin: publicDoHOrigin, http: working}}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := d.query(ctx, "example.net", dnsmessage.TypeMX); err != nil {
		t.Fatalf("fallback not reached: %v", err)
	}
}
