package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"net/netip"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

//go:embed setup_receiver.sql
var setupReceiverSchema string

const SetupReceiverMaximumBytes = 65536
const SetupReceiverObservationTimeout = 90 * time.Second

// This private work comes from the original canary/effect/credential rows.
// There is no HTTP or report-import decoder for either claim or observation.
type SetupReceiverClaim struct {
	Host                 SetupVerificationClaim          `json:"-"`
	Target               SetupVerificationTarget         `json:"-"`
	Material             SetupVerificationCanaryMaterial `json:"-"`
	Lookup               OutboundDeliveryProofLookup     `json:"-"`
	PreparedAt, Deadline time.Time                       `json:"-"`
}

func (SetupReceiverClaim) String() string     { return "[private original canary receiver claim]" }
func (v SetupReceiverClaim) GoString() string { return v.String() }

type SetupReceiverObservation struct {
	Host, Account, Mailbox                            string     `json:"-"`
	Peer                                              netip.Addr `json:"-"`
	UIDValidity, UID                                  uint32     `json:"-"`
	StartedAt, CheckedAt                              time.Time  `json:"-"`
	TLSVerified, ReadOnly, FullMessage, StableMailbox bool       `json:"-"`
	Raw                                               []byte     `json:"-"`
}

func (SetupReceiverObservation) String() string {
	return "[private independent final receiver observation]"
}
func (v SetupReceiverObservation) GoString() string { return v.String() }

func SetupReceiverIndependent(c SetupReceiverClaim, host, account, mailbox string) bool {
	if !ValidateSetupVerificationBinding(c.Host.Binding) || !sourceproof.PublicHostname(host) ||
		len(account) < 1 || len(account) > 254 || len(mailbox) < 1 || len(mailbox) > 255 ||
		strings.ContainsAny(account+mailbox, "\x00\r\n") {
		return false
	}
	for _, origin := range append([]string{c.Host.Binding.MailOrigin, c.Host.Binding.WebmailOrigin}, receiverSourceOrigins(c.Host.Binding)...) {
		u, err := url.Parse(origin)
		if err != nil || strings.EqualFold(host, u.Hostname()) {
			return false
		}
	}
	return true
}

func receiverSourceOrigins(b *application.MailVerificationPublicBinding) []string {
	origins := make([]string, 0, len(b.Sources))
	for _, source := range b.Sources {
		origins = append(origins, source.Origin)
	}
	return origins
}

// Accept simple relay-generated IDs, never another ANAS verification ID.
var receiverRelayID = regexp.MustCompile(`^<[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)*@[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)+>$`)

// A relay can re-encode the fixed ASCII message. Require identical decoded
// bytes including the complete nonce, and reject ambiguous headers.
func SetupReceiverMessageMatches(material SetupVerificationCanaryMaterial, raw []byte) bool {
	if !ValidSetupVerificationCanaryMaterial(material) || len(raw) == 0 || len(raw) > SetupReceiverMaximumBytes {
		return false
	}
	expected, err := mail.ReadMessage(bytes.NewReader(material.Raw))
	if err != nil {
		return false
	}
	actual, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	ids := actual.Header["Message-Id"]
	if len(ids) != 1 {
		return false
	}
	if id := ids[0]; id != expected.Header.Get("Message-ID") &&
		(strings.HasPrefix(strings.ToLower(id), "<anas-verification.") || !receiverRelayID.MatchString(id)) {
		return false
	}
	relayed := ids[0] != expected.Header.Get("Message-ID")
	for _, key := range []string{"From", "To", "Subject", "Mime-Version", "Date", "Content-Type", "Content-Transfer-Encoding"} {
		if len(actual.Header[key]) != 1 || len(expected.Header[key]) != 1 {
			return false
		}
		if relayed && (key == "Date" || key == "Content-Type" || key == "Content-Transfer-Encoding") {
			continue
		}
		if actual.Header[key][0] != expected.Header[key][0] {
			return false
		}
	}
	if len(actual.Header["Bcc"]) != 0 || len(actual.Header["Cc"]) != 0 {
		return false
	}
	if relayed {
		date, err := actual.Header.Date()
		if err != nil || date.Before(material.CreatedAt.Truncate(time.Second)) || date.After(material.CreatedAt.Add(15*time.Minute)) {
			return false
		}
	}
	media, params, err := mime.ParseMediaType(actual.Header.Get("Content-Type"))
	if err != nil || media != "text/plain" || len(params) != 1 {
		return false
	}
	encoding := actual.Header.Get("Content-Transfer-Encoding")
	if relayed && params["charset"] == "utf-8" && encoding == "quoted-printable" {
		actual.Body = quotedprintable.NewReader(actual.Body)
	} else if params["charset"] != "us-ascii" || encoding != "7bit" {
		return false
	}
	want, err := io.ReadAll(expected.Body)
	if err != nil {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(actual.Body, SetupReceiverMaximumBytes+1))
	return err == nil && bytes.Equal(body, want)
}

