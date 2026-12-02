package main

import "net/http"

// Serving this page only checks current administrator access. Each operation
// uses the separate inbound API and its current authority, version and gate.
func (s *loginHandler) setupInboundPage(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.setupAccess(w, r); !ok {
		return
	}
	raw, err := mailUI.ReadFile("ui/setup-inbound.html")
	if err != nil {
		loginError(w, http.StatusServiceUnavailable, "verification-unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	w.Write(raw)
}
