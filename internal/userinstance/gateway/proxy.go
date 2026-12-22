// Package gateway forwards authenticated requests to a fixed instance backend.
// The caller holds the lifecycle lease for the entire exchange, including
// upgraded connections and event streams. Revocation cancels its context.
package gateway

import (
	"context"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

type Backend struct {
	Socket, Host, Token string
	Prepare             func(*http.Request)
	Modify              func(*http.Response) error
	OnError             func(http.ResponseWriter, *http.Request, error)
}

// NewProxy uses ReverseProxy's native upgrade handling and immediate SSE flushing.
func NewProxy(backend Backend) *httputil.ReverseProxy {
	return newProxy(backend, "unix", backend.Socket, nil)
}

// NewDashboardProxy pins the TCP destination independently of the public
// HTTP Host. The adapter must validate OIDC redirects and consume its own
// cookies before the shared response filter removes them.
func NewDashboardProxy(endpoint, host string, prepare func(*http.Request), validate func(*http.Response) error) *httputil.ReverseProxy {
	return newProxy(Backend{Host: host, Prepare: prepare}, "tcp", endpoint, validate)
}

func newProxy(backend Backend, network, address string, dashboard func(*http.Response) error) *httputil.ReverseProxy {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		d.Timeout = 5 * time.Second
		return d.DialContext(ctx, network, address)
	}, MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 30 * time.Second}
	return &httputil.ReverseProxy{
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(&url.URL{Scheme: "http", Host: backend.Host})
			p.Out.Host = backend.Host
			for key := range p.Out.Header {
				lower := strings.ToLower(key)
				if lower == "authorization" || lower == "cookie" || lower == "forwarded" || lower == "x-real-ip" || strings.HasPrefix(lower, "x-forwarded-") || strings.HasPrefix(lower, "x-anas-") || lower == "x-api-token" || lower == "x-target-uri" {
					p.Out.Header.Del(key)
				}
			}
			if backend.Token != "" {
				p.Out.Header.Set("X-Api-Token", backend.Token)
			}
			if backend.Prepare != nil {
				backend.Prepare(p.Out)
			}
		}, Transport: transport,
		ModifyResponse: func(r *http.Response) error {
			if dashboard != nil {
				if err := dashboard(r); err != nil {
					return err
				}
			}
			r.Header.Set("Cache-Control", "no-store")
			r.Header.Del("Set-Cookie")
			for key, values := range r.Header {
				lower := strings.ToLower(key)
				if lower == "authorization" || lower == "x-api-token" || strings.HasPrefix(lower, "x-anas-") || containsToken(values, backend.Token) {
					r.Header.Del(key)
				}
			}
			r.Header.Del("Access-Control-Allow-Origin")
			r.Header.Del("Access-Control-Allow-Credentials")
			if backend.Modify != nil {
				if err := backend.Modify(r); err != nil {
					return err
				}
			}
			if dashboard != nil {
				return nil
			}
			if location, err := r.Location(); err == nil && location.IsAbs() {
				if location.User != nil || location.Scheme != "http" || strings.HasPrefix(location.Path, "//") || containsToken([]string{location.Path, location.Fragment, location.Query().Encode()}, backend.Token) {
					r.Header.Del("Location")
					return nil
				}
				if location.Host == backend.Host {
					location.Scheme = ""
					location.Host = ""
					r.Header.Set("Location", location.String())
				} else {
					r.Header.Del("Location")
				}
			}
			return nil
		}, ErrorHandler: backend.OnError,
	}
}

// Backends sometimes reflect an API token in a redirect or diagnostic header.
func containsToken(values []string, token string) bool {
	if token == "" {
		return false
	}
	for _, value := range values {
		if strings.Contains(value, token) {
			return true
		}
		if decoded, err := url.QueryUnescape(value); err == nil && strings.Contains(decoded, token) {
			return true
		}
	}
	return false
}
