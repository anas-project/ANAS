package runner

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

const mailBindingSchema = "anas.mail-runtime-binding/v1"
const mailBindingLifetime = 15 * time.Minute
const mailBindingCapacity = 128

var mailBindingReceiptPattern = regexp.MustCompile(`^mvr-[a-f0-9]{64}$`)

// MailVerificationScope is provided by the authenticated host adapter. The
// declared actor further isolates receipts but is never an authorization input.
type MailVerificationScope struct {
	WorkspaceID, WorkspacePath, ClientID, Actor string
}

type mailBindingVersions struct {
	configVersion, deployment, artifact                 string
	config, secrets, frozen, policy, runtime, instances [sha256.Size]byte
}

func (mailBindingVersions) String() string     { return "[private mail binding versions]" }
func (v mailBindingVersions) GoString() string { return v.String() }

type mailBindingObservation struct {
	public        application.MailVerificationPublicBinding
	versions      mailBindingVersions
	state, reason string
}

type mailBindingReceipt struct {
	scope                       MailVerificationScope
	observation                 mailBindingObservation
	expires                     time.Time
	invalidState, invalidReason string
}

// MailVerificationBindingService keeps only bounded, process-local receipts.
// It does not restore receipts from a file or run ledger. Restart, expiration
// and any failed revalidation require a new explicit capture.
type MailVerificationBindingService struct {
	mu       sync.Mutex
	receipts map[string]mailBindingReceipt
	now      func() time.Time
	random   func([]byte) (int, error)
	observe  func(context.Context, string) mailBindingObservation
}

func NewMailVerificationBindingService() *MailVerificationBindingService {
	return &MailVerificationBindingService{
		receipts: make(map[string]mailBindingReceipt),
		now:      time.Now,
		random:   rand.Read,
		observe:  observeMailVerificationBinding,
	}
}

