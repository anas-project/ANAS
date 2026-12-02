package store

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/directorymail"
)

// Reserved migration33; registration is a separately reviewed shared-file hunk.
//
//go:embed setup_verification.sql
var setupVerificationSchema string

const (
	SetupVerificationLifetime            = 15 * time.Minute
	SetupVerificationLeaseDuration       = time.Minute
	SetupVerificationMaximumRuns         = 4096
	SetupVerificationMaximumObservations = 128
)

var (
	ErrSetupVerificationInvalid  = errors.New("mail verification input invalid")
	ErrSetupVerificationConflict = errors.New("mail verification version or operation changed")
	ErrSetupVerificationBusy     = errors.New("mail verification observation in progress")
	ErrSetupVerificationTerminal = errors.New("mail verification no longer authorizes work")
	ErrSetupVerificationCapacity = errors.New("mail verification history capacity reached")
	ErrSetupVerificationNotFound = errors.New("mail verification unavailable")
	verificationOperation        = regexp.MustCompile(`^verify-[a-f0-9]{32}$`)
	verificationReceipt          = regexp.MustCompile(`^mvr-[a-f0-9]{64}$`)
	verificationConfigVersion    = regexp.MustCompile(`^cfgv-[a-f0-9]{64}$`)
	verificationIdentity         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,159}$`)
	verificationProfile          = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
)

// Authority carries the actual current Mail session. It must be obtained only
// after fresh directory administrator checks. The raw cookie is never stored.
type SetupVerificationAuthority struct {
	Session, Owner, Group string `json:"-"`
}

func (SetupVerificationAuthority) String() string     { return "[private verification authority]" }
func (a SetupVerificationAuthority) GoString() string { return a.String() }

// Consent describes one exact effect, not a reusable send permission. The B
// browser handler accepts no effects. A future producer must additionally check
// its actual fresh protocol grant, source/route proof and runtime binding both
// before and after the effect. This ledger never sends anything itself.
type SetupVerificationConsent struct {
	Kind         string `json:"kind"`
	Sender       string `json:"sender"`
	Recipient    string `json:"recipient"`
	StimulusMode string `json:"stimulus_mode,omitempty"`
}
type SetupVerificationRequest struct {
	OperationID string                     `json:"operation_id"`
	Revision    int64                      `json:"revision"`
	SourceID    string                     `json:"source_id"`
	MailboxID   string                     `json:"mailbox_id"`
	Address     string                     `json:"address"`
	Effects     []SetupVerificationConsent `json:"effects"`
}
type SetupVerificationTarget struct {
	SourceID           string `json:"source_id"`
	MailboxID          string `json:"mailbox_id"`
	Address            string `json:"address"`
	ClaimVersion       string `json:"claim_version"`
	ProjectionRevision string `json:"projection_revision"`
	AuthorizationEpoch int64  `json:"authorization_epoch"`
}
type SetupVerificationStep struct {
	Name      string    `json:"name"`
	Layer     string    `json:"layer"`
	State     string    `json:"state"`
	Reason    string    `json:"reason"`
	Version   int64     `json:"version"`
	CheckedAt time.Time `json:"checked_at"`
}
type SetupVerificationEffect struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	State      string     `json:"state"`
	Reason     string     `json:"reason"`
	PlannedAt  time.Time  `json:"planned_at"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}
type SetupVerificationView struct {
	OperationID          string                                     `json:"operation_id"`
	Revision             int64                                      `json:"revision"`
	Version              int64                                      `json:"version"`
	State                string                                     `json:"state"`
	PersistedState       string                                     `json:"persisted_state"`
	Reason               string                                     `json:"reason"`
	CreatedAt            time.Time                                  `json:"created_at"`
	UpdatedAt            time.Time                                  `json:"updated_at"`
	ExpiresAt            time.Time                                  `json:"expires_at"`
	CheckedAt            time.Time                                  `json:"checked_at"`
	BindingObservedAt    *time.Time                                 `json:"binding_observed_at"`
	Binding              *application.MailVerificationPublicBinding `json:"observed_binding,omitempty"`
	RequiresRevalidation bool                                       `json:"requires_revalidation"`
	Enabled              bool                                       `json:"enabled"`
	CanEnable            bool                                       `json:"can_enable"`
	Steps                []SetupVerificationStep                    `json:"steps"`
	Effects              []SetupVerificationEffect                  `json:"effects"`
	ObservedChecks       *SetupVerificationChecksView               `json:"observed_checks"`
}

// Private claims never serialize their receipt, session or lease. Neither this
// object nor a successful host observation is an activation or delivery proof.
type SetupVerificationClaim struct {
	RunID            string                                     `json:"-"`
	OperationID      string                                     `json:"-"`
	Version          int64                                      `json:"-"`
	Lease            string                                     `json:"-"`
	LeaseUntil       time.Time                                  `json:"-"`
	Action           string                                     `json:"-"`
	Receipt          string                                     `json:"-"`
	BindingExpiresAt *time.Time                                 `json:"-"`
	Binding          *application.MailVerificationPublicBinding `json:"-"`
}

func (SetupVerificationClaim) String() string     { return "[private verification claim]" }
func (c SetupVerificationClaim) GoString() string { return c.String() }

