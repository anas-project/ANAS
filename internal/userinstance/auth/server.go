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
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/iamoidc"
	"github.com/anas-project/ANAS/internal/securefs"
)

// Sign-in outcomes passed to Pages.Status.
const (
	StatusNotEnabled  = "not_enabled"
	StatusLoginFailed = "login_failed"
	StatusSignedOut   = "signed_out"
)

var modulePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var viewPattern = regexp.MustCompile(`^[a-z]{1,32}$`)

// Pages are the consuming Module's own pages around the shared session. Every
// field is optional; without them the server answers with plain status text.
type Pages struct {
	Policy       ConsolePolicy
	Console      ConsoleAction
	SettingsView string
	// Status renders a sign-in outcome (one of the Status constants).
	Status func(w http.ResponseWriter, r *http.Request, code int, kind string)
	// Public paths are served without a session. They must be static and
	// identity-free.
	Public map[string]http.Handler
	// Session paths are served to any live session, including one that must
	// resume first, so sign-out stays reachable.
	Session map[string]http.Handler
	// Recovery serves /_anas/recovery, /_anas/recovery.js and
	// /_anas/recovery.css, and replaces "/" and view targets while the person
	// must resume. It runs only for GET with a fresh identity.
	Recovery http.Handler
	// Views maps a fixed name to a fixed /_anas/ path that sign-in may return
	// to. No caller-supplied return address is ever accepted.
	Views map[string]string
	// StateHeader, when set, carries "resume_required" on the 403 given to a
	// valid session that must resume first.
	StateHeader string
}

type Options struct {
	// Module fixes the cookie names and the state schema, so two Modules never
	// accept each other's cookies or state files.
	Module                 string
	Origin, StateDirectory string
	Pages                  Pages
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
	view           string
}
type session struct {
	identity iamoidc.Authentication
	csrf     string
	ctx      context.Context
	cancel   context.CancelFunc
}
type identityKey struct{}

type Server struct {
	options                                 Options
	sessionCookie, flowCookie, logoutCookie string
	schema                                  string
	provider                                *iamoidc.OIDC
	mu                                      sync.Mutex
	lock                                    *os.File
	state                                   state
	failed                                  bool
	flows                                   map[string]pendingFlow
	logouts                                 map[string]pendingFlow
	sessions                                map[string]*session
	stopChanges                             chan struct{}
}

