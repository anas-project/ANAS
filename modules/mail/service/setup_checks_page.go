package main

import "net/http"

// The checks page shares the setup page's fresh administrator gate. Rendering
// the page cannot create a verification run or perform an observation.
func (s *loginHandler) setupChecksPage(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.setupAccess(w, r); !ok {
		return
	}
	raw, err := mailUI.ReadFile("ui/setup-checks.html")
	if err != nil {
		loginError(w, http.StatusServiceUnavailable, "verification-unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	w.Write(raw)
}
