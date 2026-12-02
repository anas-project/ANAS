package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/iamoidc"
	"github.com/anas-project/ANAS/internal/securefs"
)

const sessionCookie = "__Host-gopeed-session"
const flowCookie = "__Host-gopeed-flow"
const logoutCookie = "__Host-gopeed-logout"

type Options struct {
	Origin, StateDirectory string
	OIDC                   iamoidc.OIDCConfig
	HTTPClient             *http.Client
	Enabled                func(string) bool
	Next                   http.Handler
	// Resume runs only after a fresh login and explicit same-origin user POST.
	// It must reconcile/clear the lifecycle latch without starting work itself.
	Resume func(context.Context, string) error
}

type pendingFlow struct {
	flow           iamoidc.Flow
	binding        string
	reauthenticate bool
	seedingView    bool
}
type session struct {
	identity iamoidc.Authentication
	csrf     string
	ctx      context.Context
	cancel   context.CancelFunc
}
type identityKey struct{}

type Server struct {
	options     Options
	provider    *iamoidc.OIDC
	mu          sync.Mutex
	lock        *os.File
	state       state
	failed      bool
	flows       map[string]pendingFlow
	logouts     map[string]pendingFlow
	sessions    map[string]*session
	stopChanges chan struct{}
}

func New(ctx context.Context, options Options) (*Server, error) {
	u, err := url.Parse(options.Origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || options.OIDC.Callback != options.Origin+"/oidc/callback" || options.Enabled == nil {
		return nil, ErrState
	}
	provider, err := iamoidc.NewOIDC(ctx, options.OIDC, options.HTTPClient)
	if err != nil {
		return nil, ErrState
	}
	state, lock, err := openState(ctx, options.StateDirectory, options.OIDC.Issuer, options.OIDC.ClientID)
	if err != nil {
		return nil, err
	}
	return &Server{options: options, provider: provider, lock: lock, state: state, flows: map[string]pendingFlow{}, logouts: map[string]pendingFlow{}, sessions: map[string]*session{}, stopChanges: make(chan struct{}, 1)}, nil
}

func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failed = true
	for _, session := range s.sessions {
		session.cancel()
	}
	if s.lock == nil {
		return nil
	}
	err := securefs.Unlock(s.lock)
	closeErr := s.lock.Close()
	s.lock = nil
	if err != nil {
		return err
	}
	return closeErr
}

func (s *Server) Healthy() bool { s.mu.Lock(); defer s.mu.Unlock(); return !s.failed && s.lock != nil }

func random() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}
func digest(raw string) string {
	b := sha256.Sum256([]byte(raw))
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func cookie(w http.ResponseWriter, name, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, Expires: expires, MaxAge: int(time.Until(expires).Seconds())})
}
func clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
}
func deny(w http.ResponseWriter, status int) { http.Error(w, http.StatusText(status), status) }

func Current(ctx context.Context) (iamoidc.Authentication, bool) {
	v, ok := ctx.Value(identityKey{}).(*session)
	if !ok || v.ctx.Err() != nil {
		return iamoidc.Authentication{}, false
	}
	return v.identity, true
}

// ValidCSRF consumes only this server's live session, never a caller-selected
// identity or token persisted by a downstream handler. Same-origin checks
// remain mandatory at the action boundary as well.
func ValidCSRF(ctx context.Context, token string) bool {
	v, ok := ctx.Value(identityKey{}).(*session)
	return ok && v.ctx.Err() == nil && len(token) == 43 && subtle.ConstantTimeCompare([]byte(token), []byte(v.csrf)) == 1
}

// Check consumes only the request context established by this server. An
// anchor supplied by a header, query or another user's session is never enough.
func (s *Server) Check(ctx context.Context, anchor string) error {
	if err := s.CheckFresh(ctx, anchor); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Policies[anchor].ResumeRequired {
		return ErrDenied
	}
	return nil
}

