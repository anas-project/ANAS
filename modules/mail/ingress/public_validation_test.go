// TEST_CASES: MAILMOD-T-103
package ingress

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestPublicSourceValidationDoesNotCreateCredentials(t *testing.T) {
	for _, mode := range []string{"worker", "relay", "forward"} {
		t.Run(mode, func(t *testing.T) {
			s := configSource()
			if mode != "worker" {
				s.Provider = "cloud-relay"
			}
			if mode == "forward" {
				s.CloudflareForward = &CloudflareForwardSpec{AccountID: strings.Repeat("1", 32), ZoneID: strings.Repeat("2", 32), Domain: "forward.example.test"}
				s.Credentials.Routing, s.Credentials.Destination = strings.Repeat("r", 40), strings.Repeat("d", 40)
			}
			raw, _ := json.Marshal([]SourceSpec{s.SourceSpec})
			specs, err := ParseSourceDescriptions(string(raw), []string{"example.test"})
			if err != nil || !reflect.DeepEqual(specs, []SourceSpec{s.SourceSpec}) {
				t.Fatal("public source rejected or altered", err)
			}
			if _, err := ParseSources(string(raw), "", []string{"example.test"}); err == nil {
				t.Fatal("complete source parser accepted missing credentials")
			}
			if ValidateSources([]RuntimeSource{{SourceSpec: s.SourceSpec}}, nil) == nil {
				t.Fatal("public source became a runtime binding")
			}
			keys, _ := json.Marshal(map[string]SourceCredentials{s.ID: s.Credentials})
			if _, err := ParseSources(string(raw), string(keys), []string{"example.test"}); err != nil {
				t.Fatal("complete source binding rejected", err)
			}
		})
	}
}

func TestPublicSourceValidationKeepsIdentityAndRoutingGuards(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*SourceSpec)
	}{
		{"invalid-id", func(s *SourceSpec) { s.ID = "other" }},
		{"missing-generation", func(s *SourceSpec) { s.Generation = "" }},
		{"plaintext-origin", func(s *SourceSpec) { s.Origin = "http://source.example.test" }},
		{"origin-path", func(s *SourceSpec) { s.Origin += "/private" }},
		{"origin-query", func(s *SourceSpec) { s.Origin += "?" }},
		{"origin-credentials", func(s *SourceSpec) { s.Origin = "https://user:synthetic@source.example.test" }},
		{"empty-domains", func(s *SourceSpec) { s.Domains = nil }},
		{"duplicate-domains", func(s *SourceSpec) { s.Domains = []string{"example.test", "example.test"} }},
		{"foreign-domain", func(s *SourceSpec) { s.Domains = []string{"foreign.example.test"} }},
		{"noncanonical-domain", func(s *SourceSpec) { s.Domains = []string{"Example.test"} }},
		{"unknown-provider", func(s *SourceSpec) { s.Provider = "unknown" }},
		{"unknown-mode", func(s *SourceSpec) { s.Mode = "ready" }},
		{"missing-capacity", func(s *SourceSpec) { s.CapacityBytes = 0 }},
		{"invalid-retention", func(s *SourceSpec) { s.DeliveredDays = 0 }},
		{"wrong-worker-binding", func(s *SourceSpec) { s.Cloudflare = &CloudflareRuleSpec{ZoneID: "invalid", Worker: "valid-worker"} }},
		{"forward-receive-overlap", func(s *SourceSpec) {
			s.Provider = "cloud-relay"
			s.CloudflareForward = &CloudflareForwardSpec{AccountID: strings.Repeat("1", 32), ZoneID: strings.Repeat("2", 32), Domain: "example.test"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := configSource().SourceSpec
			tc.edit(&s)
			raw, _ := json.Marshal([]SourceSpec{s})
			if _, err := ParseSourceDescriptions(string(raw), []string{"example.test"}); err == nil {
				t.Fatal("invalid public source accepted")
			}
		})
	}
	for _, raw := range []string{`null`, `[{"id":null}]`, `[{"id":"a","id":"b"}]`, `[{"credentials":{}}]`, `[] []`} {
		if _, err := ParseSourceDescriptions(raw, nil); err == nil {
			t.Fatal("ambiguous or non-public source JSON accepted")
		}
	}
}

func TestPublicSourceValidationKeepsActiveDrainingCapacity(t *testing.T) {
	a, old := configSource().SourceSpec, configSource().SourceSpec
	old.ID, old.Origin = "33333333-3333-4333-8333-333333333333", "https://old.example.test"
	raw, _ := json.Marshal([]SourceSpec{a, old})
	if _, err := ParseSourceDescriptions(string(raw), nil); err == nil {
		t.Fatal("two active receivers accepted")
	}
	old.Mode = "draining"
	raw, _ = json.Marshal([]SourceSpec{a, old})
	specs, err := ParseSourceDescriptions(string(raw), nil)
	if err != nil {
		t.Fatal("draining source rejected", err)
	}
	if ValidateSourceCapacity(specs, 2<<30) == nil || ValidateSourceCapacity(specs, 4<<30) != nil {
		t.Fatal("public validation did not reserve the draining allocation")
	}
	for _, change := range []func(*SourceSpec){func(s *SourceSpec) { s.ID = a.ID }, func(s *SourceSpec) { s.Origin = a.Origin }} {
		duplicate := old
		change(&duplicate)
		raw, _ := json.Marshal([]SourceSpec{a, duplicate})
		if _, err := ParseSourceDescriptions(string(raw), nil); err == nil {
			t.Fatal("duplicate public source identity accepted")
		}
	}
}
