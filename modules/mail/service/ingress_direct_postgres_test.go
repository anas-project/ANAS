// TEST_CASES: MAILMOD-T-080
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
	"reflect"
	"testing"
	"time"
)

func directFixtureID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	b[6], b[8] = b[6]&15|64, b[8]&63|128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type forwardFixtureSync struct {
	routes []ingress.Route
	calls  int
	before func()
}

func (f *forwardFixtureSync) Synchronize(_ context.Context, routes []ingress.Route) error {
	f.calls++
	f.routes = append([]ingress.Route(nil), routes...)
	if f.before != nil {
		f.before()
	}
	return ingress.ErrDestinationPending
}

// Actual PostgreSQL and source TLS handlers retain the original route/mode
// checks. The new source gate is established by normal Store E operations with
// named typed component prerequisites, not by SQL-seeding activated state.
func TestPostgreSQLDirectVPSRouteCoordinator(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Minute)
	defer cancel()
	db := directPGFreshDatabase(t, ctx)
	data := store.Store{DB: db}
	direct := newDirectPGSource(t, data, "direct.example.com", "cloud-relay", "")
	worker := newDirectPGSource(t, data, "worker.example.com", "worker-r2", "")
	forwarded := newDirectPGSource(t, data, "forward.example.com", "cloud-relay", "in.example.com")
	if direct.entry.spec.ID == forwarded.entry.spec.ID || direct.entry.spec.Generation == forwarded.entry.spec.Generation || direct.entry.spec.Origin == forwarded.entry.spec.Origin || direct.entry.spec.Reservation().IdentityFingerprint == forwarded.entry.spec.Reservation().IdentityFingerprint {
		t.Fatal("direct and forward reused a reserved source identity")
	}
	f := newDirectPGFixture(t, ctx, db, direct, worker, forwarded)
	// A normal deployed configuration permits one active source per domain.
	// Each mode therefore has its own primary/alias tuple; no direct identity is
	// mutated into forward, and no overlapping active source is manufactured.
	type measuredTarget struct {
		ready  map[string]string
		routes []ingress.Route
	}
	targets := map[string]measuredTarget{}
	for _, source := range []*directPGSource{direct, worker, forwarded} {
		owner, box, version := directFixtureID(t), directFixtureID(t), directFixtureID(t)
		primary, alias := "main-"+box+"@"+source.domain, "alias-"+box+"@"+source.domain
		resource := identity.MailboxResource{ID: box, OwnerAnchor: owner, Kind: "primary", DefaultAddress: primary, State: "active", Version: version, OperationID: version, OperationState: "complete", Addresses: []identity.AddressResource{
			{Address: primary, Kind: "primary", State: "active", Version: version, OperationID: version, OperationState: "complete"},
			{Address: alias, Kind: "alias", State: "active", Version: version, OperationID: version, OperationState: "complete"},
		}}
		projection, e := data.StageMailbox(ctx, resource, "")
		if e != nil || projection.Applied {
			t.Fatal("target must only be staged before actual route synchronization", e)
		}
		targets[source.entry.spec.ID] = measuredTarget{map[string]string{box: projection.Revision}, []ingress.Route{{Address: primary, MailboxID: box, OwnerAnchor: owner, ClaimVersion: version}, {Address: alias, MailboxID: box, OwnerAnchor: owner, ClaimVersion: version}}}
	}
	for _, s := range []*directPGSource{direct, worker} {
		t.Run(s.entry.spec.Provider, func(t *testing.T) {
			parentT := f.t
			f.t = t
			defer func() { f.t = parentT }()
			ready, want := targets[s.entry.spec.ID].ready, targets[s.entry.spec.ID].routes
			var err error
			f.refreshAll()
			runtime := f.runtime(s)
			if s.entry.spec.Provider == "cloud-relay" {
				before, posts := s.read(t, ctx), s.routePosts.Load()
				s.wrongMode.Store(true)
				if err = runtime.Synchronize(ctx, ready); !errors.Is(err, ingress.ErrIdentity) {
					t.Fatal("forward source accepted as direct", err)
				}
				s.assertUnchanged(t, ctx, before, posts)
				s.wrongMode.Store(false)
			}
			err = runtime.Synchronize(ctx, ready)
			if s.entry.spec.Provider == "worker-r2" {
				if err == nil {
					t.Fatal("worker source without public routing reported success")
				}
				summary, e := data.IngressSummary(ctx, s.entry.spec.ID, s.entry.spec.Generation)
				if e != nil || summary.RouteError != "cloudflare-not-configured" {
					t.Fatal("missing worker routing not reported", e)
				}
				s.assertRoutes(t, ctx, want)
				return
			}
			if err != nil {
				t.Fatal("VPS direct source route reconciliation failed", err)
			}
			s.assertRoutes(t, ctx, want)
			before, posts := s.read(t, ctx), s.routePosts.Load()
			if err = data.CloudflareRuleFailure(ctx, s.entry.spec.ID, s.entry.spec.Generation, "cloudflare-not-configured"); err != nil {
				t.Fatal(err)
			}
			if err = runtime.Synchronize(ctx, ready); err != nil {
				t.Fatal("VPS route retry failed", err)
			}
			summary, e := data.IngressSummary(ctx, s.entry.spec.ID, s.entry.spec.Generation)
			if e != nil || summary.RouteError != "" {
				t.Fatal("stale Cloudflare error not cleared", e)
			}
			s.assertUnchanged(t, ctx, before, posts)
			s.assertRoutes(t, ctx, want)

			// Forward has its own complete identity/reservation and correct E
			// prerequisite. The direct source is never reinterpreted in place.
			forward := &forwardFixtureSync{}
			forwarded.entry.forward = forward
			f.refreshAll()
			forwardRuntime := f.runtime(forwarded)
			forwardReady, forwardWant := targets[forwarded.entry.spec.ID].ready, targets[forwarded.entry.spec.ID].routes
			if err = forwardRuntime.Synchronize(ctx, forwardReady); !errors.Is(err, ingress.ErrDestinationPending) || forward.calls != 1 || len(forward.routes) != 2 {
				t.Fatal("forward synchronization bypassed or falsely reported ready", err)
			}
			if fp, _, e := store.IngressRoutesFingerprint(forward.routes); e != nil {
				t.Fatal(e)
			} else if expected, _, e := store.IngressRoutesFingerprint(forwardWant); e != nil || fp != expected {
				t.Fatal("forward routes changed exact main/alias identity", e)
			}
			forwarded.assertRoutes(t, ctx, forwardWant)
			prior, priorPosts := forwarded.read(t, ctx), forwarded.routePosts.Load()
			forwarded.wrongMode.Store(true)
			if err = forwardRuntime.Synchronize(ctx, forwardReady); !errors.Is(err, ingress.ErrIdentity) || forward.calls != 1 {
				t.Fatal("direct relay accepted as forward", err)
			}
			forwarded.assertUnchanged(t, ctx, prior, priorPosts)
			forwarded.wrongMode.Store(false)
		})
	}
}

