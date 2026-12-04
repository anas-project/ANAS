package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

//go:embed address_transfer_operation.sql
var addressTransferOperationSchema string
var ErrTransferOperation = errors.New("mail address transfer coordination unavailable")
var ErrTransferChanged = errors.New("mail address transfer operation changed")
var ErrTransferUnknown = errors.New("mail address transfer effect requires readback")

// ErrTransferPending means that no effect started: the moved address has not
// left the old mailbox's applied projection yet, so the step can be retried.
var ErrTransferPending = errors.New("mail address transfer waits for the old mailbox projection")

type AddressTransferView struct {
	ID                     string                          `json:"operation_id"`
	Version                int64                           `json:"version"`
	Phase                  string                          `json:"phase"`
	Review                 directorymail.TransferReview    `json:"review"`
	CreatedAt              time.Time                       `json:"created_at"`
	UpdatedAt              time.Time                       `json:"updated_at"`
	ExpiresAt              time.Time                       `json:"expires_at"`
	Effects                []AddressTransferEffectView     `json:"effects"`
	ReceivingConfiguration *AddressTransferReceivingReview `json:"receiving_configuration,omitempty"`
}
type AddressTransferReceivingReview struct {
	ConfigurationVersion string   `json:"configuration_version"`
	Generation           string   `json:"generation"`
	Domains              []string `json:"domains"`
	Services             []string `json:"services"`
}
type AddressTransferEffectView struct {
	Step       string     `json:"step"`
	State      string     `json:"state"`
	Reason     string     `json:"reason"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// Private material is never serialized by an API. SessionID refers to the
// original real session; no cookie, opaque authority or target intent is public.
type AddressTransferMaterial struct {
	View                                                    AddressTransferView               `json:"-"`
	ReceivingBaseConfigVersion, ReceivingConfigVersion      string                            `json:"-"`
	ReceivingCoverage                                       []byte                            `json:"-"`
	SessionID, Group, ReviewSHA                             string                            `json:"-"`
	Fact                                                    directorymail.TransferClaimFact   `json:"-"`
	Intent                                                  directorymail.AccountIntent       `json:"-"`
	Proof                                                   *directorymail.TransferRecord     `json:"-"`
	Portal                                                  *directorymail.TransferPeerResult `json:"-"`
	PortalAuthority                                         string                            `json:"-"`
	ConsentUntil, PortalUntil, DatabaseNow, PostgresStarted time.Time                         `json:"-"`
}

func (AddressTransferMaterial) String() string     { return "[private address transfer material]" }
func (v AddressTransferMaterial) GoString() string { return v.String() }

type AddressTransferEffect struct {
	ID, Step  string                  `json:"-"`
	ExpiresAt time.Time               `json:"-"`
	Material  AddressTransferMaterial `json:"-"`
}

func (AddressTransferEffect) String() string     { return "[private address transfer effect]" }
func (v AddressTransferEffect) GoString() string { return v.String() }
func TransferReviewDigest(v directorymail.TransferReview) string {
	raw, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func transferOpFactMatches(r directorymail.TransferReview, f directorymail.TransferClaimFact) bool {
	return f.Address == r.Address && f.Owner == r.FromOwner && f.PersonGUID == r.FromPersonGUID && f.Mailbox.ID == r.FromMailbox && f.ClaimVersion == r.FromClaimVersion && f.Mailbox.Version == r.FromMailboxVersion && f.ManagementVersion == r.FromManagementVersion && f.ClaimKind == r.FromKind && (f.ClaimState == "active" || f.ClaimState == "retained")
}
func transferOwners(ctx context.Context, tx *sql.Tx, owners ...string) error {
	sort.Strings(owners)
	last := ""
	for _, owner := range owners {
		if owner == last {
			continue
		}
		if !verificationUUID(owner) {
			return ErrTransferChanged
		}
		if _, e := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "anas-mail-owner:"+owner); e != nil {
			return e
		}
		last = owner
	}
	return nil
}

const transferOpSelect = `SELECT id::text,version,phase,review,created_at,updated_at,expires_at,session_id::text,administrator_group::text,review_sha256,current_fact,target_intent,proof,portal_state,COALESCE(portal_authority::text,''),consent_until,portal_until,clock_timestamp(),postgres_started_at,COALESCE(receiving_base_config_version,''),COALESCE(receiving_config_version,''),receiving_coverage FROM mail.address_transfer_operation`

func scanTransferOp(q interface{ Scan(...any) error }) (AddressTransferMaterial, error) {
	var v AddressTransferMaterial
	var review, fact, intent, proof, portal []byte
	var consent, until sql.NullTime
	e := q.Scan(&v.View.ID, &v.View.Version, &v.View.Phase, &review, &v.View.CreatedAt, &v.View.UpdatedAt, &v.View.ExpiresAt, &v.SessionID, &v.Group, &v.ReviewSHA, &fact, &intent, &proof, &portal, &v.PortalAuthority, &consent, &until, &v.DatabaseNow, &v.PostgresStarted, &v.ReceivingBaseConfigVersion, &v.ReceivingConfigVersion, &v.ReceivingCoverage)
	if e != nil {
		return v, e
	}
	if json.Unmarshal(review, &v.View.Review) != nil || !v.View.Review.Valid() || TransferReviewDigest(v.View.Review) != v.ReviewSHA || json.Unmarshal(fact, &v.Fact) != nil || json.Unmarshal(intent, &v.Intent) != nil {
		return AddressTransferMaterial{}, ErrTransferChanged
	}
	if len(proof) > 0 {
		var p directorymail.TransferRecord
		if json.Unmarshal(proof, &p) != nil || !p.Valid() {
			return AddressTransferMaterial{}, ErrTransferChanged
		}
		v.Proof = &p
	}
	if len(portal) > 0 {
		var p directorymail.TransferPeerResult
		if json.Unmarshal(portal, &p) != nil {
			return AddressTransferMaterial{}, ErrTransferChanged
		}
		v.Portal = &p
	}
	v.ConsentUntil, v.PortalUntil = consent.Time, until.Time
	v.View.Effects = []AddressTransferEffectView{}
	return v, nil
}
func transferRead(ctx context.Context, tx *sql.Tx, id string, lock bool) (AddressTransferMaterial, error) {
	tail := ""
	if lock {
		tail = " FOR UPDATE"
	}
	v, e := scanTransferOp(tx.QueryRowContext(ctx, transferOpSelect+` WHERE id=$1`+tail, id))
	if e != nil {
		return v, e
	}
	rows, e := tx.QueryContext(ctx, `SELECT step,state,reason,started_at,finished_at FROM mail.address_transfer_effect WHERE operation_id=$1 ORDER BY started_at,id`, id)
	if e != nil {
		return v, e
	}
	defer rows.Close()
	for rows.Next() {
		var x AddressTransferEffectView
		if e = rows.Scan(&x.Step, &x.State, &x.Reason, &x.StartedAt, &x.FinishedAt); e != nil {
			return v, e
		}
		v.View.Effects = append(v.View.Effects, x)
	}
	return v, rows.Err()
}
func transferAuth(ctx context.Context, tx *sql.Tx, a SetupVerificationAuthority, v AddressTransferMaterial, lock bool) (string, error) {
	if v.View.Review.Actor != a.Owner || v.Group != a.Group {
		return "", ErrSessionDenied
	}
	if lock {
		if e := transferOwners(ctx, tx, a.Owner, v.View.Review.FromOwner, v.View.Review.Preparation.ToOwner); e != nil {
			return "", e
		}
	}
	sid, e := verificationSession(ctx, tx, a, lock)
	if e != nil {
		return "", e
	}
	return sid, nil
}
func transferStep(ctx context.Context, tx *sql.Tx, id, phase, reason string) error {
	var version int64
	if e := tx.QueryRowContext(ctx, `UPDATE mail.address_transfer_operation SET version=version+1,phase=$2,updated_at=clock_timestamp() WHERE id=$1 RETURNING version`, id, phase).Scan(&version); e != nil {
		return e
	}
	_, e := tx.ExecContext(ctx, `INSERT INTO mail.address_transfer_step(operation_id,version,phase,reason) VALUES($1,$2,$3,$4)`, id, version, phase, reason)
	return e
}
func (s Store) CreateAddressTransfer(ctx context.Context, a SetupVerificationAuthority, r directorymail.TransferReview, f directorymail.TransferClaimFact, intent directorymail.AccountIntent) (AddressTransferView, error) {
	var zero AddressTransferView
	if s.transferConfigVersion != "" && r.MailConfigVersion != s.transferConfigVersion {
		return zero, ErrTransferChanged
	}
	if !r.Valid() || r.Actor != a.Owner || !transferOpFactMatches(r, f) || intent.Username != r.Preparation.Username {
		return zero, ErrTransferChanged
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	if e = transferOwners(ctx, tx, a.Owner, r.FromOwner, r.Preparation.ToOwner); e != nil {
		return zero, e
	}
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return zero, e
	}
	known, e := transferRead(ctx, tx, r.OperationID, true)
	if e == nil {
		if known.Group != a.Group || !reflect.DeepEqual(known.View.Review, r) || !reflect.DeepEqual(known.Fact, f) || known.Intent != intent {
			return zero, ErrTransferChanged
		}
		return known.View, tx.Commit()
	}
	if !errors.Is(e, sql.ErrNoRows) {
		return zero, e
	}
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.address_transfer_operation WHERE actor=$1`, a.Owner).Scan(&count); e != nil || count >= 256 {
		if e != nil {
			return zero, e
		}
		return zero, ErrTransferOperation
	}
	raw, _ := json.Marshal(r)
	facts, _ := json.Marshal(f)
	target, _ := json.Marshal(intent)
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.address_transfer_operation(id,actor,actor_guid,administrator_group,session_id,phase,review,review_sha256,address,from_owner,from_claim_version,preparation_id,to_creation_operation,current_fact,target_intent) VALUES($1,$2,$3,$4,$5,'review',$6,$7,$8,$9,$10,$11,$12,$13,$14)`, r.OperationID, a.Owner, r.ActorGUID, a.Group, sid, raw, TransferReviewDigest(r), r.Address, r.FromOwner, r.FromClaimVersion, r.Preparation.ID, r.Preparation.ToCreationOperation, facts, target)
	if e != nil {
		return zero, e
	}
	if s.transferBaseConfigVersion != "" {
		if _, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET receiving_base_config_version=$2 WHERE id=$1`, r.OperationID, s.transferBaseConfigVersion); e != nil {
			return zero, e
		}
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.address_transfer_step(operation_id,version,phase,reason) VALUES($1,1,'review','server-tuple-observed')`, r.OperationID)
	if e != nil {
		return zero, e
	}
	v, e := transferRead(ctx, tx, r.OperationID, false)
	if e != nil {
		return zero, e
	}
	return v.View, tx.Commit()
}
func (s Store) ReadAddressTransfer(ctx context.Context, a SetupVerificationAuthority, id string) (AddressTransferMaterial, error) {
	var zero AddressTransferMaterial
	if !verificationUUID(id) {
		return zero, ErrTransferChanged
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	v, e := transferRead(ctx, tx, id, false)
	if e != nil {
		return zero, e
	}
	if _, e = transferAuth(ctx, tx, a, v, false); e != nil {
		return zero, e
	}
	return v, tx.Commit()
}
func (s Store) ConfirmAddressTransfer(ctx context.Context, a SetupVerificationAuthority, id string, version int64, portal directorymail.TransferPeerAuthority, configurationVersion ...string) (AddressTransferView, error) {
	var zero AddressTransferView
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	before, e := transferRead(ctx, tx, id, false)
	if e != nil {
		return zero, e
	}
	sid, e := transferAuth(ctx, tx, a, before, true)
	if e != nil {
		return zero, e
	}
	v, e := transferRead(ctx, tx, id, true)
	if e != nil {
		return zero, e
	}
	if v.View.Version != version || v.View.Phase == "complete" || v.View.Phase == "cancelled" || !v.DatabaseNow.Before(v.View.ExpiresAt) || !portal.Valid(v.DatabaseNow) || portal.ActorGUID != v.View.Review.ActorGUID || portal.PreparationID != v.View.Review.Preparation.ID || portal.PortalConfigVersion != v.View.Review.Preparation.PortalConfigVersion {
		return zero, ErrTransferChanged
	}
	if s.transferConfigVersion != "" {
		if len(configurationVersion) != 1 || configurationVersion[0] != s.transferConfigVersion || !s.transferConfigurationCompatible(v) {
			return zero, ErrTransferChanged
		}
	} else if len(configurationVersion) != 0 {
		return zero, ErrTransferChanged
	}
	for _, x := range v.View.Effects {
		if x.State == "started" || x.State == "unknown" {
			return zero, ErrTransferUnknown
		}
	}
	until := v.DatabaseNow.Add(90 * time.Second)
	if v.View.ExpiresAt.Before(until) {
		until = v.View.ExpiresAt
	}
	if portal.ExpiresAt.Before(until) {
		until = portal.ExpiresAt
	}
	var epoch int64
	if e = tx.QueryRowContext(ctx, `SELECT authorization_epoch FROM mail.mailbox_projection WHERE mailbox_id=$1`, v.View.Review.FromMailbox).Scan(&epoch); e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET session_id=$2,portal_authority=$3,consent_until=$4,portal_until=$5,postgres_started_at=pg_postmaster_start_time(),consent_epoch=$6 WHERE id=$1`, id, sid, portal.ID, until, portal.ExpiresAt, epoch)
	if e != nil {
		return zero, e
	}
	phase := v.View.Phase
	if phase == "review" {
		phase = "confirmed"
		if v.Fact.ClaimState == "retained" && v.Fact.Mailbox.DefaultAddress == v.View.Review.RemainingDefault {
			phase = "withdrawn"
		}
	}
	reason := "explicit-current-dual-authority"
	if s.transferConfigVersion != "" {
		if _, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET receiving_base_config_version=$2,receiving_config_version=$3,receiving_coverage=NULL WHERE id=$1`, id, s.transferBaseConfigVersion, s.transferConfigVersion); e != nil {
			return zero, e
		}
		reason = "explicit-current-dual-authority-receiving:" + s.transferConfigVersion
	}
	if e = transferStep(ctx, tx, id, phase, reason); e != nil {
		return zero, e
	}
	v, e = transferRead(ctx, tx, id, false)
	if e != nil {
		return zero, e
	}
	return v.View, tx.Commit()
}
func transferEffectPhase(v AddressTransferMaterial, step string) bool {
	switch step {
	case "default":
		return v.View.Phase == "confirmed" && v.Fact.Mailbox.DefaultAddress == v.View.Review.Address
	case "withdraw":
		return (v.View.Phase == "confirmed" || v.View.Phase == "default-observed") && v.Fact.Mailbox.DefaultAddress == v.View.Review.RemainingDefault && v.Fact.ClaimState == "active"
	case "record-proof":
		return v.View.Phase == "withdrawn" && v.Fact.ClaimState == "retained"
	case "transfer-claim":
		return v.View.Phase == "proof-recorded" && v.Proof != nil
	case "create":
		return v.View.Phase == "claim-transferred" && v.Proof != nil
	case "confirm":
		return v.View.Phase == "person-observed" && v.Proof != nil
	case "complete":
		return v.View.Phase == "account-created" && v.Proof != nil
	}
	return false
}

// The original consent stays bound to its epoch. A withdrawal can carry that
// consent forward by exactly one epoch, for this transfer only.
type transferWithdrawalObservation struct {
	Before identity.MailboxResource         `json:"before"`
	Result *directorymail.TransferClaimFact `json:"result,omitempty"`
}

func transferWithdrawalMatches(v AddressTransferMaterial, effectID string, observed transferWithdrawalObservation, p Projection) bool {
	fact, before := v.Fact, observed.Before
	r := v.View.Review
	if !p.Applied || observed.Result == nil || *observed.Result != fact ||
		fact.Address != r.Address || fact.Owner != r.FromOwner || fact.PersonGUID != r.FromPersonGUID ||
		fact.Mailbox.ID != r.FromMailbox || fact.Mailbox.State != "active" || fact.ClaimKind != "alias" ||
		fact.ClaimState != "retained" || fact.Mailbox.DefaultAddress != r.RemainingDefault ||
		before.ID != r.FromMailbox || before.OwnerAnchor != r.FromOwner || before.State != fact.Mailbox.State ||
		before.Kind != fact.Mailbox.Kind || before.DefaultAddress != r.RemainingDefault ||
		before.Version == fact.Mailbox.Version {
		return false
	}
	before.Version = fact.Mailbox.Version
	before.Addresses = append([]identity.AddressResource(nil), before.Addresses...)
	found, defaultMatches := false, false
	for i := range before.Addresses {
		a := &before.Addresses[i]
		switch a.Address {
		case r.RemainingDefault:
			defaultMatches = a.State == "active" && a.Version == fact.DefaultClaimVersion
		case r.Address:
			if a.State != "active" || a.Kind != "alias" || a.OperationState != "complete" ||
				a.Version == fact.ClaimVersion || a.TransferRecord != "" {
				return false
			}
			a.State, a.Version, a.OperationID = "retained", fact.ClaimVersion, effectID
			found = true
		}
	}
	expected, _, err := ProjectionFingerprint(before)
	return found && defaultMatches && err == nil && expected == p.Fingerprint
}

// Moving the claim removes it from the old mailbox's directory resource. The
// next synchronization therefore advances the epoch once more. Before is the
// projection that transfer-claim admission checked and locked.
type transferClaimObservation struct {
	Before  identity.MailboxResource      `json:"before"`
	Epoch   int64                         `json:"epoch"`
	Consent int64                         `json:"consent"`
	Result  *directorymail.TransferRecord `json:"result,omitempty"`
}

// transferClaimRemoved rebuilds the only resource the move may leave behind:
// the saved resource without exactly the retained claim named by the proof.
func transferClaimRemoved(proof directorymail.TransferRecord, before identity.MailboxResource) (string, bool) {
	if before.ID != proof.FromMailbox || before.OwnerAnchor != proof.FromOwner || before.Version != proof.FromMailboxVersion ||
		before.DefaultAddress != proof.RemainingDefault || proof.Address == proof.RemainingDefault {
		return "", false
	}
	kept, removed := []identity.AddressResource{}, 0
	for _, a := range before.Addresses {
		if a.Address != proof.Address {
			kept = append(kept, a)
			continue
		}
		if a.Kind != "alias" || a.State != "retained" || a.OperationState != "complete" ||
			a.Version != proof.FromClaimVersion || a.TransferRecord != "" {
			return "", false
		}
		removed++
	}
	before.Addresses = kept
	fingerprint, _, err := ProjectionFingerprint(before)
	return fingerprint, removed == 1 && err == nil
}

// transferSettledStep reports the steps after the claim has moved. They start
// only from the applied projection without the address. The transfer's own
// synchronization is then complete and cannot change the epoch mid-step.
func transferSettledStep(step string) bool {
	return step == "create" || step == "confirm" || step == "complete"
}

// TransferClaimSettled also lets the coordinator wait before it starts a step.
// It grants nothing; effect admission repeats the check under row locks.
func TransferClaimSettled(p Projection, address string) bool {
	if !p.Applied {
		return false
	}
	for _, a := range p.Resource.Addresses {
		if a.Address == address {
			return false
		}
	}
	return true
}

func transferClaimAuthority(ctx context.Context, tx *sql.Tx, v AddressTransferMaterial, consent int64, p Projection) error {
	if v.Proof == nil {
		return ErrTransferChanged
	}
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT observation FROM mail.address_transfer_effect
 WHERE operation_id=$1 AND step='transfer-claim' AND state='observed' AND reason='actual-readback'`, v.View.ID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTransferChanged
	}
	if err != nil {
		return err
	}
	var observed transferClaimObservation
	if json.Unmarshal(raw, &observed) != nil || observed.Result == nil || *observed.Result != *v.Proof ||
		observed.Consent != consent || observed.Epoch < consent || p.Epoch <= observed.Epoch {
		return ErrTransferChanged
	}
	expected, ok := transferClaimRemoved(*v.Proof, observed.Before)
	if !ok || expected != p.Fingerprint {
		return ErrTransferChanged
	}
	return nil
}

