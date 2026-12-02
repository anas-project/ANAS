package store

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

const InboundAutomaticPublic = "automatic-public-mx-once"
const InboundExternalEML = "source-chain-external-eml"

// New action leases are independent of B60/C120. Every action is additionally
// clamped to the ORIGINAL run/receipt. They never refresh either authority.
func IngressActivationActionBudget(action string) time.Duration {
	switch action {
	case "prepare":
		return 120 * time.Second
	case "source-route", "destination", "close-public-rule", "close-source-route":
		return 240 * time.Second
	case "public-rule", "public-send":
		return 300 * time.Second
	case "activate":
		return 180 * time.Second
	}
	return 0
}

type SetupVerificationInboundClaim struct {
	Host                                                        SetupVerificationClaim       `json:"-"`
	Input                                                       SetupVerificationChecksInput `json:"-"`
	CanaryID, StepID, SourceID, Generation, Action, Mode, Owner string                       `json:"-"`
	GateVersion                                                 int64                        `json:"-"`
	Target                                                      SetupVerificationTarget      `json:"-"`
	SourceIntroduced, PublicIntroduced                          bool                         `json:"-"`
	StartedAt                                                   time.Time                    `json:"-"`
}

func (SetupVerificationInboundClaim) String() string     { return "[private inbound verification claim]" }
func (c SetupVerificationInboundClaim) GoString() string { return c.String() }