// The actual route handlers and PostgreSQL remain real. A distinct confirmed
// administrator canary mailbox supplies the E component prerequisites, so the
// measured mailbox is still first applied/confirmed by this coordinator.
func TestPostgreSQLLocalReadinessWaitsForAllSources(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Minute)
	defer cancel()
	db := directPGFreshDatabase(t, ctx)
	data := store.Store{DB: db}
	sources := []*directPGSource{
		newDirectPGSource(t, data, "one-ready.example.com", "cloud-relay", "delivery-ready.example.com"),
		newDirectPGSource(t, data, "two-ready.example.com", "cloud-relay", ""),
		newDirectPGSource(t, data, "one-unavailable.example.com", "cloud-relay", "delivery-unavailable.example.com"),
		newDirectPGSource(t, data, "two-unavailable.example.com", "cloud-relay", ""),
	}
	f := newDirectPGFixture(t, ctx, db, sources...)
	for index, unavailable := range []bool{false, true} {
		t.Run(fmt.Sprintf("source-unavailable-%t", unavailable), func(t *testing.T) {
			parentT := f.t
			f.t = t
			defer func() { f.t = parentT }()
			pair := sources[index*2 : index*2+2]
			owner, box, version := directFixtureID(t), directFixtureID(t), directFixtureID(t)
			primary, alias := "main-"+box+"@"+pair[0].domain, "alias-"+box+"@"+pair[1].domain
			resource := identity.MailboxResource{ID: box, OwnerAnchor: owner, Kind: "primary", DefaultAddress: primary, State: "active", Version: version, OperationID: version, OperationState: "complete", Addresses: []identity.AddressResource{
				{Address: primary, Kind: "primary", State: "active", Version: version, OperationID: version, OperationState: "complete"},
				{Address: alias, Kind: "alias", State: "active", Version: version, OperationID: version, OperationState: "complete"},
			}}
			backend := &syncDMS{}
			forward := &forwardFixtureSync{}
			pair[0].entry.forward = forward
			runtime := f.runtime(pair...)
			f.refreshAll()
			pair[1].unavailable.Store(unavailable)
			forward.before = func() {
				if !backend.receipt.Applied {
					t.Fatal("public coordination preceded DMS confirmation")
				}
				for i, s := range pair {
					s.assertRoutes(t, ctx, []ingress.Route{{Address: []string{primary, alias}[i], MailboxID: box, OwnerAnchor: owner, ClaimVersion: version}})
				}
				actual, e := data.MailboxProjection(ctx, box)
				if e != nil || actual.Applied {
					t.Fatal("public pending reached after premature local projection confirmation", e)
				}
			}
			coordinator := mailCoordinator{store: data, directory: &syncDirectory{resource: resource}, dms: backend, sources: runtime}
			err := coordinator.reconcileMailbox(ctx, identity.MailboxReference{ID: box, OwnerAnchor: owner})
			projection, e := data.MailboxProjection(ctx, box)
			if e != nil {
				t.Fatal(e)
			}
			if unavailable {
				if err == nil || projection.Applied || forward.calls != 0 {
					t.Fatal("unavailable source granted readiness", err)
				}
				return
			}
			if !errors.Is(err, ingress.ErrDestinationPending) || !projection.Applied || projection.Mailbox.State != "active" || forward.calls != 1 {
				t.Fatal("verified local mailbox not available while public verification pending", err)
			}
			if !reflect.DeepEqual(forward.routes, []ingress.Route{{Address: primary, MailboxID: box, OwnerAnchor: owner, ClaimVersion: version}}) {
				t.Fatal("forwarding changed the exact selected primary route")
			}
			_, cookie, e := data.AdmitSession(ctx, store.VerifiedLogin{OwnerAnchor: owner, Issuer: fixtureIssuer, SID: "multisource-" + owner, AuthenticatedAt: time.Now().Add(-time.Minute), Expires: time.Now().Add(time.Hour)})
			if e != nil {
				t.Fatal(e)
			}
			grant, e := data.MailboxForSession(ctx, cookie, box)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = data.IssueCredentials(ctx, grant); e != nil {
				t.Fatal(e)
			}
		})
	}
}