type verificationRun struct {
	id, operation, owner, group, session         string
	revision, version                            int64
	draft                                        SetupDraft
	request                                      SetupVerificationRequest
	target                                       SetupVerificationTarget
	postgresStarted                              time.Time
	state, reason                                string
	binding                                      *application.MailVerificationPublicBinding
	bindingChecked, bindingExpires               *time.Time
	bindingExpiresKey                            string
	receipt, lease                               string
	leaseUntil                                   *time.Time
	created, updated, expires, now, livePostgres time.Time
}

func (verificationRun) String() string     { return "[private verification run]" }
func (v verificationRun) GoString() string { return v.String() }

const verificationSelect = `SELECT id::text,operation_id,owner_anchor,administrator_anchor,session_id::text,
 draft_revision,draft,request,target,postgres_started_at,version,state,reason,binding,binding_checked_at,
 COALESCE(binding_receipt,''),binding_expires_at,COALESCE(binding_expires_key,''),COALESCE(lease_token::text,''),lease_until,created_at,
 updated_at,expires_at,clock_timestamp(),pg_postmaster_start_time() FROM mail.setup_verification_run`

func verificationUUID(s string) bool {
	return anchorPattern.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}
func verificationAddress(s string) bool { a, e := primaryAddress(s); return e == nil && a == s }
func verificationOrigin(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && len(s) <= 300 && !strings.ContainsAny(s, "\x00\r\n")
}
func verificationDomain(s string) bool {
	d, e := directorymail.Domain(s, "")
	return e == nil && d == s
}
func verificationRequestValid(r SetupVerificationRequest) bool {
	if !verificationOperation.MatchString(r.OperationID) || r.Revision < 1 || r.Revision >= 9007199254740991 || len(r.Effects) > 3 || r.Effects == nil {
		return false
	}
	if r.SourceID != "" && !verificationUUID(r.SourceID) {
		return false
	}
	if (r.MailboxID == "") != (r.Address == "") || r.MailboxID != "" && (!verificationUUID(r.MailboxID) || !verificationAddress(r.Address)) {
		return false
	}
	seen := map[string]bool{}
	for _, e := range r.Effects {
		if e.Kind != "inbound-canary" && e.Kind != "outbound-canary" && e.Kind != "notification-canary" || seen[e.Kind] || !verificationAddress(e.Sender) || !verificationAddress(e.Recipient) || r.MailboxID == "" {
			return false
		}
		if e.Kind == "outbound-canary" && e.Sender != r.Address || e.Kind != "outbound-canary" && e.Recipient != r.Address {
			return false
		}
		// Empty inbound mode remains readable for pre-E history. It cannot arm
		// E: the dedicated producer requires an explicit matching fixed mode.
		if e.StimulusMode != "" && (e.Kind != "inbound-canary" || e.StimulusMode != InboundAutomaticPublic && e.StimulusMode != InboundExternalEML && e.StimulusMode != InboundDirectExternalEML) {
			return false
		}
		seen[e.Kind] = true
	}
	return true
}
func VerificationOperationValid(s string) bool { return verificationOperation.MatchString(s) }
func verificationDecode(raw []byte, into any, maximum int) bool {
	if len(raw) == 0 || len(raw) > maximum {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var extra any
	return d.Decode(into) == nil && d.Decode(&extra) == io.EOF
}

// ValidateBinding is shared by persistence and the authenticated host client.
// It checks typed public fields only. No secret reference or credential value
// is accepted as a version, proof or browser-facing fingerprint.
func ValidateSetupVerificationBinding(b *application.MailVerificationPublicBinding) bool {
	if b == nil || !verificationConfigVersion.MatchString(b.DesiredConfigVersion) || !verificationIdentity.MatchString(b.DeploymentID) || !verificationIdentity.MatchString(b.MailArtifactID) || !verificationIdentity.MatchString(b.MailVersion) || b.MailRevision < 1 || !verificationOrigin(b.MailOrigin) || !verificationOrigin(b.WebmailOrigin) || b.MailOrigin == b.WebmailOrigin {
		return false
	}
	l := b.Limits
	if len(l.Domains) < 1 || len(l.Domains) > 20 || l.MaxAdditional < 0 || l.MaxAdditional > 1000000 || l.MaxAliases < 0 || l.MaxAliases > 1000000 || l.CapacityBytes < 1 || l.CapacityBytes > 9007199254740991 || l.SendPerMinute < 1 || l.SendPerMinute > 1000000 || b.IngressCapacityBytes < 0 || b.IngressCapacityBytes > 9007199254740991 {
		return false
	}
	domains := map[string]bool{}
	for _, v := range l.Domains {
		if !verificationDomain(v) || domains[v] {
			return false
		}
		domains[v] = true
	}
	if b.Sources == nil || b.Outbound.Profiles == nil || len(b.Sources) > 8 || len(b.Outbound.Profiles) > 8 || b.Outbound.Domains == nil || len(b.Outbound.Domains) > 100 {
		return false
	}
	if n := b.NativeDirect; n != nil {
		if len(b.Sources) != 0 || !verificationUUID(n.Generation) || !verificationDomain(n.SMTPHost) || net.ParseIP(n.SMTPHost) != nil {
			return false
		}
	}
	sources := map[string]bool{}
	for _, s := range b.Sources {
		if !verificationUUID(s.ID) || !verificationUUID(s.Generation) || sources[s.ID] || s.Provider != "cloud-relay" && s.Provider != "worker-r2" || s.Mode != "active" && s.Mode != "draining" || !verificationOrigin(s.Origin) || len(s.Domains) == 0 || len(s.Domains) > 20 || s.CapacityBytes < 1 || s.CapacityBytes > b.IngressCapacityBytes || s.DeliveredDays < 1 || s.DeliveredDays > 3650 {
			return false
		}
		sources[s.ID] = true
		seen := map[string]bool{}
		for _, d := range s.Domains {
			if !domains[d] || seen[d] {
				return false
			}
			seen[d] = true
		}
	}
	profiles := map[string]bool{}
	for _, p := range b.Outbound.Profiles {
		if !verificationProfile.MatchString(p.ID) || profiles[p.ID] {
			return false
		}
		profiles[p.ID] = true
		switch p.Provider {
		case "direct":
			if p.Host != "" || p.Port != 0 || p.TLS != "" || p.UsesAuthentication {
				return false
			}
		case "smtp", "resend":
			if len(p.Host) > 253 || !verificationDomain(p.Host) || net.ParseIP(p.Host) != nil || p.Port < 1 || p.Port > 65535 || p.TLS != "tls" && p.TLS != "starttls" || !p.UsesAuthentication {
				return false
			}
			if p.Provider == "resend" && (p.Host != "smtp.resend.com" || !(p.Port == 587 && p.TLS == "starttls" || p.Port == 465 && p.TLS == "tls")) {
				return false
			}
		default:
			return false
		}
	}
	if len(profiles) == 0 {
		return b.Outbound.Default == "" && len(b.Outbound.Domains) == 0
	}
	if !profiles[b.Outbound.Default] {
		return false
	}
	for d, id := range b.Outbound.Domains {
		if !verificationDomain(d) || !profiles[id] {
			return false
		}
	}
	return true
}
func SetupVerificationBindingResultValid(r application.MailVerificationBindingResult, now time.Time) bool {
	if r.Schema != "anas.mail-runtime-binding/v1" || !application.MailVerificationBindingReason(r.Reason) || r.CheckedAt.IsZero() || r.CheckedAt.Before(now.Add(-time.Minute)) || r.CheckedAt.After(now.Add(5*time.Second)) {
		return false
	}
	if r.State == "complete" {
		return r.Reason == "bound" && verificationReceipt.MatchString(r.Receipt) && r.ExpiresAt != nil && r.ExpiresAt.After(now) && r.ExpiresAt.After(r.CheckedAt) && !r.ExpiresAt.After(r.CheckedAt.Add(SetupVerificationLifetime)) && ValidateSetupVerificationBinding(r.Binding)
	}
	return (r.State == "unknown" || r.State == "mismatch") && r.Reason != "bound" && r.Receipt == "" && r.ExpiresAt == nil && r.Binding == nil
}
func verificationBindingEqual(a, b *application.MailVerificationPublicBinding) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
func verificationRequestEqual(a, b SetupVerificationRequest) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
func verificationTerminal(state string) bool {
	switch state {
	case "failed", "unknown", "expired", "invalidated", "cancelled":
		return true
	}
	return false
}
func verificationReason(s string) string {
	if ingressActivationReason(s) {
		return s
	}
	if verificationCheckReason(s) {
		return s
	}
	if application.MailVerificationBindingReason(s) {
		return s
	}
	switch s {
	case "native-smtp-accepted", "native-smtp-rejected", "native-smtp-outcome-unknown", "native-smtp-unavailable", "native-tls-unverified", "native-auth-unavailable", "canary-input-invalid", "canary-dispatch-consumed", "canary-result-unconfirmed":
		return s
	case "upstream-accepted", "independent-receiver-observed":
		return s
	case "observation-pending", "binding-recorded", "producer-unavailable", "saved-draft", "direct-no-cloud-source", "notification-not-selected", "draft-changed", "session-changed", "administrator-changed", "target-changed", "postgres-restarted", "verification-expired", "lease-expired", "effect-outcome-unknown", "authorization-changed", "binding-response-invalid", "binding-unavailable", "observation-capacity", "cancelled", "effect-planned", "effect-started", "effect-rejected", "effect-cancelled":
		return s
	}
	return "observation_unavailable"
}
func scanVerification(row projectionScanner) (verificationRun, error) {
	var v verificationRun
	var draft, request, target, binding []byte
	e := row.Scan(&v.id, &v.operation, &v.owner, &v.group, &v.session, &v.revision, &draft, &request, &target, &v.postgresStarted, &v.version, &v.state, &v.reason, &binding, &v.bindingChecked, &v.receipt, &v.bindingExpires, &v.bindingExpiresKey, &v.lease, &v.leaseUntil, &v.created, &v.updated, &v.expires, &v.now, &v.livePostgres)
	if errors.Is(e, sql.ErrNoRows) {
		return v, ErrSetupVerificationNotFound
	}
	if e != nil {
		return v, e
	}
	if !verificationUUID(v.id) || !verificationOperation.MatchString(v.operation) || !verificationDecode(draft, &v.draft, 8192) || v.draft.Validate() != nil || !verificationDecode(request, &v.request, 4096) || !verificationRequestValid(v.request) || !verificationDecode(target, &v.target, 2048) || v.revision != v.request.Revision || v.operation != v.request.OperationID {
		return verificationRun{}, ErrSetupVerificationInvalid
	}
	if len(binding) > 0 {
		var b application.MailVerificationPublicBinding
		if !verificationDecode(binding, &b, 32768) || !ValidateSetupVerificationBinding(&b) {
			return verificationRun{}, ErrSetupVerificationInvalid
		}
		v.binding = &b
	}
	if v.bindingExpiresKey != "" {
		exact, e := time.Parse(time.RFC3339Nano, v.bindingExpiresKey)
		if e != nil || v.bindingExpires == nil || !exact.Truncate(time.Microsecond).Equal(v.bindingExpires.Truncate(time.Microsecond)) {
			return verificationRun{}, ErrSetupVerificationInvalid
		}
		v.bindingExpires = &exact
	}
	if v.receipt != "" && (!verificationReceipt.MatchString(v.receipt) || v.binding == nil || v.bindingChecked == nil || v.bindingExpires == nil) {
		return verificationRun{}, ErrSetupVerificationInvalid
	}
	return v, nil
}
func verificationSession(ctx context.Context, tx *sql.Tx, a SetupVerificationAuthority, lock bool) (string, error) {
	if lock {
		if e := setupEditor(ctx, tx, a.Session, a.Owner, a.Group); e != nil {
			return "", e
		}
	}
	hash, ok := sessionHash(a.Session)
	if !ok || !anchorPattern.MatchString(a.Owner) || !anchorPattern.MatchString(a.Group) {
		return "", ErrSessionDenied
	}
	var id string
	e := tx.QueryRowContext(ctx, `SELECT s.id::text FROM mail.web_session s JOIN mail.person p ON p.anchor=s.owner_anchor JOIN mail.admission_group g ON g.role='administrator' AND g.anchor=$3 WHERE s.token_hash=$1 AND s.owner_anchor=$2 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp() AND p.directory_state='enabled'`, hash, a.Owner, a.Group).Scan(&id)
	if errors.Is(e, sql.ErrNoRows) {
		return "", ErrSessionDenied
	}
	return id, e
}
func verificationLock(ctx context.Context, tx *sql.Tx) error {
	_, e := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('anas-mail-setup',0))`)
	return e
}
func verificationTarget(ctx context.Context, tx *sql.Tx, a SetupVerificationAuthority, r SetupVerificationRequest, lock bool) (SetupVerificationTarget, error) {
	out := SetupVerificationTarget{SourceID: r.SourceID, MailboxID: r.MailboxID, Address: r.Address}
	if r.MailboxID == "" {
		return out, nil
	}
	if lock {
		var id string
		if e := tx.QueryRowContext(ctx, `SELECT id::text FROM mail.mailbox WHERE id=$1 FOR SHARE`, r.MailboxID).Scan(&id); e != nil {
			if errors.Is(e, sql.ErrNoRows) {
				return out, ErrSetupVerificationConflict
			}
			return out, e
		}
		if e := tx.QueryRowContext(ctx, `SELECT mailbox_id::text FROM mail.mailbox_projection WHERE mailbox_id=$1 FOR SHARE`, r.MailboxID).Scan(&id); e != nil {
			if errors.Is(e, sql.ErrNoRows) {
				return out, ErrSetupVerificationConflict
			}
			return out, e
		}
	}
	p, e := scanProjection(tx.QueryRowContext(ctx, projectionSelect+` WHERE p.mailbox_id=$1 AND p.authorization_epoch=m.authorization_epoch`, r.MailboxID))
	if errors.Is(e, sql.ErrNoRows) {
		return out, ErrSetupVerificationConflict
	}
	if e != nil {
		return out, e
	}
	if !p.Applied || p.Mailbox.OwnerAnchor != a.Owner || p.Mailbox.State != "active" || p.Resource.State != "active" || p.Resource.OperationState != "complete" {
		return out, ErrSetupVerificationConflict
	}
	for _, address := range p.Resource.Addresses {
		if address.Address == r.Address && address.State == "active" && address.OperationState == "complete" {
			out.ClaimVersion = address.Version
			out.ProjectionRevision = p.Revision
			out.AuthorizationEpoch = p.Epoch
			return out, nil
		}
	}
	return out, ErrSetupVerificationConflict
}
func verificationStale(v verificationRun, draft SetupState, a SetupVerificationAuthority, session string, target SetupVerificationTarget) string {
	if !v.postgresStarted.Equal(v.livePostgres) {
		return "postgres-restarted"
	}
	if !v.now.Before(v.expires) {
		return "verification-expired"
	}
	if v.group != a.Group {
		return "administrator-changed"
	}
	if session != "" && v.session != session {
		return "session-changed"
	}
	if draft.Revision != v.revision || draft.Draft != v.draft {
		return "draft-changed"
	}
	if target != v.target {
		return "target-changed"
	}
	if v.lease != "" && v.leaseUntil != nil && !v.now.Before(*v.leaseUntil) {
		return "lease-expired"
	}
	return ""
}
func verificationInitialSteps(d SetupDraft) []SetupVerificationStep {
	out := []SetupVerificationStep{{Name: "draft", Layer: "draft", State: "passed", Reason: "saved-draft"}, {Name: "runtime-binding", Layer: "configuration", State: "pending", Reason: "observation-pending"}}
	for _, x := range [][2]string{{"policy", "configuration"}, {"inbound-route", "source"}, {"source-access", "authorization"}, {"cloud-storage", "source"}, {"local-processing", "native"}, {"local-storage", "native"}, {"outbound-acceptance", "native"}, {"upstream-acceptance", "upstream"}, {"final-delivery", "destination"}, {"dns", "dns"}, {"dependencies", "dependencies"}, {"authorization", "authorization"}, {"notification", "notification"}} {
		s := SetupVerificationStep{Name: x[0], Layer: x[1], State: "unknown", Reason: "producer-unavailable"}
		if d.Inbound == "direct" && (s.Name == "source-access" || s.Name == "cloud-storage") {
			s.State = "not-applicable"
			s.Reason = "direct-no-cloud-source"
		}
		if s.Name == "notification" && (d.Inbound == "direct" || d.NotificationURL == "") {
			s.State = "not-applicable"
			s.Reason = "notification-not-selected"
		}
		out = append(out, s)
	}
	return out
}
func verificationStep(ctx context.Context, tx *sql.Tx, id string, version int64, state, reason string, at time.Time) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_step(run_id,version,name,layer,state,reason,checked_at) VALUES($1,$2,'runtime-binding','configuration',$3,$4,$5)`, id, version, state, verificationReason(reason), at)
	return e
}
func verificationInvalidate(ctx context.Context, tx *sql.Tx, v verificationRun, state, reason string) error {
	if verificationTerminal(v.state) {
		return nil
	}
	if !verificationTerminal(state) {
		return ErrSetupVerificationInvalid
	}
	_, e := tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET version=version+1,state=$2,reason=$3,binding_receipt=NULL,binding_expires_at=NULL,binding_expires_key=NULL,lease_token=NULL,lease_until=NULL,updated_at=clock_timestamp() WHERE id=$1`, v.id, state, verificationReason(reason))
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_effect SET state=CASE WHEN state='started' THEN 'unknown' ELSE 'cancelled' END,reason=CASE WHEN state='started' THEN 'effect-outcome-unknown' ELSE 'effect-cancelled' END,finished_at=clock_timestamp(),lease_token=NULL,lease_until=NULL WHERE run_id=$1 AND state IN ('planned','started')`, v.id); e != nil {
		return e
	}
	return verificationStep(ctx, tx, v.id, v.version+1, "unknown", reason, v.now)
}
func verificationTerminalState(reason string) string {
	if reason == "verification-expired" {
		return "expired"
	}
	if reason == "lease-expired" || reason == "effect-outcome-unknown" {
		return "unknown"
	}
	return "invalidated"
}

