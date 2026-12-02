package runtimelimits

import (
	"net/netip"
	"sort"
	"strconv"
)

// Non-public destinations/sources and this host's own addresses are denied on
// the engine veth. The policy applies to both TCP and UDP before shared shaping.
var privatePrefixes = []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4", "::/96", "::ffff:0:0/96", "64:ff9b:1::/48", "100::/64", "2001:db8::/32", "fc00::/7", "fe80::/10", "ff00::/8"}

func IsolationPrefixes(hostAddresses []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	denied := make([]netip.Prefix, 0, len(privatePrefixes))
	for _, raw := range privatePrefixes {
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			return nil, ErrScope
		}
		v := p.Masked().String()
		out = append(out, v)
		seen[v] = true
		denied = append(denied, p.Masked())
	}
	for _, v := range hostAddresses {
		a, err := netip.ParseAddr(v)
		if err != nil || a.Zone() != "" {
			return nil, ErrScope
		}
		a = a.Unmap()
		// A private or link-local endpoint is already denied by its whole
		// prefix. Duplicating it as a host rule changes filter preferences
		// whenever another container's veth is recreated, invalidating an
		// unchanged live peer. Omit only these mathematically redundant rules;
		// a new public host endpoint still changes the program and must be
		// explicitly installed before that program can be attested.
		covered := false
		for _, prefix := range denied {
			if prefix.Contains(a) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		p := netip.PrefixFrom(a, a.BitLen()).String()
		if !seen[p] {
			out = append(out, p)
			seen[p] = true
		}
	}
	sort.Strings(out[len(privatePrefixes):])
	if len(out) > 1024 {
		return nil, ErrScope
	}
	return out, nil
}
func (n Network) isolationCommands(l Link, down bool) []Command {
	var out []Command
	hook, key := "ingress", "dst_ip"
	if down {
		hook, key = "egress", "src_ip"
	}
	for i, p := range n.BlockedPrefixes {
		prefix, _ := netip.ParsePrefix(p)
		protocol := "ip"
		if prefix.Addr().Is6() {
			protocol = "ipv6"
		}
		out = append(out, Command{"tc", []string{"filter", "replace", "dev", l.Interface, hook, "protocol", protocol, "pref", strconv.Itoa(31000 + i), "handle", "1", "flower", "skip_hw", key, p, "action", "drop"}})
	}
	return out
}