func ValidSetupReceiverObservation(c SetupReceiverClaim, o SetupReceiverObservation, now time.Time) bool {
	return SetupReceiverIndependent(c, o.Host, o.Account, o.Mailbox) &&
		o.TLSVerified && o.ReadOnly && o.FullMessage && o.StableMailbox &&
		sourceproof.GloballyRoutable(o.Peer) && o.UIDValidity != 0 && o.UID != 0 &&
		!c.PreparedAt.IsZero() && c.PreparedAt.Before(c.Deadline) &&
		!o.StartedAt.Before(c.PreparedAt) && !o.CheckedAt.Before(o.StartedAt) &&
		!o.CheckedAt.After(o.StartedAt.Add(SetupReceiverObservationTimeout)) &&
		!o.CheckedAt.After(now) && now.Before(c.Deadline) &&
		SetupReceiverMessageMatches(c.Material, o.Raw)
}

func SetupReceiverNativeProofCurrent(c SetupReceiverClaim, p OutboundDeliveryProof, at time.Time) bool {
	return p.Found && p.Association == "bound" && p.Coverage == "continuous" &&
		verificationUUID(p.SourceID) && verificationUUID(p.OccurrenceID) && p.BounceCreatedAt == nil &&
		p.NativeAcceptedAt != nil && !p.NativeAcceptedAt.Before(c.Material.CreatedAt) && !p.NativeAcceptedAt.After(at) &&
		p.Recipient.Ordinal == 0 && p.Recipient.Address == c.Material.Recipient &&
		p.Recipient.State == "upstream-accepted" && p.Recipient.NativeAt != nil &&
		!p.Recipient.NativeAt.Before(*p.NativeAcceptedAt) && !p.Recipient.NativeAt.After(at)
}

func receiverClaimForRun(ctx context.Context, tx *sql.Tx, v verificationRun) (SetupReceiverClaim, error) {
	var c SetupReceiverClaim
	if verificationTerminal(v.state) || v.lease != "" || v.bindingExpires == nil || v.receipt == "" ||
		!ValidateSetupVerificationBinding(v.binding) {
		return c, ErrSetupVerificationConflict
	}
	var id, state, kind, request, envelope, from, recipient string
	var reserved *time.Time
	err := tx.QueryRowContext(ctx, `SELECT e.id::text,e.state,e.kind,COALESCE(c.submission_request,''),
 COALESCE(c.submission_envelope,''),COALESCE(c.submission_visible_from,''),COALESCE(c.submission_recipient,''),c.submission_reserved_at
 FROM mail.setup_verification_effect e JOIN mail.setup_verification_canary c ON c.effect_id=e.id
 WHERE e.run_id=$1 AND e.kind='outbound-canary'`, v.id).Scan(&id, &state, &kind, &request, &envelope, &from, &recipient, &reserved)
	if err != nil {
		return c, err
	}
	row, err := readVerificationCanary(ctx, tx, id)
	if err != nil {
		return c, err
	}
	var smtp SetupVerificationCanarySMTPResult
	if kind != "outbound-canary" || state != "observed" || !row.recorded.Valid || !row.afterChecked.Valid ||
		!row.credential.Valid || !row.started.Valid || !row.until.Valid || reserved == nil ||
		reserved.Before(row.started.Time) || reserved.After(row.until.Time) ||
		!submissionRequestPattern.MatchString(request) || envelope != row.material.Sender || from != envelope || recipient != row.material.Recipient ||
		!verificationDecode(row.smtp, &smtp, 2048) || smtp.State != "accepted" ||
		!ValidSetupVerificationCanarySMTPResult(smtp, SetupVerificationCanaryDispatch{StartedAt: row.started.Time, Material: row.material}) {
		return c, ErrSetupVerificationConflict
	}
	c.Host = SetupVerificationClaim{RunID: v.id, OperationID: v.operation, Version: v.version, Action: "revalidate", Receipt: v.receipt, Binding: v.binding, BindingExpiresAt: v.bindingExpires}
	c.Target, c.Material = v.target, row.material
	c.Lookup = OutboundDeliveryProofLookup{CredentialID: row.credential.String, RequestID: request, OwnerAnchor: v.owner,
		MailboxID: v.target.MailboxID, SessionID: v.session, AuthorizationEpoch: v.target.AuthorizationEpoch,
		Envelope: envelope, VisibleFrom: from, Recipient: recipient}
	c.PreparedAt, c.Deadline = v.now, v.expires
	if v.bindingExpires.Before(c.Deadline) {
		c.Deadline = *v.bindingExpires
	}
	return c, nil
}

