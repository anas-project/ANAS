// TEST_CASES: MAILMOD-T-112
package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type verificationRoundTripper func(*http.Request) (*http.Response, error)

func (f verificationRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSetupVerificationHostRejectsAmbiguousPublicWire(t *testing.T) {
	good := ledgerHostResult()
	raw, _ := json.Marshal(good)
	for _, tc := range []struct {
		name   string
		change func(string) string
	}{
		{"duplicate-top", func(s string) string { return strings.Replace(s, `"schema":`, `"schema":"other","schema":`, 1) }},
		{"case-alias", func(s string) string { return strings.Replace(s, `"schema":`, `"SCHEMA":`, 1) }},
		{"nested-duplicate", func(s string) string {
			return strings.Replace(s, `"mail_revision":1`, `"mail_revision":1,"mail_revision":1`, 1)
		}},
		{"nested-case", func(s string) string { return strings.Replace(s, `"max_aliases":`, `"MAX_ALIASES":`, 1) }},
		{"null-scalar", func(s string) string { return strings.Replace(s, `"max_aliases":0`, `"max_aliases":null`, 1) }},
		{"omitted-scalar", func(s string) string { return strings.Replace(s, `"max_aliases":0,`, "", 1) }},
		{"unknown-private", func(s string) string { return strings.TrimSuffix(s, "}") + `,"private_secret":"synthetic"}` }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := []byte(tc.change(string(raw)))
			var value application.MailVerificationBindingResult
			if json.Unmarshal(bad, &value) == nil && verificationHostJSON(bad, value) {
				t.Fatal("ambiguous host JSON accepted")
			}
		})
	}
	if !verificationHostJSON(raw, good) {
		t.Fatal("exact host JSON rejected")
	}
}
func TestSetupVerificationHostUsesOnlyPinnedTransportOnce(t *testing.T) {
	for _, mode := range []string{"complete", "unknown", "redirect", "denied", "oversize", "wrong-receipt", "bad-receipt", "null-sources", "private-field"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "token")
			if e := os.WriteFile(file, []byte("synthetic-service-token"), 0600); e != nil {
				t.Fatal(e)
			}
			result := ledgerHostResult()
			input := application.MailVerificationBindingRequest{Action: "revalidate", Actor: fixtureAnchor, OperationID: "verify-" + strings.Repeat("a", 32), Receipt: result.Receipt}
			status := 200
			if mode == "unknown" {
				result.State = "unknown"
				result.Reason = "runtime_not_observed"
				result.Receipt = ""
				result.Binding = nil
				result.ExpiresAt = nil
			}
			if mode == "redirect" {
				status = 302
			}
			if mode == "denied" {
				status = 403
			}
			if mode == "wrong-receipt" {
				result.Receipt = "mvr-" + strings.Repeat("c", 64)
			}
			if mode == "bad-receipt" {
				result.Receipt = "mvr-" + strings.Repeat("z", 64)
			}
			if mode == "null-sources" {
				result.Binding.Sources = nil
			}
			raw, _ := json.Marshal(result)
			if mode == "oversize" {
				raw = []byte(strings.Repeat("x", 65537))
			}
			if mode == "private-field" {
				raw = []byte(strings.TrimSuffix(string(raw), "}") + `,"token":"synthetic-private"}`)
			}
			calls := 0
			transport := verificationRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != "POST" || req.URL.String() != "https://host.example.test/api/v1/service/workspaces/main/applications/mail/mail-verification-binding" || req.Header.Get("Authorization") != "Bearer synthetic-service-token" || req.Header.Get("Content-Type") != "application/json" {
					t.Fatal("request escaped exact configured host scope")
				}
				deadline, ok := req.Context().Deadline()
				if !ok || time.Until(deadline) > 25*time.Second {
					t.Fatal("host read is unbounded")
				}
				request, _ := io.ReadAll(req.Body)
				var actual application.MailVerificationBindingRequest
				if json.Unmarshal(request, &actual) != nil || actual != input {
					t.Fatal("private request changed")
				}
				return &http.Response{StatusCode: status, Header: http.Header{"Location": []string{"https://other.test/private"}}, Body: io.NopCloser(strings.NewReader(string(raw))), Request: req}, nil
			})
			host := &hostWorkerInstaller{origin: "https://host.example.test", workspace: "main", tokenFile: file, client: &http.Client{Transport: transport}}
			out, e := host.ObserveMailVerificationBinding(context.Background(), input)
			valid := mode == "complete" || mode == "unknown"
			if (e == nil) != valid || calls != 1 {
				t.Fatal("invalid response accepted or network operation repeated", calls, e)
			}
			if !valid && (out.Receipt != "" || out.Binding != nil) {
				t.Fatal("invalid raw response retained in return value")
			}
		})
	}
}

