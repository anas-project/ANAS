package httpapi

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEveryRouteDeclaresSecurityMetadata(t *testing.T) {
	inventory, err := RouteInventory(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory) != 79 {
		t.Fatalf("route inventory contains %d routes, want 79", len(inventory))
	}
	for _, policy := range inventory {
		if err := validateRoutePolicy(policy); err != nil {
			t.Errorf("%s %s: %v", policy.Method, policy.Pattern, err)
		}
	}
}

func TestFullPlaintextRejectsCredentialsAndBodiesEvenOnHealth(t *testing.T) {
	handler, err := NewHandlerWithSecurity(nil, nil, SecurityOptions{
		InitialState: StateFull,
		HostAllowed:  func(*http.Request) bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := []*http.Request{
		httptest.NewRequest(http.MethodGet, "/healthz", strings.NewReader("body")),
		httptest.NewRequest(http.MethodGet, "/healthz", nil),
		httptest.NewRequest(http.MethodGet, "/healthz", nil),
	}
	tests[1].Header.Set("Cookie", "session=secret")
	tests[2].Header.Set("Authorization", "Bearer secret")
	for _, request := range tests {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Fatalf("credentialed/body health = %d, %s", response.Code, response.Body.String())
		}
	}
}

func TestSecurityHeadersDistinguishPlaintextAndTLS(t *testing.T) {
	handler := NewHandler(nil, nil)
	plainRequest := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	plainResponse := httptest.NewRecorder()
	handler.ServeHTTP(plainResponse, plainRequest)
	if plainResponse.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("plaintext response included HSTS")
	}
	for _, name := range []string{"Cache-Control", "Content-Security-Policy", "Permissions-Policy", "Referrer-Policy", "X-Content-Type-Options", "X-Frame-Options"} {
		if plainResponse.Header().Get(name) == "" {
			t.Errorf("plaintext response omitted %s", name)
		}
	}
	if policy := plainResponse.Header().Get("Referrer-Policy"); policy != "strict-origin" {
		t.Fatalf("Referrer-Policy = %q, want strict-origin so the HTTPS enrollment handoff keeps an exact Origin without leaking a path", policy)
	}

	// HSTS follows the serving certificate: only a publicly trusted (ACME)
	// certificate earns it, so a browser that cached it is never locked out of
	// the internal CA or temporary certificate a fresh install serves.
	for _, test := range []struct {
		issuer CertificateIssuer
		want   bool
	}{
		{CertificateIssuerNone, false},
		{CertificateIssuerTemporary, false},
		{CertificateIssuerInternal, false},
		{CertificateIssuerACME, true},
	} {
		material := CertificateMaterial{Issuer: test.issuer}
		if test.issuer == CertificateIssuerInternal || test.issuer == CertificateIssuerACME {
			material.InternalCAPEM = []byte("ca")
		}
		systemState, err := newSystemHTTPState(SystemOptions{CurrentCertificate: func(context.Context) (CertificateMaterial, error) { return material, nil }})
		if err != nil {
			t.Fatal(err)
		}
		handler, err := newHandler(nil, nil, SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, nil, nil, nil, nil, nil, nil, systemState)
		if err != nil {
			t.Fatal(err)
		}
		tlsRequest := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		tlsRequest.TLS = &tls.ConnectionState{}
		tlsResponse := httptest.NewRecorder()
		handler.ServeHTTP(tlsResponse, tlsRequest)
		if got := tlsResponse.Header().Get("Strict-Transport-Security") != ""; got != test.want {
			t.Fatalf("%s certificate: HSTS sent = %v, want %v", test.issuer, got, test.want)
		}
		if policy := tlsResponse.Header().Get("Referrer-Policy"); policy != "strict-origin" {
			t.Fatalf("TLS Referrer-Policy = %q, want strict-origin", policy)
		}
	}
}

