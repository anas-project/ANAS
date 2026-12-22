package auth

import (
	"context"
	"net/http"
)

// SessionLifetime is shared by requests in one authenticated browser session.
// An application with its own login can discard its private cookies on logout,
// expiry or revocation, including when there is no browser on the back channel.
func SessionLifetime(ctx context.Context) (context.Context, bool) {
	v, ok := ctx.Value(identityKey{}).(*session)
	if !ok || ctx.Err() != nil || v.ctx.Err() != nil {
		return nil, false
	}
	return v.ctx, true
}

// EndApplicationSession is for the application's fixed same-origin sign-out
// POST. It cannot end a different session or accept a caller's return URL.
func (s *Server) EndApplicationSession(w http.ResponseWriter, r *http.Request) {
	v, ok := r.Context().Value(identityKey{}).(*session)
	if !ok || r.Method != http.MethodPost || r.Header.Get("Origin") != s.options.Origin || s.getSession(r) != v || v.ctx.Err() != nil {
		deny(w, http.StatusForbidden)
		return
	}
	s.finishLogout(w, r, v, true)
}
