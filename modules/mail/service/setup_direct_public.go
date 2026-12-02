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

// The public DNS and CA/hostname checks retain T037 semantics: these are NAS
// network observations, never an external sender attestation or final delivery.
func observeSetupDirectPublic(ctx context.Context, domain, host string) (sourceproof.DirectPublic, error) {
	p, e := ingress.ObserveNativeDirectDNS(ctx, domain, host)
	if e != nil {
		return p, errSetupDirect
	}
	var group sync.WaitGroup
	slots := make(chan struct{}, 4)
	for i := range p.Addresses {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				return
			}
			bounded, done := context.WithTimeout(ctx, 3*time.Second)
			defer done()
			address, e := netip.ParseAddr(p.Addresses[i].Address)
			if e != nil {
				return
			}
			dialer := &net.Dialer{Timeout: 3 * time.Second}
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
			p.Addresses[i].SMTP, p.Addresses[i].TLS = smtpProbe(bounded, dial, address, host, nil)
			p.Addresses[i].CheckedAt = time.Now().UTC()
		}(i)
	}
	group.Wait()
	p.CheckedAt = time.Now().UTC()
	if ctx.Err() != nil || !p.ValidAt(domain, host, p.CheckedAt) {
		return p, errSetupDirect
	}
	return p, nil
}
