// TEST_CASES: MAILMOD-T-080
package main

// The two direct PG tests have their own fresh-only fixture. These helpers use
// the normal Store E state machine; they do not seed activated/public flags.
// Core, provider, DNS, public SMTP and native receipts are controlled component
// prerequisites. Only the source TLS/identity/route handlers are actual network
// producers here. None of this file is public, native-host or provider evidence.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/cloudrelay"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type directPGSource struct {
	entry                  ingressEntry
	domain, forwardDomain  string
	wrongMode, unavailable atomic.Bool
	routePosts             atomic.Int64
	baseline               ingress.RouteState
	baselinePosts          int64
}

func newDirectPGSource(t *testing.T, data store.Store, domain, provider, forwardDomain string) *directPGSource {
	t.Helper()
	id, generation := directFixtureID(t), directFixtureID(t)
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	ledger, e := cloudrelay.InitializeRouteLedger(dir, id, generation, []string{domain})
	if e != nil {
		t.Fatal(e)
	}
	originals, e := cloudrelay.InitializeOriginalStore(ledger, 8<<20, 7)
	if e != nil {
		t.Fatal(e)
	}
	readerHash, controlHash := sha256.Sum256([]byte("direct-pg-reader:"+id)), sha256.Sum256([]byte("direct-pg-control:"+id))
	reader, control := hex.EncodeToString(readerHash[:]), hex.EncodeToString(controlHash[:])
	handler, e := cloudrelay.NewSourceHandler(originals, reader, control, nil)
	if e != nil {
		t.Fatal(e)
	}
	out := &directPGSource{domain: domain, forwardDomain: forwardDomain}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/routes" && r.Method == http.MethodPost {
			out.routePosts.Add(1)
		}
		if r.URL.Path == "/v1/status" {
			if r.Header.Get("Authorization") != "Bearer "+reader {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if out.unavailable.Load() {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			actualForward := forwardDomain
			if out.wrongMode.Load() {
				if actualForward == "" {
					actualForward = "mismatched-delivery.example.com"
				} else {
					actualForward = ""
				}
			}
			if forwardDomain != "" || out.wrongMode.Load() {
				_ = json.NewEncoder(w).Encode(ingress.SourceStatus{Schema: "anas.mail-source/v1", SourceID: id, Generation: generation, CapacityBytes: 8 << 20, DeliveredDays: 7, AccountQuota: "unknown", Notifications: "unconfigured", ForwardDomain: actualForward})
				return
			}
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	client, e := ingress.NewSourceClient(ingress.SourceConfig{ID: id, Generation: generation, Origin: server.URL, Token: reader, ControlToken: control, Domains: []string{domain}, AdditionalCA: ca})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(client.Close)
	spec := ingress.SourceSpec{ID: id, Generation: generation, Provider: provider, Mode: "active", Origin: server.URL, Domains: []string{domain}, CapacityBytes: 8 << 20, DeliveredDays: 7}
	if provider == "worker-r2" {
		spec.Cloudflare = &ingress.CloudflareRuleSpec{ZoneID: strings.Repeat("1", 32), Worker: "component-worker"}
	}
	if forwardDomain != "" {
		spec.CloudflareForward = &ingress.CloudflareForwardSpec{AccountID: strings.Repeat("2", 32), ZoneID: strings.Repeat("3", 32), Domain: forwardDomain}
	}
	out.entry = ingressEntry{client: client, spec: spec, routes: &ingress.RouteSync{Ledger: data, Source: client, ID: id, Generation: generation}}
	return out
}

func (s *directPGSource) read(t *testing.T, ctx context.Context) ingress.RouteState {
	t.Helper()
	v, e := s.entry.client.ReadRoutes(ctx)
	if e != nil {
		t.Fatal("actual TLS route read", e)
	}
	return v
}
func (s *directPGSource) assertUnchanged(t *testing.T, ctx context.Context, before ingress.RouteState, posts int64) {
	t.Helper()
	after := s.read(t, ctx)
	if !reflect.DeepEqual(before, after) || s.routePosts.Load() != posts {
		t.Fatal("mode mismatch changed exact source routes or issued a POST")
	}
}
func (s *directPGSource) assertRoutes(t *testing.T, ctx context.Context, want []ingress.Route) {
	t.Helper()
	state := s.read(t, ctx)
	fp, _, e := store.IngressRoutesFingerprint(want)
	if e != nil || state.SourceID != s.baseline.SourceID || state.Generation != s.baseline.Generation || state.Revision != s.baseline.Revision+1 || state.Sequence != s.baseline.Sequence || state.Fingerprint != fp || s.routePosts.Load() != s.baselinePosts+1 || len(state.Bindings) != len(s.baseline.Bindings)+len(want) {
		t.Fatal("direct main/alias routes or exact one-write baseline differ", e)
	}
	history := map[string]ingress.RouteBinding{}
	for _, b := range s.baseline.Bindings {
		if b.ClosedSequence == nil {
			t.Fatal("prerequisite left an open canary")
		}
		history[b.ID] = b
	}
	selected := map[ingress.Route]bool{}
	for _, r := range want {
		if selected[r] {
			t.Fatal("duplicate expected route")
		}
		selected[r] = true
	}
	for _, b := range state.Bindings {
		if b.ClosedSequence != nil {
			old, ok := history[b.ID]
			if !ok || !reflect.DeepEqual(old, b) {
				t.Fatal("closed canary history changed")
			}
			delete(history, b.ID)
			continue
		}
		if !selected[b.Route] {
			t.Fatal("VPS route identity mismatch")
		}
		delete(selected, b.Route)
	}
	if len(history) != 0 || len(selected) != 0 {
		t.Fatal("route identities omitted")
	}
}

type directPGFixture struct {
	t          *testing.T
	ctx        context.Context
	data       store.Store
	resource   identity.MailboxResource
	projection store.Projection
	authority  store.SetupVerificationAuthority
	entries    map[string]ingressEntry
	bindings   map[string]*application.MailVerificationPublicBinding
	sources    []*directPGSource
}

func directPGOperation(t *testing.T) string {
	return "verify-" + strings.ReplaceAll(directFixtureID(t), "-", "")
}

func newDirectPGFixture(t *testing.T, ctx context.Context, db *sql.DB, sources ...*directPGSource) *directPGFixture {
	t.Helper()
	data := store.Store{DB: db}
	owner, box, version := directFixtureID(t), directFixtureID(t), directFixtureID(t)
	address := "administrator-" + box + "@admin.example.com"
	resource := identity.MailboxResource{ID: box, OwnerAnchor: owner, Kind: "primary", DefaultAddress: address, State: "active", Version: version, OperationID: version, OperationState: "complete", Addresses: []identity.AddressResource{{Address: address, Kind: "primary", State: "active", Version: version, OperationID: version, OperationState: "complete"}}}
	f := &directPGFixture{t: t, ctx: ctx, data: data, resource: resource, entries: map[string]ingressEntry{}, bindings: map[string]*application.MailVerificationPublicBinding{}, sources: sources}
	for _, s := range sources {
		for _, domain := range s.entry.spec.Domains {
			if domain == "admin.example.com" {
				t.Fatal("administrator primary must not be a receiving route")
			}
		}
		if _, dup := f.entries[s.entry.spec.ID]; dup {
			t.Fatal("duplicate source identity")
		}
		f.entries[s.entry.spec.ID] = s.entry
	}
	f.configure()
	f.stageResource()
	at := f.now()
	_, cookie, e := data.AdmitSession(ctx, store.VerifiedLogin{OwnerAnchor: owner, Issuer: "https://identity.example.com", SID: box, AuthenticatedAt: at.Add(-time.Minute), Expires: at.Add(time.Hour)})
	if e != nil {
		t.Fatal(e)
	}
	group := directFixtureID(t)
	if e = data.PinAdmissionGroup(ctx, "administrator", group); e != nil {
		t.Fatal(e)
	}
	f.authority = store.SetupVerificationAuthority{Session: cookie, Owner: owner, Group: group}
	for _, s := range sources {
		f.prepareSource(s)
	}
	return f
}
func (f *directPGFixture) prepareSource(s *directPGSource) {
	f.t.Helper()
	id := s.entry.spec.ID
	address := "canary-" + directFixtureID(f.t) + "@" + s.domain
	claim := directFixtureID(f.t)
	f.resource.Addresses = append(f.resource.Addresses, identity.AddressResource{Address: address, Kind: "alias", State: "active", Version: claim, OperationID: claim, OperationState: "complete"})
	f.stageResource()
	f.activate(id, address)
	for i := range f.resource.Addresses {
		if f.resource.Addresses[i].Address == address {
			f.resource.Addresses[i].State = "retained"
		}
	}
	f.stageResource()
	f.refresh(id)
	// This is normal safe withdrawal of a now-retained claim through the real
	// source client. It does not run the measured public synchronizer or mutate
	// provider history. That retained history is kept until normal whole-DB DROP.
	if e := s.entry.routes.Synchronize(f.ctx, []ingress.Route{}, nil); e != nil {
		f.t.Fatal("retained prerequisite canary cleanup", e)
	}
	s.baseline = s.read(f.t, f.ctx)
	s.baselinePosts = s.routePosts.Load()
	if len(s.baseline.Bindings) != 1 || s.baseline.Bindings[0].Address != address || s.baseline.Bindings[0].MailboxID != f.resource.ID || s.baseline.Bindings[0].OwnerAnchor != f.resource.OwnerAnchor || s.baseline.Bindings[0].ClaimVersion != claim || s.baseline.Bindings[0].ClosedSequence == nil || s.baseline.Revision != 2 || s.baselinePosts != 2 {
		f.t.Fatal("exact prerequisite route history did not close")
	}
}
func (f *directPGFixture) refreshAll() {
	for _, s := range f.sources {
		f.refresh(s.entry.spec.ID)
	}
}
func (f *directPGFixture) runtime(sources ...*directPGSource) *ingressRuntime {
	r := &ingressRuntime{store: f.data, entries: map[string]ingressEntry{}}
	for _, s := range sources {
		r.entries[s.entry.spec.ID] = s.entry
	}
	return r
}
func (f *directPGFixture) selectedRoute(address string) ingress.Route {
	for _, a := range f.resource.Addresses {
		if a.Address == address && a.State == "active" && a.OperationState == "complete" {
			return ingress.Route{Address: address, MailboxID: f.resource.ID, OwnerAnchor: f.resource.OwnerAnchor, ClaimVersion: a.Version}
		}
	}
	f.t.Fatal("component canary target absent")
	return ingress.Route{}
}
func (f *directPGFixture) hostBinding() *application.MailVerificationPublicBinding {
	ids, domains := []string{}, []string{"admin.example.com"}
	seen := map[string]bool{"admin.example.com": true}
	for id, e := range f.entries {
		ids = append(ids, id)
		for _, d := range e.spec.Domains {
			if !seen[d] {
				domains = append(domains, d)
				seen[d] = true
			}
		}
	}
	sort.Strings(ids)
	sort.Strings(domains)
	b := &application.MailVerificationPublicBinding{DesiredConfigVersion: "cfgv-" + strings.Repeat("a", 64), DeploymentID: "deploy-20261115-component", MailArtifactID: "deploy-20261115-component", MailVersion: "0.1.0", MailRevision: 1, MailOrigin: "https://mail.example.com", WebmailOrigin: "https://webmail.example.com", Limits: application.MailVerificationLimits{Domains: domains, MaxAdditional: 2, MaxAliases: 10, CapacityBytes: 1 << 30, SendPerMinute: 10}, IngressCapacityBytes: int64(len(ids)) * (8 << 20), Sources: []application.MailVerificationSource{}, Outbound: application.MailVerificationOutbound{Default: "direct", Profiles: []application.MailVerificationOutboundProfile{{ID: "direct", Provider: "direct"}}, Domains: map[string]string{}}}
	for _, id := range ids {
		s := f.entries[id].spec
		b.Sources = append(b.Sources, application.MailVerificationSource{ID: s.ID, Generation: s.Generation, Provider: s.Provider, Mode: s.Mode, Origin: s.Origin, Domains: append([]string{}, s.Domains...), CapacityBytes: s.CapacityBytes, DeliveredDays: s.DeliveredDays, Notifications: s.Notifications})
	}
	return b
}

func (f *directPGFixture) now() time.Time {
	f.t.Helper()
	var at time.Time
	if e := f.data.DB.QueryRowContext(f.ctx, `SELECT clock_timestamp()`).Scan(&at); e != nil {
		f.t.Fatal(e)
	}
	return at.UTC()
}
func (f *directPGFixture) configure() {
	f.t.Helper()
	ids := []string{}
	for id := range f.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	reservations := []store.IngressReservation{}
	specs := []ingress.SourceSpec{}
	descriptions := []store.IngressSwitchSource{}
	for _, id := range ids {
		e := f.entries[id]
		reservations = append(reservations, e.spec.Reservation())
		specs = append(specs, e.spec)
		d, err := ingressSwitchSourceSpec(e.spec)
		if err != nil {
			f.t.Fatal(err)
		}
		descriptions = append(descriptions, d)
	}
	raw, e := json.Marshal(specs)
	if e != nil {
		f.t.Fatal(e)
	}
	parsed, e := ingress.ParseSourceDescriptions(string(raw), f.hostBinding().Limits.Domains)
	if e != nil || !reflect.DeepEqual(parsed, specs) {
		f.t.Fatal("actual source description admission", e)
	}
	if e = ingress.ValidateSourceCapacity(parsed, int64(len(ids))*(8<<20)); e != nil {
		f.t.Fatal(e)
	}
	if err := f.data.ReserveIngressSources(f.ctx, int64(len(ids))*(8<<20), reservations); err != nil {
		f.t.Fatal("real source reservation", err)
	}
	if err := f.data.ConfigureIngressCutoverSources(f.ctx, descriptions); err != nil {
		f.t.Fatal("deployed source description", err)
	}
}
func (f *directPGFixture) readRoutes(id string) ingress.RouteState {
	f.t.Helper()
	out, e := f.entries[id].client.ReadRoutes(f.ctx)
	if e != nil {
		f.t.Fatal("actual source readback", e)
	}
	return out
}
func directPGRouteResult(s ingress.RouteState) store.IngressRouteResult {
	out := store.IngressRouteResult{SourceID: s.SourceID, Generation: s.Generation, OperationID: s.OperationID, Fingerprint: s.Fingerprint, Revision: s.Revision, Sequence: s.Sequence, Bindings: []store.IngressRouteBinding{}}
	for _, b := range s.Bindings {
		out.Bindings = append(out.Bindings, store.IngressRouteBinding{IngressBinding: store.IngressBinding{SourceID: s.SourceID, Generation: s.Generation, Address: b.Address, MailboxID: b.MailboxID, OwnerAnchor: b.OwnerAnchor, ClaimVersion: b.ClaimVersion, FirstSequence: b.FirstSequence}, ClosedSequence: b.ClosedSequence})
	}
	return out
}
func (f *directPGFixture) stageResource() {
	f.t.Helper()
	f.resource.Version = directFixtureID(f.t)
	f.resource.OperationID = f.resource.Version
	p, e := f.data.StageMailbox(f.ctx, f.resource, f.projection.Revision)
	if e != nil {
		f.t.Fatal(e)
	}
	p, e = f.data.ConfirmMailbox(f.ctx, f.resource.ID, p.Revision, p.Fingerprint)
	if e != nil {
		f.t.Fatal(e)
	}
	f.projection = p
}
func (f *directPGFixture) inboundRead(c store.SetupVerificationInboundClaim) store.IngressActivationRead {
	f.t.Helper()
	e := f.entries[c.SourceID]
	start := f.now()
	status, err := e.client.Status(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	statusAt := f.now()
	routeStart := f.now()
	routes := f.readRoutes(c.SourceID)
	routeAt := f.now()
	forward := ""
	if e.spec.CloudflareForward != nil {
		forward = e.spec.CloudflareForward.Domain
	}
	// Native projection completion is an explicit typed component prerequisite,
	// not a DMS/IMAP acceptance claim. The DB projection was really confirmed.
	p, lookupErr := f.data.MailboxProjection(f.ctx, c.Target.MailboxID)
	if lookupErr != nil || !p.Applied || p.Revision != c.Target.ProjectionRevision || p.Fingerprint != c.Input.ProjectionFingerprint || p.Mailbox.ID != f.resource.ID {
		f.t.Fatal("controlled native prerequisite lacks exact confirmed canary projection", lookupErr)
	}
	nativeAt := f.now()
	return store.IngressActivationRead{SourceID: c.SourceID, Generation: c.Generation, CapacityBytes: status.CapacityBytes, UsedBytes: status.UsedBytes, DeliveredDays: status.DeliveredDays, PendingReservations: status.PendingReservations, Notifications: status.Notifications, ForwardDomain: status.ForwardDomain, ExpectedForwardDomain: forward, PressureScan: status.PressureScan, Alert: status.Alert != nil, StatusStarted: start, StatusChecked: statusAt, Routes: directPGRouteResult(routes), RoutesStarted: routeStart, RoutesChecked: routeAt, NativeMailboxID: c.Target.MailboxID, NativeRevision: c.Target.ProjectionRevision, NativeFingerprint: c.Input.ProjectionFingerprint, NativeApplied: true, NativeStarted: nativeAt, NativeChecked: nativeAt}
}
func (f *directPGFixture) activate(id, address string) {
	f.t.Helper()
	entry := f.entries[id]
	saved, e := f.data.SetupDraft(f.ctx, f.authority.Session, f.authority.Owner, f.authority.Group)
	if e != nil {
		f.t.Fatal(e)
	}
	draft := store.SetupDraft{Inbound: entry.spec.Provider, Domain: strings.Split(address, "@")[1], SourceURL: entry.spec.Origin, IngressSecretRef: "secrets.MAIL_INGRESS_SOURCES", Outbound: store.SetupOutbound{Provider: "direct"}, LimitsConfirmed: true, Limits: store.SetupLimits{AdditionalMailboxes: 2, Aliases: 10, MailboxBytes: 1 << 30, MessagesPerMinute: 10, CloudBytes: 8 << 20, DeliveredDays: 7}}
	saved, e = f.data.SaveSetupDraft(f.ctx, f.authority.Session, f.authority.Owner, f.authority.Group, saved.Revision, draft)
	if e != nil {
		f.t.Fatal(e)
	}
	req := store.SetupVerificationRequest{OperationID: directPGOperation(f.t), Revision: saved.Revision, SourceID: id, MailboxID: f.resource.ID, Address: address, Effects: []store.SetupVerificationConsent{{Kind: "inbound-canary", Sender: address, Recipient: address, StimulusMode: store.InboundAutomaticPublic}}}
	v, created, e := f.data.StartSetupVerification(f.ctx, f.authority, req)
	if e != nil || !created {
		f.t.Fatal("E prerequisite Start", e)
	}
	original, e := f.data.ClaimSetupVerification(f.ctx, f.authority, req.OperationID, v.Version)
	if e != nil {
		f.t.Fatal(e)
	}
	at := f.now()
	expiry := at.Add(15 * time.Minute)
	host := application.MailVerificationBindingResult{Schema: "anas.mail-runtime-binding/v1", State: "complete", Reason: "bound", CheckedAt: at, ExpiresAt: &expiry, Receipt: "mvr-" + strings.ReplaceAll(directFixtureID(f.t), "-", "") + strings.ReplaceAll(directFixtureID(f.t), "-", ""), Binding: f.hostBinding()}
	if v, e = f.data.RecordSetupVerificationBinding(f.ctx, f.authority, original, host); e != nil || v.State != "waiting-producers" {
		f.t.Fatal("typed Core prerequisite", e)
	}
	claim := func(action string) store.SetupVerificationInboundClaim {
		f.t.Helper()
		v, e := f.data.SetupVerificationInboundHistory(f.ctx, f.authority, req.OperationID)
		if e != nil {
			f.t.Fatal(e)
		}
		c, e := f.data.ClaimSetupVerificationInbound(f.ctx, f.authority, req.OperationID, v.Version, v.GateVersion, action, store.InboundAutomaticPublic)
		if e != nil {
			f.t.Fatal("E claim", action, e)
		}
		return c
	}
	currentHost := func(c store.SetupVerificationInboundClaim) application.MailVerificationBindingResult {
		h := host
		h.CheckedAt = f.now()
		h.ExpiresAt = c.Host.BindingExpiresAt
		h.Receipt = c.Host.Receipt
		h.Binding = c.Host.Binding
		return h
	}
	authorize := func(c store.SetupVerificationInboundClaim) ingress.ActivationAuthorize {
		return func(ctx context.Context) error {
			return f.data.AuthorizeIngressActivationStep(ctx, f.authority, c, currentHost(c))
		}
	}
	c := claim("prepare")
	if _, e = f.data.RecordSetupVerificationInboundPreparation(f.ctx, f.authority, c, f.inboundRead(c), currentHost(c)); e != nil {
		f.t.Fatal("E actual source reads", e)
	}
	c = claim("source-route")
	routes, e := f.data.SetupVerificationInboundRoutes(f.ctx, f.authority, c)
	if e != nil {
		f.t.Fatal(e)
	}
	result, e := entry.client.ApplyActivationRoutes(store.IngressActivationContext(f.ctx, c), f.data, c, routes, authorize(c))
	if e != nil {
		f.t.Fatal("E actual source route", e)
	}
	if _, e = f.data.FinishIngressActivationStep(f.ctx, f.authority, c, result, currentHost(c)); e != nil {
		f.t.Fatal(e)
	}
	if entry.spec.CloudflareForward != nil {
		cfg := entry.spec.CloudflareForward
		if e = f.data.EnsureForwardSource(f.ctx, id, entry.spec.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain); e != nil {
			f.t.Fatal(e)
		}
		c = claim("destination")
		result = f.typedProviderStep(c, authorize(c))
		if _, e = f.data.FinishIngressActivationStep(f.ctx, f.authority, c, result, currentHost(c)); e != nil {
			f.t.Fatal(e)
		}
	}
	c = claim("public-rule")
	if entry.spec.Cloudflare == nil && entry.spec.CloudflareForward == nil {
		// Call the real self-managed applicability branch, including its fresh
		// authority callback. No provider row or synthetic rule is created.
		handler := &loginHandler{sources: &ingressRuntime{store: f.data, entries: f.entries}}
		result, e = handler.applyInboundStep(f.ctx, f.data, f.authority, c, authorize(c))
		if e != nil {
			f.t.Fatal("actual self-managed E applicability", e)
		}
	} else {
		result = f.typedProviderStep(c, authorize(c))
	}
	if _, e = f.data.FinishIngressActivationStep(f.ctx, f.authority, c, result, currentHost(c)); e != nil {
		f.t.Fatal(e)
	}
	c = claim("public-send")
	scope, e := f.data.SetupVerificationInboundPublicScope(f.ctx, f.authority, c)
	if e != nil {
		f.t.Fatal(e)
	}
	observer := directPGPublicPrerequisite{f: f}
	before, e := observer.ObservePublicIngress(f.ctx, scope, nil)
	if e != nil {
		f.t.Fatal(e)
	}
	dispatch, e := f.data.BeginSetupVerificationPublicSend(f.ctx, f.authority, c, before, currentHost(c))
	if e != nil {
		f.t.Fatal(e)
	}
	at = f.now()
	// No SMTP or DNS packet is sent: this is the named controlled producer seam.
	if e = f.data.RecordSetupVerificationPublicSMTP(f.ctx, dispatch, store.SetupVerificationPublicSMTPResult{State: "accepted", Reason: "public-mx-accepted", Stage: "ack", SMTPCode: 250, Bytes: int64(len(dispatch.Raw)), StartedAt: at, FinishedAt: at}); e != nil {
		f.t.Fatal(e)
	}
	after, e := observer.ObservePublicIngress(f.ctx, scope, &before.Peer)
	if e != nil {
		f.t.Fatal(e)
	}
	if _, e = f.data.CompleteSetupVerificationPublicSend(f.ctx, f.authority, dispatch, after, currentHost(c)); e != nil {
		f.t.Fatal(e)
	}
	raw := append([]byte{}, dispatch.Raw...)
	rawHash := sha256.Sum256(raw)
	exact := f.selectedRoute(address)
	state := f.readRoutes(id)
	at = f.now()
	kind, abi := sourceproof.WorkerEmailKind, sourceproof.WorkerEmailVersion
	if entry.spec.Provider == "cloud-relay" {
		kind, abi = sourceproof.RelaySMTPKind, sourceproof.RelaySMTPVersion
	}
	binding := store.IngressBinding{SourceID: id, Generation: entry.spec.Generation, Address: address, MailboxID: exact.MailboxID, OwnerAnchor: exact.OwnerAnchor, ClaimVersion: exact.ClaimVersion}
	observation := store.IngressObservation{SourceID: id, Generation: entry.spec.Generation, MessageID: "component-" + directFixtureID(f.t), MailboxID: exact.MailboxID, OwnerAnchor: exact.OwnerAnchor, AcceptedAddress: address, ClaimVersion: exact.ClaimVersion, EnvelopeFrom: address, Sequence: 1, Bytes: int64(len(raw)), ETag: "component-etag", ReceivedAt: at, ExpectedSHA256: hex.EncodeToString(rawHash[:]), Origin: &sourceproof.Origin{Schema: sourceproof.OriginSchema, Kind: kind, EntryVersion: abi, EventID: directFixtureID(f.t), ObservedAt: at, RouteRevision: state.Revision, RouteFingerprint: state.Fingerprint, BindingID: binding.Key()}}
	if _, e = f.data.StageIngress(f.ctx, observation); e != nil {
		f.t.Fatal("typed original source prerequisite", e)
	}
	task, e := f.data.ClaimIngress(f.ctx, id)
	if e != nil || task.ID != observation.Key() {
		f.t.Fatal("exact prerequisite task", e)
	}
	admission, e := f.data.ChooseIngressCanary(f.ctx, task, bytes.NewReader(raw))
	if e != nil || admission.State != "chosen" || !admission.Native {
		f.t.Fatal("original challenge raw", e)
	}
	task, e = f.data.AdvanceIngress(f.ctx, task, "native", admission.RawSHA256, "")
	if e != nil {
		f.t.Fatal(e)
	}
	if _, e = f.data.AdvanceIngress(f.ctx, task, "ack", task.SHA256, "stored"); e == nil {
		f.t.Fatal("missing native proof allowed ACK")
	}
	if _, e = f.data.BeginIngressCanaryNative(f.ctx, task); e != nil {
		f.t.Fatal(e)
	}
	at = f.now()
	if e = f.data.RecordIngressCanaryDelivery(f.ctx, task, store.IngressCanaryNativeObservation{ID: task.ID, MailboxID: task.Observation.MailboxID, SHA256: task.SHA256, State: "stored", SMTPCode: 250, Check: "native-delivery", StartedAt: at, ObservedAt: at}); e != nil {
		f.t.Fatal(e)
	}
	for _, phase := range []string{"ack", "cleanup", "complete"} {
		task, e = f.data.AdvanceIngress(f.ctx, task, phase, task.SHA256, "stored")
		if e != nil {
			f.t.Fatal(phase, e)
		}
	}
	c = claim("activate")
	scope, e = f.data.SetupVerificationInboundPublicScope(f.ctx, f.authority, c)
	if e != nil {
		f.t.Fatal(e)
	}
	actual, e := observer.ObservePublicIngress(f.ctx, scope, nil)
	if e != nil {
		f.t.Fatal(e)
	}
	reads := f.inboundRead(c)
	h := currentHost(c)
	until := h.CheckedAt.Add(time.Minute)
	publication := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", CheckedAt: h.CheckedAt, ExpiresAt: &until, Handle: "mpb-" + strings.ReplaceAll(directFixtureID(f.t), "-", "") + strings.ReplaceAll(directFixtureID(f.t), "-", ""), Binding: h.Binding, Verification: &h}
	active, e := f.data.ActivateSetupVerificationInbound(f.ctx, f.authority, c, reads, actual, publication)
	if e != nil || active.State != "activated" || !active.SourceChainVerified || !active.PublicPathVerified || active.Enabled {
		f.t.Fatal("typed E prerequisite failed", e)
	}
	f.bindings[id] = host.Binding
}

func (f *directPGFixture) refresh(id string) store.IngressPublicationClaim {
	f.t.Helper()
	claims, e := f.data.IngressPublicationClaims(f.ctx)
	if e != nil {
		f.t.Fatal(e)
	}
	var c store.IngressPublicationClaim
	for _, x := range claims {
		if x.SourceID == id {
			c = x
		}
	}
	if c.SourceID == "" || !reflect.DeepEqual(c.Binding, f.bindings[id]) {
		f.t.Fatal("exact activated publication prerequisite absent")
	}
	at := f.now()
	until := at.Add(time.Minute)
	result := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", Handle: c.Handle, Binding: c.Binding, CheckedAt: at, ExpiresAt: &until}
	if e = f.data.RecordIngressPublicationObservation(f.ctx, c, result); e != nil {
		f.t.Fatal(e)
	}
	c.ProbeVersion++
	return c
}

func directPGFreshDatabase(t *testing.T, parent context.Context) *sql.DB {
	t.Helper()
	path := os.Getenv("MAIL_STORE_TEST_CONFIG")
	if path == "" {
		t.Skip("owned fresh PostgreSQL fixture required; not a live-host pass")
	}
	if os.Getenv("MAIL_INGRESS_DIRECT_PG_TEST") != "1" {
		t.Fatal("T080 direct explicit isolated selection required before database access")
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() < 2 || info.Size() > 8192 {
		t.Fatal("T080 direct private owner fixture required")
	}
	input, e := os.Open(path)
	if e != nil {
		t.Fatal("T080 direct private owner fixture unreadable")
	}
	same, e := input.Stat()
	if e != nil || !os.SameFile(info, same) {
		input.Close()
		t.Fatal("T080 direct private owner fixture changed")
	}
	raw, e := io.ReadAll(io.LimitReader(input, 8193))
	closeErr := input.Close()
	if e != nil || closeErr != nil || len(raw) > 8192 {
		t.Fatal("T080 direct private owner fixture unreadable")
	}
	var v struct {
		DSN   string `json:"dsn"`
		Owner struct {
			Schema            string    `json:"schema"`
			CaseID            string    `json:"case_id"`
			Function          string    `json:"function"`
			Database          string    `json:"database"`
			DatabaseOID       uint32    `json:"database_oid"`
			Role              string    `json:"role"`
			RoleOID           uint32    `json:"role_oid"`
			PostgresStartedAt time.Time `json:"postgres_started_at"`
		} `json:"t080_direct_owned_fresh_pg"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&v) != nil {
		t.Fatal("T080 direct private owner fixture invalid")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		t.Fatal("T080 direct trailing owner fixture data")
	}
	if v.Owner.Schema != "anas.mail-T080-direct-owned-fresh-pg/v1" || v.Owner.CaseID != "MAILMOD-T-080" || (v.Owner.Function != t.Name() || t.Name() != "TestPostgreSQLDirectVPSRouteCoordinator" && t.Name() != "TestPostgreSQLLocalReadinessWaitsForAllSources") || v.Owner.Database != "anas_mail_model_1025" || v.Owner.DatabaseOID == 0 || v.Owner.RoleOID == 0 || !regexp.MustCompile(`^anas_mail_direct_[a-f0-9]{32}$`).MatchString(v.Owner.Role) || v.Owner.PostgresStartedAt.IsZero() {
		t.Fatal("T080 direct exact fresh owner identity absent")
	}
	config, e := pgx.ParseConfig(v.DSN)
	if e != nil || config.Database != v.Owner.Database || config.User != v.Owner.Role || config.Password == "" {
		t.Fatal("T080 direct DSN is not the exact owned role/database")
	}
	db, e := sql.Open("pgx", v.DSN)
	if e != nil {
		t.Fatal("T080 direct database open failed")
	}
	t.Cleanup(func() {
		if e := db.Close(); e != nil {
			t.Error("T080 direct database close failed")
		}
	})
	ctx, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	conn, e := db.Conn(ctx)
	if e != nil {
		t.Fatal("T080 direct owner preflight connection failed")
	}
	defer conn.Close()
	tx, e := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		t.Fatal("T080 direct read-only owner preflight failed")
	}
	defer tx.Rollback()
	var name, user, session string
	var dbOID, roleOID, dbOwner uint32
	var epoch time.Time
	var login, super, createDB, createRole, replication, bypass bool
	e = tx.QueryRowContext(ctx, `SELECT current_database(),current_user,session_user,d.oid,r.oid,d.datdba,pg_postmaster_start_time(),r.rolcanlogin,r.rolsuper,r.rolcreatedb,r.rolcreaterole,r.rolreplication,r.rolbypassrls FROM pg_database d JOIN pg_roles r ON r.rolname=current_user WHERE d.datname=current_database()`).Scan(&name, &user, &session, &dbOID, &roleOID, &dbOwner, &epoch, &login, &super, &createDB, &createRole, &replication, &bypass)
	if e != nil || name != v.Owner.Database || user != v.Owner.Role || session != user || dbOID != v.Owner.DatabaseOID || roleOID != v.Owner.RoleOID || dbOwner != roleOID || !epoch.Equal(v.Owner.PostgresStartedAt) || !login || super || createDB || createRole || replication || bypass {
		t.Fatal("T080 direct actual database/role/epoch differs from fresh owner identity")
	}
	var emptySchema, noOtherClients, noMemberships, noOtherOwnedDB bool
	e = tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname NOT IN ('public','information_schema') AND left(nspname,3)<>'pg_') AND NOT EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public'), NOT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datid=$1 AND pid<>pg_backend_pid()), NOT EXISTS(SELECT 1 FROM pg_auth_members WHERE member=$2 OR roleid=$2), NOT EXISTS(SELECT 1 FROM pg_database WHERE datdba=$2 AND oid<>$1)`, dbOID, roleOID).Scan(&emptySchema, &noOtherClients, &noMemberships, &noOtherOwnedDB)
	if e != nil || !emptySchema || !noOtherClients || !noMemberships || !noOtherOwnedDB {
		t.Fatal("T080 direct database is not an unused exclusive fixture")
	}
	if e = tx.Commit(); e != nil {
		t.Fatal("T080 direct read-only preflight outcome unknown; owner inspection required")
	}
	// Return this checked connection to the same pool. The database stays open
	// until the test cleanup, so a different recreated database is not adopted.
	if e = conn.Close(); e != nil {
		t.Fatal("T080 direct preflight connection release failed")
	}
	if e = (store.Store{DB: db}).Migrate(parent); e != nil {
		t.Fatal("T080 direct normal migration failed")
	}
	return db
}

// These typed provider results are deliberately local component seams. The real
// Store still creates, claims, issues once and confirms the exact original IDs.
// They are not provider HTTP, public DNS or Cloudflare account observations.
func (f *directPGFixture) typedProviderStep(c store.SetupVerificationInboundClaim, authorize ingress.ActivationAuthorize) store.IngressActivationExternalResult {
	f.t.Helper()
	entry := f.entries[c.SourceID]
	work := store.IngressActivationContext(f.ctx, c)
	result := store.IngressActivationExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, StartedAt: f.now()}
	route := f.selectedRoute(c.Target.Address)
	if e := authorize(work); e != nil {
		f.t.Fatal("typed provider current authority", e)
	}
	if entry.spec.CloudflareForward != nil {
		cfg := entry.spec.CloudflareForward
		if c.Action == "destination" {
			d, e := f.data.PrepareForwardDestination(work, c.SourceID, c.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain, route)
			if e != nil || d.State != "prepared" || d.DestinationID != "" {
				f.t.Fatal("fresh typed destination prepare", e)
			}
			if e = f.data.IssueForwardDestination(work, d); e != nil {
				f.t.Fatal(e)
			}
			id := strings.ReplaceAll(directFixtureID(f.t), "-", "")
			if e = f.data.ConfirmForwardDestination(work, d, id); e != nil {
				f.t.Fatal(e)
			}
			actual, e := f.data.ReadForwardDestination(work, c.SourceID, c.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain, route)
			if e != nil || actual.State != "created" || actual.DestinationID != id || actual.Route != route {
				f.t.Fatal("same typed destination response/readback", e)
			}
			result.DestinationID, result.DestinationVerified = id, true
		} else if c.Action == "public-rule" {
			d, e := f.data.ReadForwardDestination(work, c.SourceID, c.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain, route)
			if e != nil || d.State != "created" || d.DestinationID == "" {
				f.t.Fatal("typed destination prerequisite", e)
			}
			op, e := f.data.PrepareForwardRule(work, d)
			if e != nil || op.State != "prepared" {
				f.t.Fatal("fresh typed forwarding rule", e)
			}
			if e = f.data.IssueForwardRuleCreate(work, op); e != nil {
				f.t.Fatal(e)
			}
			digest := sha256.Sum256([]byte("component forward rule:" + c.StepID + ":" + d.Target))
			fact := store.CloudflareRuleFact{ID: strings.ReplaceAll(directFixtureID(f.t), "-", ""), Fingerprint: hex.EncodeToString(digest[:])}
			if e = f.data.RecordForwardRuleResponse(work, op, fact); e != nil {
				f.t.Fatal(e)
			}
			if e = f.data.ConfirmForwardRuleCreate(work, op, fact); e != nil {
				f.t.Fatal(e)
			}
			current, e := f.data.ForwardRules(work, c.SourceID, c.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain)
			matches := 0
			for _, v := range current {
				if v.Destination.BindingID == d.BindingID && v.State == "created" && v.Fact == fact {
					matches++
				}
			}
			if e != nil || matches != 1 {
				f.t.Fatal("exact typed forwarding rule readback", e)
			}
			result.Rule = &fact
		} else {
			f.t.Fatal("unsupported typed forwarding step")
		}
	} else if entry.spec.Provider == "worker-r2" && entry.spec.Cloudflare != nil && c.Action == "public-rule" {
		routes, e := f.data.SetupVerificationInboundRoutes(work, f.authority, c)
		if e != nil {
			f.t.Fatal(e)
		}
		if e = f.data.PrepareCloudflareRules(work, c.SourceID, c.Generation, entry.spec.Cloudflare.Worker, routes); e != nil {
			f.t.Fatal(e)
		}
		op, e := f.data.ClaimCloudflareRuleForAddress(work, c.SourceID, c.Target.Address)
		if e != nil || op.Action != "create" || op.State != "prepared" {
			f.t.Fatal("fresh typed Worker rule", e)
		}
		if e = f.data.IssueCloudflareRule(work, op); e != nil {
			f.t.Fatal(e)
		}
		digest := sha256.Sum256([]byte("component Worker rule:" + c.StepID + ":" + c.Target.Address))
		fact := store.CloudflareRuleFact{ID: strings.ReplaceAll(directFixtureID(f.t), "-", ""), Fingerprint: hex.EncodeToString(digest[:])}
		if e = f.data.RecordIngressActivationRuleResponse(work, c, op, fact); e != nil {
			f.t.Fatal(e)
		}
		if e = f.data.ConfirmCloudflareRule(work, op, fact); e != nil {
			f.t.Fatal(e)
		}
		current, e := f.data.CloudflareRuleBindings(work, c.SourceID, c.Generation)
		matches := 0
		for _, v := range current {
			if v.Address == c.Target.Address && v.Worker == entry.spec.Cloudflare.Worker && v.Fact == fact && v.ObservedAt != nil {
				matches++
			}
		}
		if e != nil || matches != 1 {
			f.t.Fatal("exact typed Worker rule readback", e)
		}
		result.Rule = &fact
	} else {
		f.t.Fatal("typed provider step does not match immutable source")
	}
	result.CheckedAt = f.now()
	return result
}

type directPGPublicPrerequisite struct{ f *directPGFixture }

func (o directPGPublicPrerequisite) ObservePublicIngress(ctx context.Context, s sourceproof.Scope, expected *sourceproof.PublicPeer) (sourceproof.PublicObservation, error) {
	f := o.f
	entry, ok := f.entries[s.SourceID]
	if !ok || s.Validate() != nil || s.Generation != entry.spec.Generation || s.Provider != entry.spec.Provider {
		return sourceproof.PublicObservation{}, ingress.ErrConfiguration
	}
	start := f.now()
	route := ingress.Route{Address: s.Address, MailboxID: s.MailboxID, OwnerAnchor: s.OwnerAnchor, ClaimVersion: s.ClaimVersion}
	target := ""
	if s.Path == sourceproof.PathWorker {
		if entry.spec.Cloudflare == nil {
			return sourceproof.PublicObservation{}, ingress.ErrConfiguration
		}
		bindings, e := f.data.CloudflareRuleBindings(ctx, s.SourceID, s.Generation)
		if e != nil {
			return sourceproof.PublicObservation{}, e
		}
		matches := 0
		for _, b := range bindings {
			if b.Address == s.Address && b.Worker == entry.spec.Cloudflare.Worker && b.Fact.ID == s.RuleID && b.ObservedAt != nil {
				matches++
				target = b.Worker
			}
		}
		if matches != 1 {
			return sourceproof.PublicObservation{}, ingress.ErrRuleConflict
		}
	} else if s.Path == sourceproof.PathCloudflareForward {
		cfg := entry.spec.CloudflareForward
		if cfg == nil {
			return sourceproof.PublicObservation{}, ingress.ErrConfiguration
		}
		d, e := f.data.ReadForwardDestination(ctx, s.SourceID, s.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain, route)
		if e != nil {
			return sourceproof.PublicObservation{}, e
		}
		if d.State != "created" || d.DestinationID != s.DestinationID || d.BindingID != s.BindingID {
			return sourceproof.PublicObservation{}, ingress.ErrRuleConflict
		}
		rules, e := f.data.ForwardRules(ctx, s.SourceID, s.Generation, cfg.AccountID, cfg.ZoneID, cfg.Domain)
		if e != nil {
			return sourceproof.PublicObservation{}, e
		}
		matches := 0
		for _, r := range rules {
			if r.Destination.BindingID == d.BindingID && r.State == "created" && r.Fact.ID == s.RuleID {
				matches++
			}
		}
		if matches != 1 {
			return sourceproof.PublicObservation{}, ingress.ErrRuleConflict
		}
		target = d.Target
	} else if s.Path != sourceproof.PathSelfManagedRelay || entry.spec.Cloudflare != nil || entry.spec.CloudflareForward != nil {
		return sourceproof.PublicObservation{}, ingress.ErrConfiguration
	}
	checked := f.now()
	fact := sourceproof.Fact{State: "observed", StartedAt: start, CheckedAt: checked, ExpiresAt: checked.Add(time.Minute)}
	na := sourceproof.Fact{State: "not-applicable"}
	peer := sourceproof.PublicPeer{Host: "mx.example.com", Address: netip.MustParseAddr("8.8.8.8")}
	if expected != nil && *expected != peer {
		return sourceproof.PublicObservation{}, ingress.ErrConfiguration
	}
	domain := strings.Split(s.Address, "@")[1]
	dns := sourceproof.DNSObservation{Fact: fact, Domain: domain, AddressHost: peer.Host, MX: []sourceproof.MXRecord{{Host: peer.Host, Preference: 10, TTL: 60}}, Addresses: []sourceproof.AddressRecord{{Address: peer.Address, TTL: 60}}}
	result := sourceproof.PublicObservation{Scope: s, StartedAt: start, CheckedAt: checked, ExpiresAt: fact.ExpiresAt, Peer: peer, DNS: dns, ProviderDNS: na, ProviderMX: []sourceproof.MXRecord{}, Rule: sourceproof.RuleObservation{Fact: na}, Destination: sourceproof.DestinationObservation{Fact: na}, Artifact: sourceproof.ArtifactObservation{Fact: na}, ForwardDNS: sourceproof.DNSObservation{MX: []sourceproof.MXRecord{}, Addresses: []sourceproof.AddressRecord{}}}
	if s.Path == sourceproof.PathWorker {
		result.ProviderDNS = fact
		result.ProviderMX = append([]sourceproof.MXRecord{}, dns.MX...)
		result.Rule = sourceproof.RuleObservation{Fact: fact, ID: s.RuleID, Address: s.Address, Action: "worker", Target: target}
		result.Artifact = sourceproof.ArtifactObservation{Fact: fact, WorkerID: strings.Repeat("2", 32), WorkerName: target, VersionID: strings.Repeat("3", 32), Bucket: "component-source-bucket", EntryVersion: sourceproof.WorkerEmailVersion}
	} else if s.Path == sourceproof.PathCloudflareForward {
		result.ProviderDNS = fact
		result.ProviderMX = append([]sourceproof.MXRecord{}, dns.MX...)
		result.Rule = sourceproof.RuleObservation{Fact: fact, ID: s.RuleID, Address: s.Address, Action: "forward", Target: target}
		result.Destination = sourceproof.DestinationObservation{Fact: fact, ID: s.DestinationID, Address: target}
		forward := sourceproof.PublicPeer{Host: "smtp.example.com", Address: netip.MustParseAddr("1.1.1.1")}
		result.ForwardPeer = &forward
		result.ForwardDNS = sourceproof.DNSObservation{Fact: fact, Domain: entry.spec.CloudflareForward.Domain, AddressHost: forward.Host, MX: []sourceproof.MXRecord{{Host: forward.Host, Preference: 10, TTL: 60}}, Addresses: []sourceproof.AddressRecord{{Address: forward.Address, TTL: 60}}}
	}
	if !store.ValidatePublicIngressObservation(s, result, checked) {
		return result, errors.New("controlled public prerequisite invalid")
	}
	return result, nil
}
