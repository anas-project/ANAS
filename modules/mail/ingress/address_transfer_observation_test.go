// TEST_CASES: MAILMOD-T-116
package ingress

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/store"
)

func TestTransferSourceObservationNeedsExactCurrentReadOnlyProof(t *testing.T) {
	for _, backend := range []string{"worker", "forward"} {
		for _, mode := range []string{"exact", "direct-unsupported", "wrong-source", "source-auth", "provider-denied", "wildcard", "unknown-matcher", "old-public-open", "old-source-open", "default-foreign", "default-changed", "source-default-missing", "public-default-missing", "disabled-wildcard", "missing-forward-intent"} {
			if backend == "worker" && mode == "missing-forward-intent" {
				continue
			}
			t.Run(backend+"/"+mode, func(t *testing.T) {
				c, state, remaining := routeFixture(t)
				old := remaining
				old.Address = "former@example.test"
				old.ClaimVersion = "77777777-7777-4777-8777-777777777777"
				closed := state.Sequence
				oldBinding := store.IngressBinding{SourceID: c.cfg.ID, Generation: c.cfg.Generation, Address: old.Address, MailboxID: old.MailboxID, OwnerAnchor: old.OwnerAnchor, ClaimVersion: old.ClaimVersion}
				state.Bindings = append(state.Bindings, RouteBinding{Route: old, ID: oldBinding.Key(), FirstSequence: 1, ClosedSequence: &closed})
				if mode == "old-source-open" {
					state.Bindings[1].ClosedSequence = nil
					state.Fingerprint, _ = RouteFingerprint([]Route{remaining, old})
				}
				if mode == "source-default-missing" {
					state.Bindings[0].ClosedSequence = &closed
					state.Fingerprint, _ = RouteFingerprint([]Route{})
				}
				spec := SourceSpec{ID: c.cfg.ID, Generation: c.cfg.Generation, Origin: c.cfg.Origin, Provider: "worker", Mode: "active", Domains: append([]string{}, c.cfg.Domains...), CapacityBytes: 1 << 20, DeliveredDays: 7}
				zone, account := strings.Repeat("1", 32), strings.Repeat("2", 32)
				var worker *CloudflareRules
				var forward *CloudflareForwardRules
				var known *store.ForwardRuleIntent
				var rule CloudflareRule
				target, destination := "", strings.Repeat("3", 32)
				if backend == "worker" {
					worker, _ = NewCloudflareRules(c, zone, "anas-transfer-rule-test", strings.Repeat("d", 40))
					spec.Cloudflare = &CloudflareRuleSpec{ZoneID: zone, Worker: worker.worker}
					rule = CloudflareRule{ID: strings.Repeat("4", 32), Name: worker.name(remaining.Address), Enabled: true, Source: "api", Actions: []CloudflareAction{{Type: "worker", Value: []string{worker.worker}}}, Matchers: []CloudflareMatcher{{Type: "literal", Field: "to", Value: remaining.Address}}}
				} else {
					forward, _ = NewCloudflareForwardRules(c, account, zone, "in.example.test", strings.Repeat("d", 40), strings.Repeat("e", 40))
					spec.Provider = "vps"
					spec.CloudflareForward = &CloudflareForwardSpec{AccountID: account, ZoneID: zone, Domain: forward.domain}
					target, _ = forward.target(remaining)
					rule = CloudflareRule{ID: strings.Repeat("4", 32), Name: forward.rules.name(remaining.Address), Enabled: true, Source: "api", Actions: []CloudflareAction{{Type: "forward", Value: []string{target}}}, Matchers: []CloudflareMatcher{{Type: "literal", Field: "to", Value: remaining.Address}}}
					known = &store.ForwardRuleIntent{Destination: store.ForwardDestinationIntent{Source: c.cfg.ID, Generation: c.cfg.Generation, Account: account, Zone: zone, Domain: forward.domain, Route: remaining, Target: target, DestinationID: destination, State: "created"}, State: "created", Fact: ruleFact(rule)}
				}
				rows := []CloudflareRule{rule}
				switch mode {
				case "direct-unsupported":
					spec.Cloudflare = nil
					spec.CloudflareForward = nil
				case "wrong-source":
					spec.ID = spec.Generation
				case "default-foreign":
					rows[0].Name = "another-controller"
				case "public-default-missing":
					rows = []CloudflareRule{}
				case "wildcard", "unknown-matcher", "old-public-open", "disabled-wildcard":
					extra := rule
					extra.ID = strings.Repeat("5", 32)
					extra.Name = "unrelated"
					switch mode {
					case "old-public-open":
						extra.Matchers = []CloudflareMatcher{{Type: "literal", Field: "to", Value: old.Address}}
					case "unknown-matcher":
						extra.Matchers = []CloudflareMatcher{{Type: "future", Field: "to", Value: "*"}}
					default:
						extra.Matchers = []CloudflareMatcher{{Type: "all"}}
					}
					if mode == "disabled-wildcard" {
						extra.Enabled = false
					}
					rows = append(rows, extra)
				case "missing-forward-intent":
					known = nil
				}
				gets, writes := 0, 0
				c.http.Transport = routeTransport(func(r *http.Request) (*http.Response, error) {
					if r.Method != "GET" {
						writes++
						return routeResponse(500, nil), nil
					}
					gets++
					if r.URL.Host == "source.example.test" {
						if r.URL.Path != "/v1/routes" || r.Header.Get("Authorization") != "Bearer "+c.cfg.Token {
							t.Error("source read scope changed")
						}
						if mode == "source-auth" {
							return routeResponse(401, nil), nil
						}
						return routeResponse(200, state), nil
					}
					if r.URL.Scheme != "https" || r.URL.Host != "api.cloudflare.com" {
						t.Error("foreign provider endpoint")
						return routeResponse(500, nil), nil
					}
					if mode == "provider-denied" {
						return routeResponse(403, nil), nil
					}
					if strings.Contains(r.URL.Path, "/accounts/") {
						if r.Header.Get("Authorization") != "Bearer "+forward.destinationToken || !strings.HasSuffix(r.URL.Path, "/addresses/"+destination) {
							t.Error("destination scope changed")
						}
						return routeResponse(200, map[string]any{"success": true, "result": map[string]any{"id": destination, "email": target, "verified": "2026-01-01T00:00:00Z"}}), nil
					}
					expectedToken := strings.Repeat("d", 40)
					if backend == "forward" {
						expectedToken = forward.rules.token
					}
					if r.Header.Get("Authorization") != "Bearer "+expectedToken {
						t.Error("provider credential crossed purpose")
					}
					if strings.HasSuffix(r.URL.Path, "/rules") {
						if r.URL.Query().Get("page") != "1" || r.URL.Query().Get("per_page") != "50" {
							t.Error("incomplete list shape")
						}
						return routeResponse(200, map[string]any{"success": true, "result": rows, "result_info": map[string]int{"page": 1, "per_page": 50, "count": len(rows), "total_count": len(rows)}}), nil
					}
					if !strings.HasSuffix(r.URL.Path, "/rules/"+rule.ID) {
						t.Error("unexpected read endpoint")
					}
					actual := rule
					if mode == "default-changed" {
						actual.Enabled = false
					}
					return routeResponse(200, map[string]any{"success": true, "result": actual}), nil
				})
				got, e := ReadTransferSource(t.Context(), spec, c, worker, forward, old, remaining, true, known)
				good := mode == "exact" || mode == "disabled-wildcard"
				if good {
					if e != nil || !got.PublicRuleAbsent || got.RemainingDefaultRule != ruleFact(rule) || got.State.SourceID != c.cfg.ID || got.IdentityFingerprint != spec.Reservation().IdentityFingerprint {
						t.Fatal("exact read-only proof unavailable", e)
					}
					want := 3
					if backend == "forward" {
						want = 4
					}
					if gets != want {
						t.Fatal("unexpected read count", gets)
					}
				} else if e == nil {
					t.Fatal("unproven source accepted", mode)
				}
				if writes != 0 {
					t.Fatal("observation wrote source/provider")
				}
				if (mode == "direct-unsupported" || mode == "wrong-source") && gets != 0 {
					t.Fatal("unsupported identity reached network")
				}
			})
		}
	}
}

