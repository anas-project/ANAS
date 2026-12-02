package main

import "net/http"

// The page is a current-administrator view. Every separate API request derives
// its own current authority and never treats rendered actions as a grant.
func (s *loginHandler) setupSourceSwitchPage(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.setupAccess(w, r); !ok {
		return
	}
	raw, err := mailUI.ReadFile("ui/setup-source-switch.html")
	if err != nil {
		loginError(w, http.StatusServiceUnavailable, "source-switch-unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; form-action 'none'; frame-ancestors 'none'; base-uri 'none'")
	w.Write(raw)
}
