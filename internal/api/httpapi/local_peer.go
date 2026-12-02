package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// LocalPeerSource is the Principal.Source of requests from the terminal anas
// command over anasd's unix socket. Audit records carry it so terminal and
// console actions stay distinguishable.
const LocalPeerSource = "local_socket"

// LocalSocketHost is the fixed Host the terminal client sends. The socket has
// no network name; a constant keeps the Host check meaningful.
const LocalSocketHost = "anasd"

// LocalPeer is the process on the other end of the unix socket, as reported
// by the kernel (SO_PEERCRED). Allowed is decided once per connection.
type LocalPeer struct {
	UID     uint32
	Name    string
	Allowed bool
}

func (peer LocalPeer) principalID() string {
	return fmt.Sprintf("local:%d/%s", peer.UID, peer.Name)
}

type localPeerContextKey struct{}

// WithLocalPeer records the connection's peer for LocalPeerAuthorizer.
func WithLocalPeer(ctx context.Context, peer LocalPeer) context.Context {
	return context.WithValue(ctx, localPeerContextKey{}, peer)
}

// LocalPeerFromContext returns the socket peer of a terminal request.
func LocalPeerFromContext(ctx context.Context) (LocalPeer, bool) { return localPeerFromContext(ctx) }

// PrincipalID is the job and audit actor for this peer.
func (peer LocalPeer) PrincipalID() string { return peer.principalID() }

func localPeerFromContext(ctx context.Context) (LocalPeer, bool) {
	peer, ok := ctx.Value(localPeerContextKey{}).(LocalPeer)
	return peer, ok
}

// LocalSocketHostPolicy accepts only the fixed terminal Host.
func LocalSocketHostPolicy(r *http.Request) bool {
	return r.Host == LocalSocketHost
}

// LocalPeerOnly answers 403 to a peer that may connect to the socket file but
// is neither root nor in the anas group, before any route runs.
func LocalPeerOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, ok := localPeerFromContext(r.Context())
		if !ok || !peer.Allowed {
			writeProblem(w, http.StatusForbidden, "local_peer_forbidden", "only root and members of the anas group may use the anasd socket")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// LocalPeerAuthorizer grants owner routes to an allowed socket peer. Root and
// anas group members administer the host already, so no session or password
// is asked; bootstrap and enrollment routes stay with their own credentials.
func LocalPeerAuthorizer() func(*http.Request, AuthorizationRequest) (Principal, error) {
	return func(request *http.Request, authorization AuthorizationRequest) (Principal, error) {
		peer, ok := localPeerFromContext(request.Context())
		if !ok || !peer.Allowed {
			return Principal{}, ErrForbidden
		}
		state, ok := ConsoleStateFromContext(request.Context())
		if !ok {
			return Principal{}, ErrForbidden
		}
		if access, ok := authorization.Policy.Access[state]; !ok || access.Authentication != AuthenticationOwner {
			return Principal{}, ErrForbidden
		}
		return Principal{ID: peer.principalID(), Role: "owner", Source: LocalPeerSource, AuthenticatedAt: time.Now().UTC()}, nil
	}
}
