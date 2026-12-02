// TEST_CASES: MAILMOD-T-103
package smtpconfig

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestPublicRoutingValidationDoesNotCreateCredentials(t *testing.T) {
	public := fixture().Public()
	raw, _ := json.Marshal(public)
	parsed, err := ParseRouting(string(raw))
	if err != nil || !reflect.DeepEqual(parsed, public) {
		t.Fatal("public authenticated routing rejected or altered", err)
	}
	if parsed.Validate() == nil {
		t.Fatal("public routing was sufficient for authenticated delivery")
	}
	if _, err := parsed.Render(); err == nil {
		t.Fatal("public routing generated a private Postfix binding")
	}
	if _, err := Parse(string(raw), ""); err == nil {
		t.Fatal("complete parser accepted missing managed credentials")
	}
	if _, err := Parse(string(raw), `{"resend":"synthetic-resend-key","eusend":"synthetic-eusend-key"}`); err != nil {
		t.Fatal("complete valid binding rejected", err)
	}
	for _, raw := range []string{"", `{"default":"direct","profiles":[{"id":"direct","provider":"direct"}]}`} {
		if _, err := ParseRouting(raw); err != nil {
			t.Fatal("unconfigured or direct public routing rejected", err)
		}
	}
}

func TestPublicRoutingValidationKeepsStructuralGuards(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Config)
	}{
		{"missing-default", func(c *Config) { c.Default = "missing" }},
		{"duplicate-profile", func(c *Config) { c.Profiles[1].ID = c.Profiles[0].ID }},
		{"unknown-domain-route", func(c *Config) { c.Domains["example.test"] = "missing" }},
		{"invalid-domain", func(c *Config) { c.Domains["BAD.example.test"] = c.Default }},
		{"unknown-provider", func(c *Config) { c.Profiles[1].Provider = "other" }},
		{"invalid-host", func(c *Config) { c.Profiles[1].Host = "smtp.example.test\n" }},
		{"invalid-port", func(c *Config) { c.Profiles[1].Port = 0 }},
		{"plaintext", func(c *Config) { c.Profiles[1].TLS = "none" }},
		{"invalid-username", func(c *Config) { c.Profiles[1].Username = "user:other" }},
		{"inline-password", func(c *Config) { c.Profiles[1].Password = "synthetic-private" }},
		{"wrong-resend-host", func(c *Config) { c.Profiles[0].Host = "foreign.example.test" }},
		{"wrong-resend-tls-port", func(c *Config) { c.Profiles[0].TLS = "tls" }},
		{"direct-with-endpoint", func(c *Config) { c.Profiles[1].Provider = "direct" }},
		{"serialized-public-limit", func(c *Config) {
			c.Domains = map[string]string{}
			for i := 0; i < 100; i++ {
				c.Domains[fmt.Sprintf("%060d.example.test", i)] = c.Default
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture().Public()
			tc.edit(&c)
			raw, _ := json.Marshal(c)
			if _, err := ParseRouting(string(raw)); err == nil {
				t.Fatal("invalid public routing accepted")
			}
		})
	}
	for _, raw := range []string{`{"unknown":true}`, `{"profiles":[]} {}`, `{"profiles":"wrong"}`} {
		if _, err := ParseRouting(raw); err == nil {
			t.Fatal("malformed public routing accepted")
		}
	}
}
