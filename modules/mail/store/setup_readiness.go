package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

// SetupReadinessEvidence is a private, read-only projection of the existing
// activation, original delivery proof, and current publication observation.
// It contains no new activation, send permission, lease, or persisted ready bit.
// The original external-receiver CLI proof is a separate evidence chain;
// neither this object nor native/upstream acceptance supplies that proof.
type SetupReadinessEvidence struct {
	Setup                                                           SetupState                                 `json:"-"`
	CheckedAt                                                       time.Time                                  `json:"-"`
	ExpiresAt                                                       time.Time                                  `json:"-"`
	Binding                                                         *application.MailVerificationPublicBinding `json:"-"`
	Public                                                          sourceproof.PublicObservation              `json:"-"`
	Direct                                                          *SetupDirectEvidence                       `json:"-"`
	SourceID                                                        string                                     `json:"-"`
	Generation                                                      string                                     `json:"-"`
	GateVersion                                                     int64                                      `json:"-"`
	ProbeVersion                                                    int64                                      `json:"-"`
	RunVersion                                                      int64                                      `json:"-"`
	Reason                                                          string                                     `json:"-"`
	InboundProofAt                                                  *time.Time                                 `json:"-"`
	PublicProofAt                                                   *time.Time                                 `json:"-"`
	OutboundProofAt                                                 *time.Time                                 `json:"-"`
	NativeProofAt                                                   *time.Time                                 `json:"-"`
	NotificationProofAt                                             *time.Time                                 `json:"-"`
	NotificationEndpoint                                            string                                     `json:"-"`
	NotificationState                                               string                                     `json:"-"`
	NotificationReason                                              string                                     `json:"-"`
	notificationCanaryID, notificationTaskID, notificationMessageID string
	notificationCreatedAt                                           time.Time
}

func (SetupReadinessEvidence) String() string     { return "[private current setup readiness evidence]" }
func (v SetupReadinessEvidence) GoString() string { return v.String() }

// Current validates historical delivery at its original observation time. Only
// the current machine publication observation expires readiness; a completed
// canary is never replayed to renew its old SMTP/DNS observation. The caller
// checks publication expiry again at use after the other bounded observations.
func (v SetupReadinessEvidence) Current(state SetupState, now time.Time) bool {
	if state.Draft.Inbound == "direct" {
		return state.Revision > 0 && state.Revision == v.Setup.Revision && state.Draft == v.Setup.Draft && v.Reason == "current-direct-proof" && v.SourceID == "" && v.Generation == "" && v.GateVersion == 0 && v.Direct != nil && v.Direct.Current(v.Binding, state.Draft.Domain, now) && !v.CheckedAt.IsZero() && !v.CheckedAt.After(now) && now.Before(v.ExpiresAt) && v.RunVersion > 0 && v.ProbeVersion > 0 && v.InboundProofAt != nil && v.NativeProofAt != nil && v.PublicProofAt != nil && v.InboundProofAt.Equal(v.Direct.Native.ServerTLS.ReceivedAt) && v.NativeProofAt.Equal(v.Direct.Native.CheckedAt) && v.PublicProofAt.Equal(v.Direct.CurrentPublic.CheckedAt)
	}
	return state.Revision > 0 && v.Setup.Revision == state.Revision &&
		v.Setup.Draft == state.Draft && v.Reason == "current-inbound-proof" &&
		!v.CheckedAt.IsZero() && !v.CheckedAt.After(now) && now.Before(v.ExpiresAt) &&
		ValidateSetupVerificationBinding(v.Binding) &&
		verificationUUID(v.SourceID) && verificationUUID(v.Generation) &&
		v.GateVersion > 0 && v.ProbeVersion > 0 && v.RunVersion > 0 &&
		setupReadinessSource(state.Draft, v.Binding, v.SourceID, v.Generation) &&
		v.Public.Scope.SourceID == v.SourceID && v.Public.Scope.Generation == v.Generation &&
		v.Public.DNS.Domain == state.Draft.Domain &&
		setupReadinessPublicPath(state.Draft.Inbound, v.Public.Scope.Path) &&
		ValidatePublicIngressObservation(v.Public.Scope, v.Public, v.Public.CheckedAt) &&
		v.InboundProofAt != nil && v.PublicProofAt != nil && v.NativeProofAt != nil &&
		!v.InboundProofAt.IsZero() && !v.PublicProofAt.IsZero() && !v.NativeProofAt.IsZero() &&
		v.PublicProofAt.Equal(v.Public.CheckedAt) &&
		!v.InboundProofAt.After(v.CheckedAt) && !v.PublicProofAt.After(v.CheckedAt) &&
		!v.NativeProofAt.After(v.CheckedAt)
}