type SetupVerificationInboundView struct {
	OperationID          string                         `json:"operation_id"`
	Version              int64                          `json:"version"`
	RunState             string                         `json:"run_state"`
	CanaryID             string                         `json:"canary_id"`
	Mode                 string                         `json:"mode"`
	State                string                         `json:"state"`
	Reason               string                         `json:"reason"`
	SourceID             string                         `json:"source_id"`
	Generation           string                         `json:"generation"`
	GateVersion          int64                          `json:"gate_version"`
	SourceChainVerified  bool                           `json:"source_chain_verified"`
	PublicPathVerified   bool                           `json:"public_path_verified"`
	NativeState          string                         `json:"native_state"`
	CreatedAt            time.Time                      `json:"created_at"`
	ExpiresAt            time.Time                      `json:"expires_at"`
	CheckedAt            time.Time                      `json:"checked_at"`
	CandidateCount       int                            `json:"candidate_count"`
	StagedCount          int                            `json:"staged_count"`
	SourceOutstanding    int                            `json:"source_outstanding"`
	RequiresRevalidation bool                           `json:"requires_revalidation"`
	Enabled              bool                           `json:"enabled"`
	Steps                []SetupVerificationInboundStep `json:"steps"`
	PermittedActions     []string                       `json:"permitted_actions"`
	ReconcilableActions  []string                       `json:"reconcilable_actions"`
}
type SetupVerificationInboundStep struct {
	Name       string     `json:"name"`
	State      string     `json:"state"`
	Reason     string     `json:"reason"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

type inboundCanary struct {
	id, run, source, generation, owner, mailbox, address, claim, projection, binding, mode, sender, nonce, digest, state, reason, chosen string
	epoch                                                                                                                                int64
	raw                                                                                                                                  []byte
	created, expires, postgres                                                                                                           time.Time
	nativeStarted, sourceProof, publicProof, revoked, closed                                                                             *time.Time
	staged, candidates                                                                                                                   int
	candidateBytes                                                                                                                       int64
	sourceIntroduced, publicIntroduced                                                                                                   bool
}

func (inboundCanary) String() string     { return "[private persisted inbound canary]" }
func (v inboundCanary) GoString() string { return v.String() }

const inboundCanarySelect = `SELECT id::text,run_id::text,source_id::text,generation::text,owner_anchor,mailbox_id::text,address,claim_version::text,projection_revision::text,authorization_epoch,binding_id,mode,sender,nonce,raw,raw_sha256,state,reason,COALESCE(chosen_task_id,''),created_at,expires_at,postgres_started_at,native_started_at,source_proof_at,public_proof_at,revoked_at,closed_at,staged_count,candidate_count,candidate_bytes,source_introduced,public_introduced FROM mail.setup_verification_inbound`

func scanInboundCanary(row projectionScanner) (inboundCanary, error) {
	var v inboundCanary
	e := row.Scan(&v.id, &v.run, &v.source, &v.generation, &v.owner, &v.mailbox, &v.address, &v.claim, &v.projection, &v.epoch, &v.binding, &v.mode, &v.sender, &v.nonce, &v.raw, &v.digest, &v.state, &v.reason, &v.chosen, &v.created, &v.expires, &v.postgres, &v.nativeStarted, &v.sourceProof, &v.publicProof, &v.revoked, &v.closed, &v.staged, &v.candidates, &v.candidateBytes, &v.sourceIntroduced, &v.publicIntroduced)
	if e != nil {
		return v, e
	}
	b := IngressBinding{SourceID: v.source, Generation: v.generation, MailboxID: v.mailbox, OwnerAnchor: v.owner, Address: v.address, ClaimVersion: v.claim, FirstSequence: 1}
	if !b.valid() || b.Key() != v.binding || !verificationCanaryNonce.MatchString(v.nonce) || len(v.raw) == 0 || len(v.raw) > 4096 || ingressHash(string(v.raw)) != v.digest || !verificationUUID(v.projection) || v.epoch < 1 {
		return inboundCanary{}, ErrIngressChanged
	}
	return v, nil
}
func (v inboundCanary) target() SetupVerificationTarget {
	return SetupVerificationTarget{SourceID: v.source, MailboxID: v.mailbox, Address: v.address, ClaimVersion: v.claim, ProjectionRevision: v.projection, AuthorizationEpoch: v.epoch}
}
func (v inboundCanary) live(g ingressGate) bool {
	return v.source == g.source && v.generation == g.generation && v.postgres.Equal(g.postgres) && g.now.Before(v.expires) && v.revoked == nil && v.closed == nil
}

func inboundMaterial(id, sender, address string, at time.Time) (string, []byte, string, error) {
	if !verificationUUID(id) || !verificationAddress(sender) || !verificationAddress(address) {
		return "", nil, "", ErrSetupVerificationInvalid
	}
	var secret [32]byte
	if _, e := rand.Read(secret[:]); e != nil {
		return "", nil, "", e
	}
	nonce := hex.EncodeToString(secret[:])
	raw := []byte(fmt.Sprintf("From: <%s>\r\nTo: <%s>\r\nDate: %s\r\nMessage-ID: <anas-inbound-%s@verification.invalid>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: 7bit\r\nSubject: ANAS inbound verification\r\n\r\nANAS inbound verification v1\r\nOperation: %s\r\nChallenge: %s\r\n", sender, address, at.UTC().Format(time.RFC1123Z), id, id, nonce))
	return nonce, raw, ingressHash(string(raw)), nil
}

// Body challenge matching happens only after the normal Source.Download and
// full raw verification. Transport headers are not mailbox or public proof.
func inboundChallengeMatch(raw []byte, id, nonce string) bool {
	if len(raw) == 0 || len(raw) > 25<<20 || !verificationUUID(id) || !verificationCanaryNonce.MatchString(nonce) {
		return false
	}
	m, e := mail.ReadMessage(bytes.NewReader(raw))
	if e != nil {
		return false
	}
	if len(m.Header["Content-Type"]) != 1 || len(m.Header["Content-Transfer-Encoding"]) > 1 || len(m.Header["Mime-Version"]) > 1 {
		return false
	}
	media, params, e := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if e != nil || media != "text/plain" || len(params) > 1 || params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8") {
		return false
	}
	encoding := strings.ToLower(m.Header.Get("Content-Transfer-Encoding"))
	if encoding != "" && encoding != "7bit" && encoding != "8bit" {
		return false
	}
	body, e := io.ReadAll(io.LimitReader(m.Body, 1025))
	if e != nil || len(body) > 1024 {
		return false
	}
	// Only transport newline normalization is permitted. No substring or header
	// search, quoted content, duplicate marker, multipart or base64 inference.
	body = bytes.ReplaceAll(body, []byte("\r\n"), []byte("\n"))
	if bytes.ContainsRune(body, '\r') {
		return false
	}
	expected := fmt.Sprintf("ANAS inbound verification v1\nOperation: %s\nChallenge: %s\n", id, nonce)
	return string(body) == expected
}

// Manager lock order: owner/session -> setup -> run -> source/route/gate/budget
// -> mailbox/projection -> binding -> child -> effect/step. Do not call the D
// helper here: it takes target locks before the source serialization lock.
func inboundAuthority(ctx context.Context, tx *sql.Tx, a SetupVerificationAuthority, operation string, version int64) (verificationRun, ingressGate, error) {
	var v verificationRun
	var g ingressGate
	if !VerificationOperationValid(operation) || version < 1 {
		return v, g, ErrSetupVerificationInvalid
	}
	if e := canaryOwnerLock(ctx, tx, a.Owner); e != nil {
		return v, g, e
	}
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return v, g, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return v, g, e
	}
	v, e = scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1 FOR UPDATE`, operation))
	if e != nil {
		return v, g, e
	}
	if v.owner != a.Owner {
		return v, g, ErrSetupVerificationNotFound
	}
	if v.version != version {
		return v, g, ErrSetupVerificationConflict
	}
	if verificationTerminal(v.state) {
		return v, g, ErrSetupVerificationTerminal
	}
	if v.binding == nil || v.receipt == "" || v.bindingExpires == nil || !v.now.Before(*v.bindingExpires) {
		return v, g, ErrSetupVerificationTerminal
	}
	var generation string
	for _, source := range v.binding.Sources {
		if source.ID == v.request.SourceID && source.Mode == "active" {
			generation = source.Generation
		}
	}
	if generation == "" || v.target.SourceID == "" || v.target.MailboxID == "" {
		return v, g, ErrSetupVerificationConflict
	}
	g, e = lockIngressGate(ctx, tx, v.target.SourceID, generation)
	if e != nil {
		return v, g, e
	}
	draft, e := readSetup(ctx, tx)
	if e != nil {
		return v, g, e
	}
	target, e := verificationTarget(ctx, tx, a, v.request, true)
	if e != nil && !errors.Is(e, ErrSetupVerificationConflict) && !errors.Is(e, sql.ErrNoRows) {
		return v, g, e
	}
	if clockErr := refreshIngressGateClock(ctx, tx, &g); clockErr != nil {
		return v, g, clockErr
	}
	if g.now.Before(v.now) {
		return v, g, ErrSetupVerificationTerminal
	}
	v.now, v.livePostgres = g.now, g.postgres
	stale := verificationStale(v, draft, a, sid, target)
	if stale != "" {
		if e = verificationInvalidate(ctx, tx, v, verificationTerminalState(stale), stale); e != nil {
			return v, g, e
		}
		if e = tx.Commit(); e != nil {
			return v, g, e
		}
		return v, g, ErrSetupVerificationTerminal
	}
	if v.bindingExpires == nil || !v.now.Before(*v.bindingExpires) {
		return v, g, ErrSetupVerificationTerminal
	}
	return v, g, nil
}

