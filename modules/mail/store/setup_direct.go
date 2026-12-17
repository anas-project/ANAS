package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"reflect"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

//go:embed setup_direct.sql
var setupDirectSchema string

const InboundDirectExternalEML = sourceproof.DirectExternalEML

// Production maintenance code creates these from the original B run, current
// owned mailbox projection and protected deployed native descriptor. No API
// decodes a claim or a success report supplied by an administrator.
type SetupDirectClaim struct {
	Host                SetupVerificationClaim   `json:"-"`
	Query               sourceproof.DirectQuery  `json:"-"`
	BeforePublic        sourceproof.DirectPublic `json:"-"`
	StartedAt, Deadline time.Time                `json:"-"`
	Token               string                   `json:"-"`
}

func (SetupDirectClaim) String() string     { return "[private original direct canary claim]" }
func (c SetupDirectClaim) GoString() string { return c.String() }

type setupDirectRow struct {
	id, run, state, token, handle, publicationState            string
	query                                                      sourceproof.DirectQuery
	before, current                                            sourceproof.DirectPublic
	nativeCurrent                                              sourceproof.DirectRuntimeObservation
	created, expires, postgres                                 time.Time
	deadline, recorded, publicationChecked, publicationExpires *time.Time
	proof                                                      []byte
	publicationVersion                                         int64
}

const setupDirectSelect = `SELECT id::text,run_id::text,query,before_public,created_at,expires_at,postgres_started_at,state,COALESCE(observation_token::text,''),observation_deadline,proof,recorded_at,COALESCE(publication_handle,''),publication_version,publication_state,current_public,current_native,publication_checked_at,publication_expires_at FROM mail.setup_verification_direct`

