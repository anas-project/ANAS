package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The separate request/write envelopes preserve A25, source30, the original B60
// and all failure tails. No generic server timeout is increased.
func inboundVerificationWindow(path, method string) (time.Duration, time.Duration, bool) {
	switch path {
	case "/api/setup/verification/inbound":
		if method == http.MethodPost {
			return 90 * time.Second, 95 * time.Second, true
		}
		if method == http.MethodGet {
			return 25 * time.Second, 30 * time.Second, true
		}
	case "/api/setup/verification/inbound/message":
		if method == http.MethodGet {
			return 25 * time.Second, 30 * time.Second, true
		}
	case "/api/setup/verification/inbound/prepare":
		return 135 * time.Second, 140 * time.Second, true
	case "/api/setup/verification/inbound/source-route", "/api/setup/verification/inbound/destination", "/api/setup/verification/inbound/close-source-route", "/api/setup/verification/inbound/close-public-rule", "/api/setup/verification/inbound/reconcile":
		return 260 * time.Second, 265 * time.Second, true
	case "/api/setup/verification/inbound/public-rule", "/api/setup/verification/inbound/public-send":
		return 330 * time.Second, 335 * time.Second, true
	case "/api/setup/verification/inbound/activate":
		return 195 * time.Second, 200 * time.Second, true
	case "/api/setup/verification/inbound/cancel":
		return 35 * time.Second, 40 * time.Second, true
	}
	return 0, 0, false
}

type setupInboundStore interface {
	setupVerificationLedgerStore
	ClaimSetupVerificationInbound(context.Context, store.SetupVerificationAuthority, string, int64, int64, string, string) (store.SetupVerificationInboundClaim, error)
	RecordSetupVerificationInboundPreparation(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationRead, application.MailVerificationBindingResult) (store.SetupVerificationInboundView, error)
	AuthorizeIngressActivationStep(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, application.MailVerificationBindingResult) error
	SetupVerificationInboundRoutes(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim) ([]store.IngressRoute, error)
	FinishIngressActivationStep(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationExternalResult, application.MailVerificationBindingResult) (store.SetupVerificationInboundView, error)
	FailSetupVerificationInbound(context.Context, store.SetupVerificationInboundClaim, string) error
	SetupVerificationInboundHistory(context.Context, store.SetupVerificationAuthority, string) (store.SetupVerificationInboundView, error)
	SetupVerificationInboundMessage(context.Context, store.SetupVerificationAuthority, string) ([]byte, error)
	SetupVerificationInboundPublicScope(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim) (sourceproof.Scope, error)
	BeginSetupVerificationPublicSend(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, sourceproof.PublicObservation, application.MailVerificationBindingResult) (store.SetupVerificationPublicDispatch, error)
	RecordSetupVerificationPublicSMTP(context.Context, store.SetupVerificationPublicDispatch, store.SetupVerificationPublicSMTPResult) error
	CompleteSetupVerificationPublicSend(context.Context, store.SetupVerificationAuthority, store.SetupVerificationPublicDispatch, sourceproof.PublicObservation, application.MailVerificationBindingResult) (store.SetupVerificationInboundView, error)
	ActivateSetupVerificationInbound(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationRead, sourceproof.PublicObservation, application.MailPublicationBindingResult) (store.SetupVerificationInboundView, error)
	ClaimIngressCanaryCleanup(context.Context, store.SetupVerificationAuthority, string, int64, string) (store.SetupVerificationInboundClaim, error)
	AuthorizeIngressCanaryCleanup(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, time.Time) error
	FinishIngressCanaryCleanup(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationExternalResult) error
	CancelSetupVerificationInbound(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationInboundView, error)
	IngressCanaryReconciliation(context.Context, store.SetupVerificationAuthority, string, string) (store.SetupVerificationInboundClaim, error)
	RecordIngressCanaryReconciliation(context.Context, store.SetupVerificationAuthority, store.SetupVerificationInboundClaim, store.IngressActivationExternalResult) error
}

