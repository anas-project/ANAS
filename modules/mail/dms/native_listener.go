package dms

import (
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type nativeListenerIdentity struct {
	Family  string `json:"family"`
	Address string `json:"address"`
	Port    int    `json:"port"`
}

func nativeListenerKey(value nativeListenerIdentity) string {
	return value.Family + "|" + value.Address + "|" + strconv.Itoa(value.Port)
}
func nativeSortedListeners(values []nativeListenerIdentity) ([]nativeListenerIdentity, error) {
	slices.SortFunc(values, func(a, b nativeListenerIdentity) int {
		return strings.Compare(nativeListenerKey(a), nativeListenerKey(b))
	})
	for i := 1; i < len(values); i++ {
		if values[i] == values[i-1] {
			return nil, ErrNativeAdmission
		}
	}
	return values, nil
}
func nativeExpectedListeners(configuration, protocols, interfaces string) ([]nativeListenerIdentity, error) {
	families := map[string]bool{}
	for _, word := range strings.Fields(strings.ReplaceAll(protocols, ",", " ")) {
		switch word {
		case "all":
			families["tcp4"], families["tcp6"] = true, true
		case "ipv4":
			families["tcp4"] = true
		case "ipv6":
			families["tcp6"] = true
		default:
			return nil, ErrNativeAdmission
		}
	}
	if len(families) == 0 {
		return nil, ErrNativeAdmission
	}
	addresses := []netip.Addr{}
	switch strings.TrimSpace(interfaces) {
	case "all":
		if families["tcp4"] {
			addresses = append(addresses, netip.IPv4Unspecified())
		}
		if families["tcp6"] {
			addresses = append(addresses, netip.IPv6Unspecified())
		}
	case "loopback-only":
		if families["tcp4"] {
			addresses = append(addresses, netip.MustParseAddr("127.0.0.1"))
		}
		if families["tcp6"] {
			addresses = append(addresses, netip.IPv6Loopback())
		}
	default:
		for _, word := range strings.Fields(strings.ReplaceAll(interfaces, ",", " ")) {
			value, err := netip.ParseAddr(word)
			if err != nil || value.Zone() != "" || value.Is4In6() {
				return nil, ErrNativeAdmission
			}
			addresses = append(addresses, value)
		}
	}
	if len(addresses) == 0 {
		return nil, ErrNativeAdmission
	}
	out := []nativeListenerIdentity{}
	for _, line := range strings.Split(strings.TrimSpace(configuration), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 {
			return nil, ErrNativeAdmission
		}
		name, kind := fields[0], fields[1]
		if kind == "inet" {
			if program := filepath.Base(fields[7]); program != "smtpd" && program != "postscreen" {
				return nil, ErrNativeAdmission
			}
			target := addresses
			portName := name
			if strings.Contains(name, ":") {
				host, port, err := net.SplitHostPort(name)
				if err != nil {
					return nil, ErrNativeAdmission
				}
				address, err := netip.ParseAddr(host)
				if err != nil || address.Zone() != "" || address.Is4In6() {
					return nil, ErrNativeAdmission
				}
				target = []netip.Addr{address}
				portName = port
			}
			port, err := strconv.Atoi(portName)
			if err != nil {
				port, err = net.LookupPort("tcp", portName)
			}
			if err != nil || port < 1 || port > 65535 {
				return nil, ErrNativeAdmission
			}
			for _, address := range target {
				family := "tcp6"
				if address.Is4() {
					family = "tcp4"
				}
				if !families[family] {
					return nil, ErrNativeAdmission
				}
				out = append(out, nativeListenerIdentity{Family: family, Address: address.String(), Port: port})
			}
		} else if kind == "unix" || kind == "pass" || kind == "unix-dgram" {
			if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, "\x00\r\n") {
				return nil, ErrNativeAdmission
			}
			visibility := "private"
			switch fields[2] {
			case "n":
				visibility = "public"
			case "y", "-":
			default:
				return nil, ErrNativeAdmission
			}
			family := "unix"
			if kind == "unix-dgram" {
				family = kind
			}
			out = append(out, nativeListenerIdentity{Family: family, Address: filepath.Join("/var/spool/postfix", visibility, name)})
		}
	}
	if len(out) == 0 {
		return nil, ErrNativeAdmission
	}
	return nativeSortedListeners(out)
}

// Read only the listening UNIX sockets owned by the observed master.
func nativeOwnedUnixListeners(raw []byte, owned map[string]bool) ([]nativeListenerIdentity, error) {
	listeners := []nativeListenerIdentity{}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) < 1 || !strings.Contains(lines[0], "Inode") {
		return nil, ErrNativeAdmission
	}
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) < 7 || len(fields) > 8 {
			return nil, ErrNativeAdmission
		}
		if !owned[fields[6]] {
			continue
		}
		flags, err := strconv.ParseUint(fields[3], 16, 32)
		if err != nil {
			return nil, ErrNativeAdmission
		}
		if fields[4] == "0002" && fields[5] == "03" {
			continue // Connected datagram IPC (for example syslog) is not a listener.
		}
		if fields[4] != "0002" && flags&0x10000 == 0 {
			continue
		} // Connected IPC is not a listening surface.
		if len(fields) != 8 || strings.HasPrefix(fields[7], "@") {
			return nil, ErrNativeAdmission
		}
		path := fields[7]
		if !filepath.IsAbs(path) {
			path = filepath.Join("/var/spool/postfix", path)
		}
		if filepath.Clean(path) != path || !strings.HasPrefix(path, "/var/spool/postfix/") {
			return nil, ErrNativeAdmission
		}
		family := "unix"
		if fields[4] == "0002" {
			family = "unix-dgram"
		} else if fields[4] != "0001" {
			return nil, ErrNativeAdmission
		}
		listeners = append(listeners, nativeListenerIdentity{Family: family, Address: path})
	}
	return listeners, nil
}