func setupReadinessPublicPath(inbound, path string) bool {
	switch inbound {
	case "worker-r2":
		return path == sourceproof.PathWorker
	case "cloud-relay":
		return path == sourceproof.PathCloudflareForward
	case "vps-direct":
		return path == sourceproof.PathSelfManagedRelay
	}
	return false
}

type setupReadinessGate struct {
	source, generation, run, operation, handle, policy, publicationState string
	gateVersion, probeVersion                                            int64
	activatedPG, publicationChecked, publicationExpires                  *time.Time
	rawBinding                                                           []byte
}

func setupReadinessSource(d SetupDraft, b *application.MailVerificationPublicBinding, source, generation string) bool {
	if !ValidateSetupVerificationBinding(b) || d.Validate() != nil || d.Domain == "" {
		return false
	}
	matches := 0
	for _, s := range b.Sources {
		mode := s.Provider
		if d.Inbound == "vps-direct" && mode == "cloud-relay" {
			mode = "vps-direct"
		}
		domain := false
		for _, item := range s.Domains {
			if item == d.Domain {
				domain = true
			}
		}
		if domain && s.Mode == "active" && mode == d.Inbound &&
			s.Origin == d.SourceURL && s.CapacityBytes > 0 &&
			s.CapacityBytes <= d.Limits.CloudBytes &&
			s.DeliveredDays == d.Limits.DeliveredDays &&
			s.Notifications == (d.NotificationURL != "" && d.NotificationSecretRef != "") {
			if s.ID != source || s.Generation != generation {
				return false
			}
			matches++
		}
	}
	return matches == 1
}

func setupReadinessGateCurrent(g setupReadinessGate, v verificationRun, state SetupState, b *application.MailVerificationPublicBinding) bool {
	return g.policy == "activated" && g.publicationState == "observed" &&
		verificationUUID(g.source) && verificationUUID(g.generation) &&
		g.run == v.id && g.operation == v.operation && ingressPublicationHandle.MatchString(g.handle) &&
		g.gateVersion > 0 && g.probeVersion > 0 &&
		g.activatedPG != nil && g.activatedPG.Equal(v.livePostgres) &&
		v.postgresStarted.Equal(v.livePostgres) && !verificationTerminal(v.state) &&
		v.revision == state.Revision && v.draft == state.Draft &&
		verificationBindingEqual(b, v.binding) &&
		g.publicationChecked != nil && g.publicationExpires != nil &&
		!g.publicationChecked.After(v.now) &&
		g.publicationExpires.Equal(g.publicationChecked.Add(time.Minute)) &&
		v.now.Before(*g.publicationExpires) &&
		setupReadinessSource(state.Draft, b, g.source, g.generation)
}

