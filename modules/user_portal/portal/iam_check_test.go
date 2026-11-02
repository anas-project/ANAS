// TEST_CASES: PORTALSSO-T-001
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func frameFixture(t *testing.T) (*fixture, Flow) {
	t.Helper()
	f := newFixture(t)
	f.session.Anonymous = true
	f.session.Authentication = Authentication{}
	f.server.store.add(f.session)
	flow := Flow{State: randomID(), Nonce: randomID(), Verifier: randomID(), Cookie: randomID(), FrameNonce: randomID(), Session: f.session.ID, Silent: true, Expires: time.Now().Add(time.Minute)}
	f.server.store.addFlow(flow)
	return f, flow
}
func frameCallback(f *fixture, flow Flow, query string) *httptest.ResponseRecorder {
	return silentRequest(f, "/oidc/callback?state="+flow.State+query, &http.Cookie{Name: checkFlowCookie(flow), Value: flow.Cookie}, &http.Cookie{Name: sessionCookie, Value: f.session.ID})
}
func approveFrame(t *testing.T, f *fixture, flow Flow) {
	t.Helper()
	at := time.Now().Add(-20 * time.Minute).Unix()
	f.claims = map[string]any{"iss": f.iam.URL, "sub": f.person.Anchor, "aud": "portal", "nonce": flow.Nonce, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(), "auth_time": at}
	response := frameCallback(f, flow, "&code=code")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"status":"authorized"`) {
		t.Fatal(response.Code, response.Body.String())
	}
	for _, c := range response.Result().Cookies() {
		if c.Name == sessionCookie {
			t.Fatal("iframe authenticated without the parent")
		}
	}
	if old, ok := f.server.store.get(f.session.ID); !ok || !old.Anonymous {
		t.Fatal("anonymous session was replaced before confirmation")
	}
	for _, s := range []string{"backend-access-token", "id_token", flow.State, flow.Nonce, "code=code"} {
		if strings.Contains(response.Body.String(), s) {
			t.Fatal("credential leaked in iframe result", s)
		}
	}
}
func TestIAMFrameBoundFallbackAndCookieIsolation(t *testing.T) {
	for _, code := range []string{"login_required", "interaction_required", "consent_required", "account_selection_required", "server_error"} {
		t.Run(code, func(t *testing.T) {
			f, flow := frameFixture(t)
			response := frameCallback(f, flow, "&error="+code)
			want := "required"
			if code == "server_error" {
				want = "failed"
			}
			if response.Code != 200 || response.Header().Get("Location") != "" || !strings.Contains(response.Body.String(), `"status":"`+want+`"`) || !strings.Contains(response.Body.String(), flow.FrameNonce) {
				t.Fatal(response.Code, response.Body.String())
			}
			if !strings.Contains(response.Header().Get("Content-Security-Policy"), "frame-ancestors 'self'") {
				t.Fatal("missing scoped frame permission")
			}
			for _, c := range response.Result().Cookies() {
				if c.Name == flowCookie || c.Name == sessionCookie {
					t.Fatal("normal login or portal cookie changed")
				}
			}
			if frameCallback(f, flow, "&error="+code).Code != 401 {
				t.Fatal("replayed callback accepted")
			}
			if !strings.Contains(f.request("GET", "/", "").Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
				t.Fatal("business page became frameable")
			}
		})
	}
}
func TestIAMFrameStartValidationAndActiveSession(t *testing.T) {
	f, _ := frameFixture(t)
	nonce := randomID()
	response := f.request("GET", "/login?check=1&frame="+nonce, "")
	destination, _ := url.Parse(response.Header().Get("Location"))
	if response.Code != 303 || destination.Query().Get("prompt") != "none" {
		t.Fatal("missing native silent authorization")
	}
	for _, c := range response.Result().Cookies() {
		if c.Name != flowCookie+"_"+nonce || !c.HttpOnly || !c.Secure {
			t.Fatal("incorrect frame binding", c.Name)
		}
	}
	for _, query := range []string{"frame=", "frame=bad&check=1", "frame=" + nonce, "frame=" + nonce + "&check=1&frame=" + nonce, "frame=" + nonce + "&check=1&check=0"} {
		if f.request("GET", "/login?"+query, "").Code != 400 {
			t.Fatal("invalid frame request accepted", query)
		}
	}
	f.session.Anonymous = false
	f.server.store.add(f.session)
	response = f.request("GET", "/login?check=1&frame="+nonce, "")
	if response.Code != 200 || !strings.Contains(response.Body.String(), `"status":"current"`) {
		t.Fatal("active session restarted")
	}
}
func TestIAMFrameConfirmationRotatesSessionAndKeepsAuthenticationTime(t *testing.T) {
	f, flow := frameFixture(t)
	approveFrame(t, f, flow)
	response := f.request("POST", "/api/login-check/complete", `{"nonce":"`+flow.FrameNonce+`"}`)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var data struct {
		Authenticated bool
		CSRF          string
	}
	json.Unmarshal(response.Body.Bytes(), &data)
	if !data.Authenticated || data.CSRF == "" {
		t.Fatal("missing authenticated response")
	}
	if _, ok := f.server.store.get(f.session.ID); ok {
		t.Fatal("old session still active")
	}
	var completed Session
	for _, c := range response.Result().Cookies() {
		if c.Name == sessionCookie {
			completed, _ = f.server.store.get(c.Value)
		}
	}
	if completed.ID == "" || completed.ID == f.session.ID || completed.Anonymous || time.Since(completed.AuthTime) < 19*time.Minute || f.server.recentSession(completed) {
		t.Fatal("authentication was freshened or session not rotated")
	}
	if _, ok := f.server.store.completeIAMCheck(flow.FrameNonce, f.session.ID, "replay"); ok {
		t.Fatal("confirmation replay accepted")
	}
}
func TestIAMFrameRejectsWrongBrowserCSRFExpiryAndLateResults(t *testing.T) {
	for _, scenario := range []string{"browser", "csrf", "expiry", "logout", "manual-login", "malformed", "content-type", "directory-disabled", "directory-replaced", "iam-unavailable", "backchannel"} {
		t.Run(scenario, func(t *testing.T) {
			f, flow := frameFixture(t)
			approveFrame(t, f, flow)
			body := `{"nonce":"` + flow.FrameNonce + `"}`
			r := httptest.NewRequest("POST", "https://portal.example/api/login-check/complete", strings.NewReader(body))
			r.RemoteAddr = "127.0.0.1:1000"
			r.Header.Set("Origin", "https://portal.example")
			r.Header.Set("X-CSRF-Token", f.session.CSRF)
			r.Header.Set("Content-Type", "application/json")
			switch scenario {
			case "browser":
				f.session = Session{ID: "other", CSRF: "other-csrf", Anonymous: true, Expires: time.Now().Add(time.Minute)}
				f.server.store.add(f.session)
				r.Header.Set("X-CSRF-Token", f.session.CSRF)
			case "csrf":
				r.Header.Set("Origin", "https://evil.example")
			case "expiry":
				pending := f.server.store.flows["check:"+flow.FrameNonce]
				pending.Expires = time.Now().Add(-time.Second)
				f.server.store.flows[pending.State] = pending
			case "logout":
				f.server.store.delete(f.session.ID)
			case "manual-login":
				f.session.Anonymous = false
				f.server.store.add(f.session)
			case "malformed":
				r.Body = http.NoBody
			case "content-type":
				r.Header.Set("Content-Type", "text/plain")
			case "directory-disabled":
				person := f.directory.people[f.person.Anchor]
				person.Disabled = true
				f.directory.people[person.Anchor] = person
			case "directory-replaced":
				person := f.directory.people[f.person.Anchor]
				person.GUID = "replacement-guid"
				f.directory.people[person.Anchor] = person
			case "iam-unavailable":
				f.iam.Close()
			case "backchannel":
				f.server.store.revoke(f.person.Anchor, "", "pending-revocation", time.Now().Add(time.Minute))

			}
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.session.ID})
			response := httptest.NewRecorder()
			f.server.Handler().ServeHTTP(response, r)
			if response.Code == 200 {
				t.Fatal("unsafe confirmation accepted", scenario)
			}
			for _, c := range response.Result().Cookies() {
				if c.Name == sessionCookie {
					t.Fatal("failure issued a session")
				}
			}
		})
	}
	for _, scenario := range []string{"logout-before-callback", "manual-before-callback", "other-frame-cookie"} {
		t.Run(scenario, func(t *testing.T) {
			f, flow := frameFixture(t)
			if scenario == "logout-before-callback" {
				f.server.store.delete(f.session.ID)
			} else if scenario == "manual-before-callback" {
				f.session.Anonymous = false
				f.server.store.add(f.session)
			} else {
				flow.Cookie = "wrong"
			}
			response := frameCallback(f, flow, "&code=code")
			if strings.Contains(response.Body.String(), `"status":"authorized"`) {
				t.Fatal("late result authorized")
			}
		})
	}
}
