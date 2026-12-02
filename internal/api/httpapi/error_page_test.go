package httpapi

// REQUIREMENTS: CONSOLEUX-R-052

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBrowserNavigationErrorsRenderAnHTMLPage(t *testing.T) {
	systemState, err := newSystemHTTPState(SystemOptions{CanonicalHTTPSOrigin: "https://anas.example:8443"})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := newHandler(nil, nil, SecurityOptions{
		InitialState: StateFull,
		HostAllowed:  func(*http.Request) bool { return true },
	}, nil, nil, nil, nil, nil, nil, systemState)
	if err != nil {
		t.Fatal(err)
	}
	serve := func(method, path string, headers map[string]string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, nil)
		request.TLS = &tls.ConnectionState{}
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}

	page := serve(http.MethodGet, "/missing", map[string]string{"Sec-Fetch-Dest": "document", "Accept-Language": "zh-CN,zh;q=0.9"})
	if page.Code != http.StatusNotFound {
		t.Fatalf("status = %d", page.Code)
	}
	if got := page.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("Content-Type = %q", got)
	}
	body := page.Body.String()
	for _, want := range []string{"data-problem-page", `lang="zh-CN"`, "无法打开此页面", "<code>not_found</code>", `href="/"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("page omitted %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<script") || strings.Contains(body, `"api_version"`) {
		t.Fatalf("page carries script or JSON:\n%s", body)
	}
	csp := page.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "style-src 'sha256-") || strings.Contains(csp, "unsafe-inline") {
		t.Fatalf("CSP = %q", csp)
	}

	// Without Sec-Fetch-Dest an HTML Accept header marks the page load.
	if got := serve(http.MethodGet, "/missing", map[string]string{"Accept": "text/html,application/xhtml+xml"}); !strings.Contains(got.Body.String(), "This page cannot be opened") {
		t.Fatalf("Accept-only navigation body = %s", got.Body.String())
	}
	head := serve(http.MethodHead, "/missing", map[string]string{"Sec-Fetch-Dest": "document"})
	if head.Code != http.StatusNotFound || head.Body.Len() != 0 {
		t.Fatalf("HEAD = %d with %d bytes", head.Code, head.Body.Len())
	}

	// API calls and script fetches keep the problem JSON the console parses.
	for name, response := range map[string]*httptest.ResponseRecorder{
		"api":   serve(http.MethodGet, "/api/v1/missing", map[string]string{"Sec-Fetch-Dest": "document", "Accept": "text/html"}),
		"fetch": serve(http.MethodGet, "/missing", map[string]string{"Sec-Fetch-Dest": "empty", "Accept": "text/html"}),
		"post":  serve(http.MethodPost, "/missing", map[string]string{"Accept": "text/html"}),
	} {
		if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/problem+json") {
			t.Fatalf("%s Content-Type = %q", name, got)
		}
	}

	// A successful page load passes through untouched.
	root := serve(http.MethodGet, "/", map[string]string{"Sec-Fetch-Dest": "document"})
	if root.Code != http.StatusOK || !strings.Contains(root.Body.String(), "ANAS Console") {
		t.Fatalf("root = %d", root.Code)
	}
}
