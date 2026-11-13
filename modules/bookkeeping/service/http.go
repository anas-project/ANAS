package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

type repository interface {
	BeginFlow(context.Context) (ledger.Flow, error)
	ConsumeFlow(context.Context, string, string) (ledger.Flow, error)
	CreateSession(context.Context, ledger.Authentication) (string, ledger.Session, error)
	CurrentSession(context.Context, string) (ledger.Session, error)
	RevokeSession(context.Context, string) error
	ApplyLogout(context.Context, ledger.Logout) error
	List(context.Context, string, int) ([]ledger.Transaction, error)
	Get(context.Context, string, string) (ledger.Transaction, error)
	Material(context.Context, string, string) (ledger.Material, error)
	Ping(context.Context) error
	SaveOriginal(context.Context, string, ledger.Material, []byte, int64) (ledger.OriginalInfo, error)
	Originals(context.Context, string, int) ([]ledger.OriginalInfo, error)
	OriginalInfo(context.Context, string, string) (ledger.OriginalInfo, error)
	Original(context.Context, string, string) (ledger.Material, []byte, error)
	DeleteOriginal(context.Context, string, string) error
}
type identityProvider interface {
	AuthorizationURL(ledger.Flow) string
	Exchange(context.Context, ledger.Flow, string) (ledger.Authentication, error)
	LogoutURL(string) string
	VerifyLogout(context.Context, string) (ledger.Logout, error)
}
type handler struct {
	config     Config
	host       string
	store      repository
	iam        identityProvider
	mailClient *http.Client
}

func newHandler(c Config, s repository, iam identityProvider) http.Handler {
	u, _ := url.Parse(c.URL)
	client, _ := identityClient(c)
	return &handler{config: c, host: u.Host, store: s, iam: iam, mailClient: client}
}

const sessionCookie = "__Host-bookkeeping"
const flowCookie = "__Host-bookkeeping-flow"
const logoutCookie = "__Host-bookkeeping-logout"

func cookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func readCookie(r *http.Request, name string) string {
	all := r.CookiesNamed(name)
	if len(all) != 1 {
		return ""
	}
	return all[0].Value
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, err error) {
	status, code := 503, "unavailable"
	switch {
	case errors.Is(err, ledger.ErrUnauthorized):
		status, code = 401, "authentication-required"
	case errors.Is(err, ledger.ErrNotFound):
		status, code = 404, "not-found"
	case errors.Is(err, ledger.ErrInvalid):
		status, code = 400, "invalid-request"
	case errors.Is(err, ledger.ErrConflict):
		status, code = 409, "version-conflict"
	case errors.Is(err, ledger.ErrInUse):
		status, code = 409, "original-in-use"
	case errors.Is(err, ledger.ErrTooLarge):
		status, code = 413, "original-too-large"
	}
	reply(w, status, map[string]string{"error": code})
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", h.contentSecurityPolicy())
	if !strings.EqualFold(r.Host, h.host) {
		fail(w, ledger.ErrInvalid)
		return
	}
	timeout := 15 * time.Second
	if r.Method == "POST" && (r.URL.Path == "/api/materials" || r.URL.Path == "/materials/upload") {
		timeout = 2 * time.Minute
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(timeout))
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout))
	}
	ctx, cancel := context.WithCancel(r.Context())
	if !(r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/mail/received/") && strings.HasSuffix(r.URL.Path, "/raw")) {
		cancel()
		ctx, cancel = context.WithTimeout(r.Context(), timeout)
	}
	defer cancel()
	r = r.WithContext(ctx)
	switch r.Method + " " + r.URL.Path {
	case "GET /assets/bookkeeping.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write([]byte(materialCSS))
		return
	case "POST /api/mail/webhook":
		h.receiveMail(w, r)
		return
	case "GET /health":
		if err := h.store.Ping(ctx); err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, map[string]string{"status": "ready"})
		return
	case "GET /login":
		f, err := h.store.BeginFlow(ctx)
		if err != nil {
			fail(w, err)
			return
		}
		cookie(w, flowCookie, f.Browser, 300)
		http.Redirect(w, r, h.iam.AuthorizationURL(f), http.StatusSeeOther)
		return
	case "GET /oidc/callback":
		h.callback(w, r)
		return
	case "GET /oidc/logout-callback":
		state := readCookie(r, logoutCookie)
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(query["state"]) != 1 || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(query.Get("state"))) != 1 {
			fail(w, ledger.ErrInvalid)
			return
		}
		cookie(w, logoutCookie, "", -1)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	case "POST /oidc/backchannel-logout":
		if r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
			fail(w, ledger.ErrInvalid)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 32768)
		if r.ParseForm() != nil || len(r.PostForm["logout_token"]) != 1 {
			fail(w, ledger.ErrInvalid)
			return
		}
		l, err := h.iam.VerifyLogout(ctx, r.PostForm.Get("logout_token"))
		if err == nil {
			err = h.store.ApplyLogout(ctx, l)
		}
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, map[string]bool{"revoked": true})
		return
	}
	if r.Method == "GET" && r.URL.Path == "/settings/mail" && r.URL.RawQuery == "" && readCookie(r, sessionCookie) == "" {
		cookie(w, "__Host-bookkeeping-return", "mail", 300)
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	token := readCookie(r, sessionCookie)
	if r.Method == "GET" && r.URL.Path == "/" && token == "" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>记账</title><h1>个人记账</h1><p><a href="/login">使用 IAM 登录</a></p></html>`))
		return
	}
	s, err := h.store.CurrentSession(ctx, token)
	if err != nil {
		fail(w, err)
		return
	}
	if s.Issuer != h.config.Issuer {
		fail(w, ledger.ErrUnauthorized)
		return
	}
	if h.receivedMailRoutes(w, r, s, token) {
		return
	}
	if h.mailRoutes(w, r, s, token) {
		return
	}
	if h.materialRoutes(w, r, s, token) {
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /":
		items, err := h.store.List(ctx, s.LedgerID, 100)
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = home.Execute(w, struct {
			Items []ledger.Transaction
			CSRF  string
		}{items, ledger.CSRF(token)})
		return
	case "GET /api/me":
		reply(w, 200, map[string]any{"session": s, "csrf": ledger.CSRF(token)})
		return
	case "GET /api/categories":
		reply(w, 200, ledger.InitialCategories())
		return
	case "GET /api/transactions":
		items, err := h.store.List(ctx, s.LedgerID, 100)
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, items)
		return
	case "POST /logout":
		if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != h.config.URL {
			fail(w, ledger.ErrInvalid)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil || len(r.PostForm["csrf"]) != 1 || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(ledger.CSRF(token))) != 1 {
			fail(w, ledger.ErrInvalid)
			return
		}
		if err := h.store.RevokeSession(ctx, token); err != nil {
			fail(w, err)
			return
		}
		cookie(w, sessionCookie, "", -1)
		state := ledger.Secret()
		target := h.iam.LogoutURL(state)
		if target == "" {
			target = "/"
		} else {
			cookie(w, logoutCookie, state, 300)
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/transactions/") {
		t, err := h.store.Get(ctx, s.LedgerID, strings.TrimPrefix(r.URL.Path, "/api/transactions/"))
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, t)
		return
	}
	if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/materials/") {
		m, err := h.store.Material(ctx, s.LedgerID, strings.TrimPrefix(r.URL.Path, "/api/materials/"))
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, m)
		return
	}
	fail(w, ledger.ErrNotFound)
}
func (h *handler) contentSecurityPolicy() string {
	actions := "'self'"
	endpoints := []string{h.config.Issuer}
	if h.config.MailAccess != nil {
		endpoints = append(endpoints, h.config.MailAccess.BaseURL)
	}
	for _, endpoint := range endpoints {
		u, ok := secureURL(endpoint)
		if ok && !strings.ContainsAny(u.Host, " \t;'\"\\*") {
			// Form redirects need both the fixed Mail configuration origin and
			// its verified IAM origin. Paths/query parameters never become CSP.
			actions += " " + u.Scheme + "://" + u.Host
		}
	}
	return "default-src 'none'; style-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action " + actions
}
func (h *handler) callback(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["state"]) != 1 || len(q["code"]) != 1 || q.Get("error") != "" || q.Get("code") == "" {
		fail(w, ledger.ErrInvalid)
		return
	}
	f, err := h.store.ConsumeFlow(r.Context(), q.Get("state"), readCookie(r, flowCookie))
	if err != nil {
		fail(w, err)
		return
	}
	cookie(w, flowCookie, "", -1)
	a, err := h.iam.Exchange(r.Context(), f, q.Get("code"))
	if err != nil {
		fail(w, err)
		return
	}
	if a.Issuer != h.config.Issuer {
		fail(w, ledger.ErrUnauthorized)
		return
	}
	token, s, err := h.store.CreateSession(r.Context(), a)
	if err != nil {
		fail(w, err)
		return
	}
	cookie(w, sessionCookie, token, int(time.Until(s.Expires).Seconds()))
	target := "/"
	if readCookie(r, "__Host-bookkeeping-return") == "mail" {
		target = "/settings/mail"
	}
	cookie(w, "__Host-bookkeeping-return", "", -1)
	http.Redirect(w, r, target, http.StatusSeeOther)
}

var home = template.Must(template.New("home").Parse(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/assets/bookkeeping.css"><title>记账</title><main><h1>个人账目</h1><p><a href="/materials">原件与上传</a> · <a href="/settings/mail">邮件配置</a></p><ul>{{range .Items}}<li>{{.Description}}</li>{{else}}<li>暂无账目</li>{{end}}</ul><form method="post" action="/logout"><input type="hidden" name="csrf" value="{{.CSRF}}"><button>退出登录</button></form></main></html>`))
