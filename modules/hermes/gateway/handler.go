package gateway

import (
	"context"
	"net/http"
	"sync"

	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/internal/userinstance/auth"
	"github.com/anas-project/ANAS/internal/userinstance/control"
)

// Handler runs behind the shared authenticated gateway. A dashboard session
// is discarded when its upstream generation changes, even for the same owner.
type Handler struct {
	Lifecycle *control.Lifecycle
	// Provision is instanceclient.Client.Provision. It derives the subject
	// from the same authenticated request as the lease.
	Provision      func(context.Context) (string, error)
	MemoryBytes    int64
	Origin, Issuer string
	Logout         http.HandlerFunc
	sessions       sync.Map
}

type sessionRoute struct {
	owner, endpoint, generation string
	proxy                       *Proxy
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a, ok := auth.Current(r.Context())
	life, live := auth.SessionLifetime(r.Context())
	if !ok || !live || life.Err() != nil || h.Lifecycle == nil || !userinstance.ValidAnchor(a.Anchor) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if _, known := h.sessions.Load(life); !known || !h.Lifecycle.Ready(a.Anchor) {
		if h.enroll(r.Context(), a.Anchor) != nil {
			http.Error(w, "Unavailable", http.StatusServiceUnavailable)
			return
		}
	}
	lease, err := h.Lifecycle.Acquire(r.Context(), a.Anchor)
	if err != nil {
		http.Error(w, "Unavailable", http.StatusServiceUnavailable)
		return
	}
	defer lease.Close()
	endpoint, generation := lease.DashboardRoute()
	if !userinstance.ValidDashboardEndpoint(endpoint) || generation == "" {
		http.Error(w, "Unavailable", http.StatusServiceUnavailable)
		return
	}
	v, found := h.sessions.Load(life)
	if !found {
		proxy, err := New(a.Anchor, endpoint, h.Origin, h.Issuer, h.Logout)
		if err != nil {
			http.Error(w, "Unavailable", http.StatusServiceUnavailable)
			return
		}
		v, found = h.sessions.LoadOrStore(life, &sessionRoute{a.Anchor, endpoint, generation, proxy})
		if !found {
			context.AfterFunc(life, func() { h.sessions.Delete(life) })
		}
	}
	route := v.(*sessionRoute)
	if life.Err() != nil || route.owner != a.Anchor || route.endpoint != endpoint || route.generation != generation {
		h.sessions.CompareAndDelete(life, route)
		http.Error(w, "Session changed", http.StatusUnauthorized)
		return
	}
	route.proxy.ServeHTTP(w, r.WithContext(lease.Context()))
}

func (h *Handler) enroll(ctx context.Context, anchor string) error {
	current, ok := auth.Current(ctx)
	if !ok || current.Anchor != anchor || !userinstance.ValidAnchor(anchor) || h.Provision == nil || h.Lifecycle == nil || h.MemoryBytes <= 0 || ctx.Err() != nil {
		return control.ErrDenied
	}
	id, err := h.Provision(ctx)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return control.ErrDenied
	}
	return h.Lifecycle.RegisterProvisioned(control.User{Anchor: anchor, Enabled: true, MemoryLimitBytes: h.MemoryBytes, RunPolicy: "always"}, id)
}
