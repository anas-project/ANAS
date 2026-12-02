package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const gatewayStateDirectory = "/var/lib/anas-oauth2-proxy"
const gatewayFlowCookie = "__Host-anas_gateway_logout"
const logoutEvent = "http://schemas.openid.net/event/backchannel-logout"
const policyEvent = "https://schemas.openid.net/secevent/caep/event-type/session-revoked"

type gatewayLogout struct {
	store                                              *revocationStore
	verifier                                           *oidc.IDTokenVerifier
	client                                             *http.Client
	issuer, clientID, domain, endSession, cookieSecret string
}

func prepareGatewayState() error {
	info, err := os.Lstat(gatewayStateDirectory)
	if err != nil && !os.IsNotExist(err) {
		return errors.New("gateway private state unavailable")
	}
	if err == nil && !info.IsDir() {
		return errors.New("gateway private state must be a directory")
	}
	if err := os.MkdirAll(gatewayStateDirectory, 0700); err != nil {
		return errors.New("gateway private state unavailable")
	}
	if os.Geteuid() == 0 {
		if err := os.Chmod(gatewayStateDirectory, 0700); err != nil {
			return err
		}
		if err := os.Chown(gatewayStateDirectory, 65532, 65532); err != nil {
			return err
		}
		if err := syscall.Setgroups([]int{65532}); err != nil {
			return err
		}
		if err := syscall.Setgid(65532); err != nil {
			return err
		}
		if err := syscall.Setuid(65532); err != nil {
			return err
		}
	}
	if os.Geteuid() != 65532 {
		return errors.New("gateway must run as its unprivileged image user")
	}
	return nil
}
func newGatewayLogout(ctx context.Context, issuer, clientID, domain, trustName string) (*gatewayLogout, error) {
	issuerURL, issuerErr := url.Parse(issuer)
	if issuerErr != nil || issuerURL.Scheme != "https" || issuerURL.Host == "" || issuerURL.User != nil || issuerURL.RawQuery != "" || issuerURL.Fragment != "" {
		return nil, errors.New("gateway issuer must use HTTPS")
	}
	if clientID == "" || filepath.Base(trustName) != trustName || trustName == "" || os.Getenv("OAUTH2_PROXY_COOKIE_SECRET") == "" {
		return nil, errors.New("gateway logout configuration incomplete")
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, errors.New("gateway system trust unavailable")
	}
	ca, err := os.ReadFile("/certs/" + trustName)
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("gateway issuer trust unavailable")
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, CheckRedirect: func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	p, err := oidc.NewProvider(oidc.ClientContext(ctx, client), issuer)
	if err != nil {
		return nil, errors.New("gateway IAM discovery unavailable")
	}
	var metadata struct {
		EndSession string `json:"end_session_endpoint"`
		JWKS       string `json:"jwks_uri"`
	}
	if p.Claims(&metadata) != nil {
		return nil, errors.New("gateway IAM discovery invalid")
	}
	logout, err := url.Parse(metadata.EndSession)
	jwks, jwksErr := url.Parse(metadata.JWKS)
	base, baseErr := url.Parse(domain)
	if err != nil || logout.Scheme != "https" || logout.Host == "" || logout.User != nil || logout.Fragment != "" || jwksErr != nil || jwks.Scheme != "https" || jwks.Host == "" || jwks.User != nil || jwks.Fragment != "" || baseErr != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.Path != "" || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("gateway logout endpoint invalid")
	}
	s, err := newRevocationStore(filepath.Join(gatewayStateDirectory, reference("issuer", issuer+"\x00"+clientID)+".json"))
	if err != nil {
		return nil, err
	}
	return &gatewayLogout{store: s, verifier: p.Verifier(&oidc.Config{ClientID: clientID, SupportedSigningAlgs: []string{"RS256", "ES256"}}), client: client, issuer: issuer, clientID: clientID, domain: domain, endSession: logout.String(), cookieSecret: os.Getenv("OAUTH2_PROXY_COOKIE_SECRET")}, nil
}
func boundedReference(v string, max int) bool {
	return v != "" && len(v) <= max && !strings.ContainsAny(v, "\x00\r\n")
}
func (g *gatewayLogout) backchannel(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32768)
	if r.ParseForm() != nil {
		http.Error(w, "logout rejected", 400)
		return
	}
	raw := r.PostForm.Get("logout_token")
	if raw == "" || len(raw) > 16384 {
		http.Error(w, "logout rejected", 400)
		return
	}
	token, err := g.verifier.VerifyLogout(oidc.ClientContext(r.Context(), g.client), raw)
	now := time.Now()
	if err != nil || token.IssuedAt.Before(now.Add(-2*time.Minute)) || token.IssuedAt.After(now.Add(30*time.Second)) || !token.Expiry.After(token.IssuedAt) || !boundedReference(token.TokenID, 256) || (token.Subject != "" && !boundedReference(token.Subject, 512)) || (token.SessionID != "" && !boundedReference(token.SessionID, 1024)) {
		http.Error(w, "logout rejected", 401)
		return
	}
	var claims struct {
		AZP    string                     `json:"azp"`
		Events map[string]json.RawMessage `json:"events"`
		SubID  struct {
			Format  string `json:"format"`
			Issuer  string `json:"iss"`
			Subject string `json:"sub"`
		} `json:"sub_id"`
	}
	if token.Claims(&claims) != nil || (len(token.Audience) > 1 && claims.AZP != g.clientID) || (claims.AZP != "" && claims.AZP != g.clientID) {
		http.Error(w, "logout rejected", 401)
		return
	}
	var event map[string]json.RawMessage
	if json.Unmarshal(claims.Events[logoutEvent], &event) != nil || event == nil || len(event) != 0 {
		http.Error(w, "logout rejected", 401)
		return
	}
	cutoff := float64(0)
	if raw, ok := claims.Events[policyEvent]; ok {
		var policy struct {
			Entity string  `json:"initiating_entity"`
			Time   float64 `json:"event_timestamp"`
		}
		if len(claims.Events) != 2 || json.Unmarshal(raw, &policy) != nil || policy.Entity != "policy" || policy.Time <= 0 || math.IsInf(policy.Time, 0) || math.IsNaN(policy.Time) || policy.Time > float64(token.IssuedAt.Unix())+30 || token.Subject == "" || token.SessionID != "" || claims.SubID.Format != "iss_sub" || claims.SubID.Issuer != g.issuer || claims.SubID.Subject != token.Subject {
			http.Error(w, "logout rejected", 401)
			return
		}
		cutoff = policy.Time
	} else if len(claims.Events) != 1 || token.SessionID == "" {
		http.Error(w, "logout rejected", 401)
		return
	}
	if err := g.store.revoke(token.TokenID, token.SessionID, token.Subject, cutoff); err != nil {
		http.Error(w, "logout unavailable", 503)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func loadGatewayCookie(r *http.Request) *http.Cookie {
	// Match pinned upstream loading: the base cookie wins, otherwise join
	// contiguous numbered parts. Hash the joined value so repacking a revoked
	// cookie, adding unused parts or appending duplicate names cannot evade it.
	cookies := map[string]*http.Cookie{}
	for _, cookie := range r.Cookies() {
		if cookies[cookie.Name] == nil {
			cookies[cookie.Name] = cookie
		}
	}
	if cookie := cookies["_oauth2_proxy"]; cookie != nil {
		return cookie
	}
	var value strings.Builder
	count := 0
	for ; ; count++ {
		cookie := cookies["_oauth2_proxy_"+strconv.Itoa(count)]
		if cookie == nil {
			break
		}
		value.WriteString(cookie.Value)
	}
	if count == 0 {
		return nil
	}
	name := "_oauth2_proxy"
	if count == 1 {
		name += "_0"
	}
	return &http.Cookie{Name: name, Value: value.String()}
}
func gatewayCookie(r *http.Request) string {
	cookie := loadGatewayCookie(r)
	if cookie == nil {
		return ""
	}
	return reference("cookie", cookie.Value)
}
func validGatewayCookie(cookie *http.Cookie, secret string, now time.Time) bool {
	// Validate the pinned upstream envelope without decrypting its contents:
	// pkg/encryption/utils.go at v7.15.3. The HMAC seed is the original secret
	// string, while only the upstream AES cipher decodes it as base64.
	if cookie == nil || secret == "" {
		return false
	}
	parts := strings.Split(cookie.Value, "|")
	if len(parts) != 3 {
		return false
	}
	created, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || !time.Unix(created, 0).After(now.Add(-gatewayCookieLifetime)) || !time.Unix(created, 0).Before(now.Add(5*time.Minute)) {
		return false
	}
	if _, err := base64.URLEncoding.DecodeString(parts[0]); err != nil {
		return false
	}
	signature, err := base64.URLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(cookie.Name + parts[0] + parts[1]))
	return hmac.Equal(signature, mac.Sum(nil))
}

