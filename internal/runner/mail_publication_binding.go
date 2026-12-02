package runner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/application"
)

const mailPublicationSchema = "anas.mail-publication-binding/v1"
const mailPublicationCapacity = 1024
const mailPublicationObservationLifetime = 60 * time.Second

var mailPublicationHandle = regexp.MustCompile(`^mpb-[a-f0-9]{64}$`)
var mailPublicationUUID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var mailPublicationOperation = regexp.MustCompile(`^verify-[a-f0-9]{32}$`)

type mailPublicationKey struct {
	workspace, path, client, source, generation, mode string
}

type mailPublicationRow struct {
	key                         mailPublicationKey
	operation, receipt, actor   string
	versions                    mailBindingVersions
	invalidState, invalidReason string
}

func (mailPublicationRow) String() string     { return "[private mail publication baseline]" }
func (r mailPublicationRow) GoString() string { return r.String() }

// MailPublicationBindingService observes a fixed original baseline. Handles
// authorize nothing, contain no private digest, and survive neither this
// process nor an observed failure. Every observation still requires a current
// grant and actual managed/runtime reads in the authenticated adapter.
type MailPublicationBindingService struct {
	mu      sync.Mutex
	rows    map[string]mailPublicationRow
	current map[mailPublicationKey]string
	binding *MailVerificationBindingService
	now     func() time.Time
	random  func([]byte) (int, error)
}

func NewMailPublicationBindingService(binding *MailVerificationBindingService) *MailPublicationBindingService {
	return &MailPublicationBindingService{
		rows: make(map[string]mailPublicationRow), current: make(map[mailPublicationKey]string),
		binding: binding, now: time.Now, random: rand.Read,
	}
}

func publicationKey(scope MailVerificationScope, request application.MailPublicationBindingRequest) (mailPublicationKey, bool) {
	key := mailPublicationKey{scope.WorkspaceID, scope.WorkspacePath, scope.ClientID, request.SourceID, request.Generation, request.Mode}
	valid := scope.WorkspaceID != "" && scope.ClientID != "" && filepath.IsAbs(scope.WorkspacePath) &&
		filepath.Clean(scope.WorkspacePath) == scope.WorkspacePath &&
		(request.Mode == "" && mailPublicationUUID.MatchString(request.SourceID) && mailPublicationUUID.MatchString(request.Generation) || request.Mode == "nas-direct" && request.SourceID == "" && request.Generation == "") &&
		mailPublicationOperation.MatchString(request.OperationID)
	return key, valid
}

func publicationSource(binding *application.MailVerificationPublicBinding, request application.MailPublicationBindingRequest) bool {
	if binding == nil {
		return false
	}
	if request.Mode == "nas-direct" {
		return request.SourceID == "" && request.Generation == "" && len(binding.Sources) == 0 && binding.NativeDirect != nil && mailPublicationUUID.MatchString(binding.NativeDirect.Generation) && binding.NativeDirect.SMTPHost != ""
	}
	if request.Mode != "" {
		return false
	}
	count, matches := 0, 0
	for _, source := range binding.Sources {
		if source.ID == request.SourceID {
			count++
			if source.Generation == request.Generation {
				matches++
			}
		}
	}
	return count == 1 && matches == 1
}

func (s *MailPublicationBindingService) Observe(ctx context.Context, scope MailVerificationScope, request application.MailPublicationBindingRequest) application.MailPublicationBindingResult {
	if s == nil || s.binding == nil || s.binding.observe == nil || s.now == nil || s.random == nil || ctx == nil {
		return publicationFailure(time.Now(), "unknown", "observation_unavailable")
	}
	key, valid := publicationKey(scope, request)
	if !valid {
		return publicationFailure(s.now(), "unknown", "workspace_unavailable")
	}
	switch request.Action {
	case "bind":
		if !mailPublicationUUID.MatchString(request.Actor) || scope.Actor != request.Actor ||
			!mailBindingReceiptPattern.MatchString(request.Receipt) || request.Handle != "" {
			return publicationFailure(s.now(), "unknown", "receipt_unknown")
		}
		return s.bind(ctx, scope, key, request)
	case "observe":
		if request.Actor != "" || scope.Actor != "" || request.Receipt != "" || !mailPublicationHandle.MatchString(request.Handle) {
			return publicationFailure(s.now(), "unknown", "publication_binding_unknown")
		}
		return s.observe(ctx, key, request)
	default:
		return publicationFailure(s.now(), "unknown", "observation_unavailable")
	}
}

