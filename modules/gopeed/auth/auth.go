// Package auth gives Gopeed its sign-in, recovery and status pages on top of
// the shared per-user-instance session server in internal/userinstance/auth.
// OIDC sessions and durable revocation state are implemented there, not here.
package auth

import (
	"context"
	"net/http"

	"github.com/anas-project/ANAS/internal/iamoidc"
	shared "github.com/anas-project/ANAS/internal/userinstance/auth"
)

type Server = shared.Server

var (
	ErrDenied = shared.ErrDenied
	ErrState  = shared.ErrState
)

type Options struct {
	Policy                 shared.ConsolePolicy
	Console                shared.ConsoleAction
	Origin, StateDirectory string
	OIDC                   iamoidc.OIDCConfig
	HTTPClient             *http.Client
	Enabled                func(string) bool
	Next                   http.Handler
	// Resume runs only after a fresh login and explicit same-origin user POST.
	// It must reconcile/clear the lifecycle latch without starting work itself.
	Resume func(context.Context, string) error
}

// New starts the shared session server under Gopeed's name, so cookie names
// and the state schema stay "__Host-gopeed-*" and "anas.gopeed-auth/v1".
func New(ctx context.Context, o Options) (*Server, error) {
	shell := http.HandlerFunc(serveShell)
	return shared.New(ctx, shared.Options{
		Module: "gopeed", Origin: o.Origin, StateDirectory: o.StateDirectory, OIDC: o.OIDC, HTTPClient: o.HTTPClient,
		Enabled: o.Enabled, Next: o.Next, Resume: o.Resume,
		Pages: shared.Pages{
			Status:   WriteStatus,
			Public:   map[string]http.Handler{"/_anas/status.css": http.HandlerFunc(serveStatusStyle)},
			Session:  map[string]http.Handler{"/_anas/shell.js": shell, "/_anas/status.js": shell},
			Recovery: http.HandlerFunc(serveRecovery),
			Views:    map[string]string{"account": "/_anas/account", "admin": "/_anas/admin", "seeding": "/_anas/seeding", "instance": shared.ConsolePath}, Console: o.Console, Policy: o.Policy, SettingsView: "account",
			StateHeader: "X-ANAS-Download-State",
		},
	})
}

func Current(ctx context.Context) (iamoidc.Authentication, bool) { return shared.Current(ctx) }

// ValidCSRF consumes only the shared server's live session; see the shared
// package. Same-origin checks remain mandatory at the action boundary.
func ValidCSRF(ctx context.Context, token string) bool { return shared.ValidCSRF(ctx, token) }
