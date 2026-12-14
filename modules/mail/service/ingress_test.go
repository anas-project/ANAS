// TEST_CASES: MAILMOD-T-009
package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"github.com/anas-project/ANAS/modules/mail/cloudflare"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

func TestIngressRefusesUnreservedCloudCapacityBeforePreparingRuntime(t *testing.T) {
	cfg := loginConfig{Sources: []ingress.RuntimeSource{{SourceSpec: ingress.SourceSpec{CapacityBytes: 2 << 30}}}, IngressCapacityBytes: 1 << 30}
	if _, e := prepareIngress(cfg, store.Store{}, nil); e == nil || e.Error() != "mail source total capacity invalid" {
		t.Fatal("source budget validation did not precede native or filesystem work", e)
	}
}

// Readiness is an explicit, read-only observation. It is not authority for the
// ordinary coordinator to prepare a replacement or withdraw an old entrance.
func TestIngressCutoverChecksReplacementBeforeOldSource(t *testing.T) {
	for _, mode := range []string{"offline", "direct-offline", "wrong-capacity", "missing-notification"} {
		t.Run(mode, func(t *testing.T) {
			f := normalFixture(t, "draining", "active")
			old, next := f.sources[0], f.sources[1]
			// This is the existing durable staged policy, not a policy derived
			// from the read-only status response below.
			f.model.allowed[next.id] = false
			f.model.policies[next.id] = "staged"
			if mode == "direct-offline" {
				f.model.projections[0].resource.State = "disabled"
			}
			if mode == "wrong-capacity" {
				f.model.projections[0].resource.State = "pending"
				f.model.projections[0].applied = false
			}
			oldBefore, err := old.client.ReadRoutes(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			nextBefore, err := next.client.ReadRoutes(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			providerBefore, err := json.Marshal(f.model.forwards)
			if err != nil {
				t.Fatal(err)
			}
			spec := f.runtime.entries[next.id].spec
			spec.Notifications = true
			if mode == "direct-offline" {
				spec.Provider, spec.Cloudflare, spec.CloudflareForward = "cloud-relay", nil, nil
			}
			var reads, mutations atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/status" || r.URL.RawQuery != "" {
					mutations.Add(1)
					http.Error(w, "unexpected readiness operation", http.StatusBadRequest)
					return
				}
				reads.Add(1)
				if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				if mode == "offline" || mode == "direct-offline" {
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				status := ingress.SourceStatus{Schema: "anas.mail-source/v1", SourceID: spec.ID, Generation: spec.Generation, CapacityBytes: spec.CapacityBytes, UsedBytes: 4096, DeliveredDays: spec.DeliveredDays, AccountQuota: "unknown", Notifications: "configured"}
				if spec.CloudflareForward != nil {
					status.ForwardDomain = spec.CloudflareForward.Domain
				}
				if mode == "wrong-capacity" {
					status.CapacityBytes++
				}
				if mode == "missing-notification" {
					status.Notifications = "configuration-error"
				}
				if e := json.NewEncoder(w).Encode(status); e != nil {
					t.Error(e)
				}
			}))
			defer srv.Close()
			spec.Origin = srv.URL
			ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
			client, err := ingress.NewSourceClient(ingress.SourceConfig{ID: spec.ID, Generation: spec.Generation, Origin: srv.URL, Domains: spec.Domains, Token: strings.Repeat("a", 64), ControlToken: strings.Repeat("b", 64), AdditionalCA: ca})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			err = client.CheckReady(t.Context(), spec)
			want := ingress.ErrConfiguration
			if mode == "offline" || mode == "direct-offline" {
				want = ingress.ErrUnavailable
			}
			wantReads := int32(1)
			if mode == "offline" || mode == "direct-offline" { // 503 reads are resent
				wantReads = cloudflare.RetryGETAttempts
			}
			if !errors.Is(err, want) || reads.Load() != wantReads || mutations.Load() != 0 {
				t.Fatal("read-only replacement classification changed", err, reads.Load(), mutations.Load())
			}

			// A normal cycle uses its actual source/TLS bindings and controlled
			// read-only Store, independently of the standalone status client.
			err = f.runtime.Synchronize(t.Context(), nil)
			if !onlyActivationSourcePending(err) || f.runtime.cutoverReady {
				t.Fatal("staged replacement became an inferred cutover", err, f.runtime.cutoverReady)
			}
			oldAfter, err := old.client.ReadRoutes(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			nextAfter, err := next.client.ReadRoutes(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(oldBefore, oldAfter) || !reflect.DeepEqual(nextBefore, nextAfter) {
				t.Fatal("normal mode changed the complete old or target source record")
			}
			providerAfter, err := json.Marshal(f.model.forwards)
			if err != nil || string(providerBefore) != string(providerAfter) {
				t.Fatal("normal cycle changed the exact original provider facts", err)
			}
			old.mu.Lock()
			oldWrites, oldSync, oldPrepare, oldPreflight := old.sourceWrites, old.providerCalls["synchronize"], old.providerCalls["prepare-destinations"], old.providerCalls["preflight"]
			oldDesired := append([][]store.IngressRoute(nil), old.providerDesired...)
			old.mu.Unlock()
			next.mu.Lock()
			nextWrites, nextProviderCalls := next.sourceWrites, len(next.providerCalls)
			next.mu.Unlock()
			if oldWrites != 0 || nextWrites != 0 || nextProviderCalls != 0 || oldPrepare != 0 || oldPreflight != 0 {
				t.Fatal("ordinary cycle prepared a target or changed an entrance", oldWrites, nextWrites, nextProviderCalls, oldPrepare, oldPreflight)
			}
			if oldSync != 1 || !reflect.DeepEqual(oldDesired, [][]store.IngressRoute{{f.routes[0]}}) || f.model.readTx == 0 || f.model.writes != 0 {
				t.Fatal("admitted old receiving maintenance was not observed exactly", oldSync, oldDesired, f.model.readTx, f.model.writes)
			}
			if len(next.ledger.operations) != 0 {
				t.Fatal("staged target acquired an implicit route intent")
			}
			for _, operation := range old.ledger.operations {
				if operation.State != "confirmed" {
					t.Fatal("old exact route required an unauthorized replacement intent", operation.State)
				}
			}
		})
	}
}

func TestIngressDirectVPSReplacementRemainsFailClosed(t *testing.T) {
	for _, nextDirect := range []bool{false, true} {
		direction := "direct-to-worker"
		directIndex := 0
		if nextDirect {
			direction, directIndex = "worker-to-direct", 1
		}
		for _, fault := range []string{"missing-client", "missing-route-binding"} {
			t.Run(direction+"/"+fault, func(t *testing.T) {
				f := normalFixture(t, "draining", "active")
				before := make([]ingress.RouteState, len(f.sources))
				for i, source := range f.sources {
					var err error
					before[i], err = source.client.ReadRoutes(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					entry := f.runtime.entries[source.id]
					entry.spec.CloudflareForward = nil
					entry.forward, entry.public = nil, nil
					if i == directIndex {
						entry.spec.Provider, entry.spec.Cloudflare = "cloud-relay", nil
						if fault == "missing-client" {
							entry.client = nil
						} else {
							entry.routes = nil
						}
					} else {
						entry.spec.Provider = "worker-r2"
						entry.spec.Cloudflare = &ingress.CloudflareRuleSpec{ZoneID: strings.Repeat("4", 32), Worker: "mail-fixture"}
					}
					// These negative fixtures stop at routing-binding validation;
					// no public adapter is constructed or allowed to run.
					f.runtime.entries[source.id] = entry
					scope, err := ingressSwitchSourceSpec(entry.spec)
					if err != nil {
						t.Fatal(err)
					}
					f.model.sources[source.id] = scope
				}
				factsBefore, err := json.Marshal(f.model.forwards)
				if err != nil {
					t.Fatal(err)
				}
				err = f.runtime.Synchronize(t.Context(), nil)
				if err == nil || err.Error() != "mail source routing binding missing" || f.runtime.cutoverReady {
					t.Fatal("missing direct routing binding was not explicitly rejected", nextDirect, fault, err, f.runtime.cutoverReady)
				}
				for i, source := range f.sources {
					after, readErr := source.client.ReadRoutes(t.Context())
					if readErr != nil || !reflect.DeepEqual(before[i], after) {
						t.Fatal("binding rejection changed a source record", i, readErr)
					}
					source.mu.Lock()
					writes, providers := source.sourceWrites, len(source.providerCalls)
					source.mu.Unlock()
					if writes != 0 || providers != 0 || len(source.ledger.operations) != 0 {
						t.Fatal("binding rejection reached a route or provider effect", i, writes, providers)
					}
				}
				factsAfter, err := json.Marshal(f.model.forwards)
				if err != nil || string(factsBefore) != string(factsAfter) || f.model.writes != 0 {
					t.Fatal("binding rejection changed durable/provider facts", err, f.model.writes)
				}
			})
		}
	}
	t.Run("delivery-mode-read-is-not-replacement-readiness", func(t *testing.T) {
		const source = "22222222-2222-4222-8222-222222222222"
		const generation = "33333333-3333-4333-8333-333333333333"
		var reads, mutations atomic.Int32
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/v1/status" || r.URL.RawQuery != "" {
				mutations.Add(1)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			reads.Add(1)
			if r.Header.Get("Authorization") != "Bearer "+strings.Repeat("a", 64) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			// Valid direct delivery identity, deliberately not replacement-ready:
			// capacity/retention/notification differ from the expected spec.
			if err := json.NewEncoder(w).Encode(ingress.SourceStatus{Schema: "anas.mail-source/v1", SourceID: source, Generation: generation, CapacityBytes: 4096, UsedBytes: 1, DeliveredDays: 1, AccountQuota: "unknown", Notifications: "configuration-error"}); err != nil {
				t.Error(err)
			}
		}))
		defer srv.Close()
		ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
		client, err := ingress.NewSourceClient(ingress.SourceConfig{ID: source, Generation: generation, Origin: srv.URL, Domains: []string{"example.test"}, Token: strings.Repeat("a", 64), AdditionalCA: ca})
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		spec := ingress.SourceSpec{ID: source, Generation: generation, Origin: srv.URL, Provider: "cloud-relay", Mode: "active", Domains: []string{"example.test"}, CapacityBytes: 1 << 30, DeliveredDays: 7, Notifications: true}
		if err = client.CheckRelayMode(t.Context(), spec); err != nil || reads.Load() != 1 || mutations.Load() != 0 {
			t.Fatal("delivery-mode identity read became a cutover readiness operation", err, reads.Load(), mutations.Load())
		}
	})
}

func TestForwardPendingOnlyExcludesMixedFailures(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{ingress.ErrDestinationPending, true},
		{ingress.ErrForwardBatchPending, true},
		{errors.Join(ingress.ErrDestinationPending, ingress.ErrForwardBatchPending), true},
		{errors.Join(ingress.ErrDestinationPending, ingress.ErrRuleConflict), false},
		{errors.Join(ingress.ErrDestinationPending, ingress.ErrUnavailable), false},
		{errors.Join(ingress.ErrForwardBatchPending, context.DeadlineExceeded), false},
		{ingress.ErrRuleUnknown, false}, {nil, false},
	} {
		if got := onlyForwardPending(tc.err); got != tc.want {
			t.Fatal("pending classification", tc.err, got)
		}
	}
}
