// TEST_CASES: MAILMOD-T-116
package main

import (
	"testing"

	"github.com/anas-project/ANAS/modules/mail/dms"
)

func TestAddressTransferDirectRuntimeMustMatchProtectedBinding(t *testing.T) {
	cfg := &dms.NativeInboundConfig{Schema: "anas.mail-native-admission-runtime/v1", Generation: "10000000-0000-4000-8000-000000000001", SMTPHost: "mx.example.net", ReceivingMode: "direct", SMTPDServices: []string{"smtp/inet"}, QueueRouteVersion: "protocol-login-target/v1", AdmissionVersion: "rcpt-eom-atomic/v1", MaxAdmissions: 8, Domains: []string{"example.test"}}
	policy, err := nativeDirectPolicy(cfg)
	if err != nil {
		t.Fatal(err)
	}
	client := &dms.Client{}
	runtime := &ingressRuntime{entries: map[string]ingressEntry{}, directPolicy: &policy, directNative: client}
	if !transferReceivingRuntimeMatches(cfg, runtime, client) {
		t.Fatal("exact protected direct runtime rejected")
	}
	for _, name := range []string{"missing-runtime", "missing-policy", "missing-native", "different-native", "different-config", "cloud-member", "undeclared-mode"} {
		t.Run(name, func(t *testing.T) {
			c := *cfg
			p := policy
			r := &ingressRuntime{entries: map[string]ingressEntry{}, directPolicy: &p, directNative: client}
			actual := r
			switch name {
			case "missing-runtime":
				actual = nil
			case "missing-policy":
				r.directPolicy = nil
			case "missing-native":
				r.directNative = nil
			case "different-native":
				r.directNative = &dms.Client{}
			case "different-config":
				p.SMTPHost = "other.example.net"
			case "cloud-member":
				r.entries = map[string]ingressEntry{"one": {}}
			case "undeclared-mode":
				c.ReceivingMode = ""
			}
			if transferReceivingRuntimeMatches(&c, actual, client) {
				t.Fatal("unprotected zero-source receiving surface accepted")
			}
		})
	}
	cloud := *cfg
	cloud.ReceivingMode = ""
	original := &ingressRuntime{entries: map[string]ingressEntry{"one": {}}}
	if !transferReceivingRuntimeMatches(&cloud, original, client) {
		t.Fatal("existing nonempty cloud runtime rejected")
	}
	original.entries = map[string]ingressEntry{}
	if transferReceivingRuntimeMatches(&cloud, original, client) {
		t.Fatal("cloud mode silently became direct")
	}
}
