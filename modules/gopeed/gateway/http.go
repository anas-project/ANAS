package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/gopeed/auth"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

var ErrSpaceLow = errors.New("download filesystem is below its free-space limit")

type Gateway struct {
	lifecycle *control.Lifecycle
	proxies   map[string]*httputil.ReverseProxy
	bandwidth *FileBandwidth
	policies  map[string]config.Policy
	targets   map[string][]config.DownloadTarget
	origin    string
	engines   map[string]*native.Client
	// Enforce must positively verify all mandatory limits/network controls.
	// A missing backend cannot silently become unlimited download access.
	enforce func(context.Context, string) error
}

func New(c Config, lifecycle *control.Lifecycle, enforce func(context.Context, string) error, engines map[string]*native.Client) *Gateway {
	g := &Gateway{lifecycle: lifecycle, enforce: enforce, proxies: map[string]*httputil.ReverseProxy{}, origin: c.Origin, engines: engines}
	g.policies = map[string]config.Policy{}
	g.targets = map[string][]config.DownloadTarget{}
	for _, u := range c.Policy.Users {
		p, enabled, exists := c.Policy.EffectivePolicy(u.Anchor)
		if !exists || !enabled {
			continue
		}
		p.FileServeBPS = effectiveRate(p.FileServeBPS, c.Policy.GlobalFileServeBPS)
		g.policies[u.Anchor] = p
		g.targets[u.Anchor] = u.DownloadTargets()
	}
	g.bandwidth, _ = NewFileBandwidth(c.Policy)
	for _, instance := range c.Instances {
		transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			d.Timeout = 5 * time.Second
			return d.DialContext(ctx, "unix", instance.Socket)
		}, MaxIdleConnsPerHost: 2, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 30 * time.Second}
		g.proxies[instance.Anchor] = &httputil.ReverseProxy{
			Rewrite: func(p *httputil.ProxyRequest) {
				p.SetURL(&url.URL{Scheme: "http", Host: "gopeed.invalid"})
				p.Out.Host = "gopeed.invalid"
				for key := range p.Out.Header {
					lower := strings.ToLower(key)
					if lower == "authorization" || lower == "cookie" || lower == "forwarded" || strings.HasPrefix(lower, "x-forwarded-") || strings.HasPrefix(lower, "x-anas-") || lower == "x-api-token" || lower == "x-target-uri" {
						p.Out.Header.Del(key)
					}
				}
				p.Out.Header.Set("X-Api-Token", instance.Token)
				if officialIndex(p.Out) {
					prepareIndexRequest(p.Out)
				}
			}, Transport: transport,
			ModifyResponse: func(r *http.Response) error {
				r.Header.Set("Cache-Control", "no-store")
				r.Header.Del("Set-Cookie")
				for key := range r.Header {
					lower := strings.ToLower(key)
					if lower == "authorization" || lower == "x-api-token" || strings.HasPrefix(lower, "x-anas-") {
						r.Header.Del(key)
					}
				}
				r.Header.Del("Access-Control-Allow-Origin")
				r.Header.Del("Access-Control-Allow-Credentials")
				if officialIndex(r.Request) {
					if err := injectShell(r); err != nil {
						return err
					}
				}
				if r.Request.URL.Path == "/fs" || strings.HasPrefix(r.Request.URL.Path, "/fs/") {
					if g.bandwidth == nil {
						return ErrLimits
					}
					body, err := g.bandwidth.Body(r.Request.Context(), instance.Anchor, r.Body)
					if err != nil {
						return err
					}
					r.Body = body
				}
				if location, err := r.Location(); err == nil && location.IsAbs() {
					if location.Host == "gopeed.invalid" {
						location.Scheme = ""
						location.Host = ""
						r.Header.Set("Location", location.String())
					} else {
						r.Header.Del("Location")
					}
				}
				return nil
			}, ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				// A healthy engine with an unexpected index is not a runtime fault.
				if g.lifecycle != nil && !errors.Is(err, errShell) {
					g.lifecycle.Invalidate(instance.Anchor)
				}
				fail(w, r, 503, auth.StatusUnavailable, "Download service unavailable")
			},
		}
	}
	return g
}
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a, ok := auth.Current(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", 401)
		return
	}
	if r.URL.Path == "/_anas/targets" {
		if r.Method != "GET" {
			http.Error(w, "Managed setting", 403)
			return
		}
		targets := g.targets[a.Anchor]
		if len(targets) == 0 {
			http.Error(w, "Download service unavailable", 503)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Targets []config.DownloadTarget `json:"targets"`
		}{targets})
		return
	}
	if r.URL.Path == "/_anas/policy" {
		if r.Method != "GET" {
			http.Error(w, "Managed setting", 403)
			return
		}
		policy, exists := g.policies[a.Anchor]
		if !exists {
			http.Error(w, "Download service unavailable", 503)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Policy config.Policy `json:"configured_policy"`
		}{policy})
		return
	}
	if strings.ContainsAny(r.URL.Path, "\\\x00") || path.Clean(r.URL.Path) != strings.TrimSuffix(r.URL.Path, "/") && r.URL.Path != "/" {
		http.Error(w, "Invalid path", 400)
		return
	}
	if r.URL.Path == "/_anas/seeding" || r.URL.Path == "/_anas/seeding.js" || r.URL.Path == "/_anas/seeding.css" {
		g.seedingPage(w, r)
		return
	}
	var seeding *seedAction
	if strings.HasPrefix(r.URL.Path, "/_anas/seeding/") {
		var status int
		seeding, status = g.parseSeedAction(r)
		if status != 0 {
			http.Error(w, http.StatusText(status), status)
			return
		}
		if g.engines[a.Anchor] == nil {
			http.Error(w, "Download service unavailable", 503)
			return
		}
	}
	if r.URL.Path == "/api/web/login" || r.URL.Path == "/api/v1/proxy" || strings.HasPrefix(r.URL.Path, "/api/v1/config") && r.Method != "GET" || strings.HasPrefix(r.URL.Path, "/api/v1/extensions") && r.Method != "GET" {
		// The official settings page saves theme/language with the whole
		// engine config; the header lets the account shell explain the refusal.
		w.Header().Set("X-ANAS-Download-State", "managed_setting")
		http.Error(w, "Managed setting", 403)
		return
	}
	if r.URL.Path == "/flutter_service_worker.js" {
		w.WriteHeader(http.StatusGone)
		return
	}
	creating := r.Method == "POST" && (r.URL.Path == "/api/v1/resolve" || r.URL.Path == "/api/v1/tasks" || r.URL.Path == "/api/v1/tasks/batch")
	editing := r.Method == "PATCH" && strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") && !strings.Contains(strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/"), "/")
	if creating || editing {
		if err := validateTaskTargets(r, g.targets[a.Anchor]); err != nil {
			w.Header().Set("X-ANAS-Download-State", "target_denied")
			http.Error(w, "Download target is not writable or request is invalid", http.StatusForbidden)
			return
		}
	}
	proxy := g.proxies[a.Anchor]
	if proxy == nil || g.lifecycle == nil || g.enforce == nil {
		fail(w, r, 503, auth.StatusUnavailable, "Download service unavailable")
		return
	}
	wake := r.URL.Path == "/_anas/wake"
	if wake && r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "Method Not Allowed", 405)
		return
	}
	// A cold page load answers at once with a page that wakes the engine via
	// /_anas/wake and then reloads, instead of a blank wait of up to the
	// startup timeout. Ready never wakes, locks or probes.
	if officialIndex(r) && auth.Navigation(r) && !g.lifecycle.Ready(a.Anchor) {
		auth.WriteStatus(w, r, http.StatusAccepted, auth.StatusStarting)
		return
	}
	lease, err := g.lifecycle.Acquire(r.Context(), a.Anchor)
	if err != nil {
		if errors.Is(err, control.ErrCapacity) {
			// Identify a known admission failure without disclosing other users,
			// allocations, paths or backend diagnostics. Runtime uncertainty is
			// not capacity exhaustion and must retain its generic failure path.
			fail(w, r, 503, auth.StatusCapacityFull, "Download capacity is full; retry after an active instance stops")
			return
		}
		fail(w, r, 503, auth.StatusUnavailable, "Download service unavailable")
		return
	}
	defer lease.Close()
	if err := g.enforce(r.Context(), a.Anchor); err != nil {
		if errors.Is(err, ErrSpaceLow) {
			fail(w, r, 503, auth.StatusSpaceLow, "Download disk space is low; downloads are paused")
			return
		}
		g.lifecycle.Invalidate(a.Anchor)
		fail(w, r, 503, auth.StatusUnavailable, "Download service unavailable")
		return
	}
	if wake {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if seeding != nil {
		g.executeSeedAction(w, r.WithContext(lease.Context()), g.engines[a.Anchor], seeding)
		return
	}
	proxy.ServeHTTP(w, r.WithContext(lease.Context()))
}

func effectiveRate(personal, global int64) int64 {
	if global > 0 && (personal == 0 || personal > global) {
		return global
	}
	return personal
}

// fail keeps the plain-text body for API/asset callers and gives top-level
// page loads a localized page. Both carry only the caller's own state.
func fail(w http.ResponseWriter, r *http.Request, code int, state, message string) {
	w.Header().Set("X-ANAS-Download-State", state)
	if auth.Navigation(r) {
		auth.WriteStatus(w, r, code, state)
		return
	}
	http.Error(w, message, code)
}