// StartSetupVerification records the operation before any host observation. An
// exact replay returns the stored view and created=false, even after expiry.
// The original cookie is not persisted; a different session cannot take it over.
func (s Store) StartSetupVerification(ctx context.Context, a SetupVerificationAuthority, r SetupVerificationRequest) (SetupVerificationView, bool, error) {
	if !verificationRequestValid(r) {
		return SetupVerificationView{}, false, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return SetupVerificationView{}, false, e
	}
	defer tx.Rollback()
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return SetupVerificationView{}, false, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return SetupVerificationView{}, false, e
	}
	old, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1 FOR UPDATE`, r.OperationID))
	if e == nil {
		if old.owner != a.Owner || old.group != a.Group || old.session != sid || !verificationRequestEqual(old.request, r) {
			return SetupVerificationView{}, false, ErrSetupVerificationConflict
		}
		if !verificationTerminal(old.state) {
			draft, e := readSetup(ctx, tx)
			if e != nil {
				return SetupVerificationView{}, false, e
			}
			target, e := verificationTarget(ctx, tx, a, old.request, true)
			if e != nil && !errors.Is(e, ErrSetupVerificationConflict) && !errors.Is(e, ErrProjectionConflict) {
				return SetupVerificationView{}, false, e
			}
			if stale := verificationStale(old, draft, a, sid, target); stale != "" {
				if e = verificationInvalidate(ctx, tx, old, verificationTerminalState(stale), stale); e != nil {
					return SetupVerificationView{}, false, e
				}
				old, e = scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1`, old.id))
				if e != nil {
					return SetupVerificationView{}, false, e
				}
			}
		}
		view, e := verificationView(ctx, tx, old, a)
		if e != nil {
			return view, false, e
		}
		return view, false, tx.Commit()
	}
	if !errors.Is(e, ErrSetupVerificationNotFound) {
		return SetupVerificationView{}, false, e
	}
	draft, e := readSetup(ctx, tx)
	if e != nil {
		return SetupVerificationView{}, false, e
	}
	if draft.Revision != r.Revision {
		return SetupVerificationView{}, false, ErrSetupConflict
	}
	if draft.Draft.Inbound == "direct" && r.SourceID != "" {
		return SetupVerificationView{}, false, ErrSetupVerificationInvalid
	}
	for _, consent := range r.Effects {
		if consent.StimulusMode == InboundDirectExternalEML && (draft.Draft.Inbound != "direct" || r.SourceID != "") {
			return SetupVerificationView{}, false, ErrSetupVerificationInvalid
		}
	}
	target, e := verificationTarget(ctx, tx, a, r, true)
	if e != nil {
		return SetupVerificationView{}, false, e
	}
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.setup_verification_run`).Scan(&count); e != nil {
		return SetupVerificationView{}, false, e
	}
	if count >= SetupVerificationMaximumRuns {
		return SetupVerificationView{}, false, ErrSetupVerificationCapacity
	}
	id, e := mailboxID()
	if e != nil {
		return SetupVerificationView{}, false, e
	}
	raw, _ := json.Marshal(draft.Draft)
	request, _ := json.Marshal(r)
	targetRaw, _ := json.Marshal(target)
	_, e = tx.ExecContext(ctx, `WITH n AS(SELECT clock_timestamp() AS now) INSERT INTO mail.setup_verification_run(id,operation_id,owner_anchor,administrator_anchor,session_id,draft_revision,draft,request,target,postgres_started_at,state,reason,created_at,updated_at,expires_at) SELECT $1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9::jsonb,pg_postmaster_start_time(),'pending','observation-pending',n.now,n.now,n.now+interval '15 minutes' FROM n`, id, r.OperationID, a.Owner, a.Group, sid, r.Revision, raw, request, targetRaw)
	if e != nil {
		return SetupVerificationView{}, false, e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1`, id))
	if e != nil {
		return SetupVerificationView{}, false, e
	}
	for _, step := range verificationInitialSteps(draft.Draft) {
		if _, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_step(run_id,version,name,layer,state,reason,checked_at) VALUES($1,1,$2,$3,$4,$5,$6)`, id, step.Name, step.Layer, step.State, step.Reason, v.created); e != nil {
			return SetupVerificationView{}, false, e
		}
	}
	view, e := verificationView(ctx, tx, v, a)
	if e != nil {
		return view, false, e
	}
	return view, true, tx.Commit()
}

// ClaimSetupVerification serializes a bounded readonly host observation. A lost
// observation is terminal after its lease: no later claimant can overwrite it.
func (s Store) ClaimSetupVerification(ctx context.Context, a SetupVerificationAuthority, operation string, version int64) (SetupVerificationClaim, error) {
	if !verificationOperation.MatchString(operation) || version < 1 {
		return SetupVerificationClaim{}, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return SetupVerificationClaim{}, e
	}
	defer tx.Rollback()
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return SetupVerificationClaim{}, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return SetupVerificationClaim{}, e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1 FOR UPDATE`, operation))
	if e != nil {
		return SetupVerificationClaim{}, e
	}
	if v.owner != a.Owner {
		return SetupVerificationClaim{}, ErrSetupVerificationNotFound
	}
	if v.version != version {
		return SetupVerificationClaim{}, ErrSetupVerificationConflict
	}
	if verificationTerminal(v.state) {
		return SetupVerificationClaim{}, ErrSetupVerificationTerminal
	}
	draft, e := readSetup(ctx, tx)
	if e != nil {
		return SetupVerificationClaim{}, e
	}
	target, e := verificationTarget(ctx, tx, a, v.request, true)
	if e != nil && !errors.Is(e, ErrSetupVerificationConflict) && !errors.Is(e, ErrProjectionConflict) {
		return SetupVerificationClaim{}, e
	}
	stale := verificationStale(v, draft, a, sid, target)
	if stale != "" {
		if e = verificationInvalidate(ctx, tx, v, verificationTerminalState(stale), stale); e != nil {
			return SetupVerificationClaim{}, e
		}
		if e = tx.Commit(); e != nil {
			return SetupVerificationClaim{}, e
		}
		return SetupVerificationClaim{}, ErrSetupVerificationTerminal
	}
	var activeEffect, expiredEffect bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_effect WHERE run_id=$1 AND state='started'),EXISTS(SELECT 1 FROM mail.setup_verification_effect WHERE run_id=$1 AND state='started' AND lease_until<=clock_timestamp())`, v.id).Scan(&activeEffect, &expiredEffect); e != nil {
		return SetupVerificationClaim{}, e
	}
	if expiredEffect {
		if e = verificationInvalidate(ctx, tx, v, "unknown", "effect-outcome-unknown"); e != nil {
			return SetupVerificationClaim{}, e
		}
		if e = tx.Commit(); e != nil {
			return SetupVerificationClaim{}, e
		}
		return SetupVerificationClaim{}, ErrSetupVerificationTerminal
	}
	if v.lease != "" || activeEffect {
		return SetupVerificationClaim{}, ErrSetupVerificationBusy
	}
	var count int
	if e = tx.QueryRowContext(ctx, `SELECT count(*) FROM mail.setup_verification_step WHERE run_id=$1 AND name='runtime-binding'`, v.id).Scan(&count); e != nil {
		return SetupVerificationClaim{}, e
	}
	if count >= SetupVerificationMaximumObservations {
		return SetupVerificationClaim{}, ErrSetupVerificationCapacity
	}
	lease, e := mailboxID()
	if e != nil {
		return SetupVerificationClaim{}, e
	}
	until := v.now.Add(SetupVerificationLeaseDuration)
	if until.After(v.expires) {
		until = v.expires
	}
	_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET state='observing',reason='observation-pending',version=version+1,lease_token=$2,lease_until=$3,updated_at=clock_timestamp() WHERE id=$1`, v.id, lease, until)
	if e != nil {
		return SetupVerificationClaim{}, e
	}
	if _, e = tx.ExecContext(ctx, `INSERT INTO mail.setup_verification_step(run_id,version,name,layer,state,reason,checked_at,observation_token) VALUES($1,$2,'runtime-binding','configuration','pending','observation-pending',$3,$4)`, v.id, v.version+1, v.now, lease); e != nil {
		return SetupVerificationClaim{}, e
	}
	action := "capture"
	if v.receipt != "" {
		action = "revalidate"
	}
	claim := SetupVerificationClaim{RunID: v.id, OperationID: v.operation, Version: v.version + 1, Lease: lease, LeaseUntil: until, Action: action, Receipt: v.receipt, Binding: v.binding, BindingExpiresAt: v.bindingExpires}
	return claim, tx.Commit()
}
func verificationClaimMatches(v verificationRun, c SetupVerificationClaim) bool {
	if v.id != c.RunID || v.operation != c.OperationID || v.version != c.Version || v.lease != c.Lease || !verificationUUID(c.Lease) || v.state != "observing" || v.leaseUntil == nil || !v.leaseUntil.Equal(c.LeaseUntil) {
		return false
	}
	action := "capture"
	if v.receipt != "" {
		action = "revalidate"
	}
	if c.Action != action || c.Receipt != v.receipt || !verificationBindingEqual(c.Binding, v.binding) {
		return false
	}
	if v.bindingExpires == nil || c.BindingExpiresAt == nil {
		return v.bindingExpires == nil && c.BindingExpiresAt == nil
	}
	return v.bindingExpires.Equal(*c.BindingExpiresAt)
}
func (s Store) RecordSetupVerificationBinding(ctx context.Context, a SetupVerificationAuthority, c SetupVerificationClaim, result application.MailVerificationBindingResult) (SetupVerificationView, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return SetupVerificationView{}, e
	}
	defer tx.Rollback()
	sid, e := verificationSession(ctx, tx, a, true)
	if e != nil {
		return SetupVerificationView{}, e
	}
	if e = verificationLock(ctx, tx); e != nil {
		return SetupVerificationView{}, e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1 FOR UPDATE`, c.RunID))
	if e != nil {
		return SetupVerificationView{}, e
	}
	if v.owner != a.Owner || !verificationClaimMatches(v, c) {
		return SetupVerificationView{}, ErrSetupVerificationConflict
	}
	// A C read lease shares the run mutex, but is never a B host observation.
	// Require the precise host claim token committed by ClaimSetupVerification.
	var hostClaim bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_step WHERE run_id=$1 AND version=$2 AND name='runtime-binding' AND observation_token=$3)`, v.id, c.Version, c.Lease).Scan(&hostClaim); e != nil {
		return SetupVerificationView{}, e
	}
	if !hostClaim {
		return SetupVerificationView{}, ErrSetupVerificationConflict
	}
	draft, e := readSetup(ctx, tx)
	if e != nil {
		return SetupVerificationView{}, e
	}
	target, e := verificationTarget(ctx, tx, a, v.request, true)
	if e != nil && !errors.Is(e, ErrSetupVerificationConflict) && !errors.Is(e, ErrProjectionConflict) {
		return SetupVerificationView{}, e
	}
	stale := verificationStale(v, draft, a, sid, target)
	state, reason := "waiting-producers", "binding-recorded"
	if stale != "" {
		state, reason = verificationTerminalState(stale), stale
	} else if !SetupVerificationBindingResultValid(result, v.now) {
		state, reason = "unknown", "binding-response-invalid"
	} else if result.State != "complete" {
		state, reason = "invalidated", result.Reason
		if result.State == "unknown" {
			state = "unknown"
		}
	} else if c.Action == "revalidate" && (v.receipt != result.Receipt || v.bindingExpires == nil || !v.bindingExpires.Equal(*result.ExpiresAt) || !verificationBindingEqual(v.binding, result.Binding) || v.bindingChecked != nil && result.CheckedAt.Before(*v.bindingChecked)) {
		state, reason = "invalidated", "runtime_binding_changed"
	} else if c.Action == "capture" && v.receipt != "" {
		return SetupVerificationView{}, ErrSetupVerificationConflict
	}
	if state == "waiting-producers" && v.request.SourceID != "" {
		found := false
		for _, s := range result.Binding.Sources {
			if s.ID == v.request.SourceID {
				found = true
			}
		}
		if !found {
			state, reason = "invalidated", "runtime_binding_mismatch"
		}
	}
	if verificationTerminal(state) {
		if e = verificationInvalidate(ctx, tx, v, state, reason); e != nil {
			return SetupVerificationView{}, e
		}
	} else {
		raw, _ := json.Marshal(result.Binding)
		expires := v.expires
		if result.ExpiresAt.Before(expires) {
			expires = *result.ExpiresAt
		}
		_, e = tx.ExecContext(ctx, `UPDATE mail.setup_verification_run SET state=$2,reason=$3,version=version+1,binding=$4::jsonb,binding_checked_at=$5,binding_receipt=$6,binding_expires_at=$7,expires_at=$8,binding_expires_key=$9,lease_token=NULL,lease_until=NULL,updated_at=clock_timestamp() WHERE id=$1`, v.id, state, reason, raw, result.CheckedAt, result.Receipt, result.ExpiresAt, expires, result.ExpiresAt.UTC().Format(time.RFC3339Nano))
		if e != nil {
			return SetupVerificationView{}, e
		}
		if e = verificationStep(ctx, tx, v.id, v.version+1, "passed", "bound", result.CheckedAt); e != nil {
			return SetupVerificationView{}, e
		}
	}
	v, e = scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1`, v.id))
	if e != nil {
		return SetupVerificationView{}, e
	}
	view, e := verificationView(ctx, tx, v, a)
	if e != nil {
		return view, e
	}
	return view, tx.Commit()
}

// FailSetupVerification records a failure even after directory authorization or
// the request context was lost. Only a private lease recorded for this exact
// operation may do so, including a delayed failure of an earlier observation.
// It can only terminate, never complete a stage or start an effect.
func (s Store) FailSetupVerification(ctx context.Context, c SetupVerificationClaim, reason string) error {
	if !verificationUUID(c.RunID) || !verificationUUID(c.Lease) {
		return ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1 FOR UPDATE`, c.RunID))
	if e != nil {
		return e
	}
	if v.operation != c.OperationID {
		return ErrSetupVerificationConflict
	}
	var known bool
	if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.setup_verification_step WHERE run_id=$1 AND version=$2 AND name='runtime-binding' AND observation_token=$3)`, v.id, c.Version, c.Lease).Scan(&known); e != nil {
		return e
	}
	if !known {
		return ErrSetupVerificationConflict
	}
	// Any actual authorization/observation failure for this same operation is
	// terminal, even if its response raced a later readonly revalidation.
	if e = verificationInvalidate(ctx, tx, v, "unknown", verificationReason(reason)); e != nil {
		return e
	}
	return tx.Commit()
}
func verificationView(ctx context.Context, tx *sql.Tx, v verificationRun, a SetupVerificationAuthority) (SetupVerificationView, error) {
	out := SetupVerificationView{OperationID: v.operation, Revision: v.revision, Version: v.version, State: v.state, PersistedState: v.state, Reason: verificationReason(v.reason), CreatedAt: v.created, UpdatedAt: v.updated, ExpiresAt: v.expires, CheckedAt: v.now, BindingObservedAt: v.bindingChecked, Binding: v.binding, RequiresRevalidation: !verificationTerminal(v.state), Steps: []SetupVerificationStep{}, Effects: []SetupVerificationEffect{}}
	// This is a historical DB projection. It never asserts that runtime inputs
	// are still equal now; only an explicit new host revalidation can do that.
	if !verificationTerminal(v.state) {
		draft, e := readSetup(ctx, tx)
		if e != nil {
			return out, e
		}
		target, e := verificationTarget(ctx, tx, a, v.request, false)
		if e != nil && !errors.Is(e, ErrSetupVerificationConflict) && !errors.Is(e, ErrProjectionConflict) {
			return out, e
		}
		if stale := verificationStale(v, draft, a, "", target); stale != "" {
			out.State = verificationTerminalState(stale)
			out.Reason = stale
			out.RequiresRevalidation = false
		}
	}
	rows, e := tx.QueryContext(ctx, `SELECT DISTINCT ON(name) name,layer,state,reason,version,checked_at FROM mail.setup_verification_step WHERE run_id=$1 ORDER BY name,version DESC`, v.id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var x SetupVerificationStep
		if e = rows.Scan(&x.Name, &x.Layer, &x.State, &x.Reason, &x.Version, &x.CheckedAt); e != nil {
			rows.Close()
			return out, e
		}
		x.Reason = verificationReason(x.Reason)
		out.Steps = append(out.Steps, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	rows, e = tx.QueryContext(ctx, `SELECT id::text,kind,state,reason,planned_at,started_at,finished_at FROM mail.setup_verification_effect WHERE run_id=$1 ORDER BY planned_at,id`, v.id)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var x SetupVerificationEffect
		if e = rows.Scan(&x.ID, &x.Kind, &x.State, &x.Reason, &x.PlannedAt, &x.StartedAt, &x.FinishedAt); e != nil {
			rows.Close()
			return out, e
		}
		x.Reason = verificationReason(x.Reason)
		out.Effects = append(out.Effects, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if !verificationTerminal(out.State) {
		var alive, expired bool
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mail.web_session WHERE id=$1 AND owner_anchor=$2 AND revoked_at IS NULL AND expires_at>clock_timestamp()),EXISTS(SELECT 1 FROM mail.setup_verification_effect WHERE run_id=$3 AND state='started' AND lease_until<=clock_timestamp())`, v.session, v.owner, v.id).Scan(&alive, &expired); e != nil {
			return out, e
		}
		if !alive {
			out.State = "invalidated"
			out.Reason = "authorization-changed"
			out.RequiresRevalidation = false
		}
		if expired {
			out.State = "unknown"
			out.Reason = "effect-outcome-unknown"
			out.RequiresRevalidation = false
		}
	}
	out.ObservedChecks, e = verificationChecksView(ctx, tx, v.id)
	if e != nil {
		return out, e
	}
	sort.Slice(out.Steps, func(i, j int) bool { return out.Steps[i].Name < out.Steps[j].Name })
	return out, nil
}
func (s Store) SetupVerification(ctx context.Context, a SetupVerificationAuthority, operation string) (SetupVerificationView, error) {
	if !verificationOperation.MatchString(operation) {
		return SetupVerificationView{}, ErrSetupVerificationInvalid
	}
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return SetupVerificationView{}, e
	}
	defer tx.Rollback()
	if _, e = verificationSession(ctx, tx, a, false); e != nil {
		return SetupVerificationView{}, e
	}
	v, e := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE operation_id=$1 AND owner_anchor=$2`, operation, a.Owner))
	if e != nil {
		return SetupVerificationView{}, e
	}
	out, e := verificationView(ctx, tx, v, a)
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}