func sameReceiverClaim(a, b SetupReceiverClaim) bool {
	return reflect.DeepEqual(a.Host, b.Host) && a.Target == b.Target && reflect.DeepEqual(a.Material, b.Material) &&
		a.Lookup == b.Lookup && a.Deadline.Equal(b.Deadline)
}

func (s Store) PrepareSetupReceiver(ctx context.Context, a SetupVerificationAuthority, operation string, version int64) (SetupReceiverClaim, error) {
	var zero SetupReceiverClaim
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	v, err := canaryAuthorityTransaction(ctx, tx, a, operation, version)
	if err != nil {
		return zero, err
	}
	c, err := receiverClaimForRun(ctx, tx, v)
	if err != nil {
		return zero, err
	}
	var existing bool
	if err = tx.QueryRowContext(ctx, `SELECT receiver_result IS NOT NULL FROM mail.setup_verification_canary WHERE effect_id=$1`, c.Material.EffectID).Scan(&existing); err != nil {
		return zero, err
	}
	if existing {
		return zero, ErrSetupVerificationConflict
	}
	p, err := outboundDeliveryProofForSubmissionTx(ctx, tx, c.Lookup)
	if err != nil {
		return zero, err
	}
	if !SetupReceiverNativeProofCurrent(c, p, v.now) {
		return zero, ErrSetupVerificationConflict
	}
	if err = tx.Commit(); err != nil {
		return zero, err
	}
	return c, nil
}

// The wire object is private database storage, not a browser/API request.
// No receiver password, OAuth token or Mail session is ever persisted here.
type setupReceiverRecord struct {
	Schema                                                             string
	Host, Account, Mailbox, Peer                                       string
	UIDValidity, UID                                                   uint32
	PreparedAt, StartedAt, CheckedAt, Deadline                         time.Time
	Raw                                                                []byte
	OriginalSHA256, ReceivedSHA256, NativeSourceID, NativeOccurrenceID string
	Before, After                                                      application.MailVerificationBindingResult
}

func receiverRecord(c SetupReceiverClaim, o SetupReceiverObservation, p OutboundDeliveryProof, before, after application.MailVerificationBindingResult) setupReceiverRecord {
	sum := sha256.Sum256(o.Raw)
	// Receipts are opaque authorization secrets. Historical validation consumes
	// only the matching public binding, original timestamps and result state.
	before.Receipt = ""
	after.Receipt = ""
	return setupReceiverRecord{Schema: "anas.mail-final-receiver/v1", Host: o.Host, Account: o.Account, Mailbox: o.Mailbox, Peer: o.Peer.String(),
		UIDValidity: o.UIDValidity, UID: o.UID, PreparedAt: c.PreparedAt, StartedAt: o.StartedAt, CheckedAt: o.CheckedAt, Deadline: c.Deadline,
		Raw: append([]byte(nil), o.Raw...), OriginalSHA256: c.Material.SHA256, ReceivedSHA256: hex.EncodeToString(sum[:]),
		NativeSourceID: p.SourceID, NativeOccurrenceID: p.OccurrenceID, Before: before, After: after}
}

