package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

const addressTransferRequestBudget = 700 * time.Second
const addressTransferWriteBudget = 710 * time.Second

type addressTransferDirectory interface {
	TransferActorGUID(context.Context, string) (string, error)
	TransferPolicyVersion() string
	TransferClaim(context.Context, string, string, string) (directorymail.TransferClaimFact, error)
	TransferTargetIntent(context.Context, directorymail.TransferPreparation) (directorymail.AccountIntent, error)
	TransferManagementResult(context.Context, string, string, string, directorymail.MailRequest) (directorymail.TransferClaimFact, error)
	TransferRetained(context.Context, directorymail.TransferRecord, string, string, directorymail.AccountIntent, func() error) (string, error)
	ReadTransfer(context.Context, directorymail.TransferRecord, directorymail.AccountIntent) (string, error)
}
type addressTransferStore interface {
	CreateAddressTransfer(context.Context, store.SetupVerificationAuthority, directorymail.TransferReview, directorymail.TransferClaimFact, directorymail.AccountIntent) (store.AddressTransferView, error)
	ReadAddressTransfer(context.Context, store.SetupVerificationAuthority, string) (store.AddressTransferMaterial, error)
	ConfirmAddressTransfer(context.Context, store.SetupVerificationAuthority, string, int64, directorymail.TransferPeerAuthority, ...string) (store.AddressTransferView, error)
	BeginAddressTransferEffect(context.Context, store.SetupVerificationAuthority, string, int64, string) (store.AddressTransferEffect, error)
	RecordAddressTransferEffect(context.Context, store.SetupVerificationAuthority, store.AddressTransferEffect, *directorymail.TransferClaimFact, *directorymail.TransferRecord, *directorymail.TransferPeerResult) (store.AddressTransferView, error)
	UnknownAddressTransferEffect(context.Context, store.AddressTransferEffect, string) error
	AddressTransferAuthority(context.Context, directorymail.TransferAuthorityRequest) (store.AddressTransferCallback, error)
	AddressTransferRecovery(context.Context, store.SetupVerificationAuthority, string) (store.AddressTransferEffect, error)
	RecordAddressTransferReplacement(context.Context, store.SetupVerificationAuthority, string, int64, store.Projection, []store.VerifiedWithdrawalSource, time.Time, ...*sourceproof.NativeReceivingEvidence) (store.AddressTransferView, error)
	MailboxProjection(context.Context, string) (store.Projection, error)
	AddressTransferRevocationPending(context.Context, string, string) (bool, error)
	BindAddressTransferReceivingCoverage(context.Context, store.SetupVerificationAuthority, string, int64, store.Projection, []store.VerifiedWithdrawalSource, *sourceproof.NativeReceivingEvidence) (store.AddressTransferView, error)
	RecordAddressWithdrawal(context.Context, directorymail.TransferRecord, store.VerifiedAddressWithdrawal) (directorymail.TransferRecord, error)
	ReadAddressTransferProof(context.Context, string) (directorymail.TransferRecord, error)
	ForwardRules(context.Context, string, string, string, string, string) ([]store.ForwardRuleIntent, error)
}
type addressTransferHandler struct {
	login             *loginHandler
	data              addressTransferStore
	directory         addressTransferDirectory
	host              addressTransferHost
	peer              addressTransferPeer
	configVersion     string
	baseConfigVersion string
}