func (s *Server) CheckFresh(ctx context.Context, anchor string) error {
	a, ok := Current(ctx)
	if !ok || a.Anchor != anchor || !s.options.Enabled(anchor) {
		return ErrDenied
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.validLocked(a) {
		return ErrDenied
	}
	return nil
}

func (s *Server) pruneLocked() {
	now := time.Now()
	for state, f := range s.flows {
		if f.flow.Expires.Before(now) {
			delete(s.flows, state)
		}
	}
	for state, f := range s.logouts {
		if f.flow.Expires.Before(now) {
			delete(s.logouts, state)
		}
	}
	for key, session := range s.sessions {
		if !s.validLocked(session.identity) {
			session.cancel()
			delete(s.sessions, key)
		}
	}
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	f, err := iamoidc.NewFlow()
	if err != nil {
		deny(w, 503)
		return
	}
	binding, err := random()
	if err != nil {
		deny(w, 503)
		return
	}
	target, err := s.provider.AuthorizationURL(f)
	reauthenticate := r.URL.Query().Get("reauth") == "1"
	if reauthenticate {
		target, err = s.provider.ReauthenticationURL(f)
	}
	if err != nil {
		deny(w, 503)
		return
	}
	s.mu.Lock()
	s.pruneLocked()
	if s.failed || len(s.flows) >= 1024 {
		s.mu.Unlock()
		deny(w, 503)
		return
	}
	s.flows[f.State] = pendingFlow{flow: f, binding: digest(binding), reauthenticate: reauthenticate, seedingView: r.URL.Query().Get("view") == "seeding"}
	s.mu.Unlock()
	cookie(w, flowCookie, binding, f.Expires)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(values["state"]) != 1 || len(values["code"]) != 1 || len(values["error"]) != 0 {
		WriteStatus(w, r, 401, StatusLoginFailed)
		return
	}
	binding, err := r.Cookie(flowCookie)
	if err != nil {
		WriteStatus(w, r, 401, StatusLoginFailed)
		return
	}
	s.mu.Lock()
	f, exists := s.flows[values.Get("state")]
	delete(s.flows, values.Get("state"))
	s.mu.Unlock()
	clearCookie(w, flowCookie)
	if !exists || len(binding.Value) != 43 || subtle.ConstantTimeCompare([]byte(digest(binding.Value)), []byte(f.binding)) != 1 {
		WriteStatus(w, r, 401, StatusLoginFailed)
		return
	}
	a, err := s.provider.Exchange(r.Context(), f.flow, values.Get("code"))
	if err != nil {
		WriteStatus(w, r, 401, StatusLoginFailed)
		return
	}
	if !s.options.Enabled(a.Anchor) {
		// Verified identity without a provisioned service: explain instead of
		// a bare 403; nothing about other users or the configuration is shown.
		WriteStatus(w, r, 403, StatusNotEnabled)
		return
	}
	raw, err := random()
	if err != nil {
		deny(w, 503)
		return
	}
	csrf, err := random()
	if err != nil {
		deny(w, 503)
		return
	}
	// Browser sessions cannot outlive the signed token or the maximum local
	// lifetime; rotation requires another standard OIDC authorization.
	if maximum := time.Now().Add(8 * time.Hour); a.Expires.After(maximum) {
		a.Expires = maximum
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	if !s.validLocked(a) {
		if !s.failed && !f.reauthenticate {
			target := "/oidc/login?reauth=1"
			if f.seedingView {
				target += "&view=seeding"
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}
		WriteStatus(w, r, 403, StatusLoginFailed)
		return
	}
	if len(s.sessions) >= 10000 {
		deny(w, 503)
		return
	}
	if a.AuthenticatedAt.After(s.state.Authorizations[a.Anchor]) {
		s.state.Authorizations[a.Anchor] = a.AuthenticatedAt
		if s.persistLocked() != nil {
			deny(w, 503)
			return
		}
	}
	ctx, cancel := context.WithDeadline(context.Background(), a.Expires)
	s.sessions[digest(raw)] = &session{a, csrf, ctx, cancel}
	cookie(w, sessionCookie, raw, a.Expires)
	target := "/"
	if f.seedingView {
		target = "/_anas/seeding"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) getSession(r *http.Request) *session {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(c.Value) != 43 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
	v := s.sessions[digest(c.Value)]
	if v == nil || !s.options.Enabled(v.identity.Anchor) {
		return nil
	}
	return v
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, v *session) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(v.csrf)) != 1 {
		deny(w, 403)
		return
	}
	c, _ := r.Cookie(sessionCookie)
	s.mu.Lock()
	delete(s.sessions, digest(c.Value))
	v.cancel()
	s.mu.Unlock()
	clearCookie(w, sessionCookie)
	f, err := iamoidc.NewFlow()
	if err != nil {
		deny(w, 503)
		return
	}
	target, err := s.provider.LogoutURL(f.State, s.options.Origin+"/oidc/logout-callback")
	if err != nil {
		deny(w, 503)
		return
	}
	binding, err := random()
	if err != nil {
		deny(w, 503)
		return
	}
	s.mu.Lock()
	s.pruneLocked()
	if s.failed || len(s.logouts) >= 1024 {
		s.mu.Unlock()
		deny(w, 503)
		return
	}
	s.logouts[f.State] = pendingFlow{flow: f, binding: digest(binding)}
	s.mu.Unlock()
	cookie(w, logoutCookie, binding, f.Expires)
	// Local session is already gone. This response exposes only a standard
	// provider logout URL, never an ID/access token or backend credential.
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"logout_url": target})
}