func (s Store) RecordSetupReceiver(ctx context.Context, a SetupVerificationAuthority, c SetupReceiverClaim, o SetupReceiverObservation, before, after application.MailVerificationBindingResult) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	v, err := canaryAuthorityTransaction(ctx, tx, a, c.Host.OperationID, c.Host.Version)
	if err != nil {
		return err
	}
	current, err := receiverClaimForRun(ctx, tx, v)
	if err != nil {
		return err
	}
	if !sameReceiverClaim(c, current) || !ValidSetupReceiverObservation(c, o, v.now) ||
		!SetupVerificationCanaryHostValid(c.Host, before, before.CheckedAt) || !SetupVerificationCanaryHostValid(c.Host, after, v.now) ||
		before.CheckedAt.Before(c.PreparedAt) || before.CheckedAt.After(o.StartedAt) || after.CheckedAt.Before(o.CheckedAt) {
		return ErrSetupVerificationConflict
	}
	p, err := outboundDeliveryProofForSubmissionTx(ctx, tx, c.Lookup)
	if err != nil {
		return err
	}
	if !SetupReceiverNativeProofCurrent(c, p, o.CheckedAt) {
		return ErrSetupVerificationConflict
	}
	raw, err := json.Marshal(receiverRecord(c, o, p, before, after))
	if err != nil || len(raw) > 200000 {
		return ErrSetupVerificationInvalid
	}
	r, err := tx.ExecContext(ctx, `UPDATE mail.setup_verification_canary SET receiver_result=$2::jsonb,receiver_recorded_at=clock_timestamp()
 WHERE effect_id=$1 AND receiver_result IS NULL`, c.Material.EffectID, raw)
	if err != nil {
		return err
	}
	if n, e := r.RowsAffected(); e != nil || n != 1 {
		return ErrSetupVerificationConflict
	}
	for _, step := range []struct {
		name, layer, reason string
		at                  time.Time
	}{
		{"upstream-acceptance", "upstream", "upstream-accepted", *p.Recipient.NativeAt},
		{"final-delivery", "destination", "independent-receiver-observed", o.CheckedAt}} {
		_, err = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_step(run_id,version,name,layer,state,reason,checked_at)
 VALUES($1,$2,$3,$4,'passed',$5,$6)`, v.id, v.version+1, step.name, step.layer, step.reason, step.at)
		if err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET version=version+1,binding_checked_at=$2,updated_at=clock_timestamp() WHERE id=$1`, v.id, after.CheckedAt)
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Validate historical receiver bytes at their original completed observation;
// present readiness separately requires the current publication binding.
func receiverRecordValid(c SetupReceiverClaim, r setupReceiverRecord, p OutboundDeliveryProof) bool {
	peer, err := netip.ParseAddr(r.Peer)
	if err != nil {
		return false
	}
	sum := sha256.Sum256(r.Raw)
	if !r.Deadline.Equal(c.Deadline) || r.PreparedAt.Before(c.Material.CreatedAt) {
		return false
	}
	c.PreparedAt = r.PreparedAt
	o := SetupReceiverObservation{Host: r.Host, Account: r.Account, Mailbox: r.Mailbox, Peer: peer, UIDValidity: r.UIDValidity, UID: r.UID,
		StartedAt: r.StartedAt, CheckedAt: r.CheckedAt, TLSVerified: true, ReadOnly: true, FullMessage: true, StableMailbox: true, Raw: r.Raw}
	if r.Schema != "anas.mail-final-receiver/v1" || r.OriginalSHA256 != c.Material.SHA256 || r.ReceivedSHA256 != hex.EncodeToString(sum[:]) ||
		r.NativeSourceID != p.SourceID || r.NativeOccurrenceID != p.OccurrenceID || !ValidSetupReceiverObservation(c, o, r.CheckedAt) ||
		!SetupReceiverNativeProofCurrent(c, p, r.CheckedAt) || r.Before.Receipt != "" || r.After.Receipt != "" {
		return false
	}
	for _, host := range []application.MailVerificationBindingResult{r.Before, r.After} {
		if host.Schema != "anas.mail-runtime-binding/v1" || host.State != "complete" || host.Reason != "bound" || !verificationBindingEqual(host.Binding, c.Host.Binding) || host.ExpiresAt == nil || c.Host.BindingExpiresAt == nil || !host.ExpiresAt.Equal(*c.Host.BindingExpiresAt) ||
			!host.CheckedAt.Before(*host.ExpiresAt) || host.CheckedAt.Before(r.PreparedAt) || host.CheckedAt.After(r.Deadline) {
			return false
		}
	}
	return !r.Before.CheckedAt.After(r.StartedAt) && !r.After.CheckedAt.Before(r.CheckedAt) && r.After.CheckedAt.Before(r.Deadline)
}