func newAddressTransferHandler(login *loginHandler, cfg loginConfig, trust *tls.Config) (*addressTransferHandler, error) {
	if login == nil || login.addresses == nil || login.install == nil || cfg.PortalURL == "" || cfg.DMS == nil {
		return nil, nil
	}
	data, ok := login.store.(addressTransferStore)
	if !ok {
		return nil, errAddressTransfer
	}
	directory, ok := login.addresses.(addressTransferDirectory)
	if !ok {
		return nil, errAddressTransfer
	}
	host, ok := login.install.(addressTransferHost)
	if !ok || cfg.PortalURL == "" {
		return nil, nil
	}
	peer, e := newPortalTransferClient(cfg.PortalURL, trust, host)
	if e != nil {
		return nil, e
	}
	specs := make([]ingress.SourceSpec, 0, len(cfg.Sources))
	for _, s := range cfg.Sources {
		specs = append(specs, s.SourceSpec)
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].ID < specs[j].ID })
	hash := func(native *dms.NativeInboundConfig) (string, error) {
		raw, err := json.Marshal(struct {
			Mail, Issuer, Portal, Policy string
			Sources                      []ingress.SourceSpec
			NativeInbound                *dms.NativeInboundConfig `json:",omitempty"`
		}{cfg.URL, cfg.OIDC.Issuer, cfg.PortalURL, directory.TransferPolicyVersion(), specs, native})
		if err != nil {
			return "", err
		}
		sum := sha256.Sum256(raw)
		return hex.EncodeToString(sum[:]), nil
	}
	current, e := hash(cfg.NativeInbound)
	if e != nil {
		return nil, e
	}
	base, e := hash(nil)
	if e != nil {
		return nil, e
	}
	if actual, ok := data.(store.Store); ok {
		data = actual.WithAddressTransferConfigVersions(current, base)
	}
	return &addressTransferHandler{login: login, data: data, directory: directory, host: host, peer: peer, configVersion: current, baseConfigVersion: base}, nil
}
func transferReply(w http.ResponseWriter, v store.AddressTransferView) {
	reply(w, 200, map[string]any{"schema": "anas.mail-address-transfer-operation/v1", "operation": v})
}
func transferFailure(w http.ResponseWriter, e error) {
	status := 503
	code := "transfer-not-confirmed"
	if errors.Is(e, store.ErrTransferReceivingCoverage) {
		status = http.StatusPreconditionFailed
		code = "transfer-receiving-coverage-required"
	} else if errors.Is(e, store.ErrSessionDenied) || errors.Is(e, directorymail.ErrDenied) {
		status = 403
		code = "transfer-current-authority-required"
	} else if errors.Is(e, directorymail.ErrProtected) {
		status = 409
		code = "transfer-address-protected"
	} else if errors.Is(e, errTransferPortalReview) {
		status = 409
		code = "transfer-portal-review-required"
	} else if errors.Is(e, store.ErrTransferPending) {
		// No effect started, so the same step can be retried.
		status = 409
		code = "transfer-mailbox-update-pending"
	} else if errors.Is(e, store.ErrTransferChanged) || errors.Is(e, directorymail.ErrConflict) {
		status = 409
		code = "transfer-changed"
	} else if errors.Is(e, store.ErrTransferUnknown) {
		status = 409
		code = "transfer-readback-required"
	}
	loginError(w, status, code)
}
func (t *addressTransferHandler) current(w http.ResponseWriter, r *http.Request) (store.SetupVerificationAuthority, string, time.Time, bool) {
	a, ok := t.login.checksAuthority(w, r)
	if !ok {
		return a, "", time.Time{}, false
	}
	read, done := context.WithTimeout(r.Context(), 3*time.Second)
	session, e := t.login.store.Session(read, a.Session)
	done()
	if e != nil || session.OwnerAnchor != a.Owner || session.Issuer != t.login.issuer || !recentMailAuthentication(session.AuthenticatedAt) {
		loginError(w, 403, "recent-authentication-required")
		return a, "", time.Time{}, false
	}
	work, done := context.WithTimeout(r.Context(), 10*time.Second)
	guid, e := t.directory.TransferActorGUID(work, a.Owner)
	done()
	if e != nil || !directorymail.TransferUUID(guid) {
		transferFailure(w, errAddressTransfer)
		return a, "", time.Time{}, false
	}
	until := time.Now().Add(90 * time.Second)
	if session.Expires.Before(until) {
		until = session.Expires
	}
	recentUntil := session.AuthenticatedAt.Add(5 * time.Minute)
	if recentUntil.Before(until) {
		until = recentUntil
	}
	return a, guid, until, true
}
func (t *addressTransferHandler) same(w http.ResponseWriter, r *http.Request, a store.SetupVerificationAuthority, guid string) bool {
	next, actual, _, ok := t.current(w, r)
	if !ok {
		return false
	}
	if next != a || actual != guid {
		loginError(w, 403, "transfer-current-authority-required")
		return false
	}
	return true
}
func transferPeerInput(a store.SetupVerificationAuthority, guid, preparation string, until time.Time) directorymail.TransferPeerRequest {
	return directorymail.TransferPeerRequest{Schema: "anas.mail-address-transfer-peer/v1", PreparationID: preparation, Actor: a.Owner, ActorGUID: guid, MailCheckedAt: time.Now().UTC(), MailExpiresAt: until.UTC()}
}
func (t *addressTransferHandler) portalCurrent(ctx context.Context, a store.SetupVerificationAuthority, guid string, m store.AddressTransferMaterial) (directorymail.TransferPeerResult, error) {
	until := m.ConsentUntil
	if m.PortalUntil.Before(until) {
		until = m.PortalUntil
	}
	if !time.Now().Before(until) {
		return directorymail.TransferPeerResult{}, store.ErrSessionDenied
	}
	request := transferPeerInput(a, guid, m.View.Review.Preparation.ID, until)
	work, done := context.WithTimeout(ctx, 190*time.Second)
	defer done()
	out, e := t.peer.Call(work, "inspect", request)
	if e != nil || out.Authority == nil || out.Authority.ID != m.PortalAuthority || out.ReviewSHA256 != m.ReviewSHA || out.Preparation.ToOwner != m.View.Review.Preparation.ToOwner || out.Preparation.ToMailbox != m.View.Review.Preparation.ToMailbox || out.Preparation.ToCreationOperation != m.View.Review.Preparation.ToCreationOperation || out.Preparation.Address != m.View.Review.Address || out.Preparation.PortalConfigVersion != m.View.Review.Preparation.PortalConfigVersion {
		return directorymail.TransferPeerResult{}, errAddressTransfer
	}
	return out, nil
}
func (t *addressTransferHandler) read(w http.ResponseWriter, r *http.Request) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil || r.URL.ForceQuery || r.ContentLength != 0 || len(r.TransferEncoding) > 0 || len(q) != 1 || len(q["operation_id"]) != 1 || !directorymail.TransferUUID(q.Get("operation_id")) {
		loginError(w, 400, "invalid-transfer")
		return
	}
	a, guid, _, ok := t.current(w, r)
	if !ok {
		return
	}
	read, done := context.WithTimeout(r.Context(), 3*time.Second)
	m, e := t.data.ReadAddressTransfer(read, a, q.Get("operation_id"))
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	if !t.same(w, r, a, guid) {
		return
	}
	t.reply(w, m.View, m.ReceivingConfigVersion)
}
func (t *addressTransferHandler) review(w http.ResponseWriter, r *http.Request) {
	if !t.login.verificationOrigin(w, r) {
		return
	}
	var in struct {
		OperationID   string `json:"operation_id"`
		PreparationID string `json:"preparation_id"`
		FromOwner     string `json:"from_owner"`
		Address       string `json:"address"`
		Replacement   string `json:"replacement_default"`
	}
	if !verificationLedgerBody(w, r, "operation_id preparation_id from_owner address replacement_default", &in) || !directorymail.TransferUUID(in.OperationID) || !directorymail.TransferUUID(in.PreparationID) || !directorymail.TransferUUID(in.FromOwner) || !directorymail.TransferAddress(in.Address) {
		loginError(w, 400, "invalid-transfer")
		return
	}
	a, guid, until, ok := t.current(w, r)
	if !ok {
		return
	}
	work, done := context.WithTimeout(r.Context(), 190*time.Second)
	portal, e := t.peer.Call(work, "inspect", transferPeerInput(a, guid, in.PreparationID, until))
	done()
	if errors.Is(e, errPortalRefused) || e == nil && portal.Preparation != nil && (portal.Preparation.Stage != "prepared" || portal.Preparation.Address != in.Address) {
		// Portal answered: this preparation cannot carry this address.
		loginError(w, 409, "transfer-preparation-invalid")
		return
	}
	if e != nil || portal.Authority == nil || portal.Preparation == nil {
		transferFailure(w, errAddressTransfer)
		return
	}
	work, done = context.WithTimeout(r.Context(), 180*time.Second)
	fact, e := t.directory.TransferClaim(work, a.Owner, in.FromOwner, in.Address)
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	remaining, version := fact.Mailbox.DefaultAddress, fact.DefaultClaimVersion
	if fact.ClaimKind == "additional" {
		if !directorymail.TransferAddress(in.Replacement) || in.Replacement == in.Address {
			loginError(w, 400, "replacement-default-required")
			return
		}
		work, done = context.WithTimeout(r.Context(), 180*time.Second)
		replacement, e := t.directory.TransferClaim(work, a.Owner, in.FromOwner, in.Replacement)
		done()
		if e != nil && !errors.Is(e, directorymail.ErrConflict) && !errors.Is(e, directorymail.ErrProtected) {
			transferFailure(w, e)
			return
		}
		// The replacement must be another active alias of the same mailbox;
		// without one, the mailbox's only default address cannot be released.
		if e != nil || replacement.Mailbox.ID != fact.Mailbox.ID || replacement.ClaimKind != "alias" || replacement.ClaimState != "active" || replacement.ManagementVersion != fact.ManagementVersion {
			loginError(w, 409, "replacement-default-invalid")
			return
		}
		remaining, version = in.Replacement, replacement.ClaimVersion
	} else if in.Replacement != "" && in.Replacement != remaining {
		loginError(w, 409, "transfer-changed")
		return
	}
	work, done = context.WithTimeout(r.Context(), 50*time.Second)
	intent, e := t.directory.TransferTargetIntent(work, *portal.Preparation)
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	if !t.same(w, r, a, guid) {
		return
	}
	review := directorymail.TransferReview{Schema: directorymail.TransferReviewSchema, OperationID: in.OperationID, Actor: a.Owner, ActorGUID: guid, FromOwner: in.FromOwner, FromPersonGUID: fact.PersonGUID, FromMailbox: fact.Mailbox.ID, FromKind: fact.ClaimKind, Address: in.Address, FromClaimVersion: fact.ClaimVersion, FromMailboxVersion: fact.Mailbox.Version, FromManagementVersion: fact.ManagementVersion, RemainingDefault: remaining, ReplacementClaimVersion: version, MailConfigVersion: t.configVersion, Preparation: *portal.Preparation}
	// A lost response may leave this exact tuple already bound. Any other bound
	// tuple conflicts before a new Mail operation is stored.
	if portal.ReviewSHA256 != "" && portal.ReviewSHA256 != store.TransferReviewDigest(review) {
		transferFailure(w, store.ErrTransferChanged)
		return
	}
	work, done = context.WithTimeout(r.Context(), 3*time.Second)
	view, e := t.data.CreateAddressTransfer(work, a, review, fact, intent)
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	// Directory reads may be slow: re-read the actual session instead of reusing
	// the first deadline. Portal's original authority is neither renewed nor
	// confirmed. If binding is lost, the same operation ID safely retries it.
	next, actual, until, ok := t.current(w, r)
	if !ok {
		return
	}
	if next != a || actual != guid {
		loginError(w, 403, "transfer-current-authority-required")
		return
	}
	input := transferPeerInput(a, guid, in.PreparationID, until)
	input.AuthorizationID = portal.Authority.ID
	input.Review = &view.Review
	work, done = context.WithTimeout(r.Context(), 95*time.Second)
	bound, e := t.peer.Call(work, "review", input)
	done()
	if e != nil || bound.ReviewSHA256 != store.TransferReviewDigest(view.Review) {
		transferFailure(w, errTransferPortalReview)
		return
	}
	if !t.same(w, r, a, guid) {
		return
	}
	t.reply(w, view, "")
}
func (t *addressTransferHandler) input(w http.ResponseWriter, r *http.Request, confirm bool) (store.SetupVerificationAuthority, string, store.AddressTransferMaterial, string, bool) {
	var zero store.AddressTransferMaterial
	if !t.login.verificationOrigin(w, r) {
		return store.SetupVerificationAuthority{}, "", zero, "", false
	}
	var in struct {
		OperationID            string `json:"operation_id"`
		Version                int64  `json:"version"`
		Action                 string `json:"action"`
		Confirmed              *bool  `json:"confirmed"`
		ReceivingConfiguration string `json:"receiving_configuration_version"`
	}
	fields := "operation_id version action"
	if confirm {
		fields = "operation_id version confirmed receiving_configuration_version"
	}
	if !verificationLedgerBody(w, r, fields, &in) || !directorymail.TransferUUID(in.OperationID) || in.Version < 1 || confirm && (in.Confirmed == nil || !*in.Confirmed) {
		loginError(w, 400, "invalid-transfer")
		return store.SetupVerificationAuthority{}, "", zero, "", false
	}
	a, guid, _, ok := t.current(w, r)
	if !ok {
		return a, "", zero, "", false
	}
	read, done := context.WithTimeout(r.Context(), 3*time.Second)
	m, e := t.data.ReadAddressTransfer(read, a, in.OperationID)
	done()
	if e != nil || m.View.Version != in.Version || m.View.Review.ActorGUID != guid || !t.configurationCompatible(m) {
		transferFailure(w, store.ErrTransferChanged)
		return a, guid, zero, "", false
	}
	if confirm {
		if t.login.nativeInbound != nil && in.ReceivingConfiguration != t.configVersion {
			transferFailure(w, store.ErrTransferReceivingCoverage)
			return a, guid, zero, "", false
		}
	} else if in.Action != "recover" && !t.configurationCurrent(m) {
		transferFailure(w, store.ErrTransferReceivingCoverage)
		return a, guid, zero, "", false
	}
	return a, guid, m, in.Action, true
}
func (t *addressTransferHandler) confirm(w http.ResponseWriter, r *http.Request) {
	a, guid, m, _, ok := t.input(w, r, true)
	if !ok {
		return
	}
	_, _, until, ok := t.current(w, r)
	if !ok {
		return
	}
	input := transferPeerInput(a, guid, m.View.Review.Preparation.ID, until)
	work, done := context.WithTimeout(r.Context(), 190*time.Second)
	portal, e := t.peer.Call(work, "inspect", input)
	done()
	if e != nil || portal.Preparation == nil || portal.Preparation.ToOwner != m.View.Review.Preparation.ToOwner || portal.Preparation.ToMailbox != m.View.Review.Preparation.ToMailbox || portal.Preparation.PortalConfigVersion != m.View.Review.Preparation.PortalConfigVersion {
		transferFailure(w, errAddressTransfer)
		return
	}
	if portal.ReviewSHA256 == "" {
		transferFailure(w, errTransferPortalReview)
		return
	}
	if portal.ReviewSHA256 != m.ReviewSHA {
		transferFailure(w, store.ErrTransferChanged)
		return
	}
	if !t.same(w, r, a, guid) {
		return
	}
	input.MailCheckedAt = time.Now().UTC()
	input.AuthorizationID = portal.Authority.ID
	input.Review = &m.View.Review
	work, done = context.WithTimeout(r.Context(), 95*time.Second)
	portal, e = t.peer.Call(work, "authorize", input)
	done()
	if e != nil || portal.ReviewSHA256 != m.ReviewSHA {
		transferFailure(w, errAddressTransfer)
		return
	}
	if !t.same(w, r, a, guid) {
		return
	}
	work, done = context.WithTimeout(r.Context(), 3*time.Second)
	view, e := t.data.ConfirmAddressTransfer(work, a, m.View.ID, m.View.Version, *portal.Authority, t.configVersion)
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	t.reply(w, view, t.configVersion)
}

