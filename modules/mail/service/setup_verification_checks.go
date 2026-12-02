package main

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
)

const verificationChecksRequestTimeout = 135 * time.Second
const verificationChecksWriteTimeout = 140 * time.Second

type setupVerificationChecksStore interface {
	ClaimSetupVerificationChecks(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationChecksClaim, error)
	RecordSetupVerificationChecks(context.Context, store.SetupVerificationAuthority, store.SetupVerificationChecksClaim, store.SetupVerificationChecksResult) (store.SetupVerificationView, error)
	FailSetupVerificationChecks(context.Context, store.SetupVerificationChecksClaim, string) error
}

func (s *loginHandler) checksAuthority(w http.ResponseWriter, r *http.Request) (store.SetupVerificationAuthority, bool) {
	work, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	return s.verificationAuthority(w, r.WithContext(work))
}
func (s *loginHandler) checksAuthoritySame(w http.ResponseWriter, r *http.Request, a store.SetupVerificationAuthority) bool {
	current, ok := s.checksAuthority(w, r)
	if !ok {
		return false
	}
	if current != a {
		loginError(w, 403, "administrator-required")
		return false
	}
	return true
}

// Explicit administrator action starts only fixed authenticated reads. Four
// authority checks (10s each), DB claim/commit (3s each), A25+reads30+A25 total
// 126s before the existing source429 persistence tail (up to3s). A failed
// private attempt adds a separate3s negative tail: at most132s in all. The
// request135/write140 bounds include both tails; the independent C lease120 is
// clamped to the ORIGINAL run/receipt deadline, never renewed by this handler.
func (s *loginHandler) setupVerificationChecks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		loginError(w, 405, "method-not-allowed")
		return
	}
	if !s.verificationOrigin(w, r) {
		return
	}
	var input struct {
		OperationID string `json:"operation_id"`
		Version     *int64 `json:"version"`
	}
	if !verificationLedgerBody(w, r, "operation_id version", &input) {
		return
	}
	if input.Version == nil || *input.Version < 1 || !store.VerificationOperationValid(input.OperationID) {
		loginError(w, 400, "invalid-verification")
		return
	}
	a, ok := s.checksAuthority(w, r)
	if !ok {
		return
	}
	data, ok := s.store.(setupVerificationChecksStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	work, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	claim, e := data.ClaimSetupVerificationChecks(work, a, input.OperationID, *input.Version)
	cancel()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	resolved := false
	failure := "checks-unavailable"
	defer func() {
		if !resolved {
			negative, done := context.WithTimeout(context.Background(), 3*time.Second)
			defer done()
			_ = data.FailSetupVerificationChecks(negative, claim, failure)
		}
	}()
	// Exact DB lease and original host receipt bound all external observations.
	live, done := context.WithDeadline(r.Context(), claim.Host.LeaseUntil)
	defer done()
	request := r.WithContext(live)
	if !s.checksAuthoritySame(w, request, a) {
		failure = "authorization-changed"
		return
	}
	host, ok := s.install.(verificationHost)
	if !ok {
		failure = "binding-unavailable"
		loginError(w, 503, "verification-unavailable")
		return
	}
	observe := func() (application.MailVerificationBindingResult, error) {
		c, stop := context.WithTimeout(live, 25*time.Second)
		defer stop()
		return host.ObserveMailVerificationBinding(c, application.MailVerificationBindingRequest{Action: "revalidate", Actor: a.Owner, OperationID: claim.Host.OperationID, Receipt: claim.Host.Receipt})
	}
	before, e := observe()
	if e != nil || !store.SetupVerificationChecksHostValid(claim, before, time.Now().UTC()) || before.Binding.MailOrigin != s.origin.String() {
		failure = "binding-response-invalid"
		if application.MailVerificationBindingReason(before.Reason) && before.Reason != "bound" {
			failure = before.Reason
		}
		loginError(w, 503, "verification-unavailable")
		return
	}
	reads, stop := context.WithTimeout(live, 30*time.Second)
	checks := s.readSetupVerificationChecks(reads, claim)
	stop()
	after, e := observe()
	if e != nil || !store.SetupVerificationChecksHostValid(claim, after, time.Now().UTC()) || after.Binding.MailOrigin != s.origin.String() {
		failure = "binding-response-invalid"
		if application.MailVerificationBindingReason(after.Reason) && after.Reason != "bound" {
			failure = after.Reason
		}
		loginError(w, 503, "verification-unavailable")
		return
	}
	authorizationStarted := time.Now().UTC()
	if !s.checksAuthoritySame(w, request, a) {
		failure = "authorization-changed"
		return
	}
	authorizationChecked := time.Now().UTC()
	for i := range checks {
		if checks[i].Name == "authorization" {
			checks[i].State, checks[i].Reason = "passed", "authorization-observed"
			checks[i].StartedAt, checks[i].CheckedAt = authorizationStarted, authorizationChecked
		}
	}
	result := store.SetupVerificationChecksResult{Before: before, After: after, Checks: checks}
	if !store.ValidateSetupVerificationChecks(claim, result, time.Now().UTC()) {
		failure = "checks-response-invalid"
		loginError(w, 503, "verification-unavailable")
		return
	}
	work, cancel = context.WithTimeout(live, 3*time.Second)
	view, e := data.RecordSetupVerificationChecks(work, a, claim, result)
	cancel()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	// A post-commit authority failure still terminates the recorded attempt. Do
	// not emit its old positive observations after losing the initiating session.
	if !s.checksAuthoritySame(w, request, a) {
		failure = "authorization-changed"
		return
	}
	if view.State != "waiting-producers" {
		// The DB may have observed a draft/target/epoch change after our last
		// host read. Its terminal commit does not confirm the in-memory reads.
		switch view.State {
		case "failed", "unknown", "expired", "invalidated", "cancelled":
			resolved = true
			verificationLedgerError(w, store.ErrSetupVerificationTerminal)
		default:
			failure = "checks-response-invalid"
			loginError(w, 503, "verification-unavailable")
		}
		return
	}
	observed := view.ObservedChecks
	if view.OperationID != claim.Host.OperationID || view.Version != claim.Host.Version+1 || view.PersistedState != "waiting-producers" ||
		observed == nil || !observed.Historical || observed.Attempt != claim.Attempt || observed.Version != claim.Host.Version ||
		observed.State != "recorded" || observed.FinishedAt == nil || len(observed.Checks) != 10 {
		failure = "checks-response-invalid"
		loginError(w, 503, "verification-unavailable")
		return
	}
	resolved = true
	view.Enabled = false
	view.CanEnable = false
	reply(w, 200, map[string]any{"schema": "anas.mail-verification-checks/v1", "verification": view, "checks": observed.Checks})
}

