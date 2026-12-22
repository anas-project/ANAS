package userinstance

import "net/netip"

// Dashboard routes are service-only results. The browser cannot supply a
// hostname, credentials or a replacement URL.
func ValidDashboardEndpoint(endpoint string) bool {
	addr, err := netip.ParseAddrPort(endpoint)
	return err == nil && addr.Port() != 0 && addr.Addr().Is4() && addr.Addr().IsPrivate() && addr.String() == endpoint
}