func (s Store) ClaimSetupVerificationInbound(ctx context.Context, a SetupVerificationAuthority, operation string, version, gateVersion int64, action, mode string) (SetupVerificationInboundClaim, error) {
	var zero SetupVerificationInboundClaim
	duration := IngressActivationActionBudget(action)
	if duration == 0 || strings.HasPrefix(action, "close-") || mode != InboundAutomaticPublic && mode != InboundExternalEML {
		return zero, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	v, g, e := inboundAuthority(ctx, tx, a, operation, version)
	if e != nil {
		return zero, e
	}
	if g.version != gateVersion {
		return zero, ErrSetupVerificationConflict
	}
	if v.lease != "" {
		return zero, ErrSetupVerificationBusy
	}
	consent, ok := verificationEffectConsent(v.request, "inbound-canary")
	if !ok || consent.Sender != v.target.Address || consent.Recipient != v.target.Address || consent.StimulusMode != mode {
		return zero, ErrSetupVerificationInvalid
	}
	var child inboundCanary
	child, e = scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE run_id=$1 FOR UPDATE`, v.id))
	if errors.Is(e, sql.ErrNoRows) && action == "prepare" {
		// Existing exact binding is read after target, before creating a child. Its
		// absence is valid for a new staged source; no new receiving right is made.
		b := IngressBinding{SourceID: g.source, Generation: g.generation, MailboxID: v.target.MailboxID, OwnerAnchor: a.Owner, Address: v.target.Address, ClaimVersion: v.target.ClaimVersion, FirstSequence: 1}
		var bid string
		e = tx.QueryRowContext(ctx, `SELECT id FROM mail.ingress_binding WHERE id=$1 FOR SHARE`, b.Key()).Scan(&bid)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return zero, e
		}
		var busy bool
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_inbound WHERE source_id=$1 AND closed_at IS NULL)`, g.source).Scan(&busy); e != nil {
			return zero, e
		}
		if busy {
			return zero, ErrSetupVerificationBusy
		}
		id, e := mailboxID()
		if e != nil {
			return zero, e
		}
		if e = refreshInboundClock(ctx, tx, &v, &g); e != nil {
			return zero, e
		}
		nonce, raw, digest, e := inboundMaterial(id, consent.Sender, consent.Recipient, v.now)
		if e != nil {
			return zero, e
		}
		expires := v.expires
		if v.bindingExpires.Before(expires) {
			expires = *v.bindingExpires
		}
		// Effect consent remains one immutable original B row; it is not started
		// until the actual once-only public SMTP producer consumes it.
		_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_effect(run_id,id,kind,sender,recipient,state,reason,planned_at) VALUES($1,$2,'inbound-canary',$3,$4,'planned','effect-planned',$5)`, v.id, id, consent.Sender, consent.Recipient, v.now)
		if e != nil {
			return zero, e
		}
		_, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_inbound(id,run_id,source_id,generation,owner_anchor,mailbox_id,address,claim_version,projection_revision,authorization_epoch,binding_id,mode,sender,nonce,raw,raw_sha256,created_at,expires_at,postgres_started_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`, id, v.id, g.source, g.generation, a.Owner, v.target.MailboxID, v.target.Address, v.target.ClaimVersion, v.target.ProjectionRevision, v.target.AuthorizationEpoch, b.Key(), mode, consent.Sender, nonce, raw, digest, v.now, expires, v.postgresStarted)
		if e != nil {
			return zero, e
		}
		_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET canary_id=$2,gate_version=gate_version+1,reason='canary-prepared',updated_at=clock_timestamp() WHERE source_id=$1`, g.source, id)
		if e != nil {
			return zero, e
		}
		g.version++
		child, e = scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1`, id))
	}
	if e != nil {
		return zero, e
	}
	if e = refreshInboundClock(ctx, tx, &v, &g); e != nil {
		return zero, e
	}
	if child.mode != mode || !child.live(g) || child.target() != v.target || child.owner != a.Owner {
		return zero, ErrSetupVerificationTerminal
	}
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_activation_step WHERE canary_id=$1 AND name=$2`, child.id, action).Scan(&count); e != nil {
		return zero, e
	}
	if count != 0 {
		return zero, ErrSetupVerificationConflict
	}
	if action != "prepare" {
		var prepared bool
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_activation_step WHERE canary_id=$1 AND name='prepare' AND state='observed')`, child.id).Scan(&prepared); e != nil {
			return zero, e
		}
		if !prepared {
			return zero, ErrSetupVerificationConflict
		}
	}
	if action == "public-send" && mode != InboundAutomaticPublic {
		return zero, ErrSetupVerificationInvalid
	}
	var busy bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.ingress_activation_step WHERE canary_id=$1 AND state IN ('prepared','issued','unknown'))`, child.id).Scan(&busy); e != nil {
		return zero, e
	}
	if busy {
		return zero, ErrSetupVerificationBusy
	}
	lease, e := mailboxID()
	if e != nil {
		return zero, e
	}
	step, e := mailboxID()
	if e != nil {
		return zero, e
	}
	if e = refreshInboundClock(ctx, tx, &v, &g); e != nil {
		return zero, e
	}
	if !child.live(g) {
		return zero, ErrSetupVerificationTerminal
	}
	until := v.now.Add(duration)
	if until.After(v.expires) {
		until = v.expires
	}
	if until.After(*v.bindingExpires) {
		until = *v.bindingExpires
	}
	until = until.Truncate(time.Microsecond)
	if until.Sub(v.now) < duration-time.Second {
		return zero, ErrSetupVerificationTerminal
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mail.ingress_activation_step(id,canary_id,source_id,generation,name,gate_version,run_version,administrator_anchor,session_id,lease_token,started_at,lease_until,postgres_started_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, step, child.id, g.source, g.generation, action, g.version, v.version+1, a.Owner, v.session, lease, v.now, until, v.postgresStarted)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET active_step_id=$2 WHERE source_id=$1`, g.source, step)
	if e != nil {
		return zero, e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET state='observing',reason='inbound-step-pending',version=version+1,lease_token=$2,lease_until=$3,updated_at=clock_timestamp() WHERE id=$1`, v.id, lease, until)
	if e != nil {
		return zero, e
	}
	input, e := checksInput(ctx, tx, v)
	if e != nil {
		return zero, e
	}
	out := SetupVerificationInboundClaim{Input: input, Host: SetupVerificationClaim{RunID: v.id, OperationID: v.operation, Version: v.version + 1, Lease: lease, LeaseUntil: until, Action: "revalidate", Receipt: v.receipt, BindingExpiresAt: v.bindingExpires, Binding: v.binding}, Owner: child.owner, CanaryID: child.id, StepID: step, SourceID: g.source, Generation: g.generation, Action: action, Mode: mode, GateVersion: g.version, Target: v.target, SourceIntroduced: child.sourceIntroduced, PublicIntroduced: child.publicIntroduced, StartedAt: v.now}
	if e = inboundCommitClock(ctx, tx, &v, &g, out, child); e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}

func inboundClaimMatches(ctx context.Context, tx *sql.Tx, v *verificationRun, g *ingressGate, c SetupVerificationInboundClaim) (inboundCanary, error) {
	var zero inboundCanary
	if !verificationClaimMatches(*v, c.Host) || g.version != c.GateVersion || g.source != c.SourceID || g.generation != c.Generation || g.canary != c.CanaryID || g.step != c.StepID {
		return zero, ErrSetupVerificationConflict
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1 FOR UPDATE`, c.CanaryID))
	if e != nil {
		return zero, e
	}
	var name, state, lease string
	var until time.Time
	e = tx.QueryRowContext(ctx, `SELECT name,state,lease_token::text,lease_until FROM mail.ingress_activation_step WHERE id=$1 AND canary_id=$2 FOR UPDATE`, c.StepID, c.CanaryID).Scan(&name, &state, &lease, &until)
	if e != nil {
		return zero, e
	}
	if e = refreshInboundClock(ctx, tx, v, g); e != nil {
		return zero, e
	}
	if !child.live(*g) || child.target() != v.target {
		return zero, ErrSetupVerificationTerminal
	}
	if name != c.Action || lease != c.Host.Lease || !until.Equal(c.Host.LeaseUntil) || !v.now.Before(until) || state != "prepared" && state != "issued" {
		return zero, ErrSetupVerificationConflict
	}
	return child, nil
}

