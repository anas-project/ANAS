package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
	"github.com/coreos/go-oidc/v3/oidc"
)

type OIDC struct {
	config                       Config
	client                       *http.Client
	authorize, token, endSession string
	verifier, logoutVerifier     *oidc.IDTokenVerifier
}

var anchorPattern = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

func subjectValid(s string, anas bool) bool {
	return s != "" && len(s) <= 256 && !strings.ContainsAny(s, "\x00\r\n") && (!anas || anchorPattern.MatchString(s))
}

func newOIDC(ctx context.Context, c Config, client *http.Client) (*OIDC, error) {
	if c.validate() != nil || client == nil {
		return nil, errConfig
	}
	copy := *client
	copy.Timeout = 10 * time.Second
	copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, &copy), c.Issuer)
	if err != nil {
		return nil, ledger.ErrUnauthorized
	}
	var d struct {
		Authorization string `json:"authorization_endpoint"`
		Token         string `json:"token_endpoint"`
		JWKS          string `json:"jwks_uri"`
		Logout        string `json:"end_session_endpoint"`
	}
	if p.Claims(&d) != nil {
		return nil, ledger.ErrUnauthorized
	}
	issuer, _ := url.Parse(c.Issuer)
	for _, raw := range []string{d.Authorization, d.Token, d.JWKS} {
		u, ok := secureURL(raw)
		if !ok || u.Host != issuer.Host {
			return nil, ledger.ErrUnauthorized
		}
	}
	if d.Logout != "" {
		u, ok := secureURL(d.Logout)
		if !ok || u.Host != issuer.Host {
			return nil, ledger.ErrUnauthorized
		}
	}
	return &OIDC{config: c, client: &copy, authorize: d.Authorization, token: d.Token, endSession: d.Logout, verifier: p.Verifier(&oidc.Config{ClientID: c.ClientID, SupportedSigningAlgs: []string{"RS256"}}), logoutVerifier: p.Verifier(&oidc.Config{ClientID: c.ClientID, SupportedSigningAlgs: []string{"RS256"}, SkipExpiryCheck: true})}, nil
}
func (o *OIDC) AuthorizationURL(f ledger.Flow) string {
	sum := sha256.Sum256([]byte(f.Verifier))
	u, _ := url.Parse(o.authorize)
	u.RawQuery = url.Values{"client_id": {o.config.ClientID}, "redirect_uri": {o.config.URL + "/oidc/callback"}, "response_type": {"code"}, "scope": {"openid"}, "state": {f.State}, "nonce": {f.Nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}}.Encode()
	return u.String()
}
func (o *OIDC) Exchange(ctx context.Context, f ledger.Flow, code string) (ledger.Authentication, error) {
	var out ledger.Authentication
	if !f.Expires.After(time.Now()) || code == "" || len(code) > 4096 || strings.ContainsAny(code, "\x00\r\n") {
		return out, ledger.ErrUnauthorized
	}
	form := url.Values{"client_id": {o.config.ClientID}, "grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {o.config.URL + "/oidc/callback"}, "code_verifier": {f.Verifier}}
	if o.config.TokenAuthMethod == "client_secret_post" {
		form.Set("client_secret", o.config.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", o.token, strings.NewReader(form.Encode()))
	if err != nil {
		return out, ledger.ErrUnauthorized
	}
	if o.config.TokenAuthMethod == "client_secret_basic" {
		req.SetBasicAuth(url.QueryEscape(o.config.ClientID), url.QueryEscape(o.config.ClientSecret))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := o.client.Do(req)
	if err != nil {
		return out, ledger.ErrUnauthorized
	}
	defer resp.Body.Close()
	var reply struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}
	d := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 || d.Decode(&reply) != nil || reply.IDToken == "" {
		return out, ledger.ErrUnauthorized
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return out, ledger.ErrUnauthorized
	}
	token, err := o.verifier.Verify(oidc.ClientContext(ctx, o.client), reply.IDToken)
	if err != nil || token.Nonce != f.Nonce || !subjectValid(token.Subject, o.config.ANAS) {
		return out, ledger.ErrUnauthorized
	}
	if token.AccessTokenHash != "" && token.VerifyAccessToken(reply.AccessToken) != nil {
		return out, ledger.ErrUnauthorized
	}
	var claims struct {
		AZP string `json:"azp"`
		SID string `json:"sid"`
	}
	if token.Claims(&claims) != nil || (len(token.Audience) > 1 && claims.AZP != o.config.ClientID) || (claims.AZP != "" && claims.AZP != o.config.ClientID) || len(claims.SID) > 1024 || strings.ContainsAny(claims.SID, "\x00\r\n") || token.IssuedAt.IsZero() || token.IssuedAt.After(time.Now().Add(30*time.Second)) || !token.Expiry.After(token.IssuedAt) {
		return out, ledger.ErrUnauthorized
	}
	return ledger.Authentication{Issuer: token.Issuer, Subject: token.Subject, SID: claims.SID, IssuedAt: token.IssuedAt, Expires: token.Expiry}, nil
}
func (o *OIDC) LogoutURL(state string) string {
	if o.endSession == "" {
		return ""
	}
	u, _ := url.Parse(o.endSession)
	q := u.Query()
	q.Set("client_id", o.config.ClientID)
	q.Set("post_logout_redirect_uri", o.config.URL+"/oidc/logout-callback")
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String()
}
func (o *OIDC) VerifyLogout(ctx context.Context, raw string) (ledger.Logout, error) {
	var out ledger.Logout
	if raw == "" || len(raw) > 16384 {
		return out, ledger.ErrUnauthorized
	}
	token, err := o.logoutVerifier.Verify(oidc.ClientContext(ctx, o.client), raw)
	if err != nil {
		return out, ledger.ErrUnauthorized
	}
	var c struct {
		JTI    string                     `json:"jti"`
		SID    string                     `json:"sid"`
		AZP    string                     `json:"azp"`
		Issued int64                      `json:"iat"`
		Expiry *int64                     `json:"exp"`
		Nonce  json.RawMessage            `json:"nonce"`
		Events map[string]json.RawMessage `json:"events"`
	}
	if token.Claims(&c) != nil || c.JTI == "" || len(c.JTI) > 256 || len(c.SID) > 1024 || strings.ContainsAny(c.JTI+c.SID, "\x00\r\n") || (token.Subject == "" && c.SID == "") || (token.Subject != "" && !subjectValid(token.Subject, o.config.ANAS)) || len(c.Nonce) != 0 || (len(token.Audience) > 1 && c.AZP != o.config.ClientID) || (c.AZP != "" && c.AZP != o.config.ClientID) {
		return out, ledger.ErrUnauthorized
	}
	var event map[string]json.RawMessage
	if json.Unmarshal(c.Events["http://schemas.openid.net/event/backchannel-logout"], &event) != nil || event == nil || len(event) != 0 {
		return out, ledger.ErrUnauthorized
	}
	now := time.Now()
	issued := time.Unix(c.Issued, 0)
	if c.Issued <= 0 || issued.Before(now.Add(-5*time.Minute)) || issued.After(now.Add(30*time.Second)) || (c.Expiry != nil && (*c.Expiry <= now.Unix() || *c.Expiry <= c.Issued)) {
		return out, ledger.ErrUnauthorized
	}
	return ledger.Logout{Issuer: token.Issuer, JTI: c.JTI, Subject: token.Subject, SID: c.SID, IssuedAt: issued}, nil
}
