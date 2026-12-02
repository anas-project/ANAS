package runtimelimits

// TEST_CASES: GPD-T-028
import (
	"net/netip"
	"reflect"
	"testing"
)

func TestIsolationPrefixesIgnoreOnlyAlreadyDeniedHostAddresses(t *testing.T) {
	baseline, err := IsolationPrefixes([]string{"11.22.33.1", "2606:4700::1111"})
	if err != nil {
		t.Fatal(err)
	}
	for _, hosts := range [][]string{
		{"11.22.33.1", "2606:4700::1111", "127.0.0.1", "::1", "fe80::1234", "172.28.0.1"},
		{"fe80::5678", "10.0.1.1", "192.168.1.1", "fc00::abcd", "2606:4700::1111", "11.22.33.1"},
		{"::ffff:11.22.33.1", "2606:4700::1111", "::ffff:192.168.1.1", "11.22.33.1"},
	} {
		got, err := IsolationPrefixes(hosts)
		if err != nil || !reflect.DeepEqual(got, baseline) {
			t.Fatal("already-denied interface churn changed the isolation program", err)
		}
	}
	for _, host := range []string{"11.22.33.2", "2606:4700::2222"} {
		got, err := IsolationPrefixes([]string{"11.22.33.1", "2606:4700::1111", host})
		if err != nil || reflect.DeepEqual(got, baseline) {
			t.Fatal("new public host endpoint was omitted")
		}
		address := netip.MustParseAddr(host)
		found := false
		for _, raw := range got {
			found = found || netip.MustParsePrefix(raw).Contains(address)
		}
		if !found {
			t.Fatal("host endpoint is not blocked")
		}
	}
	for _, host := range []string{"", "not-an-address", "fe80::1%eth0", "192.168.1.1/24"} {
		if _, err := IsolationPrefixes([]string{host}); err == nil {
			t.Fatal("malformed host observation accepted")
		}
	}
}