// Observe does not authorize the caller. The host must check the exact current
// grant before and after this call, and must audit without serializing receipts.
func (s *MailVerificationBindingService) Observe(ctx context.Context, scope MailVerificationScope, request application.MailVerificationBindingRequest) application.MailVerificationBindingResult {
	if s == nil || ctx == nil || s.now == nil || s.random == nil || s.observe == nil {
		return mailBindingResult(time.Now(), "unknown", "observation_unavailable")
	}
	now := s.now()
	if scope.WorkspaceID == "" || scope.ClientID == "" || scope.Actor == "" || scope.Actor != request.Actor ||
		!filepath.IsAbs(scope.WorkspacePath) || filepath.Clean(scope.WorkspacePath) != scope.WorkspacePath {
		return mailBindingResult(now, "unknown", "workspace_unavailable")
	}
	switch request.Action {
	case "capture":
		if request.Receipt != "" {
			return mailBindingResult(now, "unknown", "receipt_unknown")
		}
		observation := s.observe(ctx, scope.WorkspacePath)
		if ctx.Err() != nil {
			return mailBindingResult(s.now(), "unknown", "observation_unavailable")
		}
		if observation.state != "complete" || observation.reason != "bound" {
			return mailBindingResult(s.now(), observation.state, observation.reason)
		}
		var random [32]byte
		n, err := s.random(random[:])
		if err != nil || n != len(random) {
			return mailBindingResult(s.now(), "unknown", "observation_unavailable")
		}
		receipt := "mvr-" + hex.EncodeToString(random[:])
		clear(random[:])
		s.mu.Lock()
		defer s.mu.Unlock()
		now = s.now()
		for key, row := range s.receipts {
			if !now.Before(row.expires) {
				delete(s.receipts, key)
			}
		}
		if len(s.receipts) >= mailBindingCapacity {
			return mailBindingResult(now, "unknown", "receipt_capacity")
		}
		if _, exists := s.receipts[receipt]; exists {
			return mailBindingResult(now, "unknown", "observation_unavailable")
		}
		row := mailBindingReceipt{scope: scope, observation: observation, expires: now.Add(mailBindingLifetime)}
		s.receipts[receipt] = row
		return mailBindingComplete(now, receipt, row)
	case "revalidate":
		if !mailBindingReceiptPattern.MatchString(request.Receipt) {
			return mailBindingResult(now, "unknown", "receipt_unknown")
		}
		s.mu.Lock()
		row, exists := s.receipts[request.Receipt]
		if !exists {
			s.mu.Unlock()
			return mailBindingResult(now, "unknown", "receipt_unknown")
		}
		if row.scope != scope {
			s.mu.Unlock()
			return mailBindingResult(now, "mismatch", "receipt_scope_mismatch")
		}
		if !now.Before(row.expires) {
			delete(s.receipts, request.Receipt)
			s.mu.Unlock()
			return mailBindingResult(now, "mismatch", "receipt_expired")
		}
		if row.invalidReason != "" {
			s.mu.Unlock()
			return mailBindingResult(now, row.invalidState, row.invalidReason)
		}
		s.mu.Unlock()

		current := s.observe(ctx, scope.WorkspacePath)
		state, reason := current.state, current.reason
		if ctx.Err() != nil {
			state, reason = "unknown", "observation_unavailable"
		} else if state == "complete" && reason == "bound" {
			if changed := mailBindingChanged(row.observation.versions, current.versions); changed != "" {
				state, reason = "mismatch", changed
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		now = s.now()
		latest, exists := s.receipts[request.Receipt]
		if !exists {
			return mailBindingResult(now, "unknown", "receipt_unknown")
		}
		if !now.Before(latest.expires) {
			delete(s.receipts, request.Receipt)
			return mailBindingResult(now, "mismatch", "receipt_expired")
		}
		// A concurrent failed observation wins. A later success cannot revive it.
		if latest.invalidReason != "" {
			return mailBindingResult(now, latest.invalidState, latest.invalidReason)
		}
		if state != "complete" || reason != "bound" {
			result := mailBindingResult(now, state, reason)
			latest.invalidState, latest.invalidReason = result.State, result.Reason
			s.receipts[request.Receipt] = latest
			return result
		}
		return mailBindingComplete(now, request.Receipt, latest)
	default:
		return mailBindingResult(now, "unknown", "observation_unavailable")
	}
}

// Invalidate is used when authorization or audit cannot be
// confirmed. It cannot reveal whether a receipt belongs to another scope.
func (s *MailVerificationBindingService) Invalidate(scope MailVerificationScope, receipt string) {
	if s == nil || !mailBindingReceiptPattern.MatchString(receipt) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.receipts[receipt]
	if ok && row.scope == scope {
		row.invalidState, row.invalidReason = "unknown", "authorization_changed"
		s.receipts[receipt] = row
	}
}

func mailBindingChanged(before, after mailBindingVersions) string {
	switch {
	case before.configVersion != after.configVersion || before.config != after.config:
		return "configuration_changed"
	case before.deployment != after.deployment || before.artifact != after.artifact:
		return "deployment_changed"
	case before.secrets != after.secrets:
		return "secret_changed"
	case before.frozen != after.frozen:
		return "artifact_changed"
	case before.policy != after.policy:
		return "policy_changed"
	case before.runtime != after.runtime:
		return "runtime_binding_changed"
	case before.instances != after.instances:
		return "runtime_changed"
	default:
		return ""
	}
}

func mailBindingResult(now time.Time, state, reason string) application.MailVerificationBindingResult {
	if (state != "mismatch" && state != "unknown") || !application.MailVerificationBindingReason(reason) || reason == "bound" {
		state, reason = "unknown", "observation_unavailable"
	}
	return application.MailVerificationBindingResult{Schema: mailBindingSchema, State: state, Reason: reason, CheckedAt: now.UTC()}
}

func mailBindingComplete(now time.Time, receipt string, row mailBindingReceipt) application.MailVerificationBindingResult {
	expires, binding := row.expires.UTC(), row.observation.public
	// Responses never share mutable public collections with a cached receipt.
	if binding.NativeDirect != nil {
		native := *binding.NativeDirect
		binding.NativeDirect = &native
	}
	binding.Limits.Domains = append([]string(nil), binding.Limits.Domains...)
	binding.Sources = append([]application.MailVerificationSource{}, binding.Sources...)
	for index := range binding.Sources {
		binding.Sources[index].Domains = append([]string(nil), binding.Sources[index].Domains...)
	}
	binding.Outbound.Profiles = append([]application.MailVerificationOutboundProfile{}, binding.Outbound.Profiles...)
	binding.Outbound.Domains = make(map[string]string, len(row.observation.public.Outbound.Domains))
	for domain, profile := range row.observation.public.Outbound.Domains {
		binding.Outbound.Domains[domain] = profile
	}
	return application.MailVerificationBindingResult{
		Schema: mailBindingSchema, State: "complete", Reason: "bound",
		CheckedAt: now.UTC(), ExpiresAt: &expires, Receipt: receipt, Binding: &binding,
	}
}
