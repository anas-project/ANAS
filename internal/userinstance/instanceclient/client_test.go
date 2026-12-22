package instanceclient

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"github.com/anas-project/ANAS/internal/userinstance"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fixture(t *testing.T, client *http.Client) Options {
	t.Helper()
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("fixture-token-one\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return Options{Module: "gopeed", Origin: "https://anas.example", Workspace: "main", DeploymentID: "dep-001", TokenFile: path, HTTPClient: client}
}

func resultJSON() string {
	return `{"deployment_id":"dep-001","instance":"private-1","state":"running","health":"healthy","limits_prepared":true,"limits_ready":true,"generation":"` + strings.Repeat("a", 64) + `"}`
}

func TestClientRejectsUntrustedWiringAndRequests(t *testing.T) {
	base := fixture(t, http.DefaultClient)
	for _, origin := range []string{"http://anas.example", "https://u:p@anas.example", "https://anas.example/path", "https://anas.example?", "https://anas.example#fragment"} {
		o := base
		o.Origin = origin
		if _, err := NewClient(o); !errors.Is(err, ErrConfig) {
			t.Errorf("accepted origin %q", origin)
		}
	}
	for _, change := range []func(*Options){func(o *Options) { o.Workspace = "../other" }, func(o *Options) { o.Module = "" }, func(o *Options) { o.Module = "../gopeed" }, func(o *Options) { o.Module = "Gopeed" }, func(o *Options) { o.Module = "a/b" }, func(o *Options) { o.DeploymentID = "../other" }, func(o *Options) { o.TokenFile = "token" }, func(o *Options) { o.HTTPClient = nil }} {
		o := base
		change(&o)
		if _, err := NewClient(o); !errors.Is(err, ErrConfig) {
			t.Fatal("accepted invalid wiring")
		}
	}
	var calls atomic.Int64
	base.HTTPClient = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { calls.Add(1); return nil, errors.New("unexpected") })}
	c, err := NewClient(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []struct {
		instance, action, generation string
		timeout                      int64
	}{
		{"../other", "inspect", "", 1}, {"private-1", "remove", "", 1}, {"private-1", "start", "", 1},
		{"private-1", "stop", strings.Repeat("a", 64), 0}, {"private-1", "inspect", "", 301},
	} {
		if _, err := c.Control(t.Context(), request.instance, request.action, request.generation, request.timeout); !errors.Is(err, ErrRequest) {
			t.Fatal("accepted invalid action")
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid request reached transport")
	}
}

func TestClientStrictBoundedResultsAndSafeFailures(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		want       error
	}{
		{"valid", resultJSON(), 200, nil},
		{"wrong_instance", strings.Replace(resultJSON(), "private-1", "private-2", 1), 200, ErrUnknown},
		{"wrong_deployment", strings.Replace(resultJSON(), "dep-001", "dep-002", 1), 200, ErrUnknown},
		{"duplicate", strings.Replace(resultJSON(), `"instance":`, `"instance":"other","instance":`, 1), 200, ErrUnknown},
		{"unknown_field", strings.Replace(resultJSON(), `"state":`, `"secret":"fixture-secret","state":`, 1), 200, ErrUnknown},
		{"missing_health", strings.Replace(resultJSON(), `"health":"healthy",`, "", 1), 200, ErrUnknown},
		{"generation", strings.Replace(resultJSON(), strings.Repeat("a", 64), "invalid", 1), 200, ErrUnknown},
		{"state", strings.Replace(resultJSON(), "running", "unknown", 1), 200, ErrUnknown},
		{"null", `null`, 200, ErrUnknown}, {"trailing", resultJSON() + ` {}`, 200, ErrUnknown},
		{"oversized", strings.Repeat(" ", 4097) + resultJSON(), 200, ErrUnknown},
		{"denied", `fixture-secret-private-error`, 403, ErrDenied},
		{"unauthorized", `fixture-secret-private-error`, 401, ErrDenied},
		{"conflict", `fixture-secret-private-error`, 409, ErrUnknown},
		{"failed", `fixture-secret-private-error`, 503, ErrUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls int
			o := fixture(t, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body)), Request: r}, nil
			})})
			c, err := NewClient(o)
			if err != nil {
				t.Fatal(err)
			}
			_, err = c.Control(t.Context(), "private-1", "start", strings.Repeat("a", 64), 1)
			if !errors.Is(err, tc.want) || calls != 1 {
				t.Fatalf("err=%v calls=%d", err, calls)
			}
			if err != nil && strings.Contains(err.Error(), "fixture-secret") {
				t.Fatal("private body leaked")
			}
		})
	}
	var calls int
	o := fixture(t, &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, errors.New("fixture-secret-transport-error")
	})})
	c, _ := NewClient(o)
	if _, err := c.Control(t.Context(), "private-1", "stop", strings.Repeat("a", 64), 1); !errors.Is(err, ErrUnknown) || calls != 1 {
		t.Fatal("lost mutation reply was retried or leaked")
	}
}

