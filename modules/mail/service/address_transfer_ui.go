package main

import (
	"html"
	"net/http"
	"strings"
)

func (s *loginHandler) addressTransferPage(w http.ResponseWriter, r *http.Request) {
	if s.transfers == nil {
		loginError(w, 503, "transfer-unavailable")
		return
	}
	if _, _, ok := s.setupAccess(w, r); !ok {
		return
	}
	raw, e := mailUI.ReadFile("ui/address-transfer.html")
	if e != nil {
		loginError(w, 503, "transfer-unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	raw = []byte(strings.Replace(string(raw), "__TRANSFER_PEER__", html.EscapeString(s.portalURL), 1))
	_, _ = w.Write(raw)
}