// A v1 declares both collections as arrays. An explicit empty [] is a complete
// observation of an empty collection; null or omission is not equivalent.
func TestSetupVerificationHostRequiresExplicitArrays(t *testing.T) {
	for _, tc := range []struct {
		name, field, mutation string
		valid                 bool
	}{
		{"empty-arrays", "", "", true},
		{"configured-profile", "", "configured", true},
		{"null-sources", "sources", "null", false},
		{"omitted-sources", "sources", "omitted", false},
		{"null-profiles", "profiles", "null", false},
		{"omitted-profiles", "profiles", "omitted", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := ledgerHostResult()
			if tc.mutation != "configured" {
				value.Binding.Outbound.Default = ""
				value.Binding.Outbound.Profiles = []application.MailVerificationOutboundProfile{}
			}
			raw, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var wire map[string]any
			if json.Unmarshal(raw, &wire) != nil {
				t.Fatal("fixture JSON")
			}
			if tc.field != "" {
				fields := wire["binding"].(map[string]any)
				if tc.field == "profiles" {
					fields = fields["outbound"].(map[string]any)
				}
				if tc.mutation == "null" {
					fields[tc.field] = nil
				} else {
					delete(fields, tc.field)
				}
				raw, err = json.Marshal(wire)
				if err != nil {
					t.Fatal(err)
				}
			}
			var typed application.MailVerificationBindingResult
			decoded := json.Unmarshal(raw, &typed) == nil
			accepted := decoded && verificationHostJSON(raw, typed) && store.SetupVerificationBindingResultValid(typed, time.Now().UTC())
			if accepted != tc.valid {
				t.Fatal("array contract accepted wrong shape")
			}
			file := filepath.Join(t.TempDir(), "token")
			if os.WriteFile(file, []byte("synthetic-service-token"), 0600) != nil {
				t.Fatal("private fixture token")
			}
			calls := 0
			host := &hostWorkerInstaller{origin: "https://host.example.test", workspace: "main", tokenFile: file, client: &http.Client{Transport: verificationRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw))), Header: http.Header{}, Request: req}, nil
			})}}
			out, err := host.ObserveMailVerificationBinding(context.Background(), application.MailVerificationBindingRequest{Action: "capture", Actor: fixtureAnchor, OperationID: "verify-" + strings.Repeat("a", 32)})
			if calls != 1 || (err == nil) != tc.valid {
				t.Fatal("host array contract or one-call boundary changed")
			}
			if !tc.valid && (out.Binding != nil || out.Receipt != "") {
				t.Fatal("invalid private result escaped")
			}
		})
	}
	t.Run("typed-nil-collections", func(t *testing.T) {
		for _, field := range []string{"sources", "profiles"} {
			value := ledgerHostResult().Binding
			value.Outbound.Default = ""
			value.Outbound.Profiles = []application.MailVerificationOutboundProfile{}
			if field == "sources" {
				value.Sources = nil
			} else {
				value.Outbound.Profiles = nil
			}
			if store.ValidateSetupVerificationBinding(value) {
				t.Fatal("typed nil collection accepted")
			}
		}
	})
}
