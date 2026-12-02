package main

import (
	"context"
	"crypto/tls"
	"net/http"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

const verificationCanaryRequestTimeout = 140 * time.Second
const verificationCanaryWriteTimeout = 145 * time.Second

type setupVerificationCanaryStore interface {
	PrepareSetupVerificationCanary(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationCanaryView, error)
	SetupVerificationCanaryTarget(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationTarget, error)
	BeginSetupVerificationCanary(context.Context, store.SetupVerificationAuthority, store.SetupVerificationClaim, store.MailboxGrant, application.MailVerificationBindingResult) (store.SetupVerificationCanaryDispatch, error)
	RecordSetupVerificationCanary(context.Context, store.SetupVerificationAuthority, store.SetupVerificationCanaryDispatch, store.SetupVerificationCanarySMTPResult, application.MailVerificationBindingResult) (store.SetupVerificationCanaryView, error)
	FailSetupVerificationCanary(context.Context, store.SetupVerificationCanaryDispatch, *store.SetupVerificationCanarySMTPResult, string) error
	SetupVerificationCanary(context.Context, store.SetupVerificationAuthority, string) (store.SetupVerificationCanaryView, error)
}

// Constructed only from prepared private runtime config and the original Mail
// login handler. Registration/long-route context is a separately reviewed hunk.
// There is no input endpoint override, browser proof or completion method.
type setupCanaryHandler struct {
	s    *loginHandler
	smtp *canarySMTPClient
}

func newSetupCanaryHandler(s *loginHandler, cfg dms.ClientConfig, trust *tls.Config) (*setupCanaryHandler, error) {
	if s == nil {
		return nil, store.ErrSetupVerificationInvalid
	}
	native, e := newCanarySMTPClient(cfg, trust)
	if e != nil {
		return nil, e
	}
	return &setupCanaryHandler{s: s, smtp: native}, nil
}
func canaryReply(w http.ResponseWriter, v store.SetupVerificationCanaryView) {
	v.Enabled = false
	v.CanEnable = false
	v.Historical = true
	reply(w, 200, map[string]any{"schema": "anas.mail-verification-canary/v1", "canary": v})
}

// Start saves explicit one-recipient consent and fixed material. Normal A
// capture follows, but no SMTP call is made until a separate explicit Send.
func (h *setupCanaryHandler) Start(w http.ResponseWriter, r *http.Request) {
	s := h.s
	if r.Method != http.MethodPost {
		loginError(w, 405, "method-not-allowed")
		return
	}
	if !s.verificationOrigin(w, r) {
		return
	}
	var input struct {
		OperationID string  `json:"operation_id"`
		Revision    *int64  `json:"revision"`
		SourceID    *string `json:"source_id"`
		MailboxID   *string `json:"mailbox_id"`
		Address     *string `json:"address"`
		Recipient   *string `json:"recipient"`
	}
	if !verificationLedgerBody(w, r, "operation_id revision source_id mailbox_id address recipient", &input) {
		return
	}
	if input.Revision == nil || input.SourceID == nil || input.MailboxID == nil || input.Address == nil || input.Recipient == nil || !store.VerificationOperationValid(input.OperationID) {
		loginError(w, 400, "invalid-verification")
		return
	}
	a, ok := s.checksAuthority(w, r)
	if !ok {
		return
	}
	data, ok := s.store.(setupVerificationCanaryStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	ledger, ok := s.store.(setupVerificationLedgerStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	if !s.checksAuthoritySame(w, r, a) {
		return
	}
	request := store.SetupVerificationRequest{OperationID: input.OperationID, Revision: *input.Revision, SourceID: *input.SourceID, MailboxID: *input.MailboxID, Address: *input.Address, Effects: []store.SetupVerificationConsent{{Kind: "outbound-canary", Sender: *input.Address, Recipient: *input.Recipient}}}
	work, done := context.WithTimeout(r.Context(), 3*time.Second)
	view, created, e := ledger.StartSetupVerification(work, a, request)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	if !created {
		// Exact replay is history only, including after a lost response. It
		// does not implicitly resume preparation, capture, submission or ACK.
		if !s.checksAuthoritySame(w, r, a) {
			return
		}
		verificationLedgerReply(w, view)
		return
	}
	work, done = context.WithTimeout(r.Context(), 3*time.Second)
	canary, e := data.PrepareSetupVerificationCanary(work, a, input.OperationID, view.Version)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	h.capturePrepared(w, r, ledger, a, input.OperationID, canary.Version)
}

// Same B Claim/Record and A25 protocol, with explicit bounded authority/DB
// windows. This captures only the first receipt; it never submits the canary.
func (h *setupCanaryHandler) capturePrepared(w http.ResponseWriter, r *http.Request, ledger setupVerificationLedgerStore, a store.SetupVerificationAuthority, operation string, version int64) {
	s := h.s
	work, done := context.WithTimeout(r.Context(), 3*time.Second)
	claim, e := ledger.ClaimSetupVerification(work, a, operation, version)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	resolved := false
	failure := "binding-unavailable"
	defer func() {
		if !resolved {
			negative, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = ledger.FailSetupVerification(negative, claim, failure)
		}
	}()
	live, stop := context.WithDeadline(r.Context(), claim.LeaseUntil)
	defer stop()
	if !s.checksAuthoritySame(w, r.WithContext(live), a) {
		failure = "authorization-changed"
		return
	}
	host, ok := s.install.(verificationHost)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	work, done = context.WithTimeout(live, 25*time.Second)
	proof, e := host.ObserveMailVerificationBinding(work, application.MailVerificationBindingRequest{Action: claim.Action, Actor: a.Owner, OperationID: claim.OperationID, Receipt: claim.Receipt})
	done()
	if e != nil || !store.SetupVerificationBindingResultValid(proof, time.Now().UTC()) || proof.State != "complete" || proof.Binding.MailOrigin != s.origin.String() {
		failure = "binding-response-invalid"
		loginError(w, 503, "verification-unavailable")
		return
	}
	work, done = context.WithTimeout(live, 3*time.Second)
	view, e := ledger.RecordSetupVerificationBinding(work, a, claim, proof)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	if !s.checksAuthoritySame(w, r.WithContext(live), a) {
		failure = "authorization-changed"
		return
	}
	if view.State != "waiting-producers" {
		resolved = true
		verificationLedgerError(w, store.ErrSetupVerificationTerminal)
		return
	}
	resolved = true
	verificationLedgerReply(w, view)
}

// Prepare permits recovery of an already stored consent if the response from
// Start/preparation was lost. It is explicit and cannot send or regenerate a
// material that already exists; any started/terminal effect remains consumed.
func (h *setupCanaryHandler) Prepare(w http.ResponseWriter, r *http.Request) {
	s := h.s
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
	data, ok := s.store.(setupVerificationCanaryStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	if !s.checksAuthoritySame(w, r, a) {
		return
	}
	work, done := context.WithTimeout(r.Context(), 3*time.Second)
	v, e := data.PrepareSetupVerificationCanary(work, a, input.OperationID, *input.Version)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	if !s.checksAuthoritySame(w, r, a) {
		return
	}
	canaryReply(w, v)
}

// Four fresh admin reads10 each, target+grant DB3+3, freshGrant10, claim3,
// A-before25, atomicbegin3, SMTP20, A-after25, record3 total135s. The negative
// tail is3s: request140/write145 keep every original A25/B60/SMTP20 budget.
// B host lease encloses25+10+3. The fresh effect lease encloses20+25+10+3=58s,
// clamped to original run/receipt/credential; the last auth is after commit.
func (h *setupCanaryHandler) Send(w http.ResponseWriter, r *http.Request) {
	s := h.s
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
	data, ok := s.store.(setupVerificationCanaryStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	ledger, ok := s.store.(setupVerificationLedgerStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	host, ok := s.install.(verificationHost)
	if !ok || h.smtp == nil {
		loginError(w, 503, "verification-unavailable")
		return
	}
	work, done := context.WithTimeout(r.Context(), 3*time.Second)
	target, e := data.SetupVerificationCanaryTarget(work, a, input.OperationID, *input.Version)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	if s.protocol == nil {
		loginError(w, 503, "verification-unavailable")
		return
	}
	work, done = context.WithTimeout(r.Context(), 3*time.Second)
	grant, e := s.protocol.store.MailboxForSession(work, a.Session, target.MailboxID)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	work, done = context.WithTimeout(r.Context(), 10*time.Second)
	grant, e = s.freshGrant(work, grant)
	done()
	if e != nil {
		loginError(w, 403, "verification-unavailable")
		return
	}
	work, done = context.WithTimeout(r.Context(), 3*time.Second)
	claim, e := ledger.ClaimSetupVerification(work, a, input.OperationID, *input.Version)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	resolved := false
	failure := "effect-outcome-unknown"
	var dispatch *store.SetupVerificationCanaryDispatch
	var result *store.SetupVerificationCanarySMTPResult
	defer func() {
		if !resolved {
			negative, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if dispatch != nil {
				_ = data.FailSetupVerificationCanary(negative, *dispatch, result, failure)
			} else {
				_ = ledger.FailSetupVerification(negative, claim, failure)
			}
		}
	}()
	if claim.Action != "revalidate" {
		loginError(w, 409, "verification-changed")
		return
	}
	live, stop := context.WithDeadline(r.Context(), claim.LeaseUntil)
	defer stop()
	observe := func(ctx context.Context) (application.MailVerificationBindingResult, error) {
		c, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		return host.ObserveMailVerificationBinding(c, application.MailVerificationBindingRequest{Action: "revalidate", Actor: a.Owner, OperationID: claim.OperationID, Receipt: claim.Receipt})
	}
	before, e := observe(live)
	if e != nil || !store.SetupVerificationCanaryHostValid(claim, before, time.Now().UTC()) || before.Binding.MailOrigin != s.origin.String() {
		failure = "binding-response-invalid"
		loginError(w, 503, "verification-unavailable")
		return
	}
	// Host observation can consume25s. Revalidate current admin authority after
	// it, immediately before the durable send permit. Begin still independently
	// rejects a host observation older than5s; never refresh its timestamp.
	if !s.checksAuthoritySame(w, r.WithContext(live), a) {
		failure = "authorization-changed"
		return
	}
	work, done = context.WithTimeout(live, 3*time.Second)
	d, e := data.BeginSetupVerificationCanary(work, a, claim, grant, before)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	dispatch = &d
	attempt, e := newCanarySMTPAttempt(d, time.Now().UTC())
	if e != nil {
		loginError(w, 503, "verification-unavailable")
		return
	}
	effect, finish := context.WithDeadline(r.Context(), d.Effect.LeaseUntil)
	defer finish()
	actual := h.smtp.submit(effect, attempt)
	result = &actual
	after, e := observe(effect)
	if e != nil || !store.SetupVerificationCanaryHostValid(d.Host, after, time.Now().UTC()) || after.Binding.MailOrigin != s.origin.String() {
		failure = "binding-response-invalid"
		loginError(w, 503, "verification-unavailable")
		return
	}
	if !s.checksAuthoritySame(w, r.WithContext(effect), a) {
		failure = "authorization-changed"
		return
	}
	work, done = context.WithTimeout(effect, 3*time.Second)
	view, e := data.RecordSetupVerificationCanary(work, a, d, actual, after)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	// This check may terminate an already committed historical observation;
	// it cannot grant another send or extend the dispatch lease.
	if !s.checksAuthoritySame(w, r, a) {
		failure = "authorization-changed"
		return
	}
	if view.OperationID != d.Effect.OperationID || view.EffectID != d.Effect.EffectID || view.Version != d.Effect.Version+1 || view.SMTP == nil || !view.Historical {
		loginError(w, 503, "verification-unavailable")
		return
	}
	if view.RunState != "waiting-producers" || view.State != "observed" || view.SMTP.State != "accepted" {
		resolved = true
		verificationLedgerError(w, store.ErrSetupVerificationTerminal)
		return
	}
	resolved = true
	canaryReply(w, view)
}
func (h *setupCanaryHandler) History(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		loginError(w, 405, "method-not-allowed")
		return
	}
	operation, e := parseVerificationQuery(r)
	if e != nil {
		loginError(w, 400, "invalid-verification")
		return
	}
	a, ok := h.s.checksAuthority(w, r)
	if !ok {
		return
	}
	data, ok := h.s.store.(setupVerificationCanaryStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	work, done := context.WithTimeout(r.Context(), 3*time.Second)
	view, e := data.SetupVerificationCanary(work, a, operation)
	done()
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	if !h.s.checksAuthoritySame(w, r, a) {
		return
	}
	canaryReply(w, view)
}
