package main

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGatewayStartup(t *testing.T) {
	dir := t.TempDir()
	issuer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		base := "https://" + r.Host
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"issuer": base, "authorization_endpoint": base + "/authorize", "token_endpoint": base + "/token", "jwks_uri": base + "/keys"})
	}))
	defer issuer.Close()
	for k, v := range map[string]string{"ORIGIN": "https://agent.fixture.test", "SERVICE_URL": issuer.URL, "ISSUER": issuer.URL, "DEPLOYMENT": "dep-test", "WORKSPACE": "main", "MEMORY_MIB": "1024", "IDLE_SECONDS": "300", "MAX_USERS": "2", "MAX_RUNNING": "1", "BUDGET_MIB": "1280", "CONTROLLER_MIB": "128", "REVOKE_SECONDS": "30"} {
		t.Setenv(k, v)
	}
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: issuer.Certificate().Raw})
	for k, b := range map[string][]byte{"ca.pem": ca, "instance-registry.json": []byte(`{"module":"hermes","people":{}}`)} {
		if err := os.WriteFile(filepath.Join(dir, k), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	base := "http://" + listener.Addr().String()
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- run(ctx, dir, filepath.Join(dir, "auth"), listener) }()
	client := http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, test := range []struct {
		path   string
		status int
	}{{"/_anas/health", 200}, {"/", 303}, {"/api/health", 401}, {"/oidc/login", 303}} {
		req, _ := http.NewRequest("GET", base+test.path, nil)
		req.Host = "agent.fixture.test"
		r, e := client.Do(req)
		if e != nil {
			select {
			case err := <-done:
				t.Fatal("startup", err)
			default:
				t.Fatal(e)
			}
		}
		r.Body.Close()
		if r.StatusCode != test.status {
			t.Fatal(test.path, r.StatusCode)
		}
		if test.path == "/oidc/login" {
			target, e := r.Location()
			if e != nil || target.Scheme+"://"+target.Host != issuer.URL || target.Query().Get("client_id") != "anas-hermes" || target.Query().Get("redirect_uri") != "https://agent.fixture.test/oidc/callback" {
				t.Fatal("wrong callback")
			}
		}
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
