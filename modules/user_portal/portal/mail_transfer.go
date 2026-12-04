package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"reflect"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
)

// New, purpose-specific phase limits. Existing Portal routes retain their
// original server deadline; these routes explicitly set their own write limit.
const transferPortalReadBudget = 65 * time.Second
const transferPortalPrepareBudget = 260 * time.Second
const transferPortalCommitBudget = 540 * time.Second

type portalTransferDirectory interface {
	TransferPerson(context.Context, string) (Person, error)
	PrepareTransferAccount(context.Context, transferJournalRecord, func() error) (directorymail.PrimaryRegistration, error)
	ObserveTransferAccount(context.Context, transferJournalRecord, *directorymail.TransferRecord) (transferDirectoryObservation, error)
	ApplyTransferCreation(context.Context, transferJournalRecord, directorymail.TransferRecord, string, func() error) (transferDirectoryObservation, error)
}
type portalTransferSession struct {
	ID, SessionID, Actor, ActorGUID, ConfigVersion, ReviewSHA256 string
	Expires                                                      time.Time
}
type portalTransferCoordinator struct {
	journal   *transferJournal
	mu        sync.Mutex
	authority map[string]portalTransferSession
}

func newPortalTransferCoordinator(j *transferJournal) *portalTransferCoordinator {
	return &portalTransferCoordinator{journal: j, authority: map[string]portalTransferSession{}}
}
func transferDeadline(w http.ResponseWriter, r *http.Request, budget time.Duration) (*http.Request, context.CancelFunc) {
	// ResponseController changes only this new route's current connection deadline.
	if e := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(budget + 5*time.Second)); e != nil {
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		return r.WithContext(ctx), func() {}
	}
	ctx, cancel := context.WithTimeout(r.Context(), budget)
	return r.WithContext(ctx), cancel
}
func (s *Server) transferEnabled() bool {
	_, ok := s.directory.(portalTransferDirectory)
	return ok && s.transfers != nil && s.transfers.journal != nil && s.creationEnabled() && s.config.Mail != nil && s.credentialsEnabled()
}