func TestClientTLSRotationRedirectsAndCookies(t *testing.T) {
	var calls atomic.Int64
	var mode atomic.Int64
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := calls.Add(1)
		if r.URL.Path != "/api/v1/service/workspaces/main/applications/gopeed/instances/private-1/actions/inspect" || r.Method != "POST" || r.Header.Get("Cookie") != "" {
			t.Error("wrong scope or browser cookies forwarded")
		}
		want := "Bearer fixture-token-one"
		if call > 1 {
			want = "Bearer fixture-token-two"
		}
		if r.Header.Get("Authorization") != want {
			t.Error("token not reloaded")
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["deployment_id"] != "dep-001" || body["timeout_seconds"] != float64(1) || len(body["request_id"].(string)) != 32 {
			t.Error("invalid API body")
		}
		if mode.Load() == 1 {
			http.Redirect(w, r, "/stolen", 307)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, resultJSON())
	}))
	defer server.Close()
	hc := server.Client()
	hc.Jar, _ = cookiejar.New(nil)
	u, _ := url.Parse(server.URL)
	hc.Jar.SetCookies(u, []*http.Cookie{{Name: "admin", Value: "fixture-admin-cookie"}})
	o := fixture(t, hc)
	o.Origin = server.URL
	c, err := NewClient(o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.Control(t.Context(), "private-1", "inspect", "", 1); err != nil {
		t.Fatal(err)
	}
	newPath := o.TokenFile + ".next"
	if err := os.WriteFile(newPath, []byte("fixture-token-two\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(newPath, o.TokenFile); err != nil {
		t.Fatal(err)
	}
	if _, err = c.Control(t.Context(), "private-1", "inspect", "", 1); err != nil {
		t.Fatal(err)
	}
	mode.Store(1)
	if _, err = c.Control(t.Context(), "private-1", "inspect", "", 1); !errors.Is(err, ErrUnknown) || calls.Load() != 3 {
		t.Fatal("redirect followed")
	}
	// A client without the test CA must still reject the server certificate.
	o.HTTPClient = &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}}
	untrusted, _ := NewClient(o)
	if _, err = untrusted.Control(t.Context(), "private-1", "inspect", "", 1); !errors.Is(err, ErrUnknown) || calls.Load() != 3 {
		t.Fatal("untrusted TLS accepted")
	}
}

func TestTokenFileFailuresDenyBeforeNetwork(t *testing.T) {
	for _, kind := range []string{"missing", "symlink", "directory", "oversized", "empty", "newline", "control"} {
		t.Run(kind, func(t *testing.T) {
			o := fixture(t, &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
				t.Error("bad token reached network")
				return nil, context.Canceled
			})})
			if err := os.Remove(o.TokenFile); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "symlink":
				target := o.TokenFile + ".real"
				os.WriteFile(target, []byte("fixture-token"), 0600)
				os.Symlink(target, o.TokenFile)
			case "directory":
				os.Mkdir(o.TokenFile, 0700)
			case "oversized":
				os.WriteFile(o.TokenFile, []byte(strings.Repeat("a", 4097)), 0600)
			case "empty":
				os.WriteFile(o.TokenFile, nil, 0600)
			case "newline":
				os.WriteFile(o.TokenFile, []byte("token\nother"), 0600)
			case "control":
				os.WriteFile(o.TokenFile, []byte("token\x00other"), 0600)
			}
			c, _ := NewClient(o)
			if _, err := c.Control(t.Context(), "private-1", "inspect", "", 1); !errors.Is(err, ErrDenied) {
				t.Fatal("bad token accepted")
			}
		})
	}
}

