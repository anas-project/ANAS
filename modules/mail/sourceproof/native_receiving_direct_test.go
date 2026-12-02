// TEST_CASES: MAILMOD-T-015 MAILMOD-T-116
package sourceproof

import "testing"

func TestNativeReceivingPolicyDirectModeIsProtectedAndBounded(t *testing.T) {
	e := nativeEvidenceFixture()
	p := NativeReceivingPolicy{ReceivingMode: "direct", Generation: e.Generation, ConfigurationSHA256: e.ConfigurationSHA256, Domains: e.Domains, Services: e.Services}
	if p.Validate() != nil || !p.Matches(e) {
		t.Fatal("complete protected direct policy rejected")
	}
	for _, mode := range []string{"auto", "cloud", "empty"} {
		changed := p.Clone()
		changed.ReceivingMode = mode
		if changed.Validate() == nil {
			t.Fatal("unrecognized receiving mode accepted")
		}
	}
	changed := p.Clone()
	changed.Services = []string{"smtpd/pass"}
	if changed.Validate() == nil {
		t.Fatal("direct policy omitted actual smtp/inet service")
	}
	changed = p.Clone()
	changed.ReceivingMode = ""
	if changed.Validate() != nil || !changed.Matches(e) {
		t.Fatal("original policy format changed")
	}
}