func inboundDB(ctx context.Context, f func(context.Context) error) error {
	work, done := context.WithTimeout(ctx, 3*time.Second)
	defer done()
	return f(work)
}
func inboundReply(w http.ResponseWriter, v store.SetupVerificationInboundView) {
	v.Enabled = false
	reply(w, 200, map[string]any{"schema": "anas.mail-verification-inbound/v1", "inbound": v})
}
func inboundError(w http.ResponseWriter, e error) {
	if errors.Is(e, store.ErrIngressActivationRequired) || errors.Is(e, store.ErrIngressHeld) || errors.Is(e, store.ErrIngressChanged) {
		// The response stays generic; the log names the check that failed.
		log.Printf("mail: setup verification inbound refused: %v", e)
		loginError(w, 409, "source-verification-unconfirmed")
		return
	}
	if !errors.Is(e, store.ErrSessionDenied) && !errors.Is(e, store.ErrSetupVerificationInvalid) {
		log.Printf("mail: setup verification inbound failed: %v", e)
	}
	verificationLedgerError(w, e)
}
func inboundReason(e error) string {
	switch {
	case errors.Is(e, ingress.ErrAuthentication):
		return "source-authentication"
	case errors.Is(e, ingress.ErrRateLimited):
		return "source-rate-limited"
	case errors.Is(e, ingress.ErrGone):
		return "source-missing"
	case errors.Is(e, ingress.ErrRuleUnknown):
		return "external-outcome-unknown"
	case errors.Is(e, ingress.ErrRuleConflict), errors.Is(e, store.ErrIngressChanged):
		return "source-route-conflict"
	default:
		return "inbound-observation-unavailable"
	}
}
func (s *loginHandler) inboundHost(ctx context.Context, a store.SetupVerificationAuthority, c store.SetupVerificationInboundClaim) (application.MailVerificationBindingResult, error) {
	host, ok := s.install.(verificationHost)
	if !ok {
		return application.MailVerificationBindingResult{}, store.ErrIngressActivationRequired
	}
	work, done := context.WithTimeout(ctx, 25*time.Second)
	defer done()
	r, e := host.ObserveMailVerificationBinding(work, application.MailVerificationBindingRequest{Action: "revalidate", Actor: a.Owner, OperationID: c.Host.OperationID, Receipt: c.Host.Receipt})
	if e != nil {
		return r, e
	}
	if !store.SetupVerificationCanaryHostValid(c.Host, r, time.Now().UTC()) || r.Binding.MailOrigin != s.origin.String() || r.CheckedAt.Before(c.StartedAt) {
		return r, store.ErrIngressChanged
	}
	return r, nil
}

// Start constructs a fixed own-address consent from the current saved draft.
// The body cannot name a receiver, endpoint, credential, raw message or proof.
func (s *loginHandler) startInboundVerification(w http.ResponseWriter, r *http.Request, data setupInboundStore) {
	var input struct {
		OperationID string  `json:"operation_id"`
		Revision    *int64  `json:"revision"`
		SourceID    *string `json:"source_id"`
		MailboxID   *string `json:"mailbox_id"`
		Address     *string `json:"address"`
		Mode        *string `json:"stimulus_mode"`
	}
	if !verificationLedgerBody(w, r, "operation_id revision source_id mailbox_id address stimulus_mode", &input) {
		return
	}
	if input.Revision == nil || input.SourceID == nil || *input.SourceID == "" || input.MailboxID == nil || input.Address == nil || input.Mode == nil || *input.Mode != store.InboundAutomaticPublic && *input.Mode != store.InboundExternalEML || !store.VerificationOperationValid(input.OperationID) {
		loginError(w, 400, "invalid-verification")
		return
	}
	a, ok := s.checksAuthority(w, r)
	if !ok {
		return
	}
	if !s.checksAuthoritySame(w, r, a) {
		return
	}
	request := store.SetupVerificationRequest{OperationID: input.OperationID, Revision: *input.Revision, SourceID: *input.SourceID, MailboxID: *input.MailboxID, Address: *input.Address, Effects: []store.SetupVerificationConsent{{Kind: "inbound-canary", Sender: *input.Address, Recipient: *input.Address, StimulusMode: *input.Mode}}}
	var view store.SetupVerificationView
	var created bool
	e := inboundDB(r.Context(), func(ctx context.Context) error {
		var e error
		view, created, e = data.StartSetupVerification(ctx, a, request)
		return e
	})
	if e != nil {
		inboundError(w, e)
		return
	}
	if !created {
		if s.checksAuthoritySame(w, r, a) {
			verificationLedgerReply(w, view)
		}
		return
	}
	// Reuse only the normal B capture primitive, not D material or its SMTP path.
	(&setupCanaryHandler{s: s}).capturePrepared(w, r, data, a, input.OperationID, view.Version)
}