func inboundHostValid(c SetupVerificationInboundClaim, r application.MailVerificationBindingResult, now time.Time) bool {
	return SetupVerificationCanaryHostValid(c.Host, r, now) && !r.CheckedAt.Before(c.StartedAt) && now.Sub(r.CheckedAt) <= 5*time.Second
}

// Preparation records only actual source/native reads bracketed by the host
// binding. It grants an exact canary route, never ordinary source activation.
func (s Store) RecordSetupVerificationInboundPreparation(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim, reads IngressActivationRead, proof application.MailVerificationBindingResult) (SetupVerificationInboundView, error) {
	var zero SetupVerificationInboundView
	if c.Action != "prepare" || !inboundHostValid(c, proof, time.Now()) {
		return zero, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	v, g, e := inboundAuthority(ctx, tx, a, c.Host.OperationID, c.Host.Version)
	if e != nil {
		return zero, e
	}
	child, e := inboundClaimMatches(ctx, tx, &v, &g, c)
	if e != nil {
		return zero, e
	}
	if !inboundHostValid(c, proof, v.now) {
		return zero, ErrSetupVerificationTerminal
	}
	if e = validateIngressActivationRead(ctx, tx, c, reads, v.now); e != nil {
		return zero, e
	}
	raw, e := activationJSON(reads)
	if e != nil {
		return zero, e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET observed=$2 WHERE id=$1`, c.StepID, raw); e != nil {
		return zero, e
	}
	if e = finishInboundStep(ctx, tx, v, c, "observed", "canary-prepared"); e != nil {
		return zero, e
	}
	out, e := inboundView(ctx, tx, v.operation, a)
	if e != nil {
		return zero, e
	}
	if e = inboundCommitClock(ctx, tx, &v, &g, c, child, proof.CheckedAt); e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}
func finishInboundStep(ctx context.Context, tx *sql.Tx, v verificationRun, c SetupVerificationInboundClaim, state, reason string) error {
	_, e := tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET state=$2,reason=$3,finished_at=clock_timestamp() WHERE id=$1`, c.StepID, state, reason)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.ingress_source_activation SET active_step_id=NULL,reason=$2,updated_at=clock_timestamp() WHERE source_id=$1 AND active_step_id=$3`, c.SourceID, reason, c.StepID)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET state='waiting-producers',reason=$2,version=version+1,lease_token=NULL,lease_until=NULL,updated_at=clock_timestamp() WHERE id=$1`, v.id, reason)
	return e
}

