//go:build linux

package runtimelimits

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

// The fixture supplies only its fresh private network namespace's links.
// Never select this test on a production host's initial network namespace.
func TestRuntimeNetworkNativePrivateNamespace(t *testing.T) {
	if os.Getenv("ANAS_RUNTIME_NETWORK_NATIVE") != "1" {
		t.Skip("private namespace fixture required")
	}
	if os.Geteuid() != 0 {
		t.Fatal("root fixture required")
	}
	self, err := os.Readlink("/proc/self/ns/net")
	// The outer fixture shares its namespace with its PID 1, so use a pinned
	// initial-network identity passed by the fixture before unshare instead.
	if err != nil || self == os.Getenv("ANAS_INITIAL_NETNS") || os.Getenv("ANAS_INITIAL_NETNS") == "" {
		t.Fatal("initial network namespace refused")
	}
	raw, err := os.ReadFile(os.Getenv("ANAS_RUNTIME_NETWORK_CONFIG"))
	var n Network
	if err != nil || json.Unmarshal(raw, &n) != nil || n.Validate() != nil {
		t.Fatal("invalid fixture network")
	}
	if err := ApplyNetwork(t.Context(), n, func(_ context.Context) error { return nil }); err != nil {
		if raw, e := run(t.Context(), "ip", "-d", "-j", "link", "show"); e == nil {
			t.Log(string(raw))
		}
		for _, l := range n.Links {
			v, e := inspectLink(t.Context(), l.Interface)
			t.Logf("veth observation: %+v %v", v, e)
		}
		t.Fatal("apply", err)
	}
	if err := VerifyNetwork(t.Context(), n); err != nil {
		t.Fatal("verify", err)
	}
	// Foreign hooks must be rejected before any filter is replaced. All links
	// here are throwaway fixture objects in this private namespace.
	for _, c := range []Command{{"ip", []string{"link", "add", "vethf00000", "type", "veth", "peer", "name", "vethf00001"}}, {"tc", []string{"qdisc", "add", "dev", "vethf00000", "clsact"}}, {"tc", []string{"filter", "add", "dev", "vethf00000", "ingress", "protocol", "all", "pref", "12", "matchall", "action", "drop"}}} {
		if _, err := run(t.Context(), c.Program, c.Args...); err != nil {
			t.Fatal("foreign fixture", err)
		}
	}
	foreign := n
	foreign.Links = append(append([]Link{}, n.Links...), Link{Instance: "foreign", Interface: "vethf00000"})
	if err := ApplyNetwork(t.Context(), foreign, func(context.Context) error { return nil }); err == nil {
		t.Fatal("foreign filters overwritten")
	}
	if err := VerifyNetwork(t.Context(), n); err != nil {
		t.Fatal("refusal changed live filters", err)
	}
	t.Log("isolation filters verified; foreign hook refused")
}
