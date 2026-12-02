package runner

import (
	"slices"
	"testing"

	"github.com/anas-project/ANAS/internal/api/httpapi"
)

// A route the HTTP policy opens to bootstrap sessions is still refused when
// the bootstrap token does not list it; the two lists must agree, or the
// console fails with 403 in first-run only (the Module icon did).
func TestBootstrapTokenRoutesCoverBootstrapHTTPRoutes(t *testing.T) {
	inventory, err := httpapi.RouteInventory(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	allowed := consoleBootstrapRoutePatterns()
	for _, policy := range inventory {
		access, ok := policy.Access[httpapi.StateBootstrap]
		if !ok || access.Authentication != httpapi.AuthenticationBootstrap {
			continue
		}
		if !slices.Contains(allowed, policy.Pattern) {
			t.Errorf("%s %s is open to bootstrap sessions but missing from the bootstrap token routes", policy.Method, policy.Pattern)
		}
	}
}