func New(ctx context.Context, options Options) (*Server, error) {
	u, err := url.Parse(options.Origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || options.OIDC.Callback != options.Origin+"/oidc/callback" || options.Enabled == nil || !modulePattern.MatchString(options.Module) {
		return nil, ErrState
	}
	if options.Pages.Console != nil && (options.Pages.Views["instance"] != ConsolePath || options.Pages.SettingsView != "" && options.Pages.Views[options.Pages.SettingsView] == "") {
		return nil, ErrState
	}
	for name, target := range options.Pages.Views {
		if !viewPattern.MatchString(name) || !strings.HasPrefix(target, "/_anas/") {
			return nil, ErrState
		}
	}
	schema := "anas." + options.Module + "-auth/v1"
	provider, err := iamoidc.NewOIDC(ctx, options.OIDC, options.HTTPClient)
	if err != nil {
		return nil, ErrState
	}
	state, lock, err := openState(ctx, options.StateDirectory, schema, options.OIDC.Issuer, options.OIDC.ClientID)
	if err != nil {
		return nil, err
	}
	prefix := "__Host-" + options.Module + "-"
	return &Server{options: options, sessionCookie: prefix + "session", flowCookie: prefix + "flow", logoutCookie: prefix + "logout", schema: schema, provider: provider, lock: lock, state: state, flows: map[string]pendingFlow{}, logouts: map[string]pendingFlow{}, sessions: map[string]*session{}, stopChanges: make(chan struct{}, 1)}, nil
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
	s.flows[f.State] = pendingFlow{flow: f, binding: digest(binding), reauthenticate: reauthenticate, view: s.view(r.URL.Query().Get("view"))}
	s.mu.Unlock()
	cookie(w, s.flowCookie, binding, f.Expires)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) callback(w http.ResponseWriter, r *http.Request) {
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(values["state"]) != 1 || len(values["code"]) != 1 || len(values["error"]) != 0 {
		s.status(w, r, 401, StatusLoginFailed)
		return
	}
	binding, err := r.Cookie(s.flowCookie)
	if err != nil {
		s.status(w, r, 401, StatusLoginFailed)
		return
	}
	s.mu.Lock()
	f, exists := s.flows[values.Get("state")]
	delete(s.flows, values.Get("state"))
	s.mu.Unlock()
	clearCookie(w, s.flowCookie)
	if !exists || len(binding.Value) != 43 || subtle.ConstantTimeCompare([]byte(digest(binding.Value)), []byte(f.binding)) != 1 {
		s.status(w, r, 401, StatusLoginFailed)
		return
	}
	a, err := s.provider.Exchange(r.Context(), f.flow, values.Get("code"))
	if err != nil {
		s.status(w, r, 401, StatusLoginFailed)
		return
	}
	if !s.options.Enabled(a.Anchor) {
		// Verified identity without a provisioned service: explain instead of
		// a bare 403; nothing about other users or the configuration is shown.
		s.status(w, r, 403, StatusNotEnabled)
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
			if f.view != "" {
				target += "&view=" + f.view
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}
		s.status(w, r, 403, StatusLoginFailed)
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
	cookie(w, s.sessionCookie, raw, a.Expires)
	target := "/"
	if f.view != "" {
		target = s.options.Pages.Views[f.view]
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (s *Server) getSession(r *http.Request) *session {
	c, err := r.Cookie(s.sessionCookie)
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
	s.finishLogout(w, r, v, false)
}

func (s *Server) finishLogout(w http.ResponseWriter, r *http.Request, v *session, redirect bool) {
	c, _ := r.Cookie(s.sessionCookie)
	s.mu.Lock()
	delete(s.sessions, digest(c.Value))
	v.cancel()
	s.mu.Unlock()
	clearCookie(w, s.sessionCookie)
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
	cookie(w, s.logoutCookie, binding, f.Expires)
	// Local session is already gone. This response exposes only a standard
	// provider logout URL, never an ID/access token or backend credential.
	if redirect {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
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
		binding, err := r.Cookie(s.logoutCookie)
		if err != nil {
			deny(w, 400)
			return
		}
		s.mu.Lock()
		f, exists := s.logouts[values.Get("state")]
		delete(s.logouts, values.Get("state"))
		s.mu.Unlock()
		clearCookie(w, s.logoutCookie)
		if !exists || f.flow.Expires.Before(time.Now()) || subtle.ConstantTimeCompare([]byte(digest(binding.Value)), []byte(f.binding)) != 1 {
			deny(w, 400)
			return
		}
		s.status(w, r, 200, StatusSignedOut)
		return
	}
	// Public, static and identity-free: status pages without a session
	// (signed out, not enabled) must still render styled.
	if h := s.options.Pages.Public[r.URL.Path]; h != nil {
		h.ServeHTTP(w, r)
		return
	}
	v := s.getSession(r)
	if v == nil {
		if name := s.viewAt(r.URL.Path); name != "" && r.Method == http.MethodGet {
			http.Redirect(w, r, "/oidc/login?view="+name, http.StatusSeeOther)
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
	if h := s.options.Pages.Session[r.URL.Path]; h != nil {
		h.ServeHTTP(w, r.WithContext(ctx))
		return
	}
	if s.options.Pages.Recovery != nil && (r.URL.Path == "/_anas/recovery" || r.URL.Path == "/_anas/recovery.js" || r.URL.Path == "/_anas/recovery.css" ||
		((r.URL.Path == "/" || s.viewAt(r.URL.Path) != "") && r.Method == http.MethodGet && s.recoveryRequired(v))) {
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
			if s.options.Pages.StateHeader != "" {
				w.Header().Set(s.options.Pages.StateHeader, "resume_required")
			}
		}
		deny(w, 403)
		return
	}
	if r.URL.Path == ConsolePath && s.options.Pages.Console != nil {
		s.console(w, r.WithContext(ctx), v)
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

func (s *Server) status(w http.ResponseWriter, r *http.Request, code int, kind string) {
	if s.options.Pages.Status == nil {
		deny(w, code)
		return
	}
	s.options.Pages.Status(w, r, code, kind)
}

// view accepts only a declared view name; anything else is the default page.
func (s *Server) view(name string) string {
	if _, ok := s.options.Pages.Views[name]; ok {
		return name
	}
	return ""
}

func (s *Server) viewAt(path string) string {
	for name, target := range s.options.Pages.Views {
		if target == path {
			return name
		}
	}
	return ""
}

func (s *Server) recoveryRequired(v *session) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.state.Policies[v.identity.Anchor]
	return p.ResumeRequired || p.Pending
}

// recovery never acquires a backend: the page only reports and confirms the
// caller's own authorization state.
func (s *Server) recovery(w http.ResponseWriter, r *http.Request, v *session) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		deny(w, http.StatusMethodNotAllowed)
		return
	}
	if s.CheckFresh(r.Context(), v.identity.Anchor) != nil {
		deny(w, http.StatusUnauthorized)
		return
	}
	s.options.Pages.Recovery.ServeHTTP(w, r)
}
