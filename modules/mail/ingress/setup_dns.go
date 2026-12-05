package ingress

import (
	"context"
	"crypto/x509"
	"net"
	"strings"

	"golang.org/x/net/dns/dnsmessage"
)

// Setup DNS checks read the same public DoH view as the public ingress proof.
// A local split-horizon zone (for example an AD zone for the mail domain) must
// not hide or replace the public receiving route. A NOERROR answer without
// records is reported as not found; NXDOMAIN, null MX and non-public answers
// are rejected by the strict public parser and remain unknown.
func publicSetupQuery(ctx context.Context, host string, qtype dnsmessage.Type) (publicDNSAnswer, error) {
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		return publicDNSAnswer{}, ErrPublicObservation
	}
	d := newPublicDNS(roots)
	defer d.close()
	return d.query(ctx, strings.TrimSuffix(host, "."), qtype)
}

func LookupPublicMX(ctx context.Context, domain string) ([]*net.MX, error) {
	answer, err := publicSetupQuery(ctx, domain, dnsmessage.TypeMX)
	if err != nil {
		return nil, err
	}
	if len(answer.mx) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: domain, IsNotFound: true}
	}
	out := make([]*net.MX, 0, len(answer.mx))
	for _, mx := range answer.mx {
		out = append(out, &net.MX{Host: mx.Host + ".", Pref: mx.Preference})
	}
	return out, nil
}

func LookupPublicIP(ctx context.Context, network, host string) ([]net.IP, error) {
	qtype := dnsmessage.TypeA
	if network == "ip6" {
		qtype = dnsmessage.TypeAAAA
	} else if network != "ip4" {
		return nil, ErrPublicObservation
	}
	answer, err := publicSetupQuery(ctx, host, qtype)
	if err != nil {
		return nil, err
	}
	if len(answer.addresses) == 0 {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	out := make([]net.IP, 0, len(answer.addresses))
	for _, a := range answer.addresses {
		out = append(out, net.IP(a.Address.AsSlice()))
	}
	return out, nil
}
