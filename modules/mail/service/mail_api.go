package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type mailAPIStore interface {
	APICodeGrant(context.Context, string, string, string, string, string) (store.APIGrant, error)
	APIGrantForApplication(context.Context, string, string, string) (store.APIGrant, error)
	APIApplication(context.Context, string) (store.APIApplication, error)
	AuthorizeAPIApplication(context.Context, store.MailboxGrant, string, string, string) (store.APICode, error)
	ExchangeAPICode(context.Context, string, string, string, string, string) (store.APIToken, error)
	IssueAPIToken(context.Context, string, string, string) (store.APIToken, error)
	CheckAPIToken(context.Context, string) (store.APIGrant, error)
	APIGrants(context.Context, string) ([]store.APIGrant, error)
	RevokeAPIGrant(context.Context, string, string) error
}

func mailAPIError(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrMailAPIConflict) {
		loginError(w, 409, "mail-api-conflict")
		return
	}
	if errors.Is(err, store.ErrMailAPIDenied) || errors.Is(err, store.ErrCredentialDenied) || errors.Is(err, store.ErrHandoffDenied) || errors.Is(err, identity.ErrAdmission) {
		loginError(w, 403, "mail-api-denied")
		return
	}
	loginError(w, 503, "mail-api-unavailable")
}
func decodeMailAPI(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 || r.URL.RawQuery != "" || r.URL.ForceQuery {
		loginError(w, 400, "invalid-request")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var extra any
	if dec.Decode(v) != nil || dec.Decode(&extra) != io.EOF {
		loginError(w, 400, "invalid-request")
		return false
	}
	return true
}
func (s *loginHandler) mailAPI(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/mail/v1/subscriptions/") && r.URL.Path != "/api/mail/v1/subscriptions/revoke" && r.URL.Path != "/api/mail/v1/subscriptions/retry" || r.URL.Path == "/api/mail/v1/application/signing-keys" {
		if s.delivery == nil {
			loginError(w, 503, "content-unavailable")
			return
		}
		s.delivery.serve(w, r)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		loginError(w, 400, "invalid-request")
		return
	}
	if r.URL.Path == "/api/mail/v1/discovery" && r.Method == "GET" {
		s.webhookDiscovery(w, r)
		return
	}
	if r.URL.Path == "/api/mail/v1/link-requests" || r.URL.Path == "/api/mail/v1/configuration" || r.URL.Path == "/api/mail/v1/subscriptions" || r.URL.Path == "/api/mail/v1/subscriptions/revoke" || r.URL.Path == "/api/mail/v1/subscriptions/retry" || r.URL.Path == "/api/mail/v1/application/subscriptions" {
		s.webhookAPI(w, r)
		return
	}
	data, ok := s.store.(mailAPIStore)
	if !ok {
		loginError(w, 503, "mail-api-unavailable")
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /api/mail/v1/authorizations":
		s.authorizeMailAPI(w, r, data)
	case "GET /api/mail/v1/grants", "POST /api/mail/v1/grants/revoke":
		if len(r.Header.Values("Authorization")) != 0 || (r.Method == "POST" && (len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != s.origin.String())) {
			loginError(w, 403, "invalid-origin")
			return
		}
		actor, ok := s.currentPerson(w, r)
		if !ok {
			return
		}
		if r.Method == "GET" {
			g, err := data.APIGrants(r.Context(), actor.Anchor)
			if err != nil {
				mailAPIError(w, err)
				return
			}
			reply(w, 200, map[string]any{"grants": g})
			return
		}
		var req struct {
			GrantID string `json:"grant_id"`
		}
		if !decodeMailAPI(w, r, &req) {
			return
		}
		if err := data.RevokeAPIGrant(r.Context(), actor.Anchor, req.GrantID); err != nil {
			mailAPIError(w, err)
			return
		}
		reply(w, 200, map[string]string{"status": "revoked"})
	case "GET /api/mail/v1/grant":
		if len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("Cookie")) != 0 || len(r.Header.Values("Origin")) != 0 || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			loginError(w, 401, "api-token-required")
			return
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		g, err := data.CheckAPIToken(r.Context(), token)
		if err == nil {
			err = s.freshAPIGrant(r.Context(), g)
		}
		if err != nil {
			mailAPIError(w, err)
			return
		}
		g, err = data.CheckAPIToken(r.Context(), token)
		if err != nil {
			mailAPIError(w, err)
			return
		}
		reply(w, 200, g)
	case "POST /api/mail/v1/token":
		s.mailAPIToken(w, r, data)
	default:
		loginError(w, 404, "not-found")
	}
}
func (s *loginHandler) authorizeMailAPI(w http.ResponseWriter, r *http.Request, data mailAPIStore) {
	if s.protocol == nil {
		loginError(w, 503, "mail-api-unavailable")
		return
	}
	if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != s.origin.String() || len(r.Header.Values("Authorization")) != 0 {
		loginError(w, 403, "invalid-origin")
		return
	}
	actor, ok := s.currentPerson(w, r)
	if !ok {
		return
	}
	cookie, _ := uniqueCookie(r, sessionCookie)
	session, err := s.store.Session(r.Context(), cookie)
	if err != nil || !recentMailAuthentication(session.AuthenticatedAt) {
		loginError(w, 403, "recent-authentication-required")
		return
	}
	var req struct {
		ApplicationID   string `json:"application_id"`
		MailboxID       string `json:"mailbox_id"`
		RedirectURI     string `json:"redirect_uri"`
		Challenge       string `json:"code_challenge"`
		ChallengeMethod string `json:"code_challenge_method"`
		Scope           string `json:"scope"`
		Consent         bool   `json:"consent"`
	}
	if !decodeMailAPI(w, r, &req) {
		return
	}
	if !req.Consent || req.Scope != "mailbox.read" || req.ChallengeMethod != "S256" {
		loginError(w, 400, "explicit-consent-required")
		return
	}
	g, err := s.protocol.store.MailboxForSession(r.Context(), cookie, req.MailboxID)
	if err == nil && g.OwnerAnchor != actor.Anchor {
		err = store.ErrMailAPIDenied
	}
	if err == nil {
		g, err = s.freshGrant(r.Context(), g)
	}
	if err != nil {
		mailAPIError(w, err)
		return
	}
	code, err := data.AuthorizeAPIApplication(r.Context(), g, req.ApplicationID, req.RedirectURI, req.Challenge)
	if err != nil {
		mailAPIError(w, err)
		return
	}
	// The app's callback owns state and must compare the returned owner with its
	// initiating local user. Never redirect an app secret through the browser.
	reply(w, 200, map[string]any{"code": code.Code, "expires_at": code.Expires, "owner_anchor": actor.Anchor, "redirect_uri": req.RedirectURI})
}
func (s *loginHandler) mailAPIToken(w http.ResponseWriter, r *http.Request, data mailAPIStore) {
	if s.protocol == nil {
		loginError(w, 503, "mail-api-unavailable")
		return
	}
	if len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("Cookie")) != 0 || len(r.Header.Values("Origin")) != 0 {
		loginError(w, 401, "application-authentication-required")
		return
	}
	app, secret, ok := r.BasicAuth()
	if !ok {
		loginError(w, 401, "application-authentication-required")
		return
	}
	var req struct {
		GrantType   string `json:"grant_type"`
		Code        string `json:"code"`
		RedirectURI string `json:"redirect_uri"`
		Verifier    string `json:"code_verifier"`
		GrantID     string `json:"grant_id"`
	}
	if !decodeMailAPI(w, r, &req) {
		return
	}
	var token store.APIToken
	var err error
	switch req.GrantType {
	case "authorization_code":
		if req.GrantID != "" {
			loginError(w, 400, "invalid-request")
			return
		}
		g, preflight := data.APICodeGrant(r.Context(), app, secret, req.Code, req.RedirectURI, req.Verifier)
		if preflight == nil {
			preflight = s.freshAPIGrant(r.Context(), g)
		}
		if preflight != nil {
			mailAPIError(w, preflight)
			return
		}
		token, err = data.ExchangeAPICode(r.Context(), app, secret, req.Code, req.RedirectURI, req.Verifier)
	case "mailbox_grant":
		if req.Code != "" || req.RedirectURI != "" || req.Verifier != "" {
			loginError(w, 400, "invalid-request")
			return
		}
		g, preflight := data.APIGrantForApplication(r.Context(), app, secret, req.GrantID)
		if preflight == nil {
			preflight = s.freshAPIGrant(r.Context(), g)
		}
		if preflight != nil {
			mailAPIError(w, preflight)
			return
		}
		token, err = data.IssueAPIToken(r.Context(), app, secret, req.GrantID)
	default:
		loginError(w, 400, "unsupported-grant-type")
		return
	}
	if err != nil {
		mailAPIError(w, err)
		return
	}
	if err = s.freshAPIGrant(r.Context(), token.Grant); err != nil {
		mailAPIError(w, err)
		return
	}
	current, err := data.CheckAPIToken(r.Context(), token.AccessToken)
	if err != nil || current.ID != token.Grant.ID {
		if err == nil {
			err = store.ErrMailAPIDenied
		}
		mailAPIError(w, err)
		return
	}
	reply(w, 200, token)
}
func (s *loginHandler) freshAPIGrant(ctx context.Context, g store.APIGrant) error {
	if s.protocol == nil {
		return store.ErrMailAPIDenied
	}
	resource, err := s.protocol.directory.Mailbox(ctx, g.OwnerAnchor, g.MailboxID)
	if errors.Is(err, identity.ErrAdmission) {
		if e := s.store.DenyPerson(ctx, g.OwnerAnchor); e != nil {
			return e
		}
	}
	if err != nil {
		return err
	}
	if resource.ID == g.MailboxID && resource.OwnerAnchor == g.OwnerAnchor && (resource.State == "disabled" || resource.State == "retained") {
		data, ok := s.store.(mailAPIStore)
		if !ok {
			return store.ErrMailAPIDenied
		}
		if err := data.RevokeAPIGrant(ctx, g.OwnerAnchor, g.ID); err != nil {
			return err
		}
		return store.ErrMailAPIDenied
	}
	fingerprint, _, err := store.ProjectionFingerprint(resource)
	if err != nil || resource.State != "active" || resource.ID != g.MailboxID || resource.OwnerAnchor != g.OwnerAnchor {
		return store.ErrMailAPIDenied
	}
	p, err := s.protocol.store.MailboxProjection(ctx, g.MailboxID)
	if err != nil {
		return err
	}
	if !p.Applied || p.Epoch != g.Epoch || p.Fingerprint != fingerprint {
		return store.ErrMailAPIDenied
	}
	return nil
}
func isMailAPIPath(path string) bool {
	return path == "/api/mail" || strings.HasPrefix(path, "/api/mail/")
}