// Directory synchronization normally removes the moved address within seconds.
// This wait only reads the projection and never extends the original consent.
const transferSettleWait = 30 * time.Second

func (t *addressTransferHandler) waitClaimSettled(ctx context.Context, m store.AddressTransferMaterial) error {
	return waitTransferSettled(ctx, func(read context.Context) (bool, error) {
		p, e := t.data.MailboxProjection(read, m.View.Review.FromMailbox)
		return e == nil && store.TransferClaimSettled(p, m.View.Review.Address), e
	})
}

// Withdrawal revokes the old mailbox's open sessions in the background (one
// retry takes seconds). The proof requires them finished, so record-proof
// waits read-only before starting its effect instead of failing after it.
func (t *addressTransferHandler) waitRevocationsDone(ctx context.Context, m store.AddressTransferMaterial) error {
	return waitTransferSettled(ctx, func(read context.Context) (bool, error) {
		pending, e := t.data.AddressTransferRevocationPending(read, m.View.Review.FromMailbox, m.View.Review.FromOwner)
		return e == nil && !pending, e
	})
}

func waitTransferSettled(ctx context.Context, settled func(context.Context) (bool, error)) error {
	work, done := context.WithTimeout(ctx, transferSettleWait)
	defer done()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		read, cancel := context.WithTimeout(work, 3*time.Second)
		ok, e := settled(read)
		cancel()
		if ok {
			return nil
		}
		if e != nil && work.Err() == nil {
			return e
		}
		select {
		case <-work.Done():
			return store.ErrTransferPending
		case <-tick.C:
		}
	}
}