func TestRoutePolicyRejectsMissingSecurityMetadata(t *testing.T) {
	tests := []RoutePolicy{
		{Method: http.MethodGet, Pattern: "/missing-permission", Scope: ScopeService, Listeners: []ListenerIdentity{ListenerDirect}, Access: map[ConsoleState]RouteAccess{StateFull: {Authentication: AuthenticationNone, Transports: []RequestTransport{TransportTLS}}}},
		{Method: http.MethodGet, Pattern: "/missing-scope", Permission: PermissionPublic, Listeners: []ListenerIdentity{ListenerDirect}, Access: map[ConsoleState]RouteAccess{StateFull: {Authentication: AuthenticationNone, Transports: []RequestTransport{TransportTLS}}}},
		{Method: http.MethodGet, Pattern: "/missing-listener", Permission: PermissionPublic, Scope: ScopeService, Access: map[ConsoleState]RouteAccess{StateFull: {Authentication: AuthenticationNone, Transports: []RequestTransport{TransportTLS}}}},
		{Method: http.MethodGet, Pattern: "/missing-states", Permission: PermissionPublic, Scope: ScopeService, Listeners: []ListenerIdentity{ListenerDirect}},
	}
	for _, policy := range tests {
		if err := validateRoutePolicy(policy); err == nil {
			t.Fatalf("policy %#v was accepted", policy)
		}
	}
}

func TestBootstrapHidesFullRoutesBeforeMethodAndAuthentication(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	authorizeCalls := 0
	handler, err := NewHandlerWithSecurity(registry, func(string) QueryService { return &fakeQueryService{} }, SecurityOptions{
		InitialState: StateBootstrap,
		HostAllowed:  func(*http.Request) bool { return true },
		Authorize: func(*http.Request, AuthorizationRequest) (Principal, error) {
			authorizeCalls++
			return Principal{ID: "forged", Role: "owner"}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/main/status", nil)
	request.Header.Set("X-Forwarded-User", "forged")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("response = %d, %s", response.Code, response.Body.String())
	}
	if authorizeCalls != 0 {
		t.Fatalf("hidden route invoked authorizer %d times", authorizeCalls)
	}
}

func TestFullPlaintextHidesTLSOnlyRoute(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	handler, err := NewHandlerWithSecurity(registry, func(string) QueryService { return &fakeQueryService{} }, SecurityOptions{
		InitialState: StateFull,
		HostAllowed:  func(*http.Request) bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/main/status", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("response = %d, %s", response.Code, response.Body.String())
	}
}

func TestDirectListenerStripsForgedIdentityHeaders(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	var observed string
	handler, err := NewHandlerWithSecurity(registry, func(string) QueryService { return &fakeQueryService{} }, SecurityOptions{
		InitialState: StateFull,
		HostAllowed:  func(*http.Request) bool { return true },
		Listener:     ListenerDirect,
		Authorize: func(request *http.Request, _ AuthorizationRequest) (Principal, error) {
			observed = request.Header.Get("X-Forwarded-User")
			if observed != "" {
				return Principal{ID: observed, Role: "owner"}, nil
			}
			return Principal{}, ErrUnauthenticated
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/main/status", nil)
	request.TLS = &tls.ConnectionState{}
	request.Header.Set("X-Forwarded-User", "forged-owner")
	request.Header.Set(proxySubjectHeader, "forged-subject")
	request.Header.Set(proxyAssertionHeader, "forged-assertion")
	request.Header.Set("Forwarded", "for=127.0.0.1;proto=https")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("response = %d, %s", response.Code, response.Body.String())
	}
	if observed != "" {
		t.Fatalf("authorizer observed forged identity %q", observed)
	}
	if request.Header.Get(proxySubjectHeader) != "" || request.Header.Get(proxyAssertionHeader) != "" {
		t.Fatal("direct listener retained trusted-proxy identity headers")
	}
}

func TestAuthorizationErrorsHaveStableBoundaries(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		code int
	}{
		{name: "unauthenticated", err: ErrUnauthenticated, code: http.StatusUnauthorized},
		{name: "forbidden", err: ErrForbidden, code: http.StatusForbidden},
		{name: "unavailable", err: errors.New("store offline"), code: http.StatusInternalServerError},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry, _ := testRegistry(t, "main")
			handler, err := NewHandlerWithSecurity(registry, func(string) QueryService { return &fakeQueryService{} }, SecurityOptions{
				InitialState: StateFull,
				HostAllowed:  func(*http.Request) bool { return true },
				Authorize:    func(*http.Request, AuthorizationRequest) (Principal, error) { return Principal{}, test.err },
			})
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/main/status", nil)
			request.TLS = &tls.ConnectionState{}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != test.code {
				t.Fatalf("response = %d, %s", response.Code, response.Body.String())
			}
		})
	}
}
