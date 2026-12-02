// TEST_CASES: MAILMOD-T-113
package ingress

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type verificationReadTransport func(*http.Request) (*http.Response, error)

func (f verificationReadTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func verificationSourceFixture(t *testing.T, mode string, forwarded bool) (SourceSpec, *SourceClient, *CloudflareRules, *CloudflareForwardRules, store.SetupVerificationChecksInput, *int) {
	t.Helper()
	source := "11111111-2222-4333-8444-555555555555"
	generation := "22222222-2222-4222-8222-222222222222"
	zone := strings.Repeat("a", 32)
	ruleID := strings.Repeat("b", 32)
	cfg := SourceConfig{ID: source, Generation: generation, Origin: "https://source.example.test", Domains: []string{"example.test"}, Token: strings.Repeat("c", 64), ControlToken: strings.Repeat("d", 64)}
	client, e := NewSourceClient(cfg)
	if e != nil {
		t.Fatal(e)
	}
	spec := SourceSpec{ID: source, Generation: generation, Provider: "worker-r2", Mode: "active", Origin: cfg.Origin, Domains: cfg.Domains, CapacityBytes: 4096, DeliveredDays: 7, Cloudflare: &CloudflareRuleSpec{ZoneID: zone, Worker: "verification"}}
	selected := Route{Address: "one@example.test", MailboxID: "33333333-3333-4333-8333-333333333333", OwnerAnchor: "44444444-4444-4444-8444-444444444444", ClaimVersion: "55555555-5555-4555-8555-555555555555"}
	fp, _ := RouteFingerprint([]Route{selected})
	binding := store.IngressBinding{SourceID: source, Generation: generation, Address: selected.Address, MailboxID: selected.MailboxID, OwnerAnchor: selected.OwnerAnchor, ClaimVersion: selected.ClaimVersion}
	in := store.SetupVerificationChecksInput{Owner: selected.OwnerAnchor, Target: store.SetupVerificationTarget{SourceID: source, MailboxID: selected.MailboxID, Address: selected.Address, ClaimVersion: selected.ClaimVersion}, Route: store.SetupVerificationRouteObservation{Known: true, Generation: generation, Revision: 1, Sequence: 1, Fingerprint: fp, BindingID: binding.Key(), FirstSequence: 1}}
	worker, e := NewCloudflareRules(client, zone, "verification", strings.Repeat("e", 64))
	if e != nil {
		t.Fatal(e)
	}
	var forward *CloudflareForwardRules
	rule := CloudflareRule{ID: ruleID, Name: worker.name(selected.Address), Enabled: true, Source: "api", Actions: []CloudflareAction{{Type: "worker", Value: []string{"verification"}}}, Matchers: []CloudflareMatcher{{Type: "literal", Field: "to", Value: selected.Address}}}
	status := SourceStatus{Schema: sourceSchema, SourceID: source, Generation: generation, CapacityBytes: 4096, UsedBytes: 10, DeliveredDays: 7, AccountQuota: "unknown", Notifications: "unconfigured"}
	in.Route.Worker, in.Route.WorkerRuleID, in.Route.WorkerFingerprint = "verification", ruleID, ruleFact(rule).Fingerprint
	target := ""
	destinationID := strings.Repeat("f", 32)
	if forwarded {
		spec.Provider = "cloud-relay"
		spec.Cloudflare = nil
		spec.CloudflareForward = &CloudflareForwardSpec{AccountID: strings.Repeat("1", 32), ZoneID: zone, Domain: "drop.example.test"}
		forward, e = NewCloudflareForwardRules(client, spec.CloudflareForward.AccountID, zone, spec.CloudflareForward.Domain, strings.Repeat("2", 64), strings.Repeat("3", 64))
		if e != nil {
			t.Fatal(e)
		}
		target, e = forward.target(selected)
		if e != nil {
			t.Fatal(e)
		}
		rule.Actions = []CloudflareAction{{Type: "forward", Value: []string{target}}}
		status.ForwardDomain = spec.CloudflareForward.Domain
		in.Route.Worker, in.Route.WorkerRuleID, in.Route.WorkerFingerprint = "", "", ""
		in.Route.ForwardAccount, in.Route.ForwardZone, in.Route.ForwardDomain = spec.CloudflareForward.AccountID, zone, spec.CloudflareForward.Domain
		in.Route.ForwardDestinationID, in.Route.ForwardRuleID, in.Route.ForwardFingerprint = destinationID, ruleID, ruleFact(rule).Fingerprint
	}
	in.Source = &application.MailVerificationSource{ID: source, Generation: generation, Provider: spec.Provider, Mode: spec.Mode, Origin: spec.Origin, Domains: spec.Domains, CapacityBytes: spec.CapacityBytes, DeliveredDays: spec.DeliveredDays}
	count := 0
	client.http.Transport = verificationReadTransport(func(r *http.Request) (*http.Response, error) {
		count++
		if r.Method != "GET" || r.Body != nil && r.ContentLength > 0 || r.URL.Scheme != "https" {
			t.Fatal("verification attempted a mutation or untrusted transport")
		}
		response := func(code int, v any) *http.Response {
			raw, _ := json.Marshal(v)
			return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(string(raw))), Header: http.Header{}, Request: r}
		}
		if r.URL.Host == "source.example.test" {
			if r.Header.Get("Authorization") != "Bearer "+cfg.Token {
				t.Fatal("wrong source credential")
			}
			if mode == "authentication" {
				return response(401, nil), nil
			}
			if mode == "rate-limited" {
				v := response(429, nil)
				v.Header.Set("Retry-After", "60")
				return v, nil
			}
			switch r.URL.Path {
			case "/v1/status":
				v := status
				if mode == "capacity-mismatch" {
					v.CapacityBytes++
				}
				if mode == "wrong-generation" {
					v.Generation = source
				}
				if mode == "pressure" {
					v.UsedBytes = v.CapacityBytes
				}
				return response(200, v), nil
			case "/v1/routes":
				v := RouteState{Schema: sourceSchema, SourceID: source, Generation: generation, Revision: 1, Sequence: 1, OperationID: "66666666-6666-4666-8666-666666666666", Fingerprint: fp, Bindings: []RouteBinding{{Route: selected, ID: binding.Key(), FirstSequence: 1}}}
				if mode == "route-revision" {
					v.Revision = 2
				}
				return response(200, v), nil
			default:
				t.Fatal("verification read poll/claim/raw or other unapproved endpoint")
			}
		}
		if r.URL.Host != "api.cloudflare.com" {
			t.Fatal("verification followed arbitrary endpoint")
		}
		if mode == "provider-forbidden" {
			return response(403, nil), nil
		}
		if strings.Contains(r.URL.Path, "/accounts/") {
			var verified any = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
			if mode == "destination-pending" {
				verified = nil
			}
			return response(200, map[string]any{"success": true, "result": map[string]any{"id": destinationID, "email": target, "verified": verified}}), nil
		}
		actual := rule
		if mode == "rule-changed" {
			actual.Enabled = false
		}
		if r.URL.RawQuery != "" {
			rows := []CloudflareRule{actual}
			if mode == "competing-rule" {
				other := actual
				other.ID = strings.Repeat("7", 32)
				other.Name = "foreign"
				rows = append(rows, other)
			}
			if mode == "catchall" {
				other := actual
				other.ID = strings.Repeat("8", 32)
				other.Matchers = []CloudflareMatcher{{Type: "all"}}
				rows = append(rows, other)
			}
			return response(200, map[string]any{"success": true, "result": rows, "result_info": map[string]any{"page": 1, "per_page": 50, "count": len(rows), "total_count": len(rows)}}), nil
		}
		return response(200, map[string]any{"success": true, "result": actual}), nil
	})
	if mode == "unrecorded" {
		in.Route.WorkerRuleID = ""
		in.Route.ForwardRuleID = ""
	}
	if mode == "draining" {
		spec.Mode = "draining"
		in.Source.Mode = "draining"
	}
	if mode == "runtime-mismatch" {
		spec.Origin = "https://other.example.test"
	}
	return spec, client, worker, forward, in, &count
}
func TestVerificationSourceReadOnlyExactScopeAndProviderOwnership(t *testing.T) {
	for _, forwarded := range []bool{false, true} {
		label := "worker"
		if forwarded {
			label = "forward"
		}
		t.Run(label, func(t *testing.T) {
			for _, mode := range []string{"exact", "authentication", "rate-limited", "wrong-generation", "capacity-mismatch", "pressure", "route-revision", "provider-forbidden", "rule-changed", "competing-rule", "unrecorded", "draining", "runtime-mismatch"} {
				t.Run(mode, func(t *testing.T) {
					spec, client, worker, forward, in, count := verificationSourceFixture(t, mode, forwarded)
					if forwarded {
						worker = nil
					}
					got := ReadVerificationSource(context.Background(), spec, client, worker, forward, in)
					if len(got) != 4 {
						t.Fatal("missing separate observations")
					}
					if mode == "exact" {
						for _, x := range got {
							if x.State != "passed" {
								t.Fatalf("exact %s was %s/%s", x.Name, x.State, x.Reason)
							}
						}
					} else {
						anyNegative := false
						for _, x := range got {
							if x.State != "passed" {
								anyNegative = true
							}
						}
						if !anyNegative {
							t.Fatal("unsupported evidence became all-positive")
						}
					}
					if mode == "draining" || mode == "runtime-mismatch" {
						if *count != 0 {
							t.Fatal("mismatched source reached network")
						}
					}
					if mode == "rate-limited" {
						before := *count
						again := ReadVerificationSource(context.Background(), spec, client, worker, forward, in)
						if *count != before || again[0].Reason != "source-rate-limited" {
							t.Fatal("local persistent client gate was bypassed")
						}
					}
					raw, _ := json.Marshal(got)
					if strings.Contains(string(raw), client.cfg.Token) || strings.Contains(string(raw), "private") {
						t.Fatal("credentials or raw provider errors escaped")
					}
				})
			}
		})
	}
}
func TestVerificationSourceReadDoesNotAdoptCatchallOrPendingDestination(t *testing.T) {
	for _, tc := range []struct {
		mode    string
		forward bool
	}{{"catchall", false}, {"destination-pending", true}} {
		t.Run(tc.mode, func(t *testing.T) {
			spec, c, w, f, in, _ := verificationSourceFixture(t, tc.mode, tc.forward)
			if tc.forward {
				w = nil
			}
			got := ReadVerificationSource(context.Background(), spec, c, w, f, in)
			if got[3].State == "passed" {
				t.Fatal("ambiguous public route accepted")
			}
		})
	}
}
