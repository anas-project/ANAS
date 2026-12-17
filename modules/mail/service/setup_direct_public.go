package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

var errSetupDirect = errors.New("direct receiving observation unavailable")

const publicMXConnectTimeout = 3 * time.Second

// The public DNS and CA/hostname checks retain T037 semantics: these are NAS
// network observations, never an external sender attestation or final delivery.
func observeSetupDirectPublic(ctx context.Context, domain, host string) (sourceproof.DirectPublic, error) {
	p, e := ingress.ObserveNativeDirectDNS(ctx, domain, host)
	if e != nil {
		return p, errSetupDirect
	}
	for i, result := range probePublicMX(ctx, host, p.Addresses, 3*time.Second) {
		p.Addresses[i] = result.DirectAddress
	}
	p.CheckedAt = time.Now().UTC()
	if ctx.Err() != nil || !p.ValidAt(domain, host, p.CheckedAt) {
		return p, errSetupDirect
	}
	return p, nil
}

type mxSMTPAddress struct {
	sourceproof.DirectAddress
	smtpProbeProgress
	Reason string `json:"reason,omitempty"`
}

// Use only the literal addresses from the public MX lookup. Direct readiness
// and one-shot relay observations apply different policies to these results.
func probePublicMX(ctx context.Context, host string, addresses []sourceproof.DirectAddress, addressTimeout time.Duration) []mxSMTPAddress {
	out := make([]mxSMTPAddress, len(addresses))
	var group sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i, entry := range addresses {
		out[i].DirectAddress = entry
		out[i].SMTP, out[i].Reason = "unknown", smtpProbeReasonDNSIncomplete
		out[i].TCP, out[i].Phase = "unknown", "pending"
		group.Add(1)
		go func(i int) {
			defer group.Done()
			address, e := netip.ParseAddr(entry.Address)
			if e != nil || !sourceproof.GloballyRoutable(address) {
				return
			}
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				out[i].Reason = smtpProbeFailureReason(ctx, ctx.Err(), smtpProbeReasonConnect)
				out[i].CheckedAt = time.Now().UTC()
				return
			}
			dialer := &net.Dialer{Timeout: publicMXConnectTimeout}
			dial := func(ctx context.Context, network, target string) (net.Conn, error) {
				if network != "tcp" || target != net.JoinHostPort(address.String(), "25") {
					return nil, errSetupDirect
				}
				conn, e := dialer.DialContext(ctx, network, target)
				if e != nil {
					return nil, e
				}
				peer, ok := conn.RemoteAddr().(*net.TCPAddr)
				if !ok || peer.Port != 25 || peer.AddrPort().Addr().Unmap() != address.Unmap() {
					conn.Close()
					return nil, errSetupDirect
				}
				return conn, nil
			}
			out[i].probe(ctx, addressTimeout, dial, address, host)
		}(i)
	}
	group.Wait()
	return out
}

func (a *mxSMTPAddress) probe(ctx context.Context, addressTimeout time.Duration, dial func(context.Context, string, string) (net.Conn, error), address netip.Addr, host string) {
	bounded, done := context.WithTimeout(ctx, addressTimeout)
	defer done()
	a.SMTP, a.TLS, a.Reason = a.observe(bounded, dial, address, host, sourceproof.PublicSMTPPort, "starttls", nil)
	a.CheckedAt = time.Now().UTC()
}
