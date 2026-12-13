// TEST_CASES: MAILMOD-T-119
package ingress

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/cloudflare"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"golang.org/x/net/dns/dnsmessage"
)

func publicScopeFixture(source RuntimeSource, path string) sourceproof.Scope {
	scope := sourceproof.Scope{SourceID: source.ID, Generation: source.Generation, Provider: source.Provider, Path: path, Address: "alice@example.net",
		MailboxID: "44444444-4444-4444-8444-444444444444", OwnerAnchor: "55555555-5555-4555-8555-555555555555", ClaimVersion: "66666666-6666-4666-8666-666666666666"}
	scope.BindingID = (store.IngressBinding{SourceID: scope.SourceID, Generation: scope.Generation, Address: scope.Address, MailboxID: scope.MailboxID, OwnerAnchor: scope.OwnerAnchor, ClaimVersion: scope.ClaimVersion}).Key()
	if path != sourceproof.PathSelfManagedRelay {
		scope.RuleID = strings.Repeat("f", 32)
	}
	if path == sourceproof.PathCloudflareForward {
		scope.DestinationID = strings.Repeat("a", 32)
	}
	return scope
}
func publicWorkerVersionFixture(source RuntimeSource, version string) map[string]any {
	module := func(name, body string) map[string]string {
		return map[string]string{"name": name, "content_type": "application/javascript+module", "content_base64": base64.StdEncoding.EncodeToString([]byte(body))}
	}
	domains, _ := json.Marshal(source.Domains)
	bindings := []map[string]string{
		{"name": "MAIL", "type": "r2_bucket", "bucket_name": source.PublicIngress.Bucket},
		{"name": "SOURCE_ID", "type": "plain_text", "text": source.ID}, {"name": "GENERATION", "type": "plain_text", "text": source.Generation},
		{"name": "DOMAINS", "type": "plain_text", "text": string(domains)}, {"name": "CAPACITY_BYTES", "type": "plain_text", "text": "1073741824"},
		{"name": "DELIVERED_DAYS", "type": "plain_text", "text": "7"}, {"name": "READER_TOKEN", "type": "secret_text"}, {"name": "CONTROL_TOKEN", "type": "secret_text"},
	}
	return map[string]any{"id": version, "main_module": "worker.mjs", "compatibility_date": "2026-07-01",
		"modules": []map[string]string{module("worker.mjs", cloudflare.WorkerSource()), module("notification.mjs", cloudflare.NotificationSource())}, "bindings": bindings}
}
func publicObserverFixture(t *testing.T, path, mode string) (*PublicIngressObserver, sourceproof.Scope, *atomic.Int32) {
	t.Helper()
	source := publicRuntimeFixture()
	source.Domains = []string{"example.net"}
	source.Origin = "https://source.example.net"
	if path != sourceproof.PathWorker {
		source.Provider = "cloud-relay"
		source.Cloudflare = nil
		source.PublicIngress = &PublicIngressSpec{SMTPHost: "mx.example.net"}
		if path == sourceproof.PathCloudflareForward {
			source.CloudflareForward = &CloudflareForwardSpec{AccountID: strings.Repeat("d", 32), ZoneID: strings.Repeat("c", 32), Domain: "forward.example.net"}
			source.Credentials.Destination = strings.Repeat("v", 32)
		} else {
			source.Credentials.Routing = ""
			source.Credentials.Observation = ""
		}
	}
	scope := publicScopeFixture(source, path)
	o, err := NewPublicIngressObserver(source, "")
	if err != nil {
		t.Fatal("actual constructor", err)
	}
	o.dns.close()
	o.provider.close()
	o.dns = publicMockDNS(t, func(host string, kind dnsmessage.Type, m *dnsmessage.Message) {
		if mode == "private-address" && kind == dnsmessage.TypeA {
			m.Answers[0].Body = &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}
		}
		if mode == "wrong-forward-peer" && host == "forward.example.net" && kind == dnsmessage.TypeMX {
			m.Answers[0].Body = &dnsmessage.MXResource{Pref: 10, MX: dnsName(t, "other.example.net")}
		}
	})
	count := &atomic.Int32{}
	if path == sourceproof.PathSelfManagedRelay {
		o.provider = nil
		t.Cleanup(o.Close)
		return o, scope, count
	}
	zone := strings.Repeat("c", 32)
	account := strings.Repeat("d", 32)
	worker := strings.Repeat("e", 32)
	version := "88888888-8888-4888-8888-888888888888"
	now := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano)
	rule := CloudflareRule{ID: scope.RuleID, Name: publicRuleName(scope), Enabled: true, Priority: 0, Source: "api",
		Matchers: []CloudflareMatcher{{Type: "literal", Field: "to", Value: scope.Address}}}
	target := "anas-source"
	action := "worker"
	if path == sourceproof.PathCloudflareForward {
		action = "forward"
		target, err = ForwardTarget(source.ID, source.Generation, sourcePublicRoute(scope), source.CloudflareForward.Domain)
		if err != nil {
			t.Fatal(err)
		}
	}
	rule.Actions = []CloudflareAction{{Type: action, Value: []string{target}}}
	o.provider = &publicProvider{http: &http.Client{Transport: publicTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		count.Add(1)
		if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "api.cloudflare.com" || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
			t.Error("public observer performed a non-fixed read")
			return nil, ErrPublicObservation
		}
		path := strings.TrimPrefix(r.URL.Path, "/client/v4/")
		token := source.Credentials.Observation
		if strings.Contains(path, "/email/routing/rules") || strings.HasSuffix(path, "/email/routing/dns") {
			token = source.Credentials.Routing
		}
		if strings.Contains(path, "/email/routing/addresses/") {
			token = source.Credentials.Destination
		}
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("source credential roles mixed")
			return nil, ErrPublicObservation
		}
		if mode == "forbidden" && strings.Contains(path, "/versions/") {
			return publicTestResponse(403, "application/json", []byte("{}")), nil
		}
		var result any
		var info any
		switch path {
		case "zones/" + zone:
			result = map[string]any{"id": zone, "name": "example.net", "type": "full", "status": "active", "paused": false}
		case "zones/" + zone + "/email/routing/dns":
			host := "mx.example.net"
			if mode == "provider-mx-conflict" {
				host = "other.example.net"
			}
			result = []any{map[string]any{"name": "example.net", "type": "MX", "content": host, "priority": 10, "ttl": 60}}
		case "zones/" + zone + "/dns_records":
			host := "mx.example.net"
			if mode == "provider-mx-conflict" {
				host = "other.example.net"
			}
			result = []any{map[string]any{"id": strings.Repeat("b", 32), "name": "example.net", "type": "MX", "content": host, "priority": 10, "ttl": 60, "proxied": false}}
			info = map[string]any{"page": 1, "per_page": 50, "count": 1, "total_count": 1, "total_pages": 1}
		case "zones/" + zone + "/email/routing/rules":
			rows := []CloudflareRule{rule}
			if mode == "duplicate-rule" {
				rows = append(rows, rule)
			}
			if mode == "conflicting-rule" {
				other := rule
				other.ID = strings.Repeat("1", 32)
				rows = append(rows, other)
			}
			result = rows
			info = map[string]any{"page": 1, "per_page": 50, "count": len(rows), "total_count": len(rows), "total_pages": 1}
			if mode == "incomplete-page" {
				info.(map[string]any)["total_pages"] = 2
			}
		case "zones/" + zone + "/email/routing/rules/" + scope.RuleID:
			copy := rule
			if mode == "rule-drift" {
				copy.Enabled = false
			}
			result = copy
		case "accounts/" + account + "/email/routing/addresses/" + scope.DestinationID:
			email := target
			if mode == "destination-drift" {
				email = "other@forward.example.net"
			}
			result = map[string]any{"id": scope.DestinationID, "email": email, "verified": now, "status": "verified"}
			if mode == "destination-unverified" {
				result.(map[string]any)["verified"] = nil
				result.(map[string]any)["status"] = "unverified"
			}
		case "accounts/" + account + "/workers/workers/" + worker:
			result = map[string]any{"id": worker, "name": "anas-source"}
		case "accounts/" + account + "/workers/scripts/anas-source/deployments":
			result = map[string]any{"deployments": []any{map[string]any{"id": "99999999-9999-4999-8999-999999999999", "created_on": now, "versions": []any{map[string]any{"version_id": version, "percentage": 100}}}}}
			info = map[string]any{"total_count": 1, "total_pages": 1}
			if mode == "split-deployment" {
				result.(map[string]any)["deployments"].([]any)[0].(map[string]any)["versions"] = []any{map[string]any{"version_id": version, "percentage": 50}, map[string]any{"version_id": scope.ClaimVersion, "percentage": 50}}
			}
		case "accounts/" + account + "/workers/workers/" + worker + "/versions/" + version:
			body := publicWorkerVersionFixture(source, version)
			result = body
			switch mode {
			case "worker-code":
				body["modules"].([]map[string]string)[0]["content_base64"] = base64.StdEncoding.EncodeToString([]byte("export default {};"))
			case "wrong-bucket":
				body["bindings"].([]map[string]string)[0]["bucket_name"] = "different-bucket"
			case "wrong-source":
				body["bindings"].([]map[string]string)[1]["text"] = scope.Generation
			case "secret-value-exposed":
				body["bindings"].([]map[string]string)[6]["text"] = "unexpected-private-value"
			case "unknown-artifact-field":
				body["enabled"] = true
			}
		default:
			t.Error("unexpected provider request")
			return nil, ErrPublicObservation
		}
		envelope := map[string]any{"success": true, "result": result, "errors": []any{}, "messages": []any{}}
		if info != nil {
			envelope["result_info"] = info
		}
		raw, _ := json.Marshal(envelope)
		return publicTestResponse(200, "application/json", raw), nil
	})}}
	t.Cleanup(o.Close)
	return o, scope, count
}
func TestPublicIngressActualReadChainControlled(t *testing.T) {
	for _, path := range []string{sourceproof.PathWorker, sourceproof.PathCloudflareForward, sourceproof.PathSelfManagedRelay} {
		t.Run(path, func(t *testing.T) {
			o, scope, count := publicObserverFixture(t, path, "")
			pre, err := o.ObservePublicIngress(t.Context(), scope, nil)
			if err != nil || pre.Peer.Validate() != nil || !pre.DNS.Fact.FreshAt(time.Now().UTC()) || pre.Scope != scope {
				t.Fatal("complete controlled read chain rejected")
			}
			post, err := o.ObservePublicIngress(t.Context(), scope, &pre.Peer)
			if err != nil || post.Peer != pre.Peer {
				t.Fatal("exact same peer rejected")
			}
			raw, _ := json.Marshal(post)
			if string(raw) != "{}" {
				t.Fatal("private observation escaped JSON")
			}
			if path == sourceproof.PathSelfManagedRelay {
				if count.Load() != 0 || post.ProviderDNS.State != "not-applicable" {
					t.Fatal("self-managed path invented provider requirement")
				}
			} else if count.Load() == 0 {
				t.Fatal("provider observation skipped")
			}
			if path == sourceproof.PathWorker && (post.Artifact.VersionID == "" || post.Artifact.WorkerName != post.Rule.Target || post.Artifact.WorkerID == post.Rule.Target) {
				t.Fatal("artifact identity missing")
			}
			if path == sourceproof.PathCloudflareForward && (post.ForwardPeer == nil || post.ForwardPeer.Host != "mx.example.net" || post.Destination.Address == scope.Address) {
				t.Fatal("forward source identity not independently observed")
			}
		})
	}
}
func TestPublicIngressUnknownAndDriftNeverPositive(t *testing.T) {
	for _, mode := range []string{"forbidden", "provider-mx-conflict", "duplicate-rule", "conflicting-rule", "incomplete-page", "rule-drift", "split-deployment", "worker-code", "wrong-bucket", "wrong-source", "secret-value-exposed", "unknown-artifact-field", "private-address"} {
		t.Run(mode, func(t *testing.T) {
			o, scope, _ := publicObserverFixture(t, sourceproof.PathWorker, mode)
			result, err := o.ObservePublicIngress(t.Context(), scope, nil)
			if err == nil || !result.ExpiresAt.IsZero() {
				t.Fatal("partial/unknown public facts became positive")
			}
			if mode == "forbidden" && (result.Artifact.Fact.State != "forbidden" || result.Artifact.Fact.Reason != "provider-forbidden") {
				t.Fatal("403 did not preserve safe layer state")
			}
			if strings.Contains(err.Error(), "unexpected-private-value") {
				t.Fatal("provider detail leaked")
			}
		})
	}
	for _, mode := range []string{"destination-drift", "destination-unverified", "wrong-forward-peer"} {
		t.Run(mode, func(t *testing.T) {
			o, scope, _ := publicObserverFixture(t, sourceproof.PathCloudflareForward, mode)
			if _, err := o.ObservePublicIngress(t.Context(), scope, nil); err == nil {
				t.Fatal("unverified forwarding path accepted")
			}
		})
	}
	t.Run("post-peer-is-fixed", func(t *testing.T) {
		o, scope, _ := publicObserverFixture(t, sourceproof.PathSelfManagedRelay, "")
		pre, err := o.ObservePublicIngress(t.Context(), scope, nil)
		if err != nil {
			t.Fatal(err)
		}
		o.dns = publicMockDNS(t, func(_ string, kind dnsmessage.Type, m *dnsmessage.Message) {
			if kind == dnsmessage.TypeA {
				m.Answers[0].Body = &dnsmessage.AResource{A: [4]byte{1, 1, 1, 1}}
			}
		})
		post, err := o.ObservePublicIngress(t.Context(), scope, &pre.Peer)
		if err == nil || post.DNS.Fact.Reason != "public-peer-changed" {
			t.Fatal("post observation silently selected replacement IP")
		}
	})
	t.Run("expected-peer-remains-advertised", func(t *testing.T) {
		o, scope, _ := publicObserverFixture(t, sourceproof.PathSelfManagedRelay, "")
		expected := sourceproof.PublicPeer{Host: "mx.example.net", Address: netip.MustParseAddr("2606:4700:4700::1111")}
		post, err := o.ObservePublicIngress(t.Context(), scope, &expected)
		if err != nil || post.Peer != expected {
			t.Fatal("post observation changed still-valid original peer")
		}
	})
	t.Run("scope-and-close", func(t *testing.T) {
		o, scope, calls := publicObserverFixture(t, sourceproof.PathWorker, "")
		wrong := scope
		wrong.BindingID = strings.Repeat("0", 64)
		if _, err := o.ObservePublicIngress(t.Context(), wrong, nil); err == nil || calls.Load() != 0 {
			t.Fatal("foreign scope reached provider")
		}
		o.Close()
		if _, err := o.ObservePublicIngress(t.Context(), scope, nil); err == nil || calls.Load() != 0 {
			t.Fatal("closed observer reused")
		}
	})
}
func TestPublicProviderStrictJSONAndReadOnlyBoundary(t *testing.T) {
	for _, raw := range []string{`{"success":true,"success":false,"result":[]}`, `{"result":{"id":"a","id":"b"},"success":true}`, `{"result":[]}{}`, strings.Repeat("[", 18) + "0" + strings.Repeat("]", 18)} {
		if exactPublicJSON([]byte(raw)) {
			t.Fatal("ambiguous provider JSON accepted")
		}
	}
	roots, err := NewPublicIngressObserver(func() RuntimeSource { s := publicRuntimeFixture(); s.Domains = []string{"example.net"}; return s }(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer roots.Close()
	if roots.provider.transport.Proxy != nil || roots.provider.transport.TLSClientConfig.InsecureSkipVerify || roots.provider.transport.TLSClientConfig.ServerName != "api.cloudflare.com" || roots.provider.http.Timeout != 30*time.Second {
		t.Fatal("fixed provider trust configuration changed")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = roots.provider.transport.DialContext(ctx, "tcp", "foreign.example.net:443"); err == nil {
		t.Fatal("arbitrary provider host dialed")
	}
	for _, server := range roots.dns.servers {
		if _, err = server.transport.DialContext(ctx, "tcp", "127.0.0.1:443"); err == nil {
			t.Fatal("arbitrary DNS host dialed")
		}
	}
	var requests atomic.Int32
	p := &publicProvider{http: &http.Client{Transport: publicTestRoundTrip(func(r *http.Request) (*http.Response, error) {
		requests.Add(1)
		if r.Method != "GET" {
			t.Error("provider write")
		}
		return publicTestResponse(302, "application/json", []byte("{}")), nil
	})}}
	if _, err = p.get(t.Context(), "zones/"+strings.Repeat("a", 32), strings.Repeat("t", 32), 100); err == nil || requests.Load() != 1 {
		t.Fatal("redirect accepted")
	}
	// Every private output remains an actual value projection; no public JSON
	// pass/blob supplied by a browser can instantiate these DTO fields.
	raw, _ := json.Marshal(sourceproof.PublicObservation{Scope: sourceproof.Scope{Address: "private"}, Peer: sourceproof.PublicPeer{Host: "private"}})
	if !reflect.DeepEqual(raw, []byte("{}")) {
		t.Fatal("private field exported")
	}
}

func TestPublicObservationFailureNamesLayers(t *testing.T) {
	now := time.Now().UTC()
	r := sourceproof.PublicObservation{}
	r.DNS.Fact = sourceproof.Fact{State: "observed", CheckedAt: now, ExpiresAt: now.Add(time.Minute)}
	r.ProviderDNS = sourceproof.Fact{State: "unavailable", Reason: "provider-timeout"}
	r.Destination.Fact = sourceproof.Fact{State: "not-applicable"}
	e := publicObservationFailure(r, now, context.DeadlineExceeded)
	if !errors.Is(e, ErrPublicObservation) {
		t.Fatal("not an observation error")
	}
	for _, want := range []string{"dns=observed", "provider-mx=unavailable/provider-timeout", "rule=missing", "deadline="} {
		if !strings.Contains(e.Error(), want) {
			t.Fatalf("%q missing %q", e, want)
		}
	}
	if strings.Contains(e.Error(), "destination") {
		t.Fatalf("not-applicable layer logged: %q", e)
	}
}