func readSetupInboundReadiness(ctx context.Context, tx *sql.Tx, state SetupState, g setupReadinessGate) (SetupReadinessEvidence, error) {
	out := SetupReadinessEvidence{Setup: state, Reason: "source-activation-unconfirmed"}
	v, err := scanVerification(tx.QueryRowContext(ctx, verificationSelect+` WHERE id=$1`, g.run))
	if err != nil {
		return out, err
	}
	out.CheckedAt = v.now
	var binding application.MailVerificationPublicBinding
	if !verificationDecode(g.rawBinding, &binding, 32768) ||
		!setupReadinessGateCurrent(g, v, state, &binding) {
		return out, nil
	}
	// This is a current target read, not the historical target in the run.
	// The original administrator receipt is not renewed or used as a new grant.
	target, err := verificationTarget(ctx, tx, SetupVerificationAuthority{Owner: v.owner}, v.request, false)
	if err != nil {
		if errors.Is(err, ErrSetupVerificationConflict) || errors.Is(err, ErrProjectionConflict) || errors.Is(err, sql.ErrNoRows) {
			out.Reason = "current-target-unconfirmed"
			return out, nil
		}
		return out, err
	}
	if target != v.target {
		out.Reason = "current-target-unconfirmed"
		return out, nil
	}
	child, err := scanInboundCanary(tx.QueryRowContext(ctx, inboundCanarySelect+` WHERE run_id=$1`, v.id))
	if err != nil {
		return out, err
	}
	if child.state != "activated" || child.mode != InboundAutomaticPublic ||
		child.source != g.source || child.generation != g.generation ||
		child.target() != target || child.revoked != nil || child.closed == nil ||
		child.sourceProof == nil || child.publicProof == nil ||
		!child.postgres.Equal(v.livePostgres) {
		out.Reason = "original-inbound-chain-unconfirmed"
		return out, nil
	}
	// Reuse the production full original public/native validator. A gate flag,
	// delivered counter, or DATA250 alone does not enter the positive branch.
	if err = validateInboundPublicChain(ctx, tx, SetupVerificationInboundClaim{Mode: child.mode}, child, v.now); err != nil {
		if errors.Is(err, ErrIngressActivationRequired) || errors.Is(err, ErrIngressChanged) || errors.Is(err, sql.ErrNoRows) {
			out.Reason = "original-inbound-chain-unconfirmed"
			return out, nil
		}
		return out, err
	}
	var raw []byte
	var started time.Time
	var finished *time.Time
	var stepState string
	if err = tx.QueryRowContext(ctx, `SELECT observed,state,started_at,finished_at
 FROM mail.ingress_activation_step WHERE canary_id=$1 AND source_id=$2 AND generation=$3 AND name='activate'`,
		child.id, child.source, child.generation).Scan(&raw, &stepState, &started, &finished); err != nil {
		return out, err
	}
	var original struct {
		Reads  IngressActivationRead
		Public json.RawMessage
	}
	if stepState != "observed" || finished == nil || finished.Before(started) || finished.After(v.now) ||
		!verificationDecode(raw, &original, 32768) {
		out.Reason = "original-public-proof-unconfirmed"
		return out, nil
	}
	public, err := decodePublicObservation(original.Public)
	if err != nil {
		return out, err
	}
	// The original production scope reader also joins the current source
	// binding, Worker rule/target or forwarding destination. A historical
	// route-operation row alone cannot establish today's selected route.
	scope, err := inboundPublicScope(ctx, tx, v, child, &public)
	if err != nil {
		if errors.Is(err, ErrIngressActivationRequired) || errors.Is(err, ErrIngressChanged) || errors.Is(err, sql.ErrNoRows) {
			out.Reason = "current-routing-unconfirmed"
			return out, nil
		}
		return out, err
	}
	if !setupReadinessPublicPath(state.Draft.Inbound, scope.Path) ||
		public.StartedAt.Before(started) || public.CheckedAt.After(*finished) ||
		!ValidatePublicIngressObservation(scope, public, *finished) {
		out.Reason = "current-public-proof-unconfirmed"
		return out, nil
	}
	var nativeAt time.Time
	var nativeObservation []byte
	if err = tx.QueryRowContext(ctx, `SELECT native_recorded_at,observation FROM mail.setup_verification_inbound_proof
 WHERE canary_id=$1 AND source_id=$2 AND generation=$3 AND native_state='stored'`,
		child.id, child.source, child.generation).Scan(&nativeAt, &nativeObservation); err != nil {
		return out, err
	}
	var message IngressObservation
	if json.Unmarshal(nativeObservation, &message) != nil || message.Key() != child.chosen {
		out.Reason = "original-inbound-chain-unconfirmed"
		return out, nil
	}
	out.Binding, out.Public, out.SourceID, out.Generation = &binding, public, g.source, g.generation
	out.GateVersion, out.ProbeVersion, out.RunVersion = g.gateVersion, g.probeVersion, v.version
	out.InboundProofAt, out.PublicProofAt, out.NativeProofAt = child.sourceProof, &public.CheckedAt, &nativeAt
	out.ExpiresAt = *g.publicationExpires
	out.Reason = "current-inbound-proof"
	if !out.Current(state, v.now) {
		out.Reason = "current-inbound-proof-unconfirmed"
	}
	out.notificationCanaryID, out.notificationTaskID, out.notificationCreatedAt = child.id, child.chosen, child.created
	out.notificationMessageID = message.MessageID
	return out, nil
}