func transferProjectionAuthority(ctx context.Context, tx *sql.Tx, v AddressTransferMaterial, step string, lock bool) error {
	// A projection can be invalidated without changing its stored epoch.
	// Join the live mailbox fence as well, and lock both for effect admission.
	q := `SELECT o.consent_epoch,p.authorization_epoch,m.authorization_epoch
 FROM mail.address_transfer_operation o JOIN mail.mailbox_projection p ON p.mailbox_id=$2
 JOIN mail.mailbox m ON m.id=p.mailbox_id WHERE o.id=$1`
	if lock {
		q += ` FOR SHARE OF p,m`
	}
	var consent, projected, live int64
	err := tx.QueryRowContext(ctx, q, v.View.ID, v.View.Review.FromMailbox).Scan(&consent, &projected, &live)
	if err != nil {
		return err
	}
	if projected != live {
		return ErrTransferChanged
	}
	if transferSettledStep(step) {
		p, err := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1`, v.View.Review.FromMailbox))
		if err != nil {
			return err
		}
		if !TransferClaimSettled(p, v.View.Review.Address) {
			return ErrTransferPending
		}
		// A fresh dual confirmation already names the settled projection.
		if consent == projected {
			return nil
		}
		return transferClaimAuthority(ctx, tx, v, consent, p)
	}
	if consent == projected {
		return nil
	}
	// The effect may advance the epoch more than once: the reconciler can stage
	// a directory write's pending state, or re-confirm a lost DMS readback.
	// Every advance already closed old grants; the exact applied projection
	// checked below is the authority.
	if step == "default" || step == "withdraw" || consent < 1 || projected <= consent {
		return ErrTransferChanged
	}
	var effectID string
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT e.id::text,e.observation FROM mail.address_transfer_effect e
 JOIN mail.address_transfer_operation o ON o.id=e.operation_id WHERE e.operation_id=$1
 AND e.step='withdraw' AND e.state='observed' AND e.reason='actual-readback' AND o.replacement_epoch=$2`, v.View.ID, consent).Scan(&effectID, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTransferChanged
	}
	if err != nil {
		return err
	}
	var observed transferWithdrawalObservation
	if json.Unmarshal(raw, &observed) != nil || observed.Result == nil {
		return ErrTransferChanged
	}
	p, err := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1`, v.View.Review.FromMailbox))
	if err != nil {
		return err
	}
	if !transferWithdrawalMatches(v, effectID, observed, p) {
		return ErrTransferChanged
	}
	return nil
}

func (s Store) BeginAddressTransferEffect(ctx context.Context, a SetupVerificationAuthority, id string, version int64, step string) (AddressTransferEffect, error) {
	var zero AddressTransferEffect
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	// Lock before owner/session/operation rows: a zero-row membership read must
	// exclude concurrent source reservation through the same original fence.
	if s.receivingPolicy != nil && s.receivingPolicy.ReceivingMode == "direct" &&
		(step == "transfer-claim" || step == "create" || step == "confirm" || step == "complete") {
		if e = ingressReservationLock(ctx, tx); e != nil {
			return zero, e
		}
	}
	v, e := transferRead(ctx, tx, id, false)
	if e != nil {
		return zero, e
	}
	sid, e := transferAuth(ctx, tx, a, v, true)
	if e != nil {
		return zero, e
	}
	v, e = transferRead(ctx, tx, id, true)
	if e != nil {
		return zero, e
	}
	var epoch time.Time
	if e = tx.QueryRowContext(ctx, `SELECT pg_postmaster_start_time()`).Scan(&epoch); e != nil {
		return zero, e
	}
	if v.View.Version != version || v.SessionID != sid || !v.PostgresStarted.Equal(epoch) || !v.DatabaseNow.Before(v.ConsentUntil) || !v.DatabaseNow.Before(v.PortalUntil) || !v.DatabaseNow.Before(v.View.ExpiresAt) || !transferEffectPhase(v, step) {
		return zero, ErrTransferChanged
	}
	if e = transferProjectionAuthority(ctx, tx, v, step, true); e != nil {
		return zero, e
	}
	var observation []byte
	if step == "withdraw" {
		var fresh bool
		e = tx.QueryRowContext(ctx, `SELECT o.replacement_revision=p.revision AND o.replacement_epoch=p.authorization_epoch AND p.applied_revision=p.revision AND o.replacement_observed_at>clock_timestamp()-interval '90 seconds' FROM mail.address_transfer_operation o JOIN mail.mailbox_projection p ON p.mailbox_id=$2 WHERE o.id=$1`, id, v.View.Review.FromMailbox).Scan(&fresh)
		if e != nil || !fresh {
			return zero, ErrTransferChanged
		}
		before, err := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1`, v.View.Review.FromMailbox))
		if err != nil {
			return zero, err
		}
		observation, e = json.Marshal(transferWithdrawalObservation{Before: before.Resource})
		if e != nil {
			return zero, e
		}
	}
	for _, x := range v.View.Effects {
		if x.Step == step || x.State == "started" || x.State == "unknown" {
			return zero, ErrTransferUnknown
		}
	}
	if step == "transfer-claim" || step == "create" || step == "confirm" || step == "complete" {
		if e = s.transferCoverageCurrent(ctx, tx, v); e != nil {
			return zero, e
		}
	}
	if step == "transfer-claim" {
		// The authority check above holds both rows until this commit.
		before, err := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1`, v.View.Review.FromMailbox))
		if err != nil {
			return zero, err
		}
		saved := transferClaimObservation{Before: before.Resource, Epoch: before.Epoch}
		if err = tx.QueryRowContext(ctx, `SELECT consent_epoch FROM mail.address_transfer_operation WHERE id=$1`, id).Scan(&saved.Consent); err != nil {
			return zero, err
		}
		if _, ok := transferClaimRemoved(*v.Proof, before.Resource); !before.Applied || !ok {
			return zero, ErrTransferChanged
		}
		if observation, err = json.Marshal(saved); err != nil {
			return zero, err
		}
	}
	effectID, e := mailboxID()
	if e != nil {
		return zero, e
	}
	until := v.ConsentUntil
	if v.PortalUntil.Before(until) {
		until = v.PortalUntil
	}
	if v.View.ExpiresAt.Before(until) {
		until = v.View.ExpiresAt
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.address_transfer_effect(id,operation_id,step,state,expires_at,observation) VALUES($1,$2,$3,'started',$4,$5)`, effectID, id, step, until, observation)
	if e != nil {
		return zero, e
	}
	if e = transferStep(ctx, tx, id, v.View.Phase, "effect-started"); e != nil {
		return zero, e
	}
	v, e = transferRead(ctx, tx, id, false)
	if e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return AddressTransferEffect{effectID, step, until, v}, nil
}
func (s Store) UnknownAddressTransferEffect(ctx context.Context, effect AddressTransferEffect, reason string) error {
	if reason != "not-confirmed" && reason != "authorization-changed" && reason != "observation-unavailable" {
		reason = "not-confirmed"
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := transferRead(ctx, tx, effect.Material.View.ID, true)
	if e != nil {
		return e
	}
	var state string
	e = tx.QueryRowContext(ctx, `SELECT state FROM mail.address_transfer_effect WHERE id=$1 AND operation_id=$2 AND step=$3 FOR UPDATE`, effect.ID, v.View.ID, effect.Step).Scan(&state)
	if e != nil {
		return e
	}
	if state == "observed" {
		return tx.Commit()
	}
	if state != "started" && state != "unknown" {
		return ErrTransferChanged
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_effect SET state='unknown',reason=$2,finished_at=COALESCE(finished_at,clock_timestamp()) WHERE id=$1`, effect.ID, reason)
	if e != nil {
		return e
	}
	if e = transferStep(ctx, tx, v.View.ID, "unknown", reason); e != nil {
		return e
	}
	return tx.Commit()
}

// RecordAddressTransferEffect accepts only a typed result from a fixed server
// producer. It cannot be reached with a browser-supplied proof/pass field. A
// lost DB acknowledgement is not permission to issue the external effect again.
func (s Store) RecordAddressTransferEffect(ctx context.Context, a SetupVerificationAuthority, effect AddressTransferEffect, fact *directorymail.TransferClaimFact, proof *directorymail.TransferRecord, portal *directorymail.TransferPeerResult) (AddressTransferView, error) {
	var zero AddressTransferView
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	v, e := transferRead(ctx, tx, effect.Material.View.ID, false)
	if e != nil {
		return zero, e
	}
	if _, e = transferAuth(ctx, tx, a, v, true); e != nil {
		return zero, e
	}
	v, e = transferRead(ctx, tx, v.View.ID, true)
	if e != nil {
		return zero, e
	}
	var state string
	var priorObservation []byte
	if e = tx.QueryRowContext(ctx, `SELECT state,observation FROM mail.address_transfer_effect WHERE id=$1 AND operation_id=$2 AND step=$3 FOR UPDATE`, effect.ID, v.View.ID, effect.Step).Scan(&state, &priorObservation); e != nil {
		return zero, e
	}
	if state == "observed" {
		return v.View, tx.Commit()
	}
	if state != "started" && state != "unknown" {
		return zero, ErrTransferChanged
	}
	r := v.View.Review
	phase := ""
	var observation any
	switch effect.Step {
	case "default", "withdraw":
		if fact == nil || proof != nil || portal != nil || fact.Address != r.Address || fact.Owner != r.FromOwner || fact.PersonGUID != r.FromPersonGUID || fact.Mailbox.ID != r.FromMailbox || fact.Mailbox.DefaultAddress != r.RemainingDefault || fact.ClaimKind != "alias" || !verificationUUID(fact.ClaimVersion) || !verificationUUID(fact.Mailbox.Version) || !verificationUUID(fact.ManagementVersion) {
			return zero, ErrTransferChanged
		}
		if effect.Step == "default" {
			if fact.ClaimState != "active" || fact.ClaimVersion == r.FromClaimVersion || fact.Mailbox.Version == r.FromMailboxVersion {
				return zero, ErrTransferChanged
			}
			phase = "default-observed"
		} else {
			if fact.ClaimState != "retained" {
				return zero, ErrTransferChanged
			}
			phase = "withdrawn"
		}
		body, _ := json.Marshal(fact)
		if _, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET current_fact=$2,replacement_observed_at=NULL WHERE id=$1`, v.View.ID, body); e != nil {
			return zero, e
		}
		observation = fact
		if effect.Step == "withdraw" && len(priorObservation) != 0 {
			var withdrawn transferWithdrawalObservation
			if json.Unmarshal(priorObservation, &withdrawn) != nil || withdrawn.Before.ID != r.FromMailbox {
				return zero, ErrTransferChanged
			}
			withdrawn.Result = fact
			observation = withdrawn
		}
	case "record-proof":
		if fact != nil || portal != nil || proof == nil || !proof.Valid() || !transferProofTuple(*proof, r) || proof.FromClaimVersion != v.Fact.ClaimVersion || proof.FromMailboxVersion != v.Fact.Mailbox.Version {
			return zero, ErrTransferChanged
		}
		raw, _ := json.Marshal(proof)
		var actual []byte
		if e = tx.QueryRowContext(ctx, `SELECT record FROM mail.address_transfer_proof WHERE id=$1 AND operation_id=$2`, proof.ProofID, r.OperationID).Scan(&actual); e != nil {
			return zero, e
		}
		var recorded directorymail.TransferRecord
		if json.Unmarshal(actual, &recorded) != nil || recorded != *proof {
			return zero, ErrTransferChanged
		}
		if _, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET proof=$2 WHERE id=$1`, v.View.ID, raw); e != nil {
			return zero, e
		}
		phase = "proof-recorded"
		observation = proof
	case "transfer-claim":
		if fact != nil || portal != nil || proof == nil || v.Proof == nil || *proof != *v.Proof {
			return zero, ErrTransferChanged
		}
		phase = "claim-transferred"
		observation = proof
		if len(priorObservation) != 0 {
			var moved transferClaimObservation
			if json.Unmarshal(priorObservation, &moved) != nil || moved.Before.ID != r.FromMailbox {
				return zero, ErrTransferChanged
			}
			moved.Result = proof
			observation = moved
		}
	case "create", "confirm", "complete":
		if fact != nil || proof != nil || portal == nil || portal.Schema != "anas.mail-address-transfer-result/v1" || portal.PreparationID != r.Preparation.ID || portal.Preparation == nil || portal.Preparation.ToOwner != r.Preparation.ToOwner || portal.Preparation.ToMailbox != r.Preparation.ToMailbox || portal.Preparation.ToCreationOperation != r.Preparation.ToCreationOperation || portal.Preparation.Address != r.Address || !verificationUUID(portal.PersonGUID) {
			return zero, ErrTransferChanged
		}
		expected := map[string]string{"create": "person-observed", "confirm": "account-created", "complete": "complete"}[effect.Step]
		if portal.Phase != expected {
			return zero, ErrTransferChanged
		}
		if v.Portal != nil && v.Portal.PersonGUID != "" && v.Portal.PersonGUID != portal.PersonGUID {
			return zero, ErrTransferChanged
		}
		safe := *portal
		safe.Authority = nil
		raw, _ := json.Marshal(safe)
		if _, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET portal_state=$2 WHERE id=$1`, v.View.ID, raw); e != nil {
			return zero, e
		}
		phase = expected
		observation = safe
	default:
		return zero, ErrTransferChanged
	}
	raw, _ := json.Marshal(observation)
	_, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_effect SET state='observed',reason='actual-readback',finished_at=clock_timestamp(),observation=$2 WHERE id=$1`, effect.ID, raw)
	if e != nil {
		return zero, e
	}
	if e = transferStep(ctx, tx, v.View.ID, phase, "actual-readback"); e != nil {
		return zero, e
	}
	v, e = transferRead(ctx, tx, v.View.ID, false)
	if e != nil {
		return zero, e
	}
	return v.View, tx.Commit()
}
func transferProofTuple(p directorymail.TransferRecord, r directorymail.TransferReview) bool {
	return p.OperationID == r.OperationID && p.Actor == r.Actor && p.FromOwner == r.FromOwner && p.FromMailbox == r.FromMailbox && p.FromKind == r.FromKind && p.Address == r.Address && p.RemainingDefault == r.RemainingDefault && p.ToOwner == r.Preparation.ToOwner && p.ToMailbox == r.Preparation.ToMailbox && p.ToCreationOperation == r.Preparation.ToCreationOperation
}

// Callback lookups perform a read-only repeatable-read transaction. LDAP and
// current Mail configuration are independently rechecked by the HTTP producer.
// The original session reference is server-held, never supplied by Portal.
type AddressTransferCallback struct {
	Material        AddressTransferMaterial `json:"-"`
	AuthenticatedAt time.Time               `json:"-"`
	Issuer          string                  `json:"-"`
}

func (s Store) AddressTransferAuthority(ctx context.Context, q directorymail.TransferAuthorityRequest) (AddressTransferCallback, error) {
	var out AddressTransferCallback
	if !q.Valid(time.Now()) {
		return out, ErrTransferChanged
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	v, e := transferRead(ctx, tx, q.OperationID, false)
	if e != nil {
		return out, e
	}
	r := v.View.Review
	if r.ActorGUID != q.ActorGUID || r.Preparation.ID != q.PreparationID || v.PortalAuthority != q.PortalAuthorizationID || v.ReviewSHA != q.ReviewSHA256 || !v.DatabaseNow.Before(v.ConsentUntil) || !v.DatabaseNow.Before(v.PortalUntil) || !v.DatabaseNow.Before(v.View.ExpiresAt) || q.ExpiresAt.After(v.ConsentUntil) || q.ExpiresAt.After(v.PortalUntil) {
		return out, ErrSessionDenied
	}
	if e = transferProjectionAuthority(ctx, tx, v, q.Step, false); e != nil {
		return out, e
	}
	e = tx.QueryRowContext(ctx, `SELECT s.authenticated_at,s.iam_issuer FROM mail.web_session s JOIN mail.person p ON p.anchor=s.owner_anchor JOIN mail.admission_group g ON g.role='administrator' AND g.anchor=$4 JOIN mail.address_transfer_operation o ON o.id=$5 JOIN mail.address_transfer_effect e ON e.operation_id=o.id AND e.id=$6 AND e.step=$7 WHERE s.id=$1 AND s.owner_anchor=$2 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp() AND s.authenticated_at>clock_timestamp()-interval '5 minutes' AND p.directory_state='enabled' AND o.actor_guid=$3 AND o.postgres_started_at=pg_postmaster_start_time() AND e.state='started' AND e.expires_at>= $8 AND e.expires_at>clock_timestamp()`, v.SessionID, r.Actor, r.ActorGUID, v.Group, q.OperationID, q.EffectID, q.Step, q.ExpiresAt).Scan(&out.AuthenticatedAt, &out.Issuer)
	if e != nil {
		return out, e
	}
	out.Material = v
	return out, tx.Commit()
}
func (s Store) AddressTransferRecovery(ctx context.Context, a SetupVerificationAuthority, id string) (AddressTransferEffect, error) {
	var out AddressTransferEffect
	v, e := s.ReadAddressTransfer(ctx, a, id)
	if e != nil {
		return out, e
	}
	out.Material = v
	e = s.DB.QueryRowContext(ctx, `SELECT id::text,step,expires_at FROM mail.address_transfer_effect WHERE operation_id=$1 AND state IN('started','unknown') ORDER BY started_at,id LIMIT 1`, id).Scan(&out.ID, &out.Step, &out.ExpiresAt)
	if errors.Is(e, sql.ErrNoRows) {
		// Nothing started or unknown: recovery has nothing to resolve.
		return out, ErrTransferChanged
	}
	return out, e
}
func (s Store) RecordAddressTransferReplacement(ctx context.Context, a SetupVerificationAuthority, id string, version int64, p Projection, sources []VerifiedWithdrawalSource, startedAt time.Time, native ...*sourceproof.NativeReceivingEvidence) (AddressTransferView, error) {
	var zero AddressTransferView
	if !p.Applied || len(sources) > 8 || len(sources) < 1 && !receivingSourceCountMatchesPolicy(s.receivingPolicy, 0) || startedAt.IsZero() || startedAt.After(time.Now().Add(time.Second)) {
		return zero, ErrTransferChanged
	}
	// No other coordination locks surround the source reservation lock, matching
	// StageMailbox/RecordAddressWithdrawal's existing lock order.
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	if e = ingressReservationLock(ctx, tx); e != nil {
		return zero, e
	}
	v, e := transferRead(ctx, tx, id, false)
	if e != nil {
		return zero, e
	}
	if _, e = transferAuth(ctx, tx, a, v, true); e != nil {
		return zero, e
	}
	v, e = transferRead(ctx, tx, id, true)
	if e != nil {
		return zero, e
	}
	if v.DatabaseNow.Sub(startedAt) > 90*time.Second || v.View.Version != version || v.View.Phase != "confirmed" && v.View.Phase != "default-observed" || p.Mailbox.ID != v.View.Review.FromMailbox || p.Mailbox.OwnerAnchor != v.View.Review.FromOwner || p.Resource.DefaultAddress != v.View.Review.RemainingDefault {
		return zero, ErrTransferChanged
	}
	actual, e := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1 FOR SHARE OF p,m`, p.Mailbox.ID))
	if e != nil {
		return zero, e
	}
	if !actual.Applied || actual.Revision != p.Revision || actual.Fingerprint != p.Fingerprint || actual.Epoch != p.Epoch {
		return zero, ErrTransferChanged
	}
	if !receivingSourceCountMatchesPolicy(s.receivingPolicy, len(sources)) || len(native) != 1 || !s.receivingPolicyMatches(native[0]) || native[0] == nil || !native[0].FreshAt(v.DatabaseNow) || !receivingProjectionMatches(actual, native[0]) ||
		native[0].Scope.Withdrawn || native[0].Scope.OperationID != id || native[0].Scope.Address != v.View.Review.Address || native[0].Scope.ClaimVersion != v.Fact.ClaimVersion {
		return zero, ErrTransferReceivingCoverage
	}
	if s.receivingPolicy.ReceivingMode == "direct" {
		if !s.transferConfigurationCurrent(v) {
			return zero, ErrTransferReceivingCoverage
		}
		if e = directReceivingSourcesCurrent(ctx, tx, v.View.Review.Address); e != nil {
			return zero, e
		}
	} else if e = transferReplacementSources(ctx, tx, v.View.Review, actual, sources); e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.address_transfer_operation SET replacement_revision=$2,replacement_epoch=$3,replacement_observed_at=$4 WHERE id=$1`, id, p.Revision, p.Epoch, startedAt)
	if e != nil {
		return zero, e
	}
	if e = transferStep(ctx, tx, id, v.View.Phase, "replacement-actually-observed"); e != nil {
		return zero, e
	}
	v, e = transferRead(ctx, tx, id, false)
	if e != nil {
		return zero, e
	}
	return v.View, tx.Commit()
}
func transferReplacementSources(ctx context.Context, tx *sql.Tx, r directorymail.TransferReview, p Projection, sources []VerifiedWithdrawalSource) error {
	seen := map[string]bool{}
	published := false
	defaultVersion := ""
	for _, a := range p.Resource.Addresses {
		if a.Address == r.RemainingDefault && a.State == "active" && a.OperationState == "complete" {
			defaultVersion = a.Version
		}
	}
	if defaultVersion == "" {
		return ErrTransferChanged
	}
	var total int
	if e := tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_route_state`).Scan(&total); e != nil {
		return e
	}
	if total != len(sources) {
		return ErrTransferChanged
	}
	for _, o := range sources {
		q := o.State
		if seen[q.SourceID] || !o.RemainingDefaultRule.valid() {
			return ErrTransferChanged
		}
		seen[q.SourceID] = true
		var matched bool
		e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_route_state s WHERE source_id=$1 AND generation=$2 AND revision=$3 AND fingerprint=$4 AND source_identity_fingerprint=$5 AND reserved_capacity_bytes>0 AND (revision=0 OR EXISTS(SELECT 1 FROM mail.ingress_route_operation o WHERE o.source_id=s.source_id AND o.id=$6 AND o.generation=s.generation AND o.expected_revision=s.revision-1 AND o.fingerprint=s.fingerprint AND o.state='confirmed')))`, q.SourceID, q.Generation, q.Revision, q.Fingerprint, o.IdentityFingerprint, q.OperationID).Scan(&matched)
		if e != nil {
			return e
		}
		if !matched {
			return ErrTransferChanged
		}
		for _, b := range q.Bindings {
			if b.Address != r.RemainingDefault || b.MailboxID != r.FromMailbox || b.OwnerAnchor != r.FromOwner || b.ClaimVersion != defaultVersion || b.ClosedSequence != nil || o.RemainingDefaultRule.ID == "" {
				continue
			}
			var known bool
			e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.cloudflare_rule WHERE source_id=$1 AND generation=$2 AND address=$3 AND rule_id=$4 AND fingerprint=$5 AND observed_at IS NOT NULL) OR EXISTS(SELECT 1 FROM mail.forward_rule f JOIN mail.forward_source s ON s.source_id=f.source_id JOIN mail.ingress_binding b ON b.id=f.binding_id AND b.source_id=f.source_id WHERE f.source_id=$1 AND s.generation=$2 AND b.generation=$2 AND f.address=$3 AND b.address=$3 AND f.rule_id=$4 AND f.fingerprint=$5 AND f.state='created' AND b.closed_sequence IS NULL AND b.owner_anchor=$6 AND b.mailbox_id=$7 AND b.claim_version=$8)`, q.SourceID, q.Generation, r.RemainingDefault, o.RemainingDefaultRule.ID, o.RemainingDefaultRule.Fingerprint, r.FromOwner, r.FromMailbox, defaultVersion).Scan(&known)
			if e != nil {
				return e
			}
			published = published || known
		}
	}
	if !published {
		return ErrTransferChanged
	}
	return nil
}

func (s Store) ReadAddressTransferProof(ctx context.Context, operation string) (directorymail.TransferRecord, error) {
	var raw []byte
	if !verificationUUID(operation) {
		return directorymail.TransferRecord{}, ErrTransferChanged
	}
	e := s.DB.QueryRowContext(ctx, `SELECT record FROM mail.address_transfer_proof WHERE operation_id=$1`, operation).Scan(&raw)
	if e != nil {
		return directorymail.TransferRecord{}, e
	}
	return directorymail.ParseTransferRecord(string(raw))
}