// This checks Portal's actual memory session, current IAM account, and the
// current AD group GUID. A Core service ticket has no personnel authority.
func (s *Server) transferSessionAuthority(ctx context.Context, id, actor, guid string) (Session, error) {
	var zero Session
	v, ok := s.store.get(id)
	if !ok || v.Anonymous || v.Subject != actor || v.DirectoryGUID != guid || !s.recentSession(v) || !s.transferEnabled() {
		return zero, errDenied
	}
	auth, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if _, e := s.oidc.account(auth, v.Authentication); e != nil {
		return zero, errDenied
	}
	d, ok := s.directory.(portalTransferDirectory)
	if !ok {
		return zero, errDenied
	}
	p, e := d.TransferPerson(auth, actor)
	if e != nil || p.Anchor != actor || p.GUID != guid || !p.canAuthenticate(v.Authentication) || !s.administrator(p) || auth.Err() != nil {
		return zero, errDenied
	}
	next, ok := s.store.get(id)
	if !ok || next.Anonymous || next.DirectoryGUID != guid || next.Subject != actor || next.Family != v.Family || next.LoginGeneration != v.LoginGeneration || !s.recentSession(next) {
		return zero, errDenied
	}
	return next, nil
}
func (s *Server) transferBrowserAuthority(w http.ResponseWriter, r *http.Request, write bool) (Session, error) {
	v, ok := s.session(r)
	if r.Context().Err() != nil || !ok || v.Anonymous {
		return Session{}, errDenied
	}
	if write && !s.csrf(r, v) {
		return Session{}, errDenied
	}
	return s.transferSessionAuthority(r.Context(), v.ID, v.Subject, v.DirectoryGUID)
}
func (s *Server) bindTransferSession(r transferJournalRecord, v Session, confirmedReview bool) error {
	if s.transfers == nil || r.Actor != v.Subject || r.ActorGUID != v.DirectoryGUID || r.PortalConfigVersion != s.digest || !s.recentSession(v) {
		return errDenied
	}
	id, e := newTransferUUID()
	if e != nil {
		return errDenied
	}
	expiry := time.Now().UTC().Add(90 * time.Second)
	if v.Expires.Before(expiry) {
		expiry = v.Expires
	}
	recentAt := v.AuthTime
	if v.VerifiedAt.After(recentAt) {
		recentAt = v.VerifiedAt
	}
	if until := recentAt.Add(s.config.RecentWindow); until.Before(expiry) {
		expiry = until
	}
	s.transfers.mu.Lock()
	defer s.transfers.mu.Unlock()
	now := time.Now()
	for id, a := range s.transfers.authority {
		if !a.Expires.After(now) {
			delete(s.transfers.authority, id)
		}
	}
	if len(s.transfers.authority) >= 128 {
		if _, ok := s.transfers.authority[r.ID]; !ok {
			return errDenied
		}
	}
	reviewSHA := ""
	if confirmedReview && r.Review != nil {
		raw, _ := json.Marshal(r.Review)
		digest := sha256.Sum256(raw)
		reviewSHA = hex.EncodeToString(digest[:])
	}
	s.transfers.authority[r.ID] = portalTransferSession{ID: id, SessionID: v.ID, Actor: r.Actor, ActorGUID: r.ActorGUID, ConfigVersion: s.digest, ReviewSHA256: reviewSHA, Expires: expiry}
	return nil
}
func newTransferUUID() (string, error) {
	raw := make([]byte, 16)
	if _, e := rand.Read(raw); e != nil {
		return "", e
	}
	raw[6] = raw[6]&15 | 64
	raw[8] = raw[8]&63 | 128
	return guidString(raw)
}
func (s *Server) transferPeerAuthority(ctx context.Context, record transferJournalRecord, request directorymail.TransferPeerRequest, inspect bool) (directorymail.TransferPeerAuthority, error) {
	var out directorymail.TransferPeerAuthority
	if s.transfers == nil {
		return out, errDenied
	}
	s.transfers.mu.Lock()
	binding, ok := s.transfers.authority[record.ID]
	s.transfers.mu.Unlock()
	if !ok || !binding.Expires.After(time.Now()) || binding.Actor != record.Actor || binding.ActorGUID != record.ActorGUID || request.Actor != record.Actor || request.ActorGUID != record.ActorGUID || binding.ConfigVersion != s.digest || record.PortalConfigVersion != s.digest || !inspect && binding.ID != request.AuthorizationID {
		return out, errDenied
	}
	if _, e := s.transferSessionAuthority(ctx, binding.SessionID, binding.Actor, binding.ActorGUID); e != nil {
		return out, e
	}
	s.transfers.mu.Lock()
	latest, ok := s.transfers.authority[record.ID]
	s.transfers.mu.Unlock()
	if !ok || latest != binding || !binding.Expires.After(time.Now()) || !request.MailExpiresAt.After(time.Now()) || ctx.Err() != nil {
		return out, errDenied
	}
	expiry := binding.Expires
	if request.MailExpiresAt.Before(expiry) {
		expiry = request.MailExpiresAt
	}
	out = directorymail.TransferPeerAuthority{ID: binding.ID, ActorGUID: binding.ActorGUID, PreparationID: record.ID, PortalConfigVersion: s.digest, CheckedAt: time.Now().UTC(), ExpiresAt: expiry}
	return out, nil
}
func (s *Server) transferRecordStep(old transferJournalRecord, phase, step, code string, obs *transferDirectoryObservation) (transferJournalRecord, error) {
	next := cloneTransferRecord(old)
	next.Revision++
	next.UpdatedAt = time.Now().UTC()
	next.Phase, next.Step, next.Result = phase, step, code
	if obs != nil && obs.Registration.MailboxID != "" {
		reg := obs.Registration
		stage := "prepared"
		switch reg.Stage {
		case "creating":
			stage = "creating"
		case "account_created":
			stage = "account-created"
		case "complete":
			stage = "complete"
		}
		next.Preparation = &directorymail.TransferPreparation{Schema: directorymail.TransferPreparationSchema, ID: old.ID, Version: next.Revision, ActorGUID: old.ActorGUID, Address: reg.Address, ToOwner: reg.Owner, ToMailbox: reg.MailboxID, ToCreationOperation: reg.OperationID, ToMailboxVersion: reg.Version, PortalConfigVersion: old.PortalConfigVersion, Username: old.Account.Username, DisplayName: old.Account.Profile.DisplayName, Stage: stage, CreatedAt: old.CreatedAt}
		if obs.PersonPresent {
			next.PersonGUID = obs.PersonGUID
		}
	}
	if e := s.transfers.journal.append(old.Revision, next); e != nil {
		return old, e
	}
	return next, nil
}
func transferPublicResult(r transferJournalRecord) directorymail.TransferPeerResult {
	digest := ""
	if r.Review != nil {
		raw, _ := json.Marshal(r.Review)
		sum := sha256.Sum256(raw)
		digest = hex.EncodeToString(sum[:])
	}
	return directorymail.TransferPeerResult{Review: r.Review, ReviewSHA256: digest, Schema: "anas.mail-address-transfer-result/v1", PreparationID: r.ID, Phase: r.Phase, Revision: r.Revision, Preparation: r.Preparation, PersonGUID: r.PersonGUID, RequiresPasswordReset: r.PersonGUID != "", Reason: r.Result}
}