func scanSetupDirect(row projectionScanner) (setupDirectRow, error) {
	var c setupDirectRow
	var query, before, current, nativeCurrent []byte
	e := row.Scan(&c.id, &c.run, &query, &before, &c.created, &c.expires, &c.postgres, &c.state, &c.token, &c.deadline, &c.proof, &c.recorded, &c.handle, &c.publicationVersion, &c.publicationState, &current, &nativeCurrent, &c.publicationChecked, &c.publicationExpires)
	if e != nil {
		return c, e
	}
	if !verificationDecode(query, &c.query, 20000) || !verificationDecode(before, &c.before, 20000) || len(current) != 0 && !verificationDecode(current, &c.current, 20000) || len(nativeCurrent) != 0 && !verificationDecode(nativeCurrent, &c.nativeCurrent, 30000) {
		return c, ErrSetupVerificationInvalid
	}
	return c, nil
}
func directBindingPolicy(v verificationRun, p sourceproof.DirectPolicy) bool {
	n := v.binding
	return v.draft.Inbound == "direct" && v.target.SourceID == "" && ValidateSetupVerificationBinding(n) && n.NativeDirect != nil && len(n.Sources) == 0 && p.Valid() && n.NativeDirect.Generation == p.Generation && n.NativeDirect.SMTPHost == p.SMTPHost
}
func directPinForRun(ctx context.Context, tx *sql.Tx, v verificationRun, p sourceproof.DirectPolicy) (sourceproof.NativeRecipientPin, error) {
	var out sourceproof.NativeRecipientPin
	if !directBindingPolicy(v, p) {
		return out, ErrSetupVerificationConflict
	}
	projected, e := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1 AND p.authorization_epoch=m.authorization_epoch`, v.target.MailboxID))
	if e != nil {
		return out, e
	}
	if !projected.Applied || projected.Mailbox.OwnerAnchor != v.owner || projected.Revision != v.target.ProjectionRevision || projected.Epoch != v.target.AuthorizationEpoch {
		return out, ErrSetupVerificationConflict
	}
	for _, a := range projected.Resource.Addresses {
		if a.Address == v.target.Address && a.Version == v.target.ClaimVersion && a.State == "active" && a.OperationState == "complete" {
			out = sourceproof.NativeRecipientPin{Address: a.Address, Managed: true, ClaimVersion: a.Version, MailboxID: projected.Mailbox.ID, OwnerAnchor: v.owner, ProtocolLogin: projected.Mailbox.ProtocolLogin, StorageRef: projected.Mailbox.StorageRef, Revision: projected.Revision, Fingerprint: projected.Fingerprint, Epoch: projected.Epoch, Generation: p.Generation}
		}
	}
	if !out.ValidManaged(p.Generation) {
		return out, ErrSetupVerificationConflict
	}
	return out, nil
}
func directHostClaim(v verificationRun) SetupVerificationClaim {
	return SetupVerificationClaim{RunID: v.id, OperationID: v.operation, Version: v.version, Action: "revalidate", Receipt: v.receipt, Binding: v.binding, BindingExpiresAt: v.bindingExpires}
}
func directClaim(v verificationRun, c setupDirectRow) SetupDirectClaim {
	deadline := c.expires
	if c.deadline != nil && c.deadline.Before(deadline) {
		deadline = *c.deadline
	}
	return SetupDirectClaim{Host: directHostClaim(v), Query: c.query, BeforePublic: c.before, StartedAt: v.now, Deadline: deadline, Token: c.token}
}
func validDirectRun(v verificationRun) bool {
	consent, ok := verificationEffectConsent(v.request, "inbound-canary")
	return ok && consent.StimulusMode == InboundDirectExternalEML && consent.Sender == v.target.Address && consent.Recipient == v.target.Address &&
		v.draft.Inbound == "direct" && v.target.SourceID == "" && !verificationTerminal(v.state) && v.lease == "" && v.bindingExpires != nil && v.receipt != "" && ValidateSetupVerificationBinding(v.binding) && v.now.Before(*v.bindingExpires)
}
func (s Store) PrepareSetupDirect(ctx context.Context, a SetupVerificationAuthority, operation string, version int64, p sourceproof.DirectPolicy, public sourceproof.DirectPublic) (SetupDirectClaim, error) {
	var zero SetupDirectClaim
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	v, e := canaryAuthorityTransaction(ctx, tx, a, operation, version)
	if e != nil {
		return zero, e
	}
	if !validDirectRun(v) || !public.ValidAt(v.draft.Domain, p.SMTPHost, v.now) {
		return zero, ErrSetupVerificationConflict
	}
	pin, e := directPinForRun(ctx, tx, v, p)
	if e != nil {
		return zero, e
	}
	id, e := mailboxID()
	if e != nil {
		return zero, e
	}
	_, raw, _, e := inboundMaterial(id, v.target.Address, v.target.Address, v.now)
	if e != nil {
		return zero, e
	}
	expires := v.expires
	if v.bindingExpires.Before(expires) {
		expires = *v.bindingExpires
	}
	if public.ExpiresAt.Before(expires) {
		expires = public.ExpiresAt
	}
	// Keep the private query and PostgreSQL timestamptz at the same
	// precision. Round down so the challenge never outlives the DNS fact.
	expires = expires.Truncate(time.Microsecond)
	q := sourceproof.DirectQuery{Schema: "anas.native-direct-canary-query/v1", CanaryID: id, Mode: InboundDirectExternalEML, Policy: p, Pin: pin, CreatedAt: v.now, ExpiresAt: expires, Raw: raw}
	if !q.Valid() {
		return zero, ErrSetupVerificationConflict
	}
	query, _ := json.Marshal(q)
	before, _ := json.Marshal(public)
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_effect(run_id,id,kind,sender,recipient,state,reason,planned_at) VALUES($1,$2,'inbound-canary',$3,$3,'planned','direct-external-stimulus-prepared',$4)`, v.id, id, v.target.Address, v.now)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_direct(id,run_id,query,before_public,created_at,expires_at,postgres_started_at,state) VALUES($1,$2,$3::jsonb,$4::jsonb,$5,$6,$7,'prepared')`, id, v.id, query, before, v.now, expires, v.postgresStarted)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET version=version+1,updated_at=clock_timestamp() WHERE id=$1`, v.id)
	if e != nil {
		return zero, e
	}
	v.version++
	c := setupDirectRow{query: q, before: public, expires: expires}
	out := directClaim(v, c)
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}
func (s Store) ClaimSetupDirectObservation(ctx context.Context, a SetupVerificationAuthority, operation string, version int64) (SetupDirectClaim, error) {
	var zero SetupDirectClaim
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	v, e := canaryAuthorityTransaction(ctx, tx, a, operation, version)
	if e != nil {
		return zero, e
	}
	c, e := scanSetupDirect(tx.QueryRowContext(ctx, setupDirectSelect+` WHERE run_id=$1 FOR UPDATE`, v.id))
	if e != nil {
		return zero, e
	}
	pin, e := directPinForRun(ctx, tx, v, c.query.Policy)
	if e != nil || !validDirectRun(v) || c.state != "prepared" || !v.now.Before(c.expires) || !c.postgres.Equal(v.livePostgres) || pin != c.query.Pin {
		return zero, ErrSetupVerificationConflict
	}
	token, e := mailboxID()
	if e != nil {
		return zero, e
	}
	deadline := v.now.Add(180 * time.Second)
	if c.expires.Before(deadline) {
		deadline = c.expires
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_direct SET state='observing',observation_token=$2,observation_deadline=$3 WHERE id=$1`, c.id, token, deadline)
	if e != nil {
		return zero, e
	}
	effectResult, e := tx.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET state='started',started_at=$2,lease_token=$3,lease_until=$4 WHERE id=$1 AND state='planned'`, c.id, v.now, token, deadline)
	if e != nil {
		return zero, e
	}
	effectCount, e := effectResult.RowsAffected()
	if e != nil || effectCount != 1 {
		return zero, ErrSetupVerificationConflict
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET version=version+1,updated_at=clock_timestamp() WHERE id=$1`, v.id)
	if e != nil {
		return zero, e
	}
	v.version++
	c.token = token
	c.deadline = &deadline
	out := directClaim(v, c)
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}
func DirectPublicSameRoute(a, b sourceproof.DirectPublic) bool {
	if a.Domain != b.Domain || a.Host != b.Host || len(a.MX) != len(b.MX) || len(a.Addresses) != len(b.Addresses) {
		return false
	}
	for i, m := range a.MX {
		if m.Host != b.MX[i].Host || m.Preference != b.MX[i].Preference {
			return false
		}
	}
	for i, p := range a.Addresses {
		if p.Address != b.Addresses[i].Address {
			return false
		}
	}
	return true
}

type setupDirectRecord struct {
	Schema              string
	Native              sourceproof.DirectReceipt
	Public              sourceproof.DirectPublic
	Before, After       application.MailVerificationBindingResult
	StartedAt, Deadline time.Time
}

func validDirectObservations(c SetupDirectClaim, n sourceproof.DirectReceipt, p sourceproof.DirectPublic, current sourceproof.DirectRuntimeObservation, before application.MailVerificationBindingResult, bound application.MailPublicationBindingResult, now time.Time) bool {
	return reflect.DeepEqual(n.Query, c.Query) && n.ValidAt(n.CheckedAt) && !n.CheckedAt.Before(c.StartedAt) && !n.CheckedAt.After(now) &&
		c.BeforePublic.ValidAt(p.Domain, c.Query.Policy.SMTPHost, n.ServerTLS.ReceivedAt) && p.ValidAt(p.Domain, c.Query.Policy.SMTPHost, now) &&
		DirectPublicSameRoute(c.BeforePublic, p) && !p.RejectsKnownLocalPeer(n.ServerTLS.Peer) && !c.BeforePublic.RejectsKnownLocalPeer(n.ServerTLS.Peer) &&
		!p.StartedAt.Before(n.CheckedAt) && SetupVerificationCanaryHostValid(c.Host, before, before.CheckedAt) && !before.CheckedAt.Before(c.StartedAt) && !before.CheckedAt.After(n.CheckedAt) &&
		bound.Verification != nil && SetupVerificationCanaryHostValid(c.Host, *bound.Verification, now) && !bound.Verification.CheckedAt.Before(p.CheckedAt) &&
		bound.Schema == "anas.mail-publication-binding/v1" && bound.State == "complete" && bound.Reason == "bound" && ingressPublicationHandle.MatchString(bound.Handle) &&
		bound.ExpiresAt != nil && bound.ExpiresAt.Equal(bound.CheckedAt.Add(time.Minute)) && now.Before(*bound.ExpiresAt) &&
		!bound.CheckedAt.Before(bound.Verification.CheckedAt) && verificationBindingEqual(bound.Binding, c.Host.Binding) && bound.Binding.NativeDirect != nil && len(bound.Binding.Sources) == 0 &&
		current.ValidAt(n.RuntimeQuery(), now) && !current.CheckedAt.Before(p.CheckedAt) && !bound.Verification.CheckedAt.Before(current.CheckedAt) && now.Before(c.Deadline)
}
func (s Store) RecordSetupDirect(ctx context.Context, a SetupVerificationAuthority, c SetupDirectClaim, n sourceproof.DirectReceipt, p sourceproof.DirectPublic, current sourceproof.DirectRuntimeObservation, before application.MailVerificationBindingResult, bound application.MailPublicationBindingResult) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := canaryAuthorityTransaction(ctx, tx, a, c.Host.OperationID, c.Host.Version)
	if e != nil {
		return e
	}
	row, e := scanSetupDirect(tx.QueryRowContext(ctx, setupDirectSelect+` WHERE run_id=$1 FOR UPDATE`, v.id))
	if e != nil {
		return e
	}
	pin, e := directPinForRun(ctx, tx, v, c.Query.Policy)
	if e != nil || !validDirectRun(v) || row.state != "observing" || row.token != c.Token || row.deadline == nil || !row.deadline.Equal(c.Deadline) || !reflect.DeepEqual(row.query, c.Query) || !reflect.DeepEqual(row.before, c.BeforePublic) || pin != c.Query.Pin || !row.postgres.Equal(v.livePostgres) || !validDirectObservations(c, n, p, current, before, bound, v.now) {
		return ErrSetupVerificationConflict
	}
	record := setupDirectRecord{Schema: "anas.mail-direct-original-proof/v1", Native: n, Public: p, Before: before, After: *bound.Verification, StartedAt: c.StartedAt, Deadline: c.Deadline}
	record.Before.Receipt = ""
	record.After.Receipt = ""
	proof, e := json.Marshal(record)
	if e != nil || len(proof) > 400000 {
		return ErrSetupVerificationInvalid
	}
	public, _ := json.Marshal(p)
	nativeCurrent, _ := json.Marshal(current)
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_direct SET state='observed',observation_token=NULL,observation_deadline=NULL,proof=$2::jsonb,recorded_at=clock_timestamp(),publication_handle=$3,publication_state='observed',current_public=$4::jsonb,publication_checked_at=$5,publication_expires_at=$6,current_native=$7::jsonb WHERE id=$1`, row.id, proof, bound.Handle, public, bound.CheckedAt, *bound.ExpiresAt, nativeCurrent)
	if e != nil {
		return e
	}
	effectResult, e := tx.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET state='observed',reason='direct-native-stored',finished_at=clock_timestamp(),lease_token=NULL,lease_until=NULL WHERE id=$1 AND state='started' AND lease_token=$2`, row.id, c.Token)
	if e != nil {
		return e
	}
	effectCount, e := effectResult.RowsAffected()
	if e != nil || effectCount != 1 {
		return ErrSetupVerificationConflict
	}
	for _, step := range []struct {
		name, layer, reason string
		at                  time.Time
	}{{"inbound-route", "native", "direct-external-tls-received", n.ServerTLS.ReceivedAt}, {"local-storage", "native", "direct-unique-guid-full-mime", n.CheckedAt}, {"dns", "dns", "direct-mx-and-certificate-observed", p.CheckedAt}} {
		_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_step(run_id,version,name,layer,state,reason,checked_at) VALUES($1,$2,$3,$4,'passed',$5,$6)`, v.id, v.version+1, step.name, step.layer, step.reason, step.at)
		if e != nil {
			return e
		}
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET version=version+1,binding_checked_at=$2,updated_at=clock_timestamp() WHERE id=$1`, v.id, bound.Verification.CheckedAt)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func (s Store) FailSetupDirect(ctx context.Context, c SetupDirectClaim) error {
	// Negative completion is bound to the original private claim and can never
	// create or revive a positive; it remains possible after the human revokes.
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var id string
	e = tx.QueryRowContext(ctx, `SELECT id::text FROM mail.setup_verification_run WHERE id=$1 AND operation_id=$2 FOR UPDATE`, c.Host.RunID, c.Host.OperationID).Scan(&id)
	if e != nil {
		return e
	}
	r, e := tx.ExecContext(ctx, `UPDATE mail.setup_verification_direct SET state='unknown',observation_token=NULL,observation_deadline=NULL,publication_state='terminal' WHERE run_id=$1 AND state='observing' AND observation_token=$2`, id, c.Token)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		return ErrSetupVerificationConflict
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET state='unknown',reason='direct-observation-unconfirmed',finished_at=clock_timestamp(),lease_token=NULL,lease_until=NULL WHERE run_id=$1 AND id=$2 AND state='started' AND lease_token=$3`, id, c.Query.CanaryID, c.Token)
	if e != nil {
		return e
	}
	return tx.Commit()
}