func TestTransferForwardObservationReadsEveryPageAndRejectsAmbiguity(t *testing.T) {
	for _, mode := range []string{"complete", "missing-page", "duplicate-id", "changing-total", "wrong-count"} {
		t.Run(mode, func(t *testing.T) {
			c, f, route, target, _ := forwardFixture(t)
			calls := 0
			c.http.Transport = routeTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != "GET" || r.URL.Query().Get("page") != strconv.Itoa(calls) || r.URL.Query().Get("per_page") != "50" {
					t.Fatal("read pagination contract changed")
				}
				rows := []CloudflareRule{}
				lo, hi := 1, 50
				if calls == 2 {
					lo, hi = 51, 51
				}
				for i := lo; i <= hi; i++ {
					row := CloudflareRule{ID: fmt.Sprintf("%032x", i), Name: f.rules.name(route.Address), Enabled: true, Actions: []CloudflareAction{{Type: "forward", Value: []string{target}}}, Matchers: []CloudflareMatcher{{Type: "literal", Field: "to", Value: route.Address}}}
					rows = append(rows, row)
				}
				total := 51
				count := len(rows)
				if calls == 2 {
					switch mode {
					case "missing-page":
						rows = []CloudflareRule{}
						count = 0
					case "duplicate-id":
						rows[0].ID = fmt.Sprintf("%032x", 1)
					case "changing-total":
						total = 52
					case "wrong-count":
						count = 0
					}
				}
				return routeResponse(200, map[string]any{"success": true, "result": rows, "result_info": map[string]int{"page": calls, "per_page": 50, "count": count, "total_count": total}}), nil
			})
			rows, e := f.transferRules(t.Context())
			if mode == "complete" {
				if e != nil || len(rows) != 51 {
					t.Fatal("complete bounded read rejected", e)
				}
			} else if e == nil {
				t.Fatal("incomplete provider list accepted")
			}
			if calls != 2 {
				t.Fatal("wrong exact page count", calls)
			}
		})
	}
}
