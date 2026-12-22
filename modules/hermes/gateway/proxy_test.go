package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPrivateDashboardCookies(t *testing.T) {
	const origin = "https://dashboard.example"
	const name = "__Host-hermes_session_at"
	const owner = "11111111-1111-4111-8111-111111111111"
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "dashboard.example" || r.Header.Get("X-Forwarded-Proto") != "https" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Anas-Owner") != "" || r.Header.Get("X-Target-Uri") != "" || r.Header.Get("X-Real-IP") != "" {
			t.Error("untrusted identity")
		}
		w.Header().Set("X-Api-Token", "private")
		w.Header().Set("X-Anas-Owner", "private")
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "https://iam.example/authorize", http.StatusFound)
			return
		case "/unexpected":
			http.Redirect(w, r, "https://unknown.example/authorize", http.StatusFound)
			return
		case "/auth/callback":
			if len(r.Cookies()) != 0 {
				t.Error("client credentials passed")
			}
			for _, k := range []string{name, "unknown"} {
				http.SetCookie(w, &http.Cookie{Name: k, Value: "private", HttpOnly: true, Secure: true, Path: "/"})
			}
		case "/auth/logout", "/me":
			if len(r.Cookies()) != 1 || r.Header.Get("Cookie") != name+"=private" {
				t.Error("wrong private session")
			}
		case "/other":
			if len(r.Cookies()) != 0 {
				t.Error("cross-session credential")
			}
		}
		w.WriteHeader(204)
	}))
	defer backend.Close()
	first, end := context.WithCancel(t.Context())
	defer end()
	p, err := New(owner, strings.TrimPrefix(backend.URL, "http://"), origin, "https://iam.example/", func(w http.ResponseWriter, _ *http.Request) { end(); w.WriteHeader(202) })
	if err != nil {
		t.Fatal(err)
	}
	call := func(life context.Context, path string, want int) {
		t.Helper()
		method := "GET"
		if path == "/auth/logout" {
			method = "POST"
		}
		r := httptest.NewRequest(method, origin+path, nil)
		r.Header.Set("Origin", origin)
		r.Header.Set("Cookie", name+"=injected")
		r.Header.Set("Authorization", "Bearer injected")
		r.Header.Set("X-Anas-Owner", "other")
		r.Header.Set("X-Target-Uri", "https://unknown.example/")
		r.Header.Set("X-Real-IP", "192.0.2.1")
		w := httptest.NewRecorder()
		p.forward(w, r, life)
		if path == "/redirect" && w.Header().Get("Location") != "https://iam.example/authorize" {
			t.Fatal("missing issuer redirect")
		}
		if w.Code != want || w.Header().Get("X-Api-Token") != "" || w.Header().Get("X-Anas-Owner") != "" || len(w.Result().Cookies()) != 0 {
			t.Fatal(path, w.Code)
		}
	}
	call(first, "/redirect", 302)
	call(first, "/unexpected", 502)
	call(first, "/auth/callback", 204)
	call(first, "/me", 204)
	call(t.Context(), "/other", 204)
	call(first, "/auth/logout", 202)
	call(first, "/me", 401)
	deadline := time.Now().Add(time.Second)
	for {
		if _, ok := p.jars.Load(first); !ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("retained cookies")
		}
		time.Sleep(time.Millisecond)
	}
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest("GET", origin+"/auth/callback", nil))
	if w.Code != 403 {
		t.Fatal("unverified callback")
	}
}

func TestDashboardRequiresAuthenticatedSessionBeforeProvision(t *testing.T) {
	h := Handler{Provision: func(context.Context) (string, error) { t.Fatal("provision before authentication"); return "", nil }, MemoryBytes: 1 << 30}
	r := httptest.NewRequest(http.MethodGet, "https://agent.example/", nil)
	r.Header.Set("X-Anas-Owner", "11111111-1111-4111-8111-111111111111")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}