type gatewayFlowKey struct{}

func (g *gatewayLogout) handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth2/backchannel-logout":
			g.backchannel(w, r)
			return
		case "/oauth2/logout-callback":
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			state := r.URL.Query().Get("state")
			cookie, err := r.Cookie(gatewayFlowCookie)
			if err != nil || !boundedReference(state, 128) || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(state)) != 1 || g.store.flow("", state, true) != nil {
				http.Error(w, "invalid sign-out response", 403)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: gatewayFlowCookie, Value: "", Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
			http.Redirect(w, r, g.domain, http.StatusSeeOther)
			return
		case "/oauth2/sign_out":
			w.Header().Set("Cache-Control", "no-store")
			nativeCookie := loadGatewayCookie(r)
			if nativeCookie == nil {
				http.Error(w, "Gateway is signed out; IAM sign-out is unconfirmed", 200)
				return
			}
			if !validGatewayCookie(nativeCookie, g.cookieSecret, time.Now()) {
				http.Error(w, "invalid gateway session", 401)
				return
			}
			if err := g.store.localLogout(gatewayCookie(r)); err != nil {
				http.Error(w, "local sign-out unavailable", 503)
				return
			}
			random := make([]byte, 32)
			if _, err := rand.Read(random); err != nil {
				http.Error(w, "sign-out unavailable", 503)
				return
			}
			state := base64.RawURLEncoding.EncodeToString(random)
			if err := g.store.flow(gatewayCookie(r), state, false); err != nil {
				http.Error(w, "sign-out unavailable", 503)
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), gatewayFlowKey{}, state))
		}
		next.ServeHTTP(w, r)
	})
}
func (g *gatewayLogout) decorate(proxy *httputil.ReverseProxy) {
	modify := proxy.ModifyResponse
	proxy.ModifyResponse = func(resp *http.Response) error {
		if state, ok := resp.Request.Context().Value(gatewayFlowKey{}).(string); ok {
			if resp.StatusCode < 200 || resp.StatusCode >= 400 {
				return errors.New("gateway local sign-out failed")
			}
			target, _ := url.Parse(g.endSession)
			q := target.Query()
			q.Set("client_id", g.clientID)
			q.Set("post_logout_redirect_uri", g.domain+"/oauth2/logout-callback")
			q.Set("state", state)
			target.RawQuery = q.Encode()
			resp.StatusCode = http.StatusSeeOther
			resp.Header.Set("Location", target.String())
			resp.Header.Set("Cache-Control", "no-store")
			resp.Header.Set("Referrer-Policy", "no-referrer")
			cookie := (&http.Cookie{Name: gatewayFlowCookie, Value: state, Path: "/", MaxAge: 300, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}).String()
			resp.Header.Add("Set-Cookie", cookie)
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 && len(resp.Header.Values("Authorization")) == 1 {
			// The token is from the loopback upstream after native verification.
			// No caller-provided bearer or unverified cookie is an identity source.
			raw, ok := strings.CutPrefix(resp.Header.Get("Authorization"), "Bearer ")
			parts := strings.Split(raw, ".")
			var claims struct {
				Issuer  string  `json:"iss"`
				Subject string  `json:"sub"`
				SID     string  `json:"sid"`
				Issued  float64 `json:"iat"`
				Expiry  float64 `json:"exp"`
			}
			var decoded []byte
			var err error
			if ok && len(parts) == 3 {
				decoded, err = base64.RawURLEncoding.DecodeString(parts[1])
			} else {
				err = errors.New("missing token")
			}
			if err != nil || json.Unmarshal(decoded, &claims) != nil || claims.Issuer != g.issuer || !boundedReference(claims.Subject, 512) || !boundedReference(claims.SID, 1024) || claims.Issued <= 0 || claims.Issued > float64(time.Now().Unix()+30) || claims.Expiry <= float64(time.Now().Unix()) {
				return errors.New("gateway verified session lacks revocation identity")
			}
			allowed, err := g.store.observe(gatewayCookie(resp.Request), claims.SID, claims.Subject, claims.Issued)
			if err != nil {
				return errors.New("gateway session state unavailable")
			}
			if !allowed {
				_ = resp.Body.Close()
				resp.Body = io.NopCloser(strings.NewReader("gateway session ended\n"))
				resp.StatusCode = http.StatusUnauthorized
				resp.ContentLength = -1
				resp.Header.Del("Content-Length")
				resp.Header.Del("Authorization")
				resp.Header.Del("Set-Cookie")
				for _, h := range identityResponseHeaders {
					resp.Header.Del(h)
				}
				resp.Header.Set("Content-Type", "text/plain; charset=utf-8")
				resp.Header.Set("Cache-Control", "no-store")
			}
		}
		if modify != nil {
			return modify(resp)
		}
		return nil
	}
}
