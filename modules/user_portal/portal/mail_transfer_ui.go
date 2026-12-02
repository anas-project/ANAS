package main

import (
	"html"
	"net/http"
	"strings"
)

func (s *Server) mailTransferPage(w http.ResponseWriter, r *http.Request) {
	if !s.transferEnabled() {
		failure(w, 503, "coordination_unavailable")
		return
	}
	origin, e := s.transferMailOrigin()
	if e != nil {
		failure(w, 503, "coordination_unavailable")
		return
	}
	raw, e := ui.ReadFile("ui/mail-transfer.html")
	if e != nil {
		failure(w, 503, "coordination_unavailable")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	raw = []byte(strings.Replace(string(raw), "__TRANSFER_PEER__", html.EscapeString(origin), 1))
	_, _ = w.Write(raw)
}
