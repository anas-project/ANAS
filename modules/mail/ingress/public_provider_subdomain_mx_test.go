// TEST_CASES: MAILMOD-T-119
package ingress

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// This unit regression exercises the original p.mx read chain with synthetic
// provider responses. It does not qualify a live Mail scope or perform HTTP.
func TestPublicProviderMXZoneTemplateForSubdomain(t *testing.T) {
	type rows []map[string]any
	type change func(map[string]any, *rows, *rows)
	cases := []struct {
		name   string
		domain string
		change change
		want   bool
	}{
		{name: "subdomain_zone_template", domain: "nan.example.net", want: true},
		{name: "apex_zone_template", domain: "example.net", want: true},
		// Cloudflare's zone object now carries this field (seen on nans 2026-12-05).
		{name: "zone_with_vanity_name_server_ips", domain: "nan.example.net", want: true, change: func(zone map[string]any, _, _ *rows) {
			zone["vanity_name_servers_ips"] = map[string]any{}
		}},
		{name: "template_wrong_zone", domain: "nan.example.net", change: func(_ map[string]any, expected, _ *rows) {
			(*expected)[0]["name"] = "other.example.net"
		}},
		{name: "target_outside_zone", domain: "nan.other.net"},
		{name: "actual_wrong_domain", domain: "nan.example.net", change: func(_ map[string]any, _, actual *rows) {
			(*actual)[0]["name"] = "other.example.net"
		}},
		{name: "actual_wrong_host", domain: "nan.example.net", change: func(_ map[string]any, _, actual *rows) {
			(*actual)[0]["content"] = "different.mx.example.net."
		}},
		{name: "actual_wrong_preference", domain: "nan.example.net", change: func(_ map[string]any, _, actual *rows) {
			(*actual)[0]["priority"] = 89
		}},
		{name: "actual_missing_MX", domain: "nan.example.net", change: func(_ map[string]any, _, actual *rows) {
			*actual = (*actual)[:2]
		}},
		{name: "actual_extra_MX", domain: "nan.example.net", change: func(_ map[string]any, _, actual *rows) {
			*actual = append(*actual, map[string]any{"id": strings.Repeat("4", 32), "name": "nan.example.net",
				"type": "MX", "content": "extra.mx.example.net.", "priority": 20, "ttl": 1, "proxied": false})
		}},
		{name: "duplicate_expected_host", domain: "nan.example.net", change: func(_ map[string]any, expected, _ *rows) {
			*expected = append(*expected, map[string]any{"name": "example.net", "type": "MX",
				"content": "route1.mx.cloudflare.net.", "priority": 88, "ttl": 1})
		}},
		{name: "duplicate_actual_host", domain: "nan.example.net", change: func(_ map[string]any, _, actual *rows) {
			*actual = append(*actual, map[string]any{"id": strings.Repeat("4", 32), "name": "nan.example.net",
				"type": "MX", "content": "route1.mx.cloudflare.net.", "priority": 88, "ttl": 1, "proxied": false})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := publicRuntimeFixture()
			source.Domains = []string{tc.domain}
			zoneID := source.Cloudflare.ZoneID
			zone := map[string]any{"id": zoneID, "name": "example.net", "status": "active", "type": "full", "paused": false}
			expected, actual := rows{}, rows{}
			hosts := []string{"route1.mx.cloudflare.net.", "route2.mx.cloudflare.net.", "route3.mx.cloudflare.net."}
			preferences := []int{88, 85, 41}
			ids := []string{strings.Repeat("1", 32), strings.Repeat("2", 32), strings.Repeat("3", 32)}
			for i, host := range hosts {
				expected = append(expected, map[string]any{"name": "example.net", "type": "MX", "content": host, "priority": preferences[i], "ttl": 1})
				actual = append(actual, map[string]any{"id": ids[i], "name": tc.domain, "type": "MX",
					"content": host, "priority": preferences[i], "ttl": 1, "proxied": false})
			}
			if tc.change != nil {
				tc.change(zone, &expected, &actual)
			}
			reads := []string{}
			provider := &publicProvider{http: &http.Client{Timeout: publicProviderReadTimeout,
				Transport: publicTestRoundTrip(func(req *http.Request) (*http.Response, error) {
					if req.Method != http.MethodGet || req.URL.Scheme != "https" || req.URL.Host != "api.cloudflare.com" ||
						req.Header.Get("Origin") != "" || req.Header.Get("Cookie") != "" {
						t.Fatal("original fixed provider read required")
					}
					deadline, ok := req.Context().Deadline()
					if !ok || time.Until(deadline) > publicProviderReadTimeout {
						t.Fatal("original provider request deadline required")
					}
					path := strings.TrimPrefix(req.URL.Path, "/client/v4/")
					reads = append(reads, path)
					token := source.Credentials.Observation
					var result any
					envelope := map[string]any{"success": true}
					switch path {
					case "zones/" + zoneID:
						if req.URL.RawQuery != "" {
							t.Fatal("zone read must have no query")
						}
						result = zone
					case "zones/" + zoneID + "/email/routing/dns":
						if req.URL.RawQuery != "" {
							t.Fatal("zone DNS template must retain the supported no-query read")
						}
						token = source.Credentials.Routing
						result = expected
					case "zones/" + zoneID + "/dns_records":
						query := req.URL.Query()
						if len(query) != 4 || query.Get("type") != "MX" || query.Get("name") != tc.domain ||
							query.Get("per_page") != "50" || query.Get("page") != "1" {
							t.Fatal("actual MX list must remain bound to the target Mail domain and original page")
						}
						for _, values := range query {
							if len(values) != 1 {
								t.Fatal("duplicate query key")
							}
						}
						result = actual
						envelope["result_info"] = map[string]any{"page": 1, "per_page": 50, "count": len(actual), "total_count": len(actual), "total_pages": 1}
					default:
						t.Fatal("unexpected provider operation")
					}
					if req.Header.Get("Authorization") != "Bearer "+token {
						t.Fatal("observation and routing credential roles must remain separate")
					}
					envelope["result"] = result
					body, err := json.Marshal(envelope)
					if err != nil {
						t.Fatal(err)
					}
					return publicTestResponse(http.StatusOK, "application/json", body), nil
				})}}
			_, observed, err := provider.mx(context.Background(), source, sourceproof.Scope{Address: "alice@" + tc.domain})
			if tc.want {
				if err != nil || len(observed) != 3 || len(reads) != 3 {
					t.Fatalf("zone template and target-domain MX should match: reads=%d rows=%d err=%v", len(reads), len(observed), err)
				}
			} else if err == nil || observed != nil {
				t.Fatal("wrong zone/domain/MX or duplicate/incomplete set must remain unqualified")
			}
		})
	}
}