func (t *addressTransferHandler) step(w http.ResponseWriter, r *http.Request) {
	a, guid, m, action, ok := t.input(w, r, false)
	if !ok {
		return
	}
	if action == "recover" {
		t.recover(w, r, a, guid, m)
		return
	}
	switch action {
	case "observe-replacement", "default", "withdraw", "record-proof", "transfer-claim", "create", "confirm", "complete":
	default:
		loginError(w, 400, "invalid-transfer")
		return
	}
	if action == "create" || action == "confirm" || action == "complete" {
		// Wait before any authority or receiving check, so waiting ages neither.
		if e := t.waitClaimSettled(r.Context(), m); e != nil {
			transferFailure(w, e)
			return
		}
	}
	if _, e := t.portalCurrent(r.Context(), a, guid, m); e != nil {
		transferFailure(w, e)
		return
	}
	if action == "observe-replacement" {
		started := time.Now().UTC()
		p, sources, native, e := t.observeReceiving(r.Context(), m, false)
		if e != nil {
			transferFailure(w, e)
			return
		}
		if !t.same(w, r, a, guid) {
			return
		}
		write, done := context.WithTimeout(r.Context(), 3*time.Second)
		view, e := t.data.RecordAddressTransferReplacement(write, a, m.View.ID, m.View.Version, p, sources, started, native)
		done()
		if e != nil {
			transferFailure(w, e)
			return
		}
		t.reply(w, view, "")
		return
	}
	var p store.Projection
	var sources []store.VerifiedWithdrawalSource
	var native *sourceproof.NativeReceivingEvidence
	if action == "record-proof" {
		// Waiting precedes the receiving observation, so it ages nothing.
		if e := t.waitRevocationsDone(r.Context(), m); e != nil {
			transferFailure(w, e)
			return
		}
		var e error
		p, sources, native, e = t.observeReceiving(r.Context(), m, true)
		if e != nil {
			transferFailure(w, e)
			return
		}
	}
	if action == "transfer-claim" || action == "create" || action == "confirm" || action == "complete" {
		// Stored m.Proof is not a bypass: obtain a current complete native/source
		// union before a new effect and migrate only this original unconsumed proof.
		if m.Proof == nil {
			transferFailure(w, store.ErrTransferReceivingCoverage)
			return
		}
		observed, sourceFacts, nativeFact, err := t.observeReceiving(r.Context(), m, true)
		if err != nil {
			transferFailure(w, err)
			return
		}
		if !t.same(w, r, a, guid) {
			return
		}
		write, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		bound, err := t.data.BindAddressTransferReceivingCoverage(write, a, m.View.ID, m.View.Version, observed, sourceFacts, nativeFact)
		cancel()
		if err != nil {
			transferFailure(w, err)
			return
		}
		m.View = bound
	}
	if !t.same(w, r, a, guid) {
		return
	}
	write, done := context.WithTimeout(r.Context(), 3*time.Second)
	effect, e := t.data.BeginAddressTransferEffect(write, a, m.View.ID, m.View.Version, action)
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	resolved := false
	defer func() {
		if !resolved {
			tail, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = t.data.UnknownAddressTransferEffect(tail, effect, "not-confirmed")
		}
	}()
	live, cancel := context.WithDeadline(r.Context(), effect.ExpiresAt)
	defer cancel()
	request := r.WithContext(live)
	var fact *directorymail.TransferClaimFact
	var proof *directorymail.TransferRecord
	var portal *directorymail.TransferPeerResult
	check := func() error { return t.effectAuthority(live, a, guid, effect.Material) }

	switch action {
	case "default", "withdraw":
		actual, er := t.directory.TransferClaim(live, a.Owner, m.View.Review.FromOwner, m.View.Review.Address)
		if er != nil || !reflect.DeepEqual(actual, m.Fact) {
			transferFailure(w, store.ErrTransferChanged)
			return
		}
		address := m.View.Review.Address
		kind := "alias.remove"
		if action == "default" {
			address = m.View.Review.RemainingDefault
			kind = "additional.default"
		}
		_, e = t.login.addresses.Apply(live, a.Owner, m.View.Review.FromOwner, directorymail.MailRequest{ID: effect.ID, Version: m.Fact.ManagementVersion, Action: kind, MailboxID: m.View.Review.FromMailbox, Address: address}, check)
		if e == nil {
			actual, e = t.directory.TransferManagementResult(live, a.Owner, m.View.Review.FromOwner, m.View.Review.Address, directorymail.MailRequest{ID: effect.ID, Version: m.Fact.ManagementVersion, Action: kind, MailboxID: m.View.Review.FromMailbox, Address: address})
			fact = &actual
		}
	case "record-proof":
		record := directorymail.TransferRecord{Schema: directorymail.TransferRecordSchema, OperationID: m.View.ID, Actor: a.Owner, Address: m.View.Review.Address, FromOwner: m.View.Review.FromOwner, FromMailbox: m.View.Review.FromMailbox, FromKind: m.View.Review.FromKind, FromClaimVersion: m.Fact.ClaimVersion, FromMailboxVersion: m.Fact.Mailbox.Version, RemainingDefault: m.View.Review.RemainingDefault, ToOwner: m.View.Review.Preparation.ToOwner, ToMailbox: m.View.Review.Preparation.ToMailbox, ToCreationOperation: m.View.Review.Preparation.ToCreationOperation}
		var value directorymail.TransferRecord
		value, e = t.data.RecordAddressWithdrawal(live, record, store.VerifiedAddressWithdrawal{MailboxID: p.Mailbox.ID, Revision: p.Revision, Fingerprint: p.Fingerprint, AuthorizationEpoch: p.Epoch, Sources: sources, Native: native})
		proof = &value
	case "transfer-claim":
		if m.Proof == nil {
			e = errAddressTransfer
		} else {
			_, e = t.directory.TransferRetained(live, *m.Proof, m.View.Review.FromPersonGUID, m.Fact.ManagementVersion, m.Intent, check)
			proof = m.Proof
		}
	case "create", "confirm", "complete":
		input := transferPeerInput(a, guid, m.View.Review.Preparation.ID, effect.ExpiresAt)
		input.AuthorizationID = m.PortalAuthority
		input.EffectID = effect.ID
		input.Step = action
		input.Review = &m.View.Review
		input.Proof = m.Proof
		var result directorymail.TransferPeerResult
		result, e = t.peer.Call(live, "commit", input)
		portal = &result
	}
	if e != nil {
		transferFailure(w, e)
		return
	}
	if !t.same(w, request, a, guid) {
		return
	}
	write, done = context.WithTimeout(request.Context(), 3*time.Second)
	view, e := t.data.RecordAddressTransferEffect(write, a, effect, fact, proof, portal)
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	resolved = true
	t.reply(w, view, "")
}
func (t *addressTransferHandler) recover(w http.ResponseWriter, r *http.Request, a store.SetupVerificationAuthority, guid string, m store.AddressTransferMaterial) {
	read, done := context.WithTimeout(r.Context(), 3*time.Second)
	effect, e := t.data.AddressTransferRecovery(read, a, m.View.ID)
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	var fact *directorymail.TransferClaimFact
	var proof *directorymail.TransferRecord
	var portal *directorymail.TransferPeerResult
	switch effect.Step {
	case "default", "withdraw":
		kind, address := "alias.remove", m.View.Review.Address
		if effect.Step == "default" {
			kind, address = "additional.default", m.View.Review.RemainingDefault
		}
		actual, er := t.directory.TransferManagementResult(r.Context(), a.Owner, m.View.Review.FromOwner, m.View.Review.Address, directorymail.MailRequest{ID: effect.ID, Version: effect.Material.Fact.ManagementVersion, Action: kind, MailboxID: m.View.Review.FromMailbox, Address: address})
		e = er
		fact = &actual
	case "record-proof":
		actual, er := t.data.ReadAddressTransferProof(r.Context(), m.View.ID)
		e = er
		proof = &actual
	case "transfer-claim":
		if m.Proof == nil {
			e = errAddressTransfer
		} else {
			_, e = t.directory.ReadTransfer(r.Context(), *m.Proof, m.Intent)
			proof = m.Proof
		}
	case "create", "confirm", "complete":
		if _, e = t.portalCurrent(r.Context(), a, guid, m); e != nil {
			break
		}
		input := transferPeerInput(a, guid, m.View.Review.Preparation.ID, m.ConsentUntil)
		input.AuthorizationID = m.PortalAuthority
		actual, er := t.peer.Call(r.Context(), "recover", input)
		e = er
		portal = &actual
	default:
		e = errAddressTransfer
	}
	if e != nil {
		transferFailure(w, e)
		return
	}
	if !t.same(w, r, a, guid) {
		return
	}
	write, done := context.WithTimeout(r.Context(), 3*time.Second)
	view, e := t.data.RecordAddressTransferEffect(write, a, effect, fact, proof, portal)
	done()
	if e != nil {
		transferFailure(w, e)
		return
	}
	t.reply(w, view, "")
}

