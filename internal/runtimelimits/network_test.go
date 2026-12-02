package runtimelimits

import (
	"context"
	"strings"
	"testing"
)

func example() Network {
	return Network{Scope: strings.Repeat("a", 32), BlockedPrefixes: []string{"10.0.0.0/8", "fc00::/7"}, Links: []Link{{"own-1", "vethabcdef0"}, {"own-2", "vethabcdef1"}, {"own-3", ""}}}
}

// TEST_CASES: GPD-T-002
func TestProgramInstallsOnlyIsolationOnAttachedVeths(t *testing.T) {
	commands, err := example().Program()
	if err != nil {
		t.Fatal(err)
	}
	// Two attached veths: one clsact plus two prefixes on two hooks each.
	if len(commands) != 2*(1+2*2) {
		t.Fatal("unexpected program", commands)
	}
	for _, cmd := range commands {
		text := " " + strings.Join(cmd.Args, " ") + " "
		if cmd.Program != "tc" || strings.Contains(text, " vethabcdef2 ") || strings.Contains(text, " htb ") || strings.Contains(text, " matchall ") || strings.Contains(text, " mirred ") || strings.Contains(text, " ifb") {
			t.Fatal("program is not isolation only", cmd)
		}
		if strings.Contains(text, " filter ") && (!strings.Contains(text, " flower ") || !strings.Contains(text, " action drop ")) {
			t.Fatal("filter does not drop", cmd)
		}
	}
}

func TestStoppedInstancesHaveNoCommands(t *testing.T) {
	n := example()
	for i := range n.Links {
		n.Links[i].Interface = ""
	}
	commands, err := n.Program()
	if err != nil || len(commands) != 0 {
		t.Fatal("stopped instances produced commands", commands, err)
	}
}

func TestNetworkRejectsAmbiguousOrPhysicalObjects(t *testing.T) {
	for _, edit := range []func(*Network){
		func(n *Network) { n.Scope = "../host" },
		func(n *Network) { n.Links[0].Interface = "eth0" },
		func(n *Network) { n.Links[1].Interface = n.Links[0].Interface },
		func(n *Network) { n.Links[1].Instance = n.Links[0].Instance },
		func(n *Network) { n.BlockedPrefixes = append(n.BlockedPrefixes, "10.0.0.1/8") },
		func(n *Network) { n.Links = nil },
	} {
		n := example()
		edit(&n)
		if _, err := n.Program(); err == nil {
			t.Fatal("unbounded network input accepted", n)
		}
	}
	if err := ApplyNetwork(context.Background(), Network{}, nil); err == nil {
		t.Fatal("missing authority executed")
	}
}
