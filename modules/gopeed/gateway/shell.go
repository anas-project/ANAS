package gateway

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The official UI is built unmodified, so it has no ANAS sign-out entry and
// reacts to an expired session with its own (disabled) password form. The
// gateway adds one same-origin script to the fixed index page; the script is
// served by the authorization layer.
const shellTag = `<script src="/_anas/shell.js" data-anas-watch defer></script>`

var errShell = errors.New("official UI index cannot carry the ANAS shell")

func officialIndex(r *http.Request) bool { return r.Method == http.MethodGet && r.URL.Path == "/" }

// prepareIndexRequest asks the engine for a complete identity-encoded index so
// the response can be edited; the page is never cached (no-store).
func prepareIndexRequest(out *http.Request) {
	for _, header := range []string{"If-Modified-Since", "If-None-Match", "If-Range", "Range"} {
		out.Header.Del(header)
	}
	// Explicit identity also stops the transport from adding its own gzip.
	out.Header.Set("Accept-Encoding", "identity")
}

// injectShell fails closed: an index that cannot carry the account menu would
// leave users without sign-out and with the misleading native login form.
func injectShell(r *http.Response) error {
	if r.StatusCode != http.StatusOK {
		return nil
	}
	if r.Header.Get("Content-Encoding") != "" || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
		return errShell
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20+1))
	r.Body.Close()
	if err != nil || len(raw) > 1<<20 {
		return errShell
	}
	at := bytes.Index(raw, []byte("</head>"))
	if at < 0 || bytes.Contains(raw, []byte("/_anas/shell.js")) {
		return errShell
	}
	body := slices.Concat(raw[:at], []byte(shellTag), raw[at:])
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	r.Header.Set("Content-Length", strconv.Itoa(len(body)))
	r.Header.Del("ETag")
	r.Header.Del("Last-Modified")
	return nil
}
