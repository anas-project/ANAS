package main

// Supplemental HTTP regression; this fake store does not prove DB isolation.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

type fakeStore struct {
	repository
	owner       string
	token       string
	revoked     bool
	unavailable bool
	seenOwner   string
}

func (s *fakeStore) CurrentSession(_ context.Context, token string) (ledger.Session, error) {
	if s.unavailable {
		return ledger.Session{}, errors.New("database secret must not leak")
	}
	if token != s.token || s.revoked {
		return ledger.Session{}, ledger.ErrUnauthorized
	}
	return ledger.Session{LedgerID: s.owner, Issuer: "https://iam.example", Subject: "person", Expires: time.Now().Add(time.Hour)}, nil
}
func (s *fakeStore) RevokeSession(context.Context, string) error { s.revoked = true; return nil }
func (s *fakeStore) List(_ context.Context, owner string, _ int) ([]ledger.Transaction, error) {
	s.seenOwner = owner
	return []ledger.Transaction{}, nil
}
func (s *fakeStore) Get(_ context.Context, owner, id string) (ledger.Transaction, error) {
	s.seenOwner = owner
	return ledger.Transaction{}, ledger.ErrNotFound
}
func (s *fakeStore) Material(_ context.Context, owner, id string) (ledger.Material, error) {
	s.seenOwner = owner
	return ledger.Material{}, ledger.ErrNotFound
}

type fakeIAM struct {
	identityProvider
	store *fakeStore
}

func (i *fakeIAM) LogoutURL(state string) string {
	if !i.store.revoked {
		panic("IAM logout attempted before local revocation")
	}
	return "https://iam.example/logout?state=" + state
}
func fixtureHandler() (http.Handler, *fakeStore) {
	s := &fakeStore{owner: ledger.NewID(), token: ledger.Secret()}
	return newHandler(Config{URL: "https://bookkeeping.example", Issuer: "https://iam.example"}, s, &fakeIAM{store: s}), s
}
func request(h http.Handler, method, path, token, body, origin string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://bookkeeping.example"+path, strings.NewReader(body))
	if token != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHTTPUsesSessionOwner(t *testing.T) {
	h, s := fixtureHandler()
	for _, path := range []string{"/api/transactions?ledger_id=another", "/api/transactions/" + ledger.NewID(), "/api/materials/" + ledger.NewID()} {
		w := request(h, "GET", path, s.token, "", "")
		if w.Code != 200 && w.Code != 404 {
			t.Fatal(w.Code)
		}
		if s.seenOwner != s.owner {
			t.Fatal("request chose ownership")
		}
	}
	for _, path := range []string{"/api/me", "/api/transactions", "/api/categories", "/api/materials/" + ledger.NewID()} {
		if w := request(h, "GET", path, "", "", ""); w.Code != 401 {
			t.Fatal("anonymous access", w.Code)
		}
	}
	if w := request(h, "POST", "/api/transactions", s.token, "", ""); w.Code != 404 {
		t.Fatal("unapproved editing endpoint exists")
	}
	s.unavailable = true
	w := request(h, "GET", "/api/me", s.token, "", "")
	if w.Code != 503 || strings.Contains(w.Body.String(), "secret") {
		t.Fatal("database failure was not closed/redacted")
	}
}
func TestLogoutRequiresSameOriginCSRF(t *testing.T) {
	h, s := fixtureHandler()
	body := url.Values{"csrf": {ledger.CSRF(s.token)}}.Encode()
	for _, origin := range []string{"", "https://other.example"} {
		if w := request(h, "POST", "/logout", s.token, body, origin); w.Code != 400 || s.revoked {
			t.Fatal("foreign logout accepted")
		}
	}
	if w := request(h, "POST", "/logout", s.token, "csrf=wrong", "https://bookkeeping.example"); w.Code != 400 || s.revoked {
		t.Fatal("invalid CSRF accepted")
	}
	w := request(h, "POST", "/logout", s.token, body, "https://bookkeeping.example")
	if w.Code != 303 || !s.revoked {
		t.Fatal("logout failed")
	}
	if request(h, "GET", "/api/me", s.token, "", "").Code != 401 {
		t.Fatal("cookie remained usable")
	}
	for _, c := range w.Result().Cookies() {
		if !c.Secure || !c.HttpOnly || c.Path != "/" || c.SameSite != http.SameSiteLaxMode {
			t.Fatal("unsafe cookie")
		}
	}
}
func TestHTTPRejectsHostAndDuplicateCookie(t *testing.T) {
	h, s := fixtureHandler()
	r := httptest.NewRequest("GET", "https://other.example/api/me", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: s.token})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal("foreign host accepted")
	}
	r = httptest.NewRequest("GET", "https://bookkeeping.example/api/me", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: s.token})
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: s.token})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("duplicate cookie accepted")
	}
}
func TestConfigRejectsUnsafeFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	raw := `{"listen":"127.0.0.1:8080","url":"https://bookkeeping.example","database_url":"postgres://fixture","issuer":"https://iam.example","client_id":"bookkeeping","token_auth_method":"none"}`
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(path); err == nil {
		t.Fatal("public config accepted")
	}
	_ = os.Chmod(path, 0600)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(link); err == nil {
		t.Fatal("symlink accepted")
	}
	for _, bad := range []string{raw + ` {}`, strings.Replace(raw, "https://iam.example", "http://iam.example", 1), strings.Replace(raw, `"token_auth_method":"none"`, `"token_auth_method":"client_secret_basic"`, 1), strings.Replace(raw, `"token_auth_method":"none"`, `"token_auth_method":"none","unknown":true`, 1)} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadConfig(path); err == nil {
			t.Fatal("unsafe configuration accepted")
		}
	}
}