func (s *loginHandler) inboundVerification(w http.ResponseWriter, r *http.Request) {
	data, ok := s.store.(setupInboundStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	if r.Method == http.MethodGet && (r.URL.Path == "/api/setup/verification/inbound" || r.URL.Path == "/api/setup/verification/inbound/message") {
		operation, e := parseVerificationQuery(r)
		if e != nil {
			loginError(w, 400, "invalid-verification")
			return
		}
		a, ok := s.checksAuthority(w, r)
		if !ok {
			return
		}
		if strings.HasSuffix(r.URL.Path, "/message") {
			var raw []byte
			e = inboundDB(r.Context(), func(ctx context.Context) error {
				var x error
				raw, x = data.SetupVerificationInboundMessage(ctx, a, operation)
				return x
			})
			if e != nil {
				inboundError(w, e)
				return
			}
			if !s.checksAuthoritySame(w, r, a) {
				return
			}
			w.Header().Set("Content-Type", "message/rfc822")
			w.Header().Set("Content-Disposition", `attachment; filename="anas-source-verification.eml"`)
			w.WriteHeader(200)
			_, _ = w.Write(raw)
			return
		}
		var view store.SetupVerificationInboundView
		e = inboundDB(r.Context(), func(ctx context.Context) error {
			var x error
			view, x = data.SetupVerificationInboundHistory(ctx, a, operation)
			return x
		})
		if e != nil {
			inboundError(w, e)
			return
		}
		if s.checksAuthoritySame(w, r, a) {
			inboundReply(w, view)
		}
		return
	}
	if r.Method != http.MethodPost {
		loginError(w, 405, "method-not-allowed")
		return
	}
	if !s.verificationOrigin(w, r) {
		return
	}
	if r.URL.Path == "/api/setup/verification/inbound" {
		s.startInboundVerification(w, r, data)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/setup/verification/inbound/")
	if action == "reconcile" {
		s.reconcileInboundVerification(w, r, data)
		return
	}
	var input struct {
		OperationID string  `json:"operation_id"`
		Version     *int64  `json:"version"`
		GateVersion *int64  `json:"gate_version"`
		Mode        *string `json:"stimulus_mode"`
	}
	if !verificationLedgerBody(w, r, "operation_id version gate_version stimulus_mode", &input) {
		return
	}
	if input.Version == nil || *input.Version < 1 || input.GateVersion == nil || *input.GateVersion < 1 || input.Mode == nil || *input.Mode != store.InboundAutomaticPublic && *input.Mode != store.InboundExternalEML || !store.VerificationOperationValid(input.OperationID) {
		loginError(w, 400, "invalid-verification")
		return
	}
	a, ok := s.checksAuthority(w, r)
	if !ok {
		return
	}
	if action == "cancel" {
		if !s.checksAuthoritySame(w, r, a) {
			return
		}
		var view store.SetupVerificationInboundView
		e := inboundDB(r.Context(), func(ctx context.Context) error {
			var x error
			view, x = data.CancelSetupVerificationInbound(ctx, a, input.OperationID, *input.GateVersion)
			return x
		})
		if e != nil {
			inboundError(w, e)
			return
		}
		if s.checksAuthoritySame(w, r, a) {
			inboundReply(w, view)
		}
		return
	}
	cleanup := action == "close-source-route" || action == "close-public-rule"
	if store.IngressActivationActionBudget(action) == 0 {
		loginError(w, 400, "invalid-verification")
		return
	}
	var claim store.SetupVerificationInboundClaim
	e := inboundDB(r.Context(), func(ctx context.Context) error {
		var x error
		if cleanup {
			claim, x = data.ClaimIngressCanaryCleanup(ctx, a, input.OperationID, *input.GateVersion, action)
		} else {
			claim, x = data.ClaimSetupVerificationInbound(ctx, a, input.OperationID, *input.Version, *input.GateVersion, action, *input.Mode)
		}
		return x
	})
	if e != nil {
		inboundError(w, e)
		return
	}
	resolved := false
	failure := "inbound-observation-unavailable"
	defer func() {
		if !resolved {
			negative, done := context.WithTimeout(context.Background(), 3*time.Second)
			defer done()
			_ = data.FailSetupVerificationInbound(negative, claim, failure)
		}
	}()
	live, done := context.WithDeadline(r.Context(), claim.Host.LeaseUntil)
	defer done()
	request := r.WithContext(live)
	var view store.SetupVerificationInboundView
	switch action {
	case "prepare":
		if _, e = s.inboundHost(live, a, claim); e != nil {
			break
		}
		reads, stop := context.WithTimeout(live, 30*time.Second)
		var actual store.IngressActivationRead
		actual, e = s.readInboundActivation(reads, claim)
		stop()
		if e != nil {
			break
		}
		var after application.MailVerificationBindingResult
		after, e = s.inboundHost(live, a, claim)
		if e != nil {
			break
		}
		if !s.checksAuthoritySame(w, request, a) {
			failure = "authorization-changed"
			return
		}
		e = inboundDB(live, func(ctx context.Context) error {
			var x error
			view, x = data.RecordSetupVerificationInboundPreparation(ctx, a, claim, actual, after)
			return x
		})
	case "public-send":
		view, e = s.sendInboundPublic(w, request, data, a, claim)
		if e == errInboundResponseWritten {
			failure = "authorization-changed"
			return
		}
	case "activate":
		view, e = s.activateInboundPublic(w, request, data, a, claim)
		if e == errInboundResponseWritten {
			failure = "authorization-changed"
			return
		}
	default:
		var actual store.IngressActivationExternalResult
		authorize := func(ctx context.Context) error {
			if cleanup {
				if !s.checksAuthoritySame(w, request, a) {
					return errInboundResponseWritten
				}
				checked := time.Now().UTC()
				return inboundDB(ctx, func(q context.Context) error { return data.AuthorizeIngressCanaryCleanup(q, a, claim, checked) })
			}
			before, x := s.inboundHost(ctx, a, claim)
			if x != nil {
				return x
			}
			if !s.checksAuthoritySame(w, request, a) {
				return errInboundResponseWritten
			}
			return inboundDB(ctx, func(q context.Context) error { return data.AuthorizeIngressActivationStep(q, a, claim, before) })
		}
		actual, e = s.applyInboundStep(live, data, a, claim, authorize)
		if e == errInboundResponseWritten {
			failure = "authorization-changed"
			return
		}
		if e != nil {
			break
		}
		if cleanup {
			if !s.checksAuthoritySame(w, request, a) {
				failure = "authorization-changed"
				return
			}
			e = inboundDB(live, func(ctx context.Context) error { return data.FinishIngressCanaryCleanup(ctx, a, claim, actual) })
			if e != nil {
				break
			}
			if !s.checksAuthoritySame(w, request, a) {
				failure = "authorization-changed"
				return
			}
			resolved = true
			reply(w, 200, map[string]any{"schema": "anas.mail-ingress-canary-closure/v1", "operation_id": input.OperationID, "action": action, "state": "observed", "original_rule_retained": actual.Preserved, "enabled": false})
			return
		}
		var after application.MailVerificationBindingResult
		after, e = s.inboundHost(live, a, claim)
		if e != nil {
			break
		}
		if !s.checksAuthoritySame(w, request, a) {
			failure = "authorization-changed"
			return
		}
		e = inboundDB(live, func(ctx context.Context) error {
			var x error
			view, x = data.FinishIngressActivationStep(ctx, a, claim, actual, after)
			return x
		})
	}
	if e != nil {
		failure = inboundReason(e)
		inboundError(w, e)
		return
	}
	if !s.checksAuthoritySame(w, request, a) {
		failure = "authorization-changed"
		return
	}
	// Only a committed current record is returned. An in-memory producer success
	// cannot escape after a target/draft/lease invalidation during the DB step.
	if view.OperationID != claim.Host.OperationID || view.Version != claim.Host.Version+1 || view.RequiresRevalidation {
		failure = "inbound-response-invalid"
		loginError(w, 409, "verification-changed")
		return
	}
	resolved = true
	inboundReply(w, view)
}

var errInboundResponseWritten = errors.New("inbound authority response already written")

func (s *loginHandler) applyInboundStep(ctx context.Context, data setupInboundStore, a store.SetupVerificationAuthority, c store.SetupVerificationInboundClaim, authorize ingress.ActivationAuthorize) (store.IngressActivationExternalResult, error) {
	var zero store.IngressActivationExternalResult
	entry, e := s.inboundEntry(c)
	if e != nil {
		return zero, e
	}
	runtime, ok := s.sources.(*ingressRuntime)
	if !ok {
		return zero, store.ErrIngressActivationRequired
	}
	var actual []store.IngressRoute
	if e = inboundDB(ctx, func(q context.Context) error {
		var x error
		actual, x = data.SetupVerificationInboundRoutes(q, a, c)
		return x
	}); e != nil {
		return zero, e
	}
	routes := []ingress.Route{}
	for _, r := range actual {
		routes = append(routes, ingress.Route{Address: r.Address, MailboxID: r.MailboxID, OwnerAnchor: r.OwnerAnchor, ClaimVersion: r.ClaimVersion})
	}
	work := store.IngressActivationContext(ctx, c)
	switch c.Action {
	case "source-route", "close-source-route":
		return entry.client.ApplyActivationRoutes(work, runtime.store, c, routes, authorize)
	case "destination":
		if entry.forwardReader == nil {
			return zero, store.ErrIngressActivationRequired
		}
		return entry.forwardReader.ApplyActivationDestination(work, runtime.store, c, authorize)
	case "public-rule", "close-public-rule":
		if entry.public != nil {
			return entry.public.ApplyActivationRule(work, runtime.store, c, routes, authorize)
		}
		if entry.forwardReader != nil {
			return entry.forwardReader.ApplyActivationForward(work, runtime.store, c, authorize)
		}
		// A direct relay has no provider rule to mutate, but still consumes a real
		// current authority check and records only this explicit not-applicable fact.
		if entry.spec.Provider != "cloud-relay" {
			return zero, store.ErrIngressActivationRequired
		}
		at := time.Now().UTC()
		if e = authorize(work); e != nil {
			return zero, e
		}
		return store.IngressActivationExternalResult{SourceID: c.SourceID, Generation: c.Generation, Action: c.Action, Address: c.Target.Address, StartedAt: at, CheckedAt: time.Now().UTC(), NotApplicable: true, Removed: c.Action == "close-public-rule"}, nil
	}
	return zero, store.ErrSetupVerificationInvalid
}

func (s *loginHandler) sendInboundPublic(w http.ResponseWriter, r *http.Request, data setupInboundStore, a store.SetupVerificationAuthority, c store.SetupVerificationInboundClaim) (store.SetupVerificationInboundView, error) {
	var zero store.SetupVerificationInboundView
	var scope sourceproof.Scope
	if e := inboundDB(r.Context(), func(ctx context.Context) error {
		var e error
		scope, e = data.SetupVerificationInboundPublicScope(ctx, a, c)
		return e
	}); e != nil {
		return zero, e
	}
	pre, stop := context.WithTimeout(r.Context(), 60*time.Second)
	before, e := s.observeInboundPublic(pre, c, scope, nil)
	stop()
	if e != nil {
		return zero, e
	}
	host, e := s.inboundHost(r.Context(), a, c)
	if e != nil {
		return zero, e
	}
	if !s.checksAuthoritySame(w, r, a) {
		return zero, errInboundResponseWritten
	}
	var d store.SetupVerificationPublicDispatch
	if e = inboundDB(r.Context(), func(ctx context.Context) error {
		var x error
		d, x = data.BeginSetupVerificationPublicSend(ctx, a, c, before, host)
		return x
	}); e != nil {
		return zero, e
	}
	attempt, e := newPublicSMTPAttempt(d, time.Now().UTC())
	if e != nil {
		return zero, e
	}
	client, e := newPublicSMTPClient(s.origin.Hostname())
	if e != nil {
		return zero, e
	}
	result := client.submit(r.Context(), attempt)
	// Persist the same one-call result before any further observation; unknown
	// DB acknowledgement consumes the dispatch and cannot start another send.
	if e = inboundDB(context.WithoutCancel(r.Context()), func(ctx context.Context) error { return data.RecordSetupVerificationPublicSMTP(ctx, d, result) }); e != nil {
		return zero, e
	}
	if result.State != "accepted" {
		// Stage and Reason are fixed classifications, never server text.
		return zero, fmt.Errorf("%w: public SMTP %s at %s: %s", store.ErrIngressActivationRequired, result.State, result.Stage, result.Reason)
	}
	post, stop := context.WithTimeout(r.Context(), 60*time.Second)
	after, e := s.observeInboundPublic(post, c, scope, &before.Peer)
	stop()
	if e != nil {
		return zero, e
	}
	host, e = s.inboundHost(r.Context(), a, c)
	if e != nil {
		return zero, e
	}
	if !s.checksAuthoritySame(w, r, a) {
		return zero, errInboundResponseWritten
	}
	var view store.SetupVerificationInboundView
	e = inboundDB(r.Context(), func(ctx context.Context) error {
		var x error
		view, x = data.CompleteSetupVerificationPublicSend(ctx, a, d, after, host)
		return x
	})
	return view, e
}
func (s *loginHandler) activateInboundPublic(w http.ResponseWriter, r *http.Request, data setupInboundStore, a store.SetupVerificationAuthority, c store.SetupVerificationInboundClaim) (store.SetupVerificationInboundView, error) {
	var zero store.SetupVerificationInboundView
	if _, e := s.inboundHost(r.Context(), a, c); e != nil {
		return zero, e
	}
	host, ok := s.install.(ingressPublicationHost)
	if !ok {
		return zero, store.ErrIngressActivationRequired
	}
	var scope sourceproof.Scope
	if e := inboundDB(r.Context(), func(ctx context.Context) error {
		var e error
		scope, e = data.SetupVerificationInboundPublicScope(ctx, a, c)
		return e
	}); e != nil {
		return zero, e
	}
	var reads store.IngressActivationRead
	var public sourceproof.PublicObservation
	var failures [2]error
	var wg sync.WaitGroup
	wg.Add(2)
	work, stop := context.WithTimeout(r.Context(), 60*time.Second)
	go func() {
		defer wg.Done()
		q, done := context.WithTimeout(work, 30*time.Second)
		defer done()
		reads, failures[0] = s.readInboundActivation(q, c)
	}()
	go func() { defer wg.Done(); public, failures[1] = s.observeInboundPublic(work, c, scope, nil) }()
	wg.Wait()
	stop()
	if e := errors.Join(failures[:]...); e != nil {
		return zero, e
	}
	bind, done := context.WithTimeout(r.Context(), 25*time.Second)
	result, e := host.ObserveMailPublicationBinding(bind, application.MailPublicationBindingRequest{Action: "bind", Actor: a.Owner, OperationID: c.Host.OperationID, SourceID: c.SourceID, Generation: c.Generation, Receipt: c.Host.Receipt})
	done()
	if e != nil {
		return zero, e
	}
	if !s.checksAuthoritySame(w, r, a) {
		return zero, errInboundResponseWritten
	}
	var view store.SetupVerificationInboundView
	e = inboundDB(r.Context(), func(ctx context.Context) error {
		var x error
		view, x = data.ActivateSetupVerificationInbound(ctx, a, c, reads, public, result)
		return x
	})
	return view, e
}

// Explicit current-admin reconciliation is read-only toward the source and
// provider. It can record the original operation's actual outcome, never issue
// a new external mutation or restore the expired run's canary authority.
func (s *loginHandler) reconcileInboundVerification(w http.ResponseWriter, r *http.Request, data setupInboundStore) {
	var input struct {
		OperationID string `json:"operation_id"`
		Action      string `json:"action"`
	}
	if !verificationLedgerBody(w, r, "operation_id action", &input) {
		return
	}
	switch input.Action {
	case "source-route", "destination", "public-rule", "close-source-route", "close-public-rule":
	default:
		loginError(w, 400, "invalid-verification")
		return
	}
	a, ok := s.checksAuthority(w, r)
	if !ok {
		return
	}
	var claim store.SetupVerificationInboundClaim
	e := inboundDB(r.Context(), func(ctx context.Context) error {
		var x error
		claim, x = data.IngressCanaryReconciliation(ctx, a, input.OperationID, input.Action)
		return x
	})
	if e != nil {
		inboundError(w, e)
		return
	}
	entry, e := s.inboundEntry(claim)
	if e != nil {
		inboundError(w, e)
		return
	}
	runtime, ok := s.sources.(*ingressRuntime)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	var worker *ingress.CloudflareRules
	if entry.public != nil {
		worker = entry.public.Client
	}
	actual, e := ingress.ReadActivationReconciliation(r.Context(), entry.client, worker, entry.forwardReader, runtime.store, claim)
	if e != nil {
		inboundError(w, e)
		return
	}
	if !s.checksAuthoritySame(w, r, a) {
		return
	}
	e = inboundDB(r.Context(), func(ctx context.Context) error { return data.RecordIngressCanaryReconciliation(ctx, a, claim, actual) })
	if e != nil {
		inboundError(w, e)
		return
	}
	if !s.checksAuthoritySame(w, r, a) {
		return
	}
	reply(w, 200, map[string]any{"schema": "anas.mail-ingress-reconciliation/v1", "operation_id": input.OperationID, "action": input.Action, "state": "historical-readback-observed", "enabled": false})
}