func checkObservation(name, layer, reason string) store.SetupVerificationCheckObservation {
	now := time.Now().UTC()
	return store.SetupVerificationCheckObservation{Name: name, Layer: layer, State: "unknown", Reason: reason, StartedAt: now, CheckedAt: now}
}
func verificationPolicy(c store.SetupVerificationChecksClaim) store.SetupVerificationCheckObservation {
	x := checkObservation("policy", "configuration", "policy-mismatch")
	x.State = "failed"
	if !c.Input.Draft.LimitsConfirmed {
		x.Reason = "limits-unconfirmed"
		return x
	}
	if !verificationInboundPolicy(c) || !verificationOutboundPolicy(c) {
		return x
	}
	x.State, x.Reason = "passed", "policy-observed"
	return x
}

// The existing C policy still requires both parts. Readiness can show an
// activated receiving path without treating a missing sending route as a
// withdrawal of its already observed storage/routing/native-delivery proof.
func verificationInboundPolicy(c store.SetupVerificationChecksClaim) bool {
	d, b := c.Input.Draft, c.Host.Binding
	if !d.LimitsConfirmed || b == nil || d.Domain == "" || !containsVerificationDomain(b.Limits.Domains, d.Domain) ||
		d.Limits.AdditionalMailboxes != b.Limits.MaxAdditional || d.Limits.Aliases != b.Limits.MaxAliases ||
		d.Limits.MailboxBytes != b.Limits.CapacityBytes || d.Limits.MessagesPerMinute != b.Limits.SendPerMinute {
		return false
	}
	if d.Inbound == "direct" {
		return c.Input.Target.SourceID == "" && c.Input.Source == nil
	}
	source := c.Input.Source
	return source != nil && source.Mode == "active" && source.Origin == d.SourceURL && containsVerificationDomain(source.Domains, d.Domain) &&
		b.IngressCapacityBytes == d.Limits.CloudBytes && source.CapacityBytes <= d.Limits.CloudBytes && source.DeliveredDays == d.Limits.DeliveredDays &&
		source.Notifications == (d.NotificationURL != "" && d.NotificationSecretRef != "")
}

func verificationOutboundPolicy(c store.SetupVerificationChecksClaim) bool {
	d, b := c.Input.Draft, c.Host.Binding
	if b == nil {
		return false
	}
	selected := b.Outbound.Default
	if id, ok := b.Outbound.Domains[d.Domain]; ok {
		selected = id
	}
	found := false
	for _, p := range b.Outbound.Profiles {
		if p.ID == selected {
			found = p.Provider == d.Outbound.Provider && p.Host == d.Outbound.Host && p.Port == d.Outbound.Port && p.TLS == d.Outbound.TLS && p.UsesAuthentication == (d.Outbound.Username != "")
		}
	}
	return found
}

func containsVerificationDomain(domains []string, want string) bool {
	for _, d := range domains {
		if d == want {
			return true
		}
	}
	return false
}