// The history/action projection is in setup_verification_inbound_view.go. It
// performs bounded read-only queries; no host/source/provider observation occurs.
func (s Store) SetupVerificationInboundHistory(ctx context.Context, a SetupVerificationAuthority, operation string) (SetupVerificationInboundView, error) {
	var zero SetupVerificationInboundView
	if !VerificationOperationValid(operation) {
		return zero, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return zero, e
	}
	defer tx.Rollback()
	if _, e = verificationSession(ctx, tx, a, false); e != nil {
		return zero, e
	}
	out, e := inboundView(ctx, tx, operation, a)
	if e != nil {
		return zero, e
	}
	if e = tx.Commit(); e != nil {
		return zero, e
	}
	return out, nil
}

// This is the only optional challenge download; automatic public attempts
// never reveal their nonce/raw before the one real public producer is used.
func (s Store) SetupVerificationInboundMessage(ctx context.Context, a SetupVerificationAuthority, operation string) ([]byte, error) {
	if !VerificationOperationValid(operation) {
		return nil, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if _, e = verificationSession(ctx, tx, a, false); e != nil {
		return nil, e
	}
	view, e := inboundView(ctx, tx, operation, a)
	if e != nil {
		return nil, e
	}
	permitted := false
	for _, action := range view.PermittedActions {
		if action == "download-message" {
			permitted = true
		}
	}
	if !permitted {
		return nil, ErrSetupVerificationTerminal
	}
	child, e := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE id=$1`, view.CanaryID))
	if e != nil {
		return nil, e
	}
	raw := append([]byte{}, child.raw...)
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return raw, nil
}

// External effects must not consume a merely allocated claim. The actual
// fresh A result and administrator recheck precede this durable authorization;
// the normal background coordinator cannot issue while the HTTP preflight is
// still reading source/provider state. Issue independently enforces the 5s age.
func (s Store) AuthorizeIngressActivationStep(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationInboundClaim, proof application.MailVerificationBindingResult) error {
	if c.Action == "prepare" || c.Action == "activate" || c.Action == "public-send" || !inboundHostValid(c, proof, time.Now()) {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, g, e := inboundAuthority(ctx, tx, a, c.Host.OperationID, c.Host.Version)
	if e != nil {
		return e
	}
	if _, e = inboundClaimMatches(ctx, tx, &v, &g, c); e != nil {
		return e
	}
	if !inboundHostValid(c, proof, v.now) {
		return ErrSetupVerificationTerminal
	}
	result, e := tx.ExecContext(ctx, `UPDATE mail.ingress_activation_step SET authorized_at=$2 WHERE id=$1 AND state='prepared' AND authorized_at IS NULL AND lease_token=$3 AND lease_until=$4 AND lease_until>clock_timestamp() AND postgres_started_at=pg_postmaster_start_time() AND $2<=clock_timestamp() AND $2>=clock_timestamp()-interval '5 seconds' AND EXISTS(SELECT 1 FROM mail.web_session w JOIN mail.person p ON p.anchor=w.owner_anchor WHERE w.id=mail.ingress_activation_step.session_id AND w.owner_anchor=mail.ingress_activation_step.administrator_anchor AND w.revoked_at IS NULL AND w.expires_at>clock_timestamp() AND p.directory_state='enabled')`, c.StepID, proof.CheckedAt, c.Host.Lease, c.Host.LeaseUntil)
	if e != nil {
		return e
	}
	n, e := result.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return ErrSetupVerificationConflict
	}
	return tx.Commit()
}
