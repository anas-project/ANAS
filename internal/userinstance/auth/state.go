// Package auth binds shared OIDC verification to the browser sessions of a
// per-user-instance Module. Each Module runs its own server under its own name.
// Durable revocation boundaries are separate from ephemeral browser sessions:
// restarting always invalidates cookies and never revives an old session.
package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/anas-project/ANAS/internal/userinstance"

	"github.com/anas-project/ANAS/internal/iamoidc"
	"github.com/anas-project/ANAS/internal/securefs"
)

var ErrDenied = errors.New("user instance authentication denied")
var ErrState = errors.New("user instance authentication state unavailable")

// ValidAnchor reports whether value is a permanent directory identity key in
// canonical form. The all-zero key never names a person.
func ValidAnchor(value string) bool {
	return userinstance.ValidAnchor(value)
}

type policy struct {
	Cutoff         time.Time `json:"cutoff"`
	Pending        bool      `json:"pending"`
	ResumeRequired bool      `json:"resume_required"`
}

type state struct {
	Schema         string               `json:"schema"`
	Issuer         string               `json:"issuer"`
	ClientID       string               `json:"client_id"`
	Subjects       map[string]time.Time `json:"subjects"`
	Authorizations map[string]time.Time `json:"authorizations"`
	Enrollment     map[string]bool      `json:"enrollment"`
	Sessions       map[string]time.Time `json:"sessions"`
	Policies       map[string]policy    `json:"policies"`
	Events         map[string]time.Time `json:"events"`
}

// openState takes a lifetime process lock: only one controller may own browser
// and lifecycle admission. It does not overwrite corrupt or missing old state.
func openState(ctx context.Context, dir, schema, issuer, clientID string) (state, *os.File, error) {
	var empty state
	if !filepath.IsAbs(dir) {
		return empty, nil, ErrState
	}
	d, entries, err := securefs.OpenDirectory(dir, "user instance authentication directory")
	if err != nil {
		return empty, nil, ErrState
	}
	defer d.Close()
	if securefs.SyncCreatedDirectoryEntries(entries) != nil {
		return empty, nil, ErrState
	}
	lock, created, err := securefs.OpenNamedFile(filepath.Join(dir, "controller.lock"), "user instance controller lock")
	if err != nil {
		return empty, nil, ErrState
	}
	if err := securefs.Lock(ctx, nil, lock, ErrState); err != nil {
		lock.Close()
		return empty, nil, ErrState
	}
	failed := func() (state, *os.File, error) { securefs.Unlock(lock); lock.Close(); return empty, nil, ErrState }
	path := filepath.Join(dir, "revocations.json")
	f, err := securefs.OpenExistingNamedFile(path, "user instance revocation state")
	if errors.Is(err, os.ErrNotExist) {
		// If the lifetime lock predates us, state loss must not reset cutoffs.
		if !created {
			return failed()
		}
		s := state{Schema: schema, Issuer: issuer, ClientID: clientID, Subjects: map[string]time.Time{}, Authorizations: map[string]time.Time{}, Enrollment: map[string]bool{}, Sessions: map[string]time.Time{}, Policies: map[string]policy{}, Events: map[string]time.Time{}}
		b, _ := json.Marshal(s)
		if securefs.ReplaceFile(dir, "revocations.json", b) != nil {
			return failed()
		}
		return s, lock, nil
	}
	if err != nil {
		return failed()
	}
	raw, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	f.Close()
	var s state
	// This is a canonical local snapshot, not an action-ABI frame (whose
	// 64 KiB wire limit is intentionally smaller). Canonical round-trip also
	// rejects duplicates, unknown/missing fields and ambiguous encodings.
	if err != nil || len(raw) > 4<<20 || json.Unmarshal(raw, &s) != nil || s.Schema != schema || s.Issuer != issuer || s.ClientID != clientID || s.Subjects == nil || s.Authorizations == nil || s.Enrollment == nil || s.Sessions == nil || s.Policies == nil || s.Events == nil {
		return failed()
	}
	canonical, err := json.Marshal(s)
	if err != nil || !bytes.Equal(raw, canonical) {
		return failed()
	}
	for anchor, cutoff := range s.Subjects {
		if !ValidAnchor(anchor) || cutoff.IsZero() {
			return failed()
		}
	}
	for anchor, p := range s.Policies {
		if !ValidAnchor(anchor) || p.Cutoff.IsZero() {
			return failed()
		}
	}
	for anchor, cutoff := range s.Authorizations {
		if !ValidAnchor(anchor) || cutoff.IsZero() {
			return failed()
		}
	}
	for anchor := range s.Enrollment {
		if !ValidAnchor(anchor) {
			return failed()
		}
	}
	return s, lock, nil
}

func (s *Server) persistLocked() error {
	if s.failed || s.lock == nil {
		return ErrState
	}
	b, err := json.Marshal(s.state)
	if err != nil || len(b) > 4<<20 || securefs.VerifyOpenNamedFile(s.lock, filepath.Join(s.options.StateDirectory, "controller.lock"), "user instance controller lock") != nil || securefs.ReplaceFile(s.options.StateDirectory, "revocations.json", b) != nil {
		s.failed = true
		for _, session := range s.sessions {
			session.cancel()
		}
		return ErrState
	}
	// Wake pending work after durable state commits. A full channel coalesces
	// events; the worker reads the authoritative pending map when it wakes.
	for _, p := range s.state.Policies {
		if p.Pending {
			select {
			case s.stopChanges <- struct{}{}:
			default:
			}
			break
		}
	}
	return nil
}
func (s *Server) PendingStopChanges() <-chan struct{} { return s.stopChanges }