func (s *MailPublicationBindingService) bind(ctx context.Context, scope MailVerificationScope, key mailPublicationKey, request application.MailPublicationBindingRequest) application.MailPublicationBindingResult {
	verified := s.binding.Observe(ctx, scope, application.MailVerificationBindingRequest{
		Action: "revalidate", Actor: request.Actor, OperationID: request.OperationID, Receipt: request.Receipt,
	})
	if ctx.Err() != nil {
		return publicationFailure(s.now(), "unknown", "observation_unavailable")
	}
	if verified.State != "complete" || verified.Reason != "bound" || verified.Receipt != request.Receipt || verified.ExpiresAt == nil {
		return publicationFailure(s.now(), verified.State, verified.Reason)
	}
	if !publicationSource(verified.Binding, request) {
		return publicationFailure(s.now(), "mismatch", "publication_binding_scope_mismatch")
	}
	// A revalidation cannot silently turn into a new capture. Read only the
	// same still-live process-local row after its genuine current observation.
	s.binding.mu.Lock()
	baseline, exists := s.binding.receipts[request.Receipt]
	usable := exists && baseline.scope == scope && s.binding.now().Before(baseline.expires) && baseline.invalidReason == ""
	s.binding.mu.Unlock()
	if !usable || !s.now().Before(*verified.ExpiresAt) {
		return publicationFailure(s.now(), "unknown", "receipt_unknown")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if oldHandle := s.current[key]; oldHandle != "" {
		old := s.rows[oldHandle]
		if old.operation == request.OperationID && old.receipt == request.Receipt && old.actor == request.Actor {
			if old.invalidReason != "" {
				return publicationFailure(s.now(), old.invalidState, old.invalidReason)
			}
			if old.versions != baseline.observation.versions {
				old.invalidState, old.invalidReason = "mismatch", "publication_binding_changed"
				s.rows[oldHandle] = old
				return publicationFailure(s.now(), old.invalidState, old.invalidReason)
			}
			return publicationComplete(s.now(), oldHandle, *verified.Binding, &verified)
		}
	}
	// Only a fresh, explicitly bound A observation reaches this point. Retire
	// terminal rows, and exact same-client/workspace baselines now proven to
	// have drifted. The idempotent original operation above cannot renew a
	// terminal row. This keeps inactive generations from exhausting the bound.
	for handle, row := range s.rows {
		sameHost := row.key.workspace == key.workspace && row.key.path == key.path && row.key.client == key.client
		if row.invalidReason != "" || sameHost && mailBindingChanged(row.versions, baseline.observation.versions) != "" {
			delete(s.rows, handle)
			if s.current[row.key] == handle {
				delete(s.current, row.key)
			}
		}
	}
	if s.current[key] == "" && len(s.current) >= mailPublicationCapacity {
		return publicationFailure(s.now(), "unknown", "publication_binding_capacity")
	}
	var random [32]byte
	n, err := s.random(random[:])
	if err != nil || n != len(random) {
		clear(random[:])
		return publicationFailure(s.now(), "unknown", "observation_unavailable")
	}
	handle := "mpb-" + hex.EncodeToString(random[:])
	clear(random[:])
	if _, exists := s.rows[handle]; exists || ctx.Err() != nil {
		return publicationFailure(s.now(), "unknown", "observation_unavailable")
	}
	if oldHandle := s.current[key]; oldHandle != "" {
		delete(s.rows, oldHandle)
	}
	s.rows[handle] = mailPublicationRow{key: key, operation: request.OperationID, receipt: request.Receipt, actor: request.Actor, versions: baseline.observation.versions}
	s.current[key] = handle
	return publicationComplete(s.now(), handle, *verified.Binding, &verified)
}

func (s *MailPublicationBindingService) observe(ctx context.Context, key mailPublicationKey, request application.MailPublicationBindingRequest) application.MailPublicationBindingResult {
	s.mu.Lock()
	row, exists := s.rows[request.Handle]
	s.mu.Unlock()
	if !exists {
		return publicationFailure(s.now(), "unknown", "publication_binding_unknown")
	}
	if row.key != key || row.operation != request.OperationID {
		return publicationFailure(s.now(), "mismatch", "publication_binding_scope_mismatch")
	}
	if row.invalidReason != "" {
		return publicationFailure(s.now(), row.invalidState, row.invalidReason)
	}
	current := s.binding.observe(ctx, key.path)
	state, reason := current.state, current.reason
	if ctx.Err() != nil {
		state, reason = "unknown", "observation_unavailable"
	} else if state == "complete" && reason == "bound" {
		if drift := mailBindingChanged(row.versions, current.versions); drift != "" {
			state, reason = "mismatch", drift
		} else if !publicationSource(&current.public, request) {
			state, reason = "mismatch", "publication_binding_scope_mismatch"
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	latest, exists := s.rows[request.Handle]
	if !exists || s.current[key] != request.Handle {
		return publicationFailure(s.now(), "unknown", "publication_binding_unknown")
	}
	// A concurrent failed observation or explicit invalidation wins. No later
	// matching read is allowed to revive that handle.
	if latest.invalidReason != "" {
		return publicationFailure(s.now(), latest.invalidState, latest.invalidReason)
	}
	if state != "complete" || reason != "bound" {
		failed := publicationFailure(s.now(), state, reason)
		latest.invalidState, latest.invalidReason = failed.State, failed.Reason
		s.rows[request.Handle] = latest
		return failed
	}
	return publicationComplete(s.now(), request.Handle, current.public, nil)
}

// Invalidate affects only the exact current service/workspace/source/operation
// scope. A guessed handle or another scope cannot revoke its owner's binding.
func (s *MailPublicationBindingService) Invalidate(scope MailVerificationScope, request application.MailPublicationBindingRequest, handle string) {
	if s == nil || !mailPublicationHandle.MatchString(handle) {
		return
	}
	key, valid := publicationKey(scope, request)
	if !valid {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if row, ok := s.rows[handle]; ok && row.key == key && row.operation == request.OperationID {
		row.invalidState, row.invalidReason = "unknown", "publication_binding_revoked"
		s.rows[handle] = row
	}
}

func publicationFailure(now time.Time, state, reason string) application.MailPublicationBindingResult {
	if state != "mismatch" && state != "unknown" || !application.MailPublicationBindingReason(reason) || reason == "bound" {
		state, reason = "unknown", "observation_unavailable"
	}
	return application.MailPublicationBindingResult{Schema: mailPublicationSchema, State: state, Reason: reason, CheckedAt: now.UTC()}
}

func publicationComplete(now time.Time, handle string, binding application.MailVerificationPublicBinding, verification *application.MailVerificationBindingResult) application.MailPublicationBindingResult {
	// The typed public projection has no Secret values or private hashes. Make
	// an independent copy so a caller cannot mutate a future observation.
	raw, err := json.Marshal(binding)
	if err != nil {
		return publicationFailure(now, "unknown", "observation_unavailable")
	}
	defer clear(raw)
	var cloned application.MailVerificationPublicBinding
	if json.Unmarshal(raw, &cloned) != nil {
		return publicationFailure(now, "unknown", "observation_unavailable")
	}
	expires := now.UTC().Add(mailPublicationObservationLifetime)
	return application.MailPublicationBindingResult{
		Schema: mailPublicationSchema, State: "complete", Reason: "bound", CheckedAt: now.UTC(),
		ExpiresAt: &expires, Handle: handle, Binding: &cloned, Verification: verification,
	}
}
