package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type setupVerificationLedgerStore interface {
	StartSetupVerification(context.Context, store.SetupVerificationAuthority, store.SetupVerificationRequest) (store.SetupVerificationView, bool, error)
	ClaimSetupVerification(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationClaim, error)
	RecordSetupVerificationBinding(context.Context, store.SetupVerificationAuthority, store.SetupVerificationClaim, application.MailVerificationBindingResult) (store.SetupVerificationView, error)
	FailSetupVerification(context.Context, store.SetupVerificationClaim, string) error
	SetupVerification(context.Context, store.SetupVerificationAuthority, string) (store.SetupVerificationView, error)
	InvalidateSetupVerification(context.Context, store.SetupVerificationAuthority, string, int64) error
}

func verificationLedgerError(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, store.ErrSessionDenied):
		loginError(w, 401, "session-unavailable")
	case errors.Is(e, store.ErrSetupVerificationInvalid):
		loginError(w, 400, "invalid-verification")
	case errors.Is(e, store.ErrSetupVerificationNotFound):
		loginError(w, 404, "verification-unavailable")
	case errors.Is(e, store.ErrSetupVerificationConflict), errors.Is(e, store.ErrSetupVerificationBusy), errors.Is(e, store.ErrSetupVerificationTerminal), errors.Is(e, store.ErrSetupConflict):
		loginError(w, 409, "verification-changed")
	case errors.Is(e, store.ErrSetupVerificationCapacity):
		loginError(w, 503, "verification-capacity")
	default:
		loginError(w, 503, "verification-unavailable")
	}
}
func (s *loginHandler) verificationAuthority(w http.ResponseWriter, r *http.Request) (store.SetupVerificationAuthority, bool) {
	person, group, ok := s.setupAccess(w, r)
	if !ok {
		return store.SetupVerificationAuthority{}, false
	}
	session, ok := uniqueCookie(r, sessionCookie)
	if !ok {
		loginError(w, 401, "session-unavailable")
		return store.SetupVerificationAuthority{}, false
	}
	return store.SetupVerificationAuthority{Session: session, Owner: person.Anchor, Group: group}, true
}
func (s *loginHandler) verificationAuthorityUnchanged(w http.ResponseWriter, r *http.Request, original store.SetupVerificationAuthority) bool {
	current, ok := s.verificationAuthority(w, r)
	if !ok {
		return false
	}
	if current != original {
		loginError(w, 403, "administrator-required")
		return false
	}
	return true
}
func verificationLedgerBody(w http.ResponseWriter, r *http.Request, fields string, target any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		loginError(w, 400, "invalid-verification")
		return false
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
	if e != nil || !uniqueInstallJSON(raw, fields) {
		loginError(w, 400, "invalid-verification")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(target) != nil || decoder.Decode(&extra) != io.EOF {
		loginError(w, 400, "invalid-verification")
		return false
	}
	return true
}
func (s *loginHandler) verificationOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.RawQuery != "" || r.URL.ForceQuery || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != s.origin.String() {
		loginError(w, 403, "invalid-origin")
		return false
	}
	return true
}
func verificationLedgerReply(w http.ResponseWriter, view store.SetupVerificationView) {
	view.Enabled = false
	view.CanEnable = false
	reply(w, 200, map[string]any{"schema": "anas.mail-verification-run/v1", "verification": view})
}