func readVerificationNative(ctx context.Context, c store.SetupVerificationChecksClaim, read func(context.Context, string) (dms.Receipt, error)) store.SetupVerificationCheckObservation {
	x := checkObservation("native-projection", "native", "native-projection-unavailable")
	if c.Input.Target.MailboxID == "" {
		x.Reason = "target-not-selected"
		return x
	}
	if read == nil {
		return x
	}
	receipt, e := read(ctx, c.Input.Target.MailboxID)
	x.CheckedAt = time.Now().UTC()
	if e != nil {
		return x
	}
	if !receipt.Applied || receipt.MailboxID != c.Input.Target.MailboxID || receipt.Revision != c.Input.Target.ProjectionRevision || receipt.Fingerprint != c.Input.ProjectionFingerprint {
		x.State, x.Reason = "failed", "native-projection-mismatch"
		return x
	}
	x.State, x.Reason, x.ProjectionRevision = "passed", "native-projection-observed", receipt.Revision
	return x
}
func (s *loginHandler) readVerificationSources(ctx context.Context, c store.SetupVerificationChecksClaim) []store.SetupVerificationCheckObservation {
	out := []store.SetupVerificationCheckObservation{}
	for _, pair := range [][2]string{{"source-access", "authorization"}, {"source-status", "source"}, {"source-route", "source"}, {"provider-route", "source"}} {
		x := checkObservation(pair[0], pair[1], "source-not-selected")
		if c.Input.Draft.Inbound == "direct" {
			x.State, x.Reason = "not-applicable", "direct-no-cloud-source"
		}
		out = append(out, x)
	}
	if c.Input.Draft.Inbound == "direct" || c.Input.Source == nil {
		return out
	}
	runtime, ok := s.sources.(*ingressRuntime)
	if !ok || runtime == nil {
		return out
	}
	entry, ok := runtime.entries[c.Input.Source.ID]
	if !ok {
		return out
	}
	mode := entry.spec.Provider
	if mode == "cloud-relay" && entry.spec.CloudflareForward == nil {
		mode = "vps-direct"
	}
	if mode != c.Input.Draft.Inbound || entry.spec.Origin != c.Input.Draft.SourceURL || !reflect.DeepEqual(entry.spec.Domains, c.Input.Source.Domains) {
		for i := range out {
			out[i].State, out[i].Reason = "failed", "source-config-mismatch"
		}
		return out
	}
	var worker *ingress.CloudflareRules
	if entry.public != nil {
		worker = entry.public.Client
	}
	return ingress.ReadVerificationSource(ctx, entry.spec, entry.client, worker, entry.forwardReader, c.Input)
}

// Each parallel group uses the same30s context. No goroutine is detached. The
// existing clients retain their shorter TLS/HTTP bounds. DNS is a resolver read,
// never an SMTP connection or a promise that a public receiving path is usable.
func (s *loginHandler) readSetupVerificationChecks(ctx context.Context, c store.SetupVerificationChecksClaim) []store.SetupVerificationCheckObservation {
	policy := verificationPolicy(c)
	var native store.SetupVerificationCheckObservation
	var sources []store.SetupVerificationCheckObservation
	dns := checkObservation("dns", "dns", "dns-unavailable")
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		var reader func(context.Context, string) (dms.Receipt, error)
		if s.dms != nil {
			reader = s.dms.Read
		}
		native = readVerificationNative(ctx, c, reader)
	}()
	go func() { defer wg.Done(); sources = s.readVerificationSources(ctx, c) }()
	go func() {
		defer wg.Done()
		domain := c.Input.Draft.Domain
		// Only an actual bound receiving domain may reach the resolver. Arbitrary
		// browser draft destinations or a guessed Cloudflare MX are never used.
		if c.Host.Binding == nil || !containsVerificationDomain(c.Host.Binding.Limits.Domains, domain) || !strings.Contains(domain, ".") {
			return
		}
		actual := s.observeSetupDNS(ctx, domain, "")
		dns.CheckedAt = actual.CheckedAt
		switch actual.Status {
		case "observed":
			dns.Reason = "dns-expected-target-unknown"
		case "not-found", "null-mx", "invalid-mx":
			dns.State, dns.Reason = "failed", "dns-not-found"
		}
	}()
	wg.Wait()
	now := time.Now().UTC()
	dep := s.dependencyObservation(now)
	dependencies := store.SetupVerificationCheckObservation{Name: "dependencies", Layer: "dependencies", State: dep.State, Reason: dep.Reason, StartedAt: now, CheckedAt: now, ObservedAt: dep.ObservedAt}
	authorization := checkObservation("authorization", "authorization", "checks-unavailable")
	notification := checkObservation("notification", "notification", "notification-delivery-unverified")
	if c.Input.Draft.Inbound == "direct" || c.Input.Draft.NotificationURL == "" {
		notification.State, notification.Reason = "not-applicable", "notification-not-selected"
	}
	out := []store.SetupVerificationCheckObservation{policy}
	out = append(out, sources...)
	out = append(out, native, dns, dependencies, authorization, notification)
	return out
}