// SetupRuntimeReadiness reads only existing, production-written rows. It does
// not import an acceptance report, read credential material, contact a provider,
// renew a human receipt, or run a verification producer.
func (s Store) SetupRuntimeReadiness(ctx context.Context) (SetupReadinessEvidence, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return SetupReadinessEvidence{}, err
	}
	defer tx.Rollback()
	state, err := readSetup(ctx, tx)
	if err != nil {
		return SetupReadinessEvidence{}, err
	}
	out := SetupReadinessEvidence{Setup: state, Reason: "source-activation-unconfirmed"}
	if err = tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&out.CheckedAt); err != nil {
		return out, err
	}
	if state.Revision < 1 {
		out.Reason = "draft-not-saved"
		return out, tx.Commit()
	}
	if state.Draft.Inbound == "direct" {
		out, err = readSetupDirectReadiness(ctx, tx, state, out.CheckedAt)
		if err != nil {
			return out, err
		}
		if err = readSetupReceiverReadiness(ctx, tx, &out); err != nil {
			return out, err
		}
		return out, tx.Commit()
	}
	rows, err := tx.QueryContext(ctx, `SELECT g.source_id::text,g.generation::text,g.activated_run_id::text,
 g.publication_operation,g.publication_handle,g.policy,g.publication_state,g.gate_version,
 g.publication_probe_version,g.activated_postgres_at,g.publication_checked_at,
 g.publication_expires_at,g.activation_binding
 FROM mail.ingress_source_activation g JOIN mail.setup_verification_run v ON v.id=g.activated_run_id
 WHERE g.policy='activated' AND v.draft_revision=$1 ORDER BY g.source_id LIMIT 9`, state.Revision)
	if err != nil {
		return out, err
	}
	gates := []setupReadinessGate{}
	for rows.Next() {
		var g setupReadinessGate
		if err = rows.Scan(&g.source, &g.generation, &g.run, &g.operation, &g.handle,
			&g.policy, &g.publicationState, &g.gateVersion, &g.probeVersion, &g.activatedPG,
			&g.publicationChecked, &g.publicationExpires, &g.rawBinding); err != nil {
			rows.Close()
			return out, err
		}
		gates = append(gates, g)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	if len(gates) > 8 {
		return out, ErrIngressChanged
	}
	matches := 0
	for _, g := range gates {
		var b application.MailVerificationPublicBinding
		if !verificationDecode(g.rawBinding, &b, 32768) || !setupReadinessSource(state.Draft, &b, g.source, g.generation) {
			continue
		}
		matches++
		if matches > 1 {
			return SetupReadinessEvidence{Setup: state, CheckedAt: out.CheckedAt, Reason: "source-selection-ambiguous"}, tx.Commit()
		}
		out, err = readSetupInboundReadiness(ctx, tx, state, g)
		if err != nil {
			return out, err
		}
	}
	if err = readSetupReceiverReadiness(ctx, tx, &out); err != nil {
		return out, err
	}
	if err = tx.Commit(); err != nil {
		return out, err
	}
	s.observeSetupNotification(ctx, &out)
	return out, nil
}
