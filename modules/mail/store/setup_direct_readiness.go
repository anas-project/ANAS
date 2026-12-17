package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

type SetupDirectEvidence struct {
	Query          sourceproof.DirectQuery              `json:"-"`
	Native         sourceproof.DirectReceipt            `json:"-"`
	BeforePublic   sourceproof.DirectPublic             `json:"-"`
	OriginalPublic sourceproof.DirectPublic             `json:"-"`
	CurrentPublic  sourceproof.DirectPublic             `json:"-"`
	CurrentNative  sourceproof.DirectRuntimeObservation `json:"-"`
}

func (e SetupDirectEvidence) Current(b *application.MailVerificationPublicBinding, domain string, now time.Time) bool {
	return ValidateSetupVerificationBinding(b) && b.NativeDirect != nil && len(b.Sources) == 0 && e.Query.Valid() &&
		b.NativeDirect.Generation == e.Query.Policy.Generation && b.NativeDirect.SMTPHost == e.Query.Policy.SMTPHost &&
		reflect.DeepEqual(e.Query, e.Native.Query) && e.Native.ValidAt(e.Native.CheckedAt) && e.BeforePublic.ValidAt(domain, e.Query.Policy.SMTPHost, e.Native.ServerTLS.ReceivedAt) &&
		e.OriginalPublic.ValidAt(domain, e.Query.Policy.SMTPHost, e.OriginalPublic.CheckedAt) && !e.OriginalPublic.StartedAt.Before(e.Native.CheckedAt) &&
		DirectPublicSameRoute(e.BeforePublic, e.OriginalPublic) && DirectPublicSameRoute(e.OriginalPublic, e.CurrentPublic) &&
		!e.BeforePublic.RejectsKnownLocalPeer(e.Native.ServerTLS.Peer) && !e.OriginalPublic.RejectsKnownLocalPeer(e.Native.ServerTLS.Peer) &&
		e.CurrentPublic.ValidAt(domain, e.Query.Policy.SMTPHost, now) && e.CurrentNative.ValidAt(e.Native.RuntimeQuery(), now) && !e.CurrentNative.CheckedAt.Before(e.CurrentPublic.CheckedAt)
}
func directHistoricalRecord(v verificationRun, c setupDirectRow) (setupDirectRecord, bool) {
	var p setupDirectRecord
	if !verificationDecode(c.proof, &p, 400000) || p.Schema != "anas.mail-direct-original-proof/v1" || !reflect.DeepEqual(p.Native.Query, c.query) || !p.Native.ValidAt(p.Native.CheckedAt) ||
		!c.query.CreatedAt.Equal(c.created) || !c.query.ExpiresAt.Truncate(time.Microsecond).Equal(c.expires) || p.StartedAt.Before(c.created) || p.Deadline.After(c.expires) || !p.StartedAt.Before(p.Deadline) ||
		p.Native.CheckedAt.Before(p.StartedAt) || !p.Native.CheckedAt.Before(p.Deadline) || p.Public.StartedAt.Before(p.Native.CheckedAt) || !p.Public.CheckedAt.Before(p.Deadline) ||
		!p.Public.ValidAt(v.draft.Domain, c.query.Policy.SMTPHost, p.Public.CheckedAt) || !c.before.ValidAt(v.draft.Domain, c.query.Policy.SMTPHost, p.Native.ServerTLS.ReceivedAt) ||
		!DirectPublicSameRoute(c.before, p.Public) || c.before.RejectsKnownLocalPeer(p.Native.ServerTLS.Peer) || p.Public.RejectsKnownLocalPeer(p.Native.ServerTLS.Peer) {
		return p, false
	}
	for _, host := range []application.MailVerificationBindingResult{p.Before, p.After} {
		if host.Schema != "anas.mail-runtime-binding/v1" || host.State != "complete" || host.Reason != "bound" || host.Receipt != "" || !verificationBindingEqual(host.Binding, v.binding) || host.ExpiresAt == nil || v.bindingExpires == nil || !host.ExpiresAt.Equal(*v.bindingExpires) || host.CheckedAt.Before(p.StartedAt) || !host.CheckedAt.Before(p.Deadline) {
			return p, false
		}
	}
	return p, !p.Before.CheckedAt.After(p.Native.CheckedAt) && !p.After.CheckedAt.Before(p.Public.CheckedAt)
}
func directReadCurrent(ctx context.Context, tx *sql.Tx, state SetupState) (verificationRun, setupDirectRow, error) {
	var v verificationRun
	var c setupDirectRow
	var id string
	e := tx.QueryRowContext(ctx, `SELECT d.run_id::text FROM mail.setup_verification_direct d JOIN mail.setup_verification_run v ON v.id=d.run_id WHERE v.draft_revision=$1 ORDER BY d.created_at DESC,d.id DESC LIMIT 1`, state.Revision).Scan(&id)
	if e != nil {
		return v, c, e
	}
	v, e = scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1`, id))
	if e != nil {
		return v, c, e
	}
	c, e = scanSetupDirect(tx.QueryRowContext(ctx, setupDirectSelect+` WHERE run_id=$1`, id))
	return v, c, e
}
func directCurrentTarget(ctx context.Context, tx *sql.Tx, state SetupState, v verificationRun, c setupDirectRow) bool {
	if state.Draft.Inbound != "direct" || v.revision != state.Revision || v.draft != state.Draft || verificationTerminal(v.state) || !v.postgresStarted.Equal(v.livePostgres) || !c.postgres.Equal(v.livePostgres) || c.state != "observed" || c.publicationState == "terminal" || !directBindingPolicy(v, c.query.Policy) {
		return false
	}
	target, e := verificationTarget(ctx, tx, SetupVerificationAuthority{Owner: v.owner}, v.request, false)
	if e != nil || target != v.target {
		return false
	}
	pin, e := directPinForRun(ctx, tx, v, c.query.Policy)
	return e == nil && pin == c.query.Pin
}
func readSetupDirectReadiness(ctx context.Context, tx *sql.Tx, state SetupState, now time.Time) (SetupReadinessEvidence, error) {
	out := SetupReadinessEvidence{Setup: state, CheckedAt: now, Reason: "direct-receiving-unconfirmed"}
	v, c, e := directReadCurrent(ctx, tx, state)
	if errors.Is(e, sql.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if !directCurrentTarget(ctx, tx, state, v, c) || c.recorded == nil || c.publicationState != "observed" || c.publicationChecked == nil || c.publicationExpires == nil ||
		c.publicationChecked.After(v.now) || !c.publicationExpires.Equal(c.publicationChecked.Add(time.Minute)) || !v.now.Before(*c.publicationExpires) || !ingressPublicationHandle.MatchString(c.handle) {
		return out, nil
	}
	p, ok := directHistoricalRecord(v, c)
	if !ok {
		return out, nil
	}
	out.Direct = &SetupDirectEvidence{Query: c.query, Native: p.Native, BeforePublic: c.before, OriginalPublic: p.Public, CurrentPublic: c.current, CurrentNative: c.nativeCurrent}
	out.Binding, out.RunVersion, out.ProbeVersion = v.binding, v.version, c.publicationVersion
	out.ExpiresAt = *c.publicationExpires
	if c.current.ExpiresAt.Before(out.ExpiresAt) {
		out.ExpiresAt = c.current.ExpiresAt
	}
	if until := c.nativeCurrent.CheckedAt.Add(time.Minute); until.Before(out.ExpiresAt) {
		out.ExpiresAt = until
	}
	out.InboundProofAt = &p.Native.ServerTLS.ReceivedAt
	out.NativeProofAt = &p.Native.CheckedAt
	out.PublicProofAt = &c.current.CheckedAt
	out.Reason = "current-direct-proof"
	if !out.Current(state, v.now) {
		out.Reason = "current-direct-proof-unconfirmed"
	}
	return out, nil
}

type SetupDirectPublicationClaim struct {
	CanaryID, RunID, OperationID, Handle string                                     `json:"-"`
	Version, RunVersion                  int64                                      `json:"-"`
	Binding                              *application.MailVerificationPublicBinding `json:"-"`
	Policy                               sourceproof.DirectPolicy                   `json:"-"`
	Domain                               string                                     `json:"-"`
	OriginalPublic                       sourceproof.DirectPublic                   `json:"-"`
	NativeQuery                          sourceproof.DirectRuntimeQuery             `json:"-"`
}

func (SetupDirectPublicationClaim) String() string     { return "[private direct publication claim]" }
func (c SetupDirectPublicationClaim) GoString() string { return c.String() }
func (s Store) SetupDirectPublicationClaim(ctx context.Context) (*SetupDirectPublicationClaim, error) {
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	state, e := readSetup(ctx, tx)
	if e != nil {
		return nil, e
	}
	if state.Draft.Inbound != "direct" {
		return nil, tx.Commit()
	}
	v, c, e := directReadCurrent(ctx, tx, state)
	if errors.Is(e, sql.ErrNoRows) {
		return nil, tx.Commit()
	}
	if e != nil {
		return nil, e
	}
	if !directCurrentTarget(ctx, tx, state, v, c) || !ingressPublicationHandle.MatchString(c.handle) {
		return nil, tx.Commit()
	}
	p, ok := directHistoricalRecord(v, c)
	if !ok {
		return nil, tx.Commit()
	}
	claim := &SetupDirectPublicationClaim{CanaryID: c.id, RunID: v.id, OperationID: v.operation, Handle: c.handle, Version: c.publicationVersion, RunVersion: v.version, Binding: v.binding, Policy: c.query.Policy, Domain: v.draft.Domain, OriginalPublic: p.Public, NativeQuery: p.Native.RuntimeQuery()}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return claim, nil
}
func ValidSetupDirectPublication(c SetupDirectPublicationClaim, r application.MailPublicationBindingResult, p sourceproof.DirectPublic, n sourceproof.DirectRuntimeObservation, now time.Time) bool {
	return verificationUUID(c.CanaryID) && verificationUUID(c.RunID) && VerificationOperationValid(c.OperationID) && c.Version > 0 && c.RunVersion > 0 && ingressPublicationHandle.MatchString(c.Handle) &&
		r.Schema == "anas.mail-publication-binding/v1" && r.State == "complete" && r.Reason == "bound" && r.Handle == c.Handle && r.Verification == nil &&
		r.ExpiresAt != nil && r.ExpiresAt.Equal(r.CheckedAt.Add(time.Minute)) && !r.CheckedAt.After(now) && now.Sub(r.CheckedAt) <= 30*time.Second && now.Before(*r.ExpiresAt) &&
		verificationBindingEqual(r.Binding, c.Binding) && ValidateSetupVerificationBinding(r.Binding) && r.Binding.NativeDirect != nil && len(r.Binding.Sources) == 0 &&
		r.Binding.NativeDirect.Generation == c.Policy.Generation && r.Binding.NativeDirect.SMTPHost == c.Policy.SMTPHost &&
		p.ValidAt(c.Domain, c.Policy.SMTPHost, now) && DirectPublicSameRoute(c.OriginalPublic, p) && !r.CheckedAt.Before(p.CheckedAt) && n.ValidAt(c.NativeQuery, now) && !n.CheckedAt.Before(p.CheckedAt)
}
func (s Store) RecordSetupDirectPublication(ctx context.Context, c SetupDirectPublicationClaim, r application.MailPublicationBindingResult, p sourceproof.DirectPublic, n sourceproof.DirectRuntimeObservation) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1 FOR UPDATE`, c.RunID))
	if e != nil {
		return e
	}
	state, e := readSetup(ctx, tx)
	if e != nil {
		return e
	}
	row, e := scanSetupDirect(tx.QueryRowContext(ctx, setupDirectSelect+` WHERE id=$1 FOR UPDATE`, c.CanaryID))
	if e != nil {
		return e
	}
	if v.version != c.RunVersion || row.run != c.RunID || row.handle != c.Handle || row.publicationVersion != c.Version || !directCurrentTarget(ctx, tx, state, v, row) || !ValidSetupDirectPublication(c, r, p, n, v.now) {
		return ErrSetupVerificationConflict
	}
	raw, _ := json.Marshal(p)
	native, _ := json.Marshal(n)
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_direct SET publication_version=publication_version+1,publication_state='observed',current_public=$2::jsonb,publication_checked_at=$3,publication_expires_at=$4,current_native=$5::jsonb WHERE id=$1`, c.CanaryID, raw, r.CheckedAt, *r.ExpiresAt, native)
	if e != nil {
		return e
	}
	return tx.Commit()
}
func (s Store) FailSetupDirectPublication(ctx context.Context, c SetupDirectPublicationClaim) error {
	r, e := s.DB.ExecContext(ctx, `UPDATE mail.setup_verification_direct SET publication_version=publication_version+1,publication_state='terminal' WHERE id=$1 AND run_id=$2 AND publication_handle=$3 AND publication_version=$4 AND postgres_started_at=pg_postmaster_start_time()`, c.CanaryID, c.RunID, c.Handle, c.Version)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil || n != 1 {
		return ErrSetupVerificationConflict
	}
	return nil
}
