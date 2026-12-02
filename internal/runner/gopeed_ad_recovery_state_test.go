package runner

import (
	"encoding/json"
	"testing"
)

// Native Perl scalars may be encoded as JSON integers or decimal strings
// after the recipient validator applies a regexp. Accept the exact two
// representations of binary flags, never general truthiness or coercion.
func adRecoveryPolicyValue(body []byte, anchor string) bool {
	var ledger struct {
		Schema  string `json:"schema"`
		Records map[string]struct {
			Anchor string `json:"anchor"`
			Client string `json:"client"`
			State  struct {
				Allowed json.Number `json:"allowed"`
			} `json:"state"`
		} `json:"records"`
	}
	if json.Unmarshal(body, &ledger) != nil || ledger.Schema != "anas.llng-policy-recipients/v1" {
		return false
	}
	matches, allowed := 0, false
	for _, record := range ledger.Records {
		flag := record.State.Allowed.String()
		if flag != "0" && flag != "1" {
			return false
		}
		if record.Anchor == anchor && record.Client == "anas-gopeed" {
			matches++
			allowed = flag == "1"
		}
	}
	return matches == 1 && allowed
}

// TEST_CASES: GPD-T-012
func TestADRecoveryPolicyEncoding(t *testing.T) {
	const prefix = `{"schema":"anas.llng-policy-recipients/v1","records":{"a":{"anchor":"alice-fixture","client":"anas-gopeed","state":{"allowed":`
	const suffix = `}}}}`
	for _, raw := range []string{`1`, `"1"`, `0`, `"0"`, `null`, `true`, `"yes"`, `2`, `-1`, `1.0`, `1e0`, `"01"`, `"1.0"`} {
		want := raw == `1` || raw == `"1"`
		if got := adRecoveryPolicyValue([]byte(prefix+raw+suffix), "alice-fixture"); got != want {
			t.Fatalf("flag %s: got %v want %v", raw, got, want)
		}
	}
	if adRecoveryPolicyValue([]byte(prefix+`1`+suffix), "other-person") {
		t.Fatal("another person's flag was accepted")
	}
	duplicate := `{"schema":"anas.llng-policy-recipients/v1","records":{"a":{"anchor":"alice-fixture","client":"anas-gopeed","state":{"allowed":1}},"b":{"anchor":"alice-fixture","client":"anas-gopeed","state":{"allowed":"1"}}}}`
	if adRecoveryPolicyValue([]byte(duplicate), "alice-fixture") {
		t.Fatal("ambiguous recipient was accepted")
	}
}