// setupVerificationLedger creates only an observe-only run. A successful
// response is a historical runtime-binding observation, never canary success,
// deployment, source activation or a permission to send a test message.
func (s *loginHandler) setupVerificationLedger(w http.ResponseWriter, r *http.Request) {
	data, ok := s.store.(setupVerificationLedgerStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
		return
	}
	if r.Method == http.MethodGet {
		query, e := parseVerificationQuery(r)
		if e != nil {
			loginError(w, 400, "invalid-verification")
			return
		}
		a, ok := s.verificationAuthority(w, r)
		if !ok {
			return
		}
		work, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		view, e := data.SetupVerification(work, a, query)
		if e != nil {
			verificationLedgerError(w, e)
			return
		}
		if !s.verificationAuthorityUnchanged(w, r, a) {
			return
		}
		verificationLedgerReply(w, view)
		return
	}
	if r.Method != http.MethodPost {
		loginError(w, 405, "method-not-allowed")
		return
	}
	if !s.verificationOrigin(w, r) {
		return
	}
	a, ok := s.verificationAuthority(w, r)
	if !ok {
		return
	}
	var input struct {
		OperationID string  `json:"operation_id"`
		Revision    *int64  `json:"revision"`
		SourceID    *string `json:"source_id"`
		MailboxID   *string `json:"mailbox_id"`
		Address     *string `json:"address"`
	}
	if !verificationLedgerBody(w, r, "operation_id revision source_id mailbox_id address", &input) {
		return
	}
	if input.Revision == nil || input.SourceID == nil || input.MailboxID == nil || input.Address == nil || !store.VerificationOperationValid(input.OperationID) {
		loginError(w, 400, "invalid-verification")
		return
	}
	if !s.verificationAuthorityUnchanged(w, r, a) {
		return
	}
	request := store.SetupVerificationRequest{OperationID: input.OperationID, Revision: *input.Revision, SourceID: *input.SourceID, MailboxID: *input.MailboxID, Address: *input.Address, Effects: []store.SetupVerificationConsent{}}
	view, created, e := data.StartSetupVerification(r.Context(), a, request)
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	if !created {
		if !s.verificationAuthorityUnchanged(w, r, a) {
			return
		}
		verificationLedgerReply(w, view)
		return
	}
	s.observeSetupVerification(w, r, data, a, input.OperationID, view.Version)
}
func parseVerificationQuery(r *http.Request) (string, error) {
	q, e := r.URL.Query()["operation_id"]
	if len(q) != 1 || !e || !store.VerificationOperationValid(q[0]) || len(r.URL.Query()) != 1 || r.URL.ForceQuery && r.URL.RawQuery == "" || r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
		return "", store.ErrSetupVerificationInvalid
	}
	// URL.Query silently discards malformed pairs, so require canonical roundtrip.
	if r.URL.RawQuery != "operation_id="+q[0] {
		return "", store.ErrSetupVerificationInvalid
	}
	return q[0], nil
}
func (s *loginHandler) setupVerificationRecheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		loginError(w, 405, "method-not-allowed")
		return
	}
	if !s.verificationOrigin(w, r) {
		return
	}
	a, ok := s.verificationAuthority(w, r)
	if !ok {
		return
	}
	data, ok := s.store.(setupVerificationLedgerStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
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
	if !s.verificationAuthorityUnchanged(w, r, a) {
		return
	}
	s.observeSetupVerification(w, r, data, a, input.OperationID, *input.Version)
}
func (s *loginHandler) observeSetupVerification(w http.ResponseWriter, r *http.Request, data setupVerificationLedgerStore, a store.SetupVerificationAuthority, operation string, version int64) {
	claim, e := data.ClaimSetupVerification(r.Context(), a, operation, version)
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	resolved := false
	failure := "observation_unavailable"
	defer func() {
		if !resolved {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = data.FailSetupVerification(ctx, claim, failure)
		}
	}()
	if !s.verificationAuthorityUnchanged(w, r, a) {
		failure = "authorization-changed"
		return
	}
	host, ok := s.install.(verificationHost)
	if !ok {
		failure = "binding-unavailable"
		loginError(w, 503, "verification-unavailable")
		return
	}
	result, e := host.ObserveMailVerificationBinding(r.Context(), application.MailVerificationBindingRequest{Action: claim.Action, Actor: a.Owner, OperationID: operation, Receipt: claim.Receipt})
	if e != nil {
		failure = "binding-unavailable"
		loginError(w, 503, "verification-unavailable")
		return
	}
	if !s.verificationAuthorityUnchanged(w, r, a) {
		failure = "authorization-changed"
		return
	}
	if result.State == "complete" && (result.Binding == nil || result.Binding.MailOrigin != s.origin.String()) {
		failure = "binding-response-invalid"
		loginError(w, 503, "verification-unavailable")
		return
	}
	view, e := data.RecordSetupVerificationBinding(r.Context(), a, claim, result)
	if e != nil {
		failure = "binding-response-invalid"
		verificationLedgerError(w, e)
		return
	}
	if !s.verificationAuthorityUnchanged(w, r, a) {
		failure = "authorization-changed"
		return
	}
	resolved = true
	verificationLedgerReply(w, view)
}
func (s *loginHandler) setupVerificationCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		loginError(w, 405, "method-not-allowed")
		return
	}
	if !s.verificationOrigin(w, r) {
		return
	}
	a, ok := s.verificationAuthority(w, r)
	if !ok {
		return
	}
	data, ok := s.store.(setupVerificationLedgerStore)
	if !ok {
		loginError(w, 503, "verification-unavailable")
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
	if !s.verificationAuthorityUnchanged(w, r, a) {
		return
	}
	if e := data.InvalidateSetupVerification(r.Context(), a, input.OperationID, *input.Version); e != nil {
		verificationLedgerError(w, e)
		return
	}
	if !s.verificationAuthorityUnchanged(w, r, a) {
		return
	}
	view, e := data.SetupVerification(r.Context(), a, input.OperationID)
	if e != nil {
		verificationLedgerError(w, e)
		return
	}
	if !s.verificationAuthorityUnchanged(w, r, a) {
		return
	}
	verificationLedgerReply(w, view)
}