func readSetupReceiverReadiness(ctx context.Context, tx *sql.Tx, e *SetupReadinessEvidence) error {
	if e.Reason != "current-inbound-proof" && e.Reason != "current-direct-proof" {
		return nil
	}
	owner, mailbox, address, claim := e.Public.Scope.OwnerAnchor, e.Public.Scope.MailboxID, e.Public.Scope.Address, e.Public.Scope.ClaimVersion
	if e.Direct != nil {
		p := e.Direct.Query.Pin
		owner, mailbox, address, claim = p.OwnerAnchor, p.MailboxID, p.Address, p.ClaimVersion
	}
	binding, err := json.Marshal(e.Binding)
	if err != nil {
		return err
	}
	var id string
	var raw []byte
	// Pick the newest original result for this exact deployed configuration and
	// recipient tuple. Arbitrarily counting historical runs must not block a
	// previously proved inbound source, and an older positive cannot hide the
	// selected newer result's invalidation.
	err = tx.QueryRowContext(ctx, `SELECT v.id::text,c.receiver_result FROM mail.setup_verification_run v
 JOIN mail.setup_verification_canary c ON c.run_id=v.id
 WHERE v.draft_revision=$1 AND v.binding=$2::jsonb AND v.owner_anchor=$3
 AND v.target->>'source_id'=$4 AND v.target->>'mailbox_id'=$5
 AND v.target->>'address'=$6 AND v.target->>'claim_version'=$7
 AND v.postgres_started_at=pg_postmaster_start_time()
 AND c.receiver_result IS NOT NULL ORDER BY c.receiver_recorded_at DESC,v.id LIMIT 1`,
		e.Setup.Revision, binding, owner, e.SourceID, mailbox, address, claim).Scan(&id, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	v, err := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1`, id))
	if err != nil {
		return err
	}
	if verificationTerminal(v.state) || !v.postgresStarted.Equal(v.livePostgres) || v.revision != e.Setup.Revision || v.draft != e.Setup.Draft ||
		!verificationBindingEqual(v.binding, e.Binding) || v.target.SourceID != e.SourceID || v.target.MailboxID != mailbox ||
		v.target.Address != address || v.target.ClaimVersion != claim || v.owner != owner {
		return nil
	}
	current, err := verificationTarget(ctx, tx, SetupVerificationAuthority{Owner: v.owner}, v.request, false)
	if errors.Is(err, ErrSetupVerificationConflict) || errors.Is(err, ErrProjectionConflict) || errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if current != v.target {
		return nil
	}
	c, err := receiverClaimForRun(ctx, tx, v)
	if errors.Is(err, ErrSetupVerificationConflict) || errors.Is(err, ErrSetupVerificationInvalid) || errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var record setupReceiverRecord
	if !verificationDecode(raw, &record, 200000) || record.CheckedAt.After(e.CheckedAt) {
		return nil
	}
	p, err := outboundDeliveryProofForSubmissionTx(ctx, tx, c.Lookup)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrOutboundDeliveryInvalid) {
		return nil
	}
	if err != nil {
		return err
	}
	if receiverRecordValid(c, record, p) {
		at := record.CheckedAt
		e.OutboundProofAt = &at
	}
	return nil
}