func (s *Server) backchannel(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" || r.ParseForm() != nil || len(r.PostForm) != 1 || len(r.PostForm["logout_token"]) != 1 {
		deny(w, 400)
		return
	}
	event, err := s.provider.VerifyLogout(r.Context(), r.PostForm.Get("logout_token"))
	if err != nil {
		deny(w, 400)
		return
	}
	if err := s.applyLogout(r.Context(), event); err != nil {
		deny(w, 503)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Host != strings.TrimPrefix(s.options.Origin, "https://") {
		deny(w, 400)
		return
	}
	switch r.URL.Path {
	case "/oidc/login":
		if r.Method != http.MethodGet {
			deny(w, 405)
			return
		}
		s.login(w, r)
		return
	case "/oidc/callback":
		if r.Method != http.MethodGet {
			deny(w, 405)
			return
		}
		s.callback(w, r)
		return
	case "/oidc/backchannel-logout":
		if r.Method != http.MethodPost || r.URL.RawQuery != "" {
			deny(w, 405)
			return
		}
		s.backchannel(w, r)
		return
	case "/oidc/logout-callback":
		if r.Method != http.MethodGet {
			deny(w, 405)
			return
		}
		values, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(values["state"]) != 1 {
			deny(w, 400)
			return
		}
		binding, err := r.Cookie(logoutCookie)
		if err != nil {
			deny(w, 400)
			return
		}
		s.mu.Lock()
		f, exists := s.logouts[values.Get("state")]
		delete(s.logouts, values.Get("state"))
		s.mu.Unlock()
		clearCookie(w, logoutCookie)
		if !exists || f.flow.Expires.Before(time.Now()) || subtle.ConstantTimeCompare([]byte(digest(binding.Value)), []byte(f.binding)) != 1 {
			deny(w, 400)
			return
		}
		WriteStatus(w, r, 200, StatusSignedOut)
		return
	case "/_anas/status.css":
		// Public, static and identity-free: status pages without a session
		// (signed out, not enabled) must still render styled.
		if r.Method != http.MethodGet {
			deny(w, 405)
			return
		}
		body, err := recoveryAssets.ReadFile("recovery.css")
		if err != nil {
			deny(w, 503)
			return
		}
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(body)
		return
	}
	v := s.getSession(r)
	if v == nil {
		if r.Method == http.MethodGet && r.URL.Path == "/_anas/seeding" {
			http.Redirect(w, r, "/oidc/login?view=seeding", http.StatusSeeOther)
			return
		}
		// Any top-level page load, including a reload after the session ended,
		// goes through ANAS sign-in. Subresource/API calls keep a plain 401 that
		// the injected shell turns into the same navigation.
		if r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/_anas/recovery" || r.Header.Get("Sec-Fetch-Mode") == "navigate") {
			http.Redirect(w, r, "/oidc/login", http.StatusSeeOther)
			return
		}
		deny(w, 401)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" && r.Header.Get("Origin") != s.options.Origin {
		deny(w, 403)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(v.ctx, cancel)
	defer stop()
	ctx = context.WithValue(ctx, identityKey{}, v)
	if r.URL.Path == "/_anas/shell.js" || r.URL.Path == "/_anas/status.js" {
		s.shell(w, r)
		return
	}
	if r.URL.Path == "/_anas/recovery" || r.URL.Path == "/_anas/recovery.js" || r.URL.Path == "/_anas/recovery.css" ||
		((r.URL.Path == "/" || r.URL.Path == "/_anas/seeding") && r.Method == http.MethodGet && s.recoveryRequired(v)) {
		s.recovery(w, r.WithContext(ctx), v)
		return
	}
	if r.URL.Path == "/oidc/logout" {
		if r.Method != "POST" {
			deny(w, 405)
			return
		}
		s.logout(w, r, v)
		return
	}
	if r.URL.Path == "/_anas/session" {
		if r.Method != "GET" {
			deny(w, 405)
			return
		}
		s.mu.Lock()
		p := s.state.Policies[v.identity.Anchor]
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"csrf_token": v.csrf, "resume_required": p.ResumeRequired, "stop_pending": p.Pending})
		return
	}
	if r.URL.Path == "/_anas/resume" {
		s.resume(w, r.WithContext(ctx), v)
		return
	}
	if s.Check(ctx, v.identity.Anchor) != nil {
		if s.CheckFresh(ctx, v.identity.Anchor) == nil {
			// Only the caller's own state: lets the open official UI move to
			// the recovery page instead of failing every request silently.
			w.Header().Set("X-ANAS-Download-State", "resume_required")
		}
		deny(w, 403)
		return
	}
	if s.options.Next == nil {
		deny(w, 503)
		return
	}
	s.options.Next.ServeHTTP(w, r.WithContext(ctx))
}

func (s *Server) resume(w http.ResponseWriter, r *http.Request, v *session) {
	if r.Method != "POST" {
		deny(w, 405)
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(v.csrf)) != 1 || s.options.Resume == nil {
		deny(w, 403)
		return
	}
	s.mu.Lock()
	p := s.state.Policies[v.identity.Anchor]
	valid := s.validLocked(v.identity) && !p.Pending
	s.mu.Unlock()
	if !valid {
		deny(w, 409)
		return
	}
	if s.options.Resume(r.Context(), v.identity.Anchor) != nil {
		deny(w, 409)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current := s.state.Policies[v.identity.Anchor]
	if !current.Cutoff.Equal(p.Cutoff) || current.Pending || !s.validLocked(v.identity) {
		deny(w, 409)
		return
	}
	current.ResumeRequired = false
	s.state.Policies[v.identity.Anchor] = current
	if s.persistLocked() != nil {
		deny(w, 503)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