// transferPrepareRefused reports a preparation refused before any directory
// write. It is final: recovery never turns it into a prepared account.
func transferPrepareRefused(r transferJournalRecord) bool {
	return r.Phase == "unknown" && r.Step == "prepare" && r.Result == "conflict" && r.Preparation == nil
}

func (s *Server) prepareMailTransfer(w http.ResponseWriter, r *http.Request) {
	r, cancel := transferDeadline(w, r, transferPortalPrepareBudget)
	defer cancel()
	v, e := s.transferBrowserAuthority(w, r, true)
	if e != nil {
		failure(w, 403, "access_denied")
		return
	}
	var in struct {
		OperationID string     `json:"operation_id"`
		Account     NewAccount `json:"account"`
	}
	if r.URL.RawQuery != "" || !decode(r, &in) || !directorymail.TransferUUID(in.OperationID) || !in.Account.valid(s.config.MailDomain) {
		failure(w, 400, "invalid_request")
		return
	}
	if !s.writes.TryLock() {
		failure(w, 409, "operation_busy")
		return
	}
	defer s.writes.Unlock()
	record, e := s.transfers.journal.read(in.OperationID)
	if errors.Is(e, os.ErrNotExist) {
		owner, e := newTransferUUID()
		if e != nil {
			failure(w, 503, "identity_unavailable")
			return
		}
		now := time.Now().UTC()
		record = transferJournalRecord{Schema: transferJournalSchema, ID: in.OperationID, Revision: 1, CreatedAt: now, UpdatedAt: now, Actor: v.Subject, ActorGUID: v.DirectoryGUID, PortalConfigVersion: s.digest, Account: in.Account, TargetOwner: owner, Phase: "intent"}
		if s.transfers.journal.append(0, record) != nil {
			failure(w, 503, "coordination_unavailable")
			return
		}
	} else if e != nil {
		failure(w, 503, "coordination_unavailable")
		return
	}
	if record.Actor != v.Subject || record.ActorGUID != v.DirectoryGUID || record.PortalConfigVersion != s.digest || record.Account != in.Account {
		failure(w, 409, "operation_conflict")
		return
	}
	if record.Phase == "intent" {
		// The journal start is durable before the first AD write. Any lost response
		// is reconciled by readback, never by calling PrepareAccount a second time.
		record, e = s.transferRecordStep(record, "prepare-started", "prepare", "", nil)
		if e != nil {
			failure(w, 503, "coordination_unavailable")
			return
		}
		if _, e = s.transferSessionAuthority(r.Context(), v.ID, v.Subject, v.DirectoryGUID); e == nil {
			reg, err := s.directory.(portalTransferDirectory).PrepareTransferAccount(r.Context(), record, func() error {
				_, e := s.transferSessionAuthority(r.Context(), v.ID, v.Subject, v.DirectoryGUID)
				return e
			})
			if err == nil {
				record, e = s.transferRecordStep(record, "prepared", "prepare", "prepared", &transferDirectoryObservation{Registration: reg})
			} else if errors.Is(err, directorymail.ErrConflict) {
				// The username or UPN is taken; nothing was written.
				record, e = s.transferRecordStep(record, "unknown", "prepare", "conflict", nil)
			} else {
				record, e = s.transferRecordStep(record, "unknown", "prepare", "not-confirmed", nil)
			}
		} else {
			record, e = s.transferRecordStep(record, "unknown", "prepare", "not-confirmed", nil)
		}
		if e != nil {
			failure(w, 503, "coordination_unavailable")
			return
		}
	}
	if transferPrepareRefused(record) {
		failure(w, 409, "username_unavailable")
		return
	}
	if record.Phase == "prepare-started" || record.Phase == "unknown" && record.Step == "prepare" {
		record, e = s.recoverPortalTransfer(r.Context(), record)
		if e != nil {
			failure(w, 503, "observation_unavailable")
			return
		}
	}
	if s.bindTransferSession(record, v, false) != nil {
		failure(w, 403, "access_denied")
		return
	}
	respond(w, 200, transferPublicResult(record))
}
func (s *Server) authorizeMailTransfer(w http.ResponseWriter, r *http.Request) {
	r, cancel := transferDeadline(w, r, transferPortalReadBudget)
	defer cancel()
	v, e := s.transferBrowserAuthority(w, r, true)
	if e != nil {
		failure(w, 403, "access_denied")
		return
	}
	var in struct {
		Version   uint64 `json:"version"`
		Confirmed *bool  `json:"confirmed"`
	}
	id := r.PathValue("id")
	if r.URL.RawQuery != "" || !directorymail.TransferUUID(id) || !decode(r, &in) || in.Confirmed == nil {
		failure(w, 400, "invalid_request")
		return
	}
	record, e := s.transfers.journal.read(id)
	if e != nil || record.Revision != in.Version || record.Actor != v.Subject || record.ActorGUID != v.DirectoryGUID || record.PortalConfigVersion != s.digest {
		failure(w, 409, "operation_conflict")
		return
	}
	// Before Mail publishes the tuple, confirmed:false only renews this session's
	// short authority (expiry or restart); it can never count as confirmation.
	// Once the tuple exists, only an explicit confirmation may replace authority.
	if *in.Confirmed != (record.Review != nil) {
		code := "review_binding_required"
		if record.Review != nil {
			code = "review_confirmation_required"
		}
		failure(w, 409, code)
		return
	}
	if s.bindTransferSession(record, v, *in.Confirmed) != nil {
		failure(w, 403, "access_denied")
		return
	}
	respond(w, 200, transferPublicResult(record))
}
func (s *Server) readMailTransfer(w http.ResponseWriter, r *http.Request) {
	r, cancel := transferDeadline(w, r, transferPortalReadBudget)
	defer cancel()
	v, e := s.transferBrowserAuthority(w, r, false)
	if e != nil {
		failure(w, 403, "access_denied")
		return
	}
	id := r.PathValue("id")
	if r.URL.RawQuery != "" || !directorymail.TransferUUID(id) {
		failure(w, 400, "invalid_request")
		return
	}
	record, e := s.transfers.journal.read(id)
	if e != nil || record.Actor != v.Subject || record.ActorGUID != v.DirectoryGUID {
		failure(w, 404, "not_found")
		return
	}
	// This GET reads only the durable operation; it does not query the peer, AD
	// creation state, reserve a mailbox, or restart any effect. Outer auth is real.
	respond(w, 200, transferPublicResult(record))
}
func (s *Server) recoverPortalTransfer(ctx context.Context, record transferJournalRecord) (transferJournalRecord, error) {
	obs, e := s.directory.(portalTransferDirectory).ObserveTransferAccount(ctx, record, record.Proof)
	if e != nil {
		return record, e
	}
	reg := obs.Registration
	if reg.Owner != record.TargetOwner || reg.Address == "" {
		return record, errDenied
	}
	if record.Preparation != nil && (reg.MailboxID != record.Preparation.ToMailbox || reg.OperationID != record.Preparation.ToCreationOperation) {
		return record, errDenied
	}
	phase := ""
	switch record.Step {
	case "prepare":
		if record.Preparation == nil && reg.Stage == "reserved" && reg.ObjectGUID == "" {
			phase = "prepared"
		}
	case "create":
		if reg.Stage == "creating" && obs.PersonPresent {
			phase = "person-observed"
		}
	case "confirm":
		if reg.Stage == "account_created" && obs.PersonPresent && reg.ObjectGUID == record.PersonGUID && obs.PersonGUID == record.PersonGUID {
			phase = "account-created"
		}
	case "complete":
		if reg.Stage == "complete" && obs.PersonPresent && reg.ObjectGUID == record.PersonGUID && obs.PersonGUID == record.PersonGUID {
			phase = "complete"
		}
	}
	if phase == "" {
		return record, nil
	}
	if record.Phase != phase {
		return s.transferRecordStep(record, phase, record.Step, "creation-observed", &obs)
	}
	return record, nil
}
func (s *Server) commitPortalTransfer(ctx context.Context, record transferJournalRecord, request directorymail.TransferPeerRequest) (transferJournalRecord, error) {
	if !s.transferReviewConfirmed(record, request.AuthorizationID) || record.Review == nil || request.Review == nil || request.Proof == nil || !reflect.DeepEqual(record.Review, request.Review) || !transferProofMatchesReview(*request.Proof, *record.Review) {
		return record, errDenied
	}
	need := map[string]string{"create": "prepared", "confirm": "person-observed", "complete": "account-created"}[request.Step]
	if need == "" || record.Phase != need {
		return record, errDenied
	}
	if record.Proof != nil && *record.Proof != *request.Proof {
		return record, errDenied
	}
	next := cloneTransferRecord(record)
	next.Revision++
	next.UpdatedAt = time.Now().UTC()
	next.Phase = request.Step + "-started"
	next.Step = request.Step
	next.Proof = request.Proof
	next.Result = ""
	if s.transfers.journal.append(record.Revision, next) != nil {
		return record, errTransferJournal
	}
	record = next
	check := func() error {
		own, e := s.transferPeerAuthority(ctx, record, request, false)
		if e != nil {
			return e
		}
		if e = s.checkCurrentMailTransferAuthority(ctx, record, request); e != nil {
			return e
		}
		// Both independently observed personnel checks must still be recent when
		// this exact LDAP request starts. Slow checks expire; they are not renewed.
		if time.Since(own.CheckedAt) > 5*time.Second || own.CheckedAt.After(time.Now()) || !time.Now().Before(own.ExpiresAt) {
			return errDenied
		}
		return nil
	}
	obs, e := s.directory.(portalTransferDirectory).ApplyTransferCreation(ctx, record, *request.Proof, request.Step, check)
	phase, code := "unknown", "not-confirmed"
	if e == nil {
		phase = map[string]string{"create": "person-observed", "confirm": "account-created", "complete": "complete"}[request.Step]
		code = "created"
	}
	// Unknown is durable even if the original request context has expired. This
	// local append cannot initiate another network/LDAP operation.
	if e != nil {
		return s.transferRecordStep(record, phase, request.Step, code, nil)
	}
	return s.transferRecordStep(record, phase, request.Step, code, &obs)
}

func (s *Server) transferReviewConfirmed(record transferJournalRecord, authorization string) bool {
	if record.Review == nil || s.transfers == nil {
		return false
	}
	raw, e := json.Marshal(record.Review)
	if e != nil {
		return false
	}
	digest := sha256.Sum256(raw)
	s.transfers.mu.Lock()
	binding, ok := s.transfers.authority[record.ID]
	s.transfers.mu.Unlock()
	return ok && binding.ID == authorization && binding.ReviewSHA256 == hex.EncodeToString(digest[:]) && binding.Expires.After(time.Now())
}