func (s *Server) validLocked(a iamoidc.Authentication) bool {
	if s.failed || !a.Expires.After(time.Now()) || !a.AuthenticatedAt.After(s.state.Subjects[a.Anchor]) {
		return false
	}
	if a.SID != "" {
		for _, key := range []string{a.Anchor + "|" + a.SID, "*|" + a.SID} {
			if cutoff, exists := s.state.Sessions[key]; exists && !a.AuthenticatedAt.After(cutoff) {
				return false
			}
		}
	}
	if p, exists := s.state.Policies[a.Anchor]; exists && !a.AuthenticatedAt.After(p.Cutoff) {
		return false
	}
	return true
}

func (s *Server) applyLogout(ctx context.Context, event iamoidc.Logout) error {
	if ctx.Err() != nil {
		return ErrState
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed || event.Issuer != s.options.OIDC.Issuer {
		return ErrState
	}
	now := time.Now()
	for id, expiry := range s.state.Events {
		if expiry.Before(now) {
			delete(s.state.Events, id)
		}
	}
	for id, cutoff := range s.state.Sessions {
		if cutoff.Before(now.Add(-24 * time.Hour)) {
			delete(s.state.Sessions, id)
		}
	}
	if _, duplicate := s.state.Events[event.ID]; duplicate {
		return nil
	}
	s.state.Events[event.ID] = event.IssuedAt.Add(6 * time.Minute)
	if !event.PolicyCutoff.IsZero() {
		p := s.state.Policies[event.Anchor]
		// Ignore older policy events after a later readmission. Timestamp, not
		// a new delivery jti/iat, identifies the policy boundary.
		if event.PolicyCutoff.After(p.Cutoff) {
			stop := !s.state.Authorizations[event.Anchor].After(event.PolicyCutoff)
			s.state.Policies[event.Anchor] = policy{Cutoff: event.PolicyCutoff, Pending: p.Pending || stop, ResumeRequired: p.ResumeRequired || stop}
		}
	} else if event.SID != "" {
		anchor := event.Anchor
		if anchor == "" {
			anchor = "*"
		}
		key := anchor + "|" + event.SID
		if event.IssuedAt.After(s.state.Sessions[key]) {
			s.state.Sessions[key] = event.IssuedAt
		}
	} else if event.IssuedAt.After(s.state.Subjects[event.Anchor]) {
		s.state.Subjects[event.Anchor] = event.IssuedAt
	}
	if err := s.persistLocked(); err != nil {
		return err
	}
	for key, session := range s.sessions {
		if !s.validLocked(session.identity) {
			session.cancel()
			delete(s.sessions, key)
		}
	}
	return nil
}

// PendingStops returns durable policy work, not tasks or browser sessions.
func (s *Server) PendingStops() map[string]time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]time.Time{}
	for anchor, p := range s.state.Policies {
		if p.Pending {
			out[anchor] = p.Cutoff
		}
	}
	return out
}

// ConfirmStopped cannot acknowledge a newer event using an older response.
func (s *Server) ConfirmStopped(anchor string, cutoff time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, exists := s.state.Policies[anchor]
	if !exists || !p.Cutoff.Equal(cutoff) {
		return ErrDenied
	}
	p.Pending = false
	s.state.Policies[anchor] = p
	return s.persistLocked()
}

// ReconcileEnrollment records local administrator disable/removal boundaries
// once, including across controller restarts. Re-enabling never clears the
// stop/resume requirement. This is Module desired-state history, not an AD
// mirror; current directory admission remains the Provider's responsibility.
func (s *Server) ReconcileEnrollment(users map[string]bool) error {
	if users == nil {
		return ErrState
	}
	for anchor := range users {
		if !ValidAnchor(anchor) {
			return ErrState
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return ErrState
	}
	changed := false
	now := time.Now().UTC()
	disable := func(anchor string) {
		p := s.state.Policies[anchor]
		cutoff := now
		if prior := s.state.Authorizations[anchor]; prior.After(cutoff) {
			cutoff = prior
		}
		if p.Cutoff.After(cutoff) {
			cutoff = p.Cutoff
		}
		s.state.Policies[anchor] = policy{Cutoff: cutoff, Pending: true, ResumeRequired: true}
	}
	for anchor, enabled := range users {
		old, known := s.state.Enrollment[anchor]
		if !known || old != enabled {
			if !enabled {
				disable(anchor)
			}
			s.state.Enrollment[anchor] = enabled
			changed = true
		}
	}
	for anchor, old := range s.state.Enrollment {
		if _, exists := users[anchor]; !exists && old {
			disable(anchor)
			s.state.Enrollment[anchor] = false
			changed = true
		}
	}
	if changed {
		if err := s.persistLocked(); err != nil {
			return err
		}
	}
	for key, session := range s.sessions {
		if !users[session.identity.Anchor] || !s.validLocked(session.identity) {
			session.cancel()
			delete(s.sessions, key)
		}
	}
	return nil
}

// AllowUnattended checks only the local policy boundary. Core must separately
// verify current membership and the registered engine before startup.
func (s *Server) AllowUnattended(ctx context.Context, anchor string) error {
	if ctx.Err() != nil || !ValidAnchor(anchor) || !s.options.Enabled(anchor) {
		return ErrDenied
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.state.Policies[anchor]
	if s.failed || s.lock == nil || p.Pending || p.ResumeRequired {
		return ErrDenied
	}
	return nil
}
