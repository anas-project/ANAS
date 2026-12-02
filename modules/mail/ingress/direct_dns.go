package ingress

import (
	"context"
	"crypto/x509"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// Reuse the original fixed system-trust DoH reader. No source object, provider
// credential, public success report, hosts file or proxy is manufactured.
func ObserveNativeDirectDNS(ctx context.Context, domain, host string) (sourceproof.DirectPublic, error) {
	var out sourceproof.DirectPublic
	if !sourceproof.PublicHostname(domain) || !sourceproof.PublicHostname(host) {
		return out, ErrPublicObservation
	}
	roots, e := x509.SystemCertPool()
	if e != nil || roots == nil {
		return out, ErrPublicObservation
	}
	d := newPublicDNS(roots)
	defer d.close()
	observed, _, e := d.observe(ctx, domain, host, nil)
	if e != nil || len(observed.MX) > 8 || len(observed.Addresses) > 8 {
		return out, ErrPublicObservation
	}
	out = sourceproof.DirectPublic{Domain: domain, Host: host, StartedAt: observed.Fact.StartedAt, CheckedAt: observed.Fact.CheckedAt, ExpiresAt: observed.Fact.ExpiresAt, MX: []sourceproof.DirectMX{}, Addresses: []sourceproof.DirectAddress{}}
	for _, m := range observed.MX {
		out.MX = append(out.MX, sourceproof.DirectMX{Host: m.Host, Preference: m.Preference, TTL: m.TTL})
	}
	for _, a := range observed.Addresses {
		out.Addresses = append(out.Addresses, sourceproof.DirectAddress{Address: a.Address.String(), TTL: a.TTL})
	}
	return out, nil
}
