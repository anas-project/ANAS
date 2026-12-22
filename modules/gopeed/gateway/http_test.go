package gateway

import (
	"context"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixedUnixProxyDropsIdentityHeadersAndPrivateResponses(t *testing.T) {
	// macOS' test temp prefix can exceed sockaddr_un's path limit.
	dir, err := os.MkdirTemp("/tmp", "gpd-proxy-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Token") != strings.Repeat("a", 64) || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Target-Uri") != "" || r.Header.Get("X-Anas-User") != "" {
			t.Error("client selected authority or backend")
		}
		w.Header().Set("Location", "/login?key="+r.Header.Get("X-Api-Token"))
		w.Header().Set("X-Info", "token="+r.Header.Get("X-Api-Token"))
		w.Header().Set("Cache-Control", "public")
		w.Header().Set("Set-Cookie", "backend-secret")
		w.Header().Set("X-Api-Token", strings.Repeat("a", 64))
		io.WriteString(w, "private-file")
	})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Shutdown(context.Background()) })
	raw, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := config.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	g := New(Config{Policy: policy, Instances: []Instance{{Anchor: policy.Users["record_a"].Anchor, Socket: socket, Token: strings.Repeat("a", 64)}}}, nil, nil, nil)
	r := httptest.NewRequest("GET", "https://downloads.example/fs/tasks/own/file", nil)
	r.Header.Set("Authorization", "Bearer forged")
	r.Header.Set("Cookie", "admin=fixture")
	r.Header.Set("X-Api-Token", "forged")
	r.Header.Set("X-Target-Uri", "https://other")
	r.Header.Set("X-Anas-User", "other")
	w := httptest.NewRecorder()
	g.proxies[policy.Users["record_a"].Anchor].ServeHTTP(w, r)
	if w.Header().Get("Location") != "" || w.Header().Get("X-Info") != "" || w.Code != 200 || w.Body.String() != "private-file" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Set-Cookie") != "" || w.Header().Get("X-Api-Token") != "" {
		t.Fatal("private proxy boundary failed")
	}
}
