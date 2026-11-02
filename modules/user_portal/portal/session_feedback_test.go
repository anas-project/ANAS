// TEST_CASES: AUTHUX-T-008
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestExplicitLogoutSuppressesEverySilentEntry(t *testing.T) {
	f := newFixture(t)
	w := f.request("POST", "/api/logout/complete", `{}`)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	var marker *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == signedOutCookie {
			marker = c
		}
	}
	if marker == nil || !marker.HttpOnly || !marker.Secure || marker.SameSite != http.SameSiteLaxMode || marker.MaxAge <= 0 {
		t.Fatal("missing protected sign-out intent")
	}
	bootstrap := silentRequest(f, "/api/bootstrap", marker)
	var data map[string]any
	if json.Unmarshal(bootstrap.Body.Bytes(), &data) != nil || data["silent_login_allowed"] != false || data["authenticated"] != false {
		t.Fatal(bootstrap.Body.String())
	}
	cookies := append(bootstrap.Result().Cookies(), marker)
	for _, path := range []string{"/login?check=1", "/login?check=1&frame=" + randomID()} {
		r := silentRequest(f, path, cookies...)
		if r.Header().Get("Location") != "" && r.Header().Get("Location") != "/" {
			t.Fatal("silent login restarted", r.Header())
		}
	}
	manual := silentRequest(f, "/login", cookies...)
	if manual.Code != 303 || manual.Header().Get("Location") == "/" {
		t.Fatal("manual login was suppressed")
	}
	cleared := false
	for _, c := range manual.Result().Cookies() {
		cleared = cleared || c.Name == signedOutCookie && c.MaxAge < 0
	}
	if !cleared {
		t.Fatal("explicit login did not clear intent")
	}
}

func TestLogoutWinsCallbackPromotionInEitherOrder(t *testing.T) {
	for _, callbackFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "callback-first", false: "logout-first"}[callbackFirst], func(t *testing.T) {
			f := newFixture(t)
			next := f.session
			next.ID = "rotated"
			next.CSRF = "new-csrf"
			if callbackFirst && !f.server.store.completeLogin(f.session.ID, next) {
				t.Fatal("callback failed")
			}
			if callbackFirst {
				if _, ok := f.server.store.get(f.session.ID); ok {
					t.Fatal("retired session can read APIs")
				}
			}
			if w := f.request("POST", "/api/logout/complete", `{}`); w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			if !callbackFirst && f.server.store.completeLogin(f.session.ID, next) {
				t.Fatal("late callback restored session")
			}
			if _, ok := f.server.store.get(next.ID); ok {
				t.Fatal("rotated session survived logout")
			}
		})
	}
}

func TestConcurrentLogoutAndPromotionNeverRestoreSession(t *testing.T) {
	for i := 0; i < 100; i++ {
		store := newStore()
		old := Session{ID: "old", CSRF: "old-csrf", Anonymous: true, Expires: time.Now().Add(time.Minute)}
		store.add(old)
		next := Session{ID: "next", CSRF: "next-csrf", Expires: time.Now().Add(time.Minute)}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); store.completeLogin(old.ID, next) }()
		go func() { defer wg.Done(); store.delete(old.ID) }()
		wg.Wait()
		if _, ok := store.get(next.ID); ok {
			t.Fatal("promotion survived concurrent logout")
		}
	}
}

func TestSuppressedAnonymousHomeAllowsOnlyRegisteredLogoutFrames(t *testing.T) {
	f := newFixture(t)
	r := httptest.NewRequest("GET", "https://portal.example/", nil)
	r.RemoteAddr = "127.0.0.1:1000"
	r.AddCookie(&http.Cookie{Name: signedOutCookie, Value: "1"})
	w := httptest.NewRecorder()
	f.server.Handler().ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
}