// Keep normal address management and this purpose-specific coordinator separate.
func (t *addressTransferHandler) serve(w http.ResponseWriter, r *http.Request) {
	if t == nil {
		loginError(w, 503, "transfer-unavailable")
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /api/address-transfers":
		t.read(w, r)
	case "POST /api/address-transfers/review":
		t.review(w, r)
	case "POST /api/address-transfers/confirm":
		t.confirm(w, r)
	case "POST /api/address-transfers/step":
		t.step(w, r)
	case "POST " + transferAuthorityPath:
		t.authority(w, r)
	default:
		loginError(w, 404, "not-found")
	}
}

const transferAuthorityPath = "/internal/mail-address-transfer-authority"

func transferPath(p string) bool {
	return p == "/api/address-transfers" || strings.HasPrefix(p, "/api/address-transfers/") || p == transferAuthorityPath
}

// The last Mail personnel read follows the independent Portal read. Neither
// endpoint waiting nor a later result timestamp renews either human authority.
func (t *addressTransferHandler) effectAuthority(ctx context.Context, a store.SetupVerificationAuthority, guid string, m store.AddressTransferMaterial) error {
	portal, e := t.portalCurrent(ctx, a, guid, m)
	if e != nil || portal.Authority == nil {
		return directorymail.ErrDenied
	}
	read, cancel := context.WithTimeout(ctx, 3*time.Second)
	fresh, e := t.login.store.Session(read, a.Session)
	cancel()
	if e != nil || fresh.OwnerAnchor != a.Owner || fresh.Issuer != t.login.issuer || !recentMailAuthentication(fresh.AuthenticatedAt) {
		return directorymail.ErrDenied
	}
	read, cancel = context.WithTimeout(ctx, 10*time.Second)
	person, e := t.login.directory.Person(read, a.Owner)
	group := ""
	if e == nil {
		group, e = t.login.administrator(read, person)
	}
	cancel()
	if e != nil || person.Anchor != a.Owner || group != a.Group {
		return directorymail.ErrDenied
	}
	checked := time.Now().UTC()
	read, cancel = context.WithTimeout(ctx, 10*time.Second)
	actual, e := t.directory.TransferActorGUID(read, a.Owner)
	cancel()
	now := time.Now().UTC()
	if e != nil || actual != guid || ctx.Err() != nil || now.Sub(checked) > 5*time.Second || now.Sub(portal.Authority.CheckedAt) > 5*time.Second || portal.Authority.CheckedAt.After(now) || !now.Before(portal.Authority.ExpiresAt) {
		return directorymail.ErrDenied
	}
	return nil
}

func (t *addressTransferHandler) configurationCompatible(m store.AddressTransferMaterial) bool {
	return m.View.Review.MailConfigVersion == t.configVersion || t.baseConfigVersion != "" &&
		(m.ReceivingBaseConfigVersion == t.baseConfigVersion || m.ReceivingBaseConfigVersion == "" && m.View.Review.MailConfigVersion == t.baseConfigVersion)
}
func (t *addressTransferHandler) configurationCurrent(m store.AddressTransferMaterial) bool {
	if !t.configurationCompatible(m) {
		return false
	}
	if t.login.nativeInbound == nil {
		return m.View.Review.MailConfigVersion == t.configVersion
	}
	return m.ReceivingConfigVersion == t.configVersion
}
func (t *addressTransferHandler) reply(w http.ResponseWriter, v store.AddressTransferView, confirmed string) {
	if c := t.login.nativeInbound; c != nil {
		v.ReceivingConfiguration = &store.AddressTransferReceivingReview{ConfigurationVersion: t.configVersion, Generation: c.Generation, Domains: append([]string(nil), c.Domains...), Services: append([]string(nil), c.SMTPDServices...)}
	}
	transferReply(w, v)
}
