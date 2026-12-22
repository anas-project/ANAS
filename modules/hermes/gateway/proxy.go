// Package gateway adapts the Hermes dashboard's own OIDC session. The
// browser holds only the outer session, never the dashboard's refresh token.
package gateway

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/internal/userinstance/auth"
	shared "github.com/anas-project/ANAS/internal/userinstance/gateway"
)

type Proxy struct {
	owner    string
	origin   *url.URL
	logout   http.HandlerFunc
	jars     sync.Map
	upstream *httputil.ReverseProxy
}

func dashboardCookie(name string) bool {
	switch name {
	case "__Host-hermes_session_at", "__Host-hermes_session_rt", "__Host-hermes_session_provider", "__Host-hermes_session_pkce", "__Host-hermes_sso_attempt":
		return true
	}
	return false
}

type jarKey struct{}

// New binds a single Core-selected endpoint. No request field participates
// in dialing. The caller holds the lifecycle lease until ServeHTTP returns.
func New(owner, endpoint, origin, issuer string, logout http.HandlerFunc) (*Proxy, error) {
	public, e := url.Parse(origin)
	iam, e2 := url.Parse(issuer)
	host, port, e3 := net.SplitHostPort(endpoint)
	if !userinstance.ValidAnchor(owner) || logout == nil || e != nil || e2 != nil || e3 != nil || host == "" || port == "" || public.Scheme != "https" || public.Host == "" || origin != "https://"+public.Host || iam.Scheme != "https" || iam.Host == "" || iam.User != nil || iam.RawQuery != "" || iam.Fragment != "" {
		return nil, errors.New("invalid dashboard route")
	}
	p := &Proxy{owner: owner, origin: public, logout: logout}
	p.upstream = shared.NewDashboardProxy(endpoint, public.Host, func(q *http.Request) {
		q.Header.Set("X-Forwarded-Proto", "https")
		q.Header.Set("X-Forwarded-Host", public.Host)
		jar := q.Context().Value(jarKey{}).(*cookiejar.Jar)
		for _, c := range jar.Cookies(public) {
			q.AddCookie(c)
		}
	},
		func(r *http.Response) error {
			cookies := r.Cookies()
			if raw := r.Header.Get("Location"); raw != "" {
				u, err := url.Parse(raw)
				if err != nil || u.User != nil || strings.Contains(raw, "\\") || strings.HasPrefix(raw, "//") || !(strings.HasPrefix(raw, "/") || u.Scheme == "https" && (u.Host == public.Host || u.Host == iam.Host)) {
					return errors.New("invalid dashboard redirect")
				}
			}
			jar := r.Request.Context().Value(jarKey{}).(*cookiejar.Jar)
			for _, c := range cookies {
				if dashboardCookie(c.Name) && c.Domain == "" && c.Path == "/" && len(c.Value) <= 16384 && (c.MaxAge < 0 || c.Secure && c.HttpOnly) {
					jar.SetCookies(public, []*http.Cookie{c})
				}
			}
			return nil
		})
	return p, nil
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a, ok := auth.Current(r.Context())
	life, live := auth.SessionLifetime(r.Context())
	if !ok || !live || a.Anchor != p.owner || r.Host != p.origin.Host || r.URL.RawPath != "" || strings.Contains(r.URL.Path, "\\") || path.Clean(r.URL.Path) != strings.TrimSuffix(r.URL.Path, "/") && r.URL.Path != "/" || strings.HasPrefix(r.URL.Path, "/auth/native") || ((r.Method != "GET" && r.Method != "HEAD" || r.Header.Get("Upgrade") != "") && r.Header.Get("Origin") != p.origin.String()) {
		http.Error(w, "Forbidden", 403)
		return
	}
	p.forward(w, r, life)
}

func (p *Proxy) forward(w http.ResponseWriter, r *http.Request, life context.Context) {
	v, found := p.jars.Load(life)
	if !found {
		jar, _ := cookiejar.New(nil)
		v, found = p.jars.LoadOrStore(life, jar)
		if !found {
			context.AfterFunc(life, func() { p.jars.Delete(life) })
		}
	}
	if life.Err() != nil {
		http.Error(w, "Unauthorized", 401)
		return
	}
	request := r.WithContext(context.WithValue(r.Context(), jarKey{}, v))
	if r.URL.Path == "/auth/logout" {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", 405)
			return
		}
		// Give the dashboard a bounded opportunity to revoke its refresh token.
		// Local and IAM logout must still run if the instance is unreachable.
		ctx, cancel := context.WithTimeout(request.Context(), 3*time.Second)
		defer cancel()
		p.upstream.ServeHTTP(&discardResponse{header: make(http.Header)}, request.WithContext(ctx))
		p.logout(w, r)
		return
	}
	p.upstream.ServeHTTP(w, request)
}

type discardResponse struct{ header http.Header }

func (d *discardResponse) Header() http.Header       { return d.header }
func (*discardResponse) WriteHeader(int)             {}
func (*discardResponse) Write(b []byte) (int, error) { return len(b), nil }