func TestClientReadsCurrentDeploymentAcrossAtomicProjectionReplacement(t *testing.T) {
	var observed []string
	o := fixture(t, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		var request struct {
			Deployment string `json:"deployment_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		observed = append(observed, request.Deployment)
		body := strings.Replace(resultJSON(), "dep-001", request.Deployment, 1)
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	o.DeploymentFile = filepath.Join(t.TempDir(), "deployment-id")
	if err := os.WriteFile(o.DeploymentFile, []byte("dep-001"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := NewClient(o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Control(t.Context(), "private-1", "inspect", "", 1); err != nil {
		t.Fatal(err)
	}
	next := o.DeploymentFile + ".next"
	if err := os.WriteFile(next, []byte("dep-002"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, o.DeploymentFile); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Control(t.Context(), "private-1", "inspect", "", 1); err != nil {
		t.Fatal(err)
	}
	if len(observed) != 2 || observed[0] != "dep-001" || observed[1] != "dep-002" {
		t.Fatal("retained client used stale deployment")
	}
}

func TestClientAddressesOnlyTheConfiguredModule(t *testing.T) {
	var paths []string
	base := fixture(t, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(resultJSON()))}, nil
	})})
	base.Module = "hermes_agent"
	c, err := NewClient(base)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Control(context.Background(), "private-1", "inspect", "", 5)
	if len(paths) != 1 || paths[0] != "/api/v1/service/workspaces/main/applications/hermes_agent/instances/private-1/actions/inspect" {
		t.Fatalf("paths = %q", paths)
	}
}

func TestProvisionOnlyForAuthenticatedSubject(t *testing.T) {
	const anchor = "11111111-1111-1111-1111-111111111111"
	const id = "u-11111111111111111111111111111111"
	calls := 0
	client, err := NewClient(fixture(t, &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		raw, err := io.ReadAll(r.Body)
		if err != nil || string(raw) != `{"anchor":"`+anchor+`"}` || r.URL.Path != "/api/v1/service/workspaces/main/applications/gopeed/instances/provision" || r.Header.Get("Authorization") != "Bearer fixture-token-one" {
			t.Fatal("wrong scope")
		}
		result := `{"instance":"` + id + `"}`
		if calls > 1 {
			result = `{"instance":"../other"}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(result))}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Provision(t.Context()); !errors.Is(err, ErrDenied) || calls != 0 {
		t.Fatal("anonymous provisioning")
	}
	if got, err := client.provision(t.Context(), anchor); err != nil || got != id {
		t.Fatal(got, err)
	}
	if _, err := client.provision(t.Context(), anchor); !errors.Is(err, ErrUnknown) {
		t.Fatal("invalid service response")
	}
}

func TestProvisionEnrollmentLimit(t *testing.T) {
	for _, tc := range []struct {
		body string
		want error
	}{
		{`{"status":409,"code":"instance_enrollment_limit"}`, userinstance.ErrEnrollmentLimit},
		{`{"status":409,"code":"other"}`, ErrUnknown},
	} {
		client, err := NewClient(fixture(t, &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 409, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})}))
		if err != nil {
			t.Fatal(err)
		}
		if id, err := client.provision(t.Context(), "11111111-1111-1111-1111-111111111111"); id != "" || !errors.Is(err, tc.want) {
			t.Fatal(id, err)
		}
	}
}

func TestDashboardEndpointRequiresExplicitClient(t *testing.T) {
	var response string
	options := fixture(t, &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
	})})
	for _, dashboard := range []bool{false, true} {
		options.Dashboard = dashboard
		c, e := NewClient(options)
		if e != nil {
			t.Fatal(e)
		}
		for _, addr := range []string{"172.28.0.3:9119", "127.0.0.1:9119", "169.254.169.254:80", "[::1]:9119", "evil.test:9119", "172.28.0.3:0", "172.28.0.3:9119/path"} {
			response = strings.Replace(resultJSON(), `"limits_prepared":true,"limits_ready":true`, `"dashboard_endpoint":"`+addr+`"`, 1)
			r, err := c.Control(t.Context(), "private-1", "inspect", "", 10)
			want := dashboard && addr == "172.28.0.3:9119"
			if (err == nil) != want || r.Ready() != want {
				t.Fatal("route", dashboard, addr, err)
			}
		}
		response = resultJSON()
		if _, err := c.Control(t.Context(), "private-1", "inspect", "", 10); (err == nil) == dashboard {
			t.Fatal("wrong transport", dashboard)
		}
	}
}
