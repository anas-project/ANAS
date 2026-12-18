package gateway

// TEST_CASES: GPD-T-010
import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/anas-project/ANAS/modules/gopeed/config"
)

const fixtureIndex = "<!DOCTYPE html>\n<html>\n<head>\n  <title>Gopeed</title>\n</head>\n<body>\n<script src=\"flutter_bootstrap.js\" async></script>\n</body>\n</html>\n"

func shellProxy(t *testing.T, handler http.HandlerFunc) http.Handler {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "gpd-shell-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "api.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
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
	anchor := policy.Users["record_a"].Anchor
	g := New(Config{Policy: policy, Instances: []Instance{{Anchor: anchor, Socket: socket, Token: strings.Repeat("a", 64)}}}, nil, nil, nil)
	return g.proxies[anchor]
}

func TestOfficialIndexCarriesAccountShellOnly(t *testing.T) {
	proxy := shellProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && r.Method == "GET" {
			if r.Header.Get("Accept-Encoding") != "identity" {
				t.Error("index request may be compressed")
			}
			for _, header := range []string{"If-None-Match", "If-Modified-Since", "Range"} {
				if r.Header.Get(header) != "" {
					t.Errorf("index request kept %s", header)
				}
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("ETag", `"fixed"`)
		io.WriteString(w, fixtureIndex)
	})
	r := httptest.NewRequest("GET", "https://downloads.example/", nil)
	for header, value := range map[string]string{"Accept-Encoding": "gzip", "If-None-Match": `"fixed"`, "If-Modified-Since": "Mon, 02 Jan 2006 15:04:05 GMT", "Range": "bytes=0-1"} {
		r.Header.Set(header, value)
	}
	w := httptest.NewRecorder()
	proxy.ServeHTTP(w, r)
	body := w.Body.String()
	if w.Code != 200 || strings.Count(body, shellTag) != 1 || !strings.Contains(body, shellTag+"</head>") || w.Header().Get("ETag") != "" || w.Header().Get("Content-Length") != "" && w.Header().Get("Content-Length") != strconv.Itoa(len(body)) {
		t.Fatalf("index shell injection failed: %d %q", w.Code, body)
	}
	for _, path := range []string{"/main.dart.js", "/index.html", "/api/v1/tasks"} {
		w := httptest.NewRecorder()
		proxy.ServeHTTP(w, httptest.NewRequest("GET", "https://downloads.example"+path, nil))
		if strings.Contains(w.Body.String(), "/_anas/shell.js") {
			t.Fatalf("%s rewritten", path)
		}
	}
	w = httptest.NewRecorder()
	proxy.ServeHTTP(w, httptest.NewRequest("HEAD", "https://downloads.example/", nil))
	if w.Code != 200 {
		t.Fatal("HEAD index changed", w.Code)
	}
}

func TestOfficialIndexWithoutShellFailsClosed(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"encoded": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "gzip")
			io.WriteString(w, "binary")
		},
		"no head": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<body></body>")
		},
		"not html": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			io.WriteString(w, fixtureIndex)
		},
		"oversize": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, strings.Repeat(" ", 1<<20)+fixtureIndex)
		},
	} {
		w := httptest.NewRecorder()
		shellProxy(t, handler).ServeHTTP(w, httptest.NewRequest("GET", "https://downloads.example/", nil))
		if w.Code != 503 || strings.Contains(w.Body.String(), "flutter_bootstrap") {
			t.Fatalf("%s: index without shell served: %d", name, w.Code)
		}
	}
	w := httptest.NewRecorder()
	shellProxy(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) }).ServeHTTP(w, httptest.NewRequest("GET", "https://downloads.example/", nil))
	if w.Code != 404 {
		t.Fatal("non-200 index altered", w.Code)
	}
}

func TestFailGivesPagesToNavigationAndPlainTextToAPI(t *testing.T) {
	page := httptest.NewRequest("GET", "https://downloads.example/", nil)
	page.Header.Set("Sec-Fetch-Mode", "navigate")
	w := httptest.NewRecorder()
	fail(w, page, 503, "capacity_full", "plain")
	if w.Code != 503 || w.Header().Get("X-ANAS-Download-State") != "capacity_full" || !strings.Contains(w.Body.String(), "<h1>Download capacity is full</h1>") {
		t.Fatalf("navigation failure page: %q", w.Body.String())
	}
	page.Header.Set("Accept-Language", "zh-CN")
	w = httptest.NewRecorder()
	fail(w, page, 503, "space_low", "plain")
	if w.Code != 503 || w.Header().Get("X-ANAS-Download-State") != "space_low" ||
		!strings.Contains(w.Body.String(), "<h1>下载空间不足</h1>") || !strings.Contains(w.Body.String(), "下载已暂停") {
		t.Fatalf("low space navigation: %q", w.Body.String())
	}
	api := httptest.NewRequest("GET", "https://downloads.example/api/v1/tasks", nil)
	api.Header.Set("Sec-Fetch-Mode", "cors")
	w = httptest.NewRecorder()
	fail(w, api, 503, "space_low", "plain")
	if w.Code != 503 || w.Header().Get("X-ANAS-Download-State") != "space_low" || strings.TrimSpace(w.Body.String()) != "plain" {
		t.Fatalf("API failure: %q", w.Body.String())
	}
}
