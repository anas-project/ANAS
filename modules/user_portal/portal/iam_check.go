package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

func validCheckNonce(value string) bool {
	if len(value) != 43 {
		return false
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	return err == nil && len(data) == 32 && base64.RawURLEncoding.EncodeToString(data) == value
}

func checkFlowCookie(f Flow) string {
	if f.FrameNonce != "" {
		return flowCookie + "_" + f.FrameNonce
	}
	return flowCookie
}

func (s *Server) iamCheckResult(w http.ResponseWriter, nonce, status string) {
	scriptNonce := randomID()
	message, _ := json.Marshal(map[string]string{"protocol": "anas.iam-check/v1", "nonce": nonce, "status": status})
	origin, _ := json.Marshal(s.config.URL)
	// Only this result document may be framed by the portal itself. Other
	// portal pages keep frame-ancestors 'none'. No tokens cross postMessage.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-"+scriptNonce+"'; frame-ancestors 'self'; base-uri 'none'; form-action 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>Sign-in check</title><script nonce=\"%s\">window.parent.postMessage(%s,%s);</script>", scriptNonce, message, origin)
}

func (s *Server) completeIAMCheck(w http.ResponseWriter, r *http.Request) {
	v, ok := s.session(r)
	if !ok || !s.csrf(r, v) || !silentLoginAllowed(r) {
		failure(w, 403, "csrf_rejected")
		return
	}
	var input struct {
		Nonce string `json:"nonce"`
	}
	if !decode(r, &input) || !validCheckNonce(input.Nonce) {
		failure(w, 400, "invalid_request")
		return
	}
	pending, ok := s.store.pendingIAMCheck(input.Nonce, v.ID)
	if !ok {
		failure(w, 401, "authentication_rejected")
		return
	}
	_, accountErr := s.oidc.account(r.Context(), pending.Authentication)
	person, directoryErr := s.directory.Person(pending.Subject)
	if accountErr != nil || directoryErr != nil || person.Anchor != pending.Subject || person.GUID != pending.DirectoryGUID || !person.canAuthenticate(pending.Authentication) {
		s.store.consumeFlow("check:" + input.Nonce)
		failure(w, 401, "authentication_rejected")
		return
	}
	completed, ok := s.store.completeIAMCheck(input.Nonce, v.ID, pending.ID)
	if !ok {
		failure(w, 401, "authentication_rejected")
		return
	}
	cookie(w, sessionCookie, completed.ID, int(time.Until(completed.Expires).Seconds()))
	respond(w, 200, map[string]any{"authenticated": true, "csrf": completed.CSRF})
}

func (s *Store) pendingIAMCheckLocked(nonce, session string) (Session, bool) {
	f, ok := s.flows["check:"+nonce]
	old, valid := s.sessions[session]
	if !ok || !f.Silent || f.FrameNonce != nonce || f.Session != session || f.Pending == nil || !valid || old.Replaced || !old.Anonymous || !f.Pending.Expires.After(time.Now()) {
		return Session{}, false
	}
	return *f.Pending, true
}

func (s *Store) pendingIAMCheck(nonce, session string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	return s.pendingIAMCheckLocked(nonce, session)
}

func (s *Store) completeIAMCheck(nonce, session, expected string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune()
	pending, ok := s.pendingIAMCheckLocked(nonce, session)
	if !ok || pending.ID != expected {
		return Session{}, false
	}
	if !s.completeLoginLocked(session, pending) {
		return Session{}, false
	}
	return pending, true
}
