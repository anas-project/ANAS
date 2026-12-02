//go:build linux

package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const partialSourceRoot = "/fixture/partial-source"
const partialFileSize = 2 << 20

func partialSourceContent() []byte {
	content := make([]byte, partialFileSize)
	for i := range content {
		content[i] = byte(i*31 + i/997)
	}
	return content
}

// Deliberately slow only the two fixture files, with a test-owned filesystem
// release marker. Neither the source nor the browser gets a control HTTP API.
// HEAD/ranges retain normal ServeContent semantics; body bytes before release
// remain bounded but continue arriving, rather than provoking read timeouts.
type partialSourceWriter struct {
	http.ResponseWriter
	ctx      context.Context
	released func() bool
	sent     int
}

func (w *partialSourceWriter) Write(p []byte) (int, error) {
	written := 0
	for len(p) > 0 {
		n := len(p)
		if !w.released() {
			if w.sent < 64<<10 {
				n = min(n, (64<<10)-w.sent)
			} else {
				timer := time.NewTimer(time.Second)
				select {
				case <-w.ctx.Done():
					timer.Stop()
					return written, w.ctx.Err()
				case <-timer.C:
				}
				n = 1
			}
		}
		m, err := w.ResponseWriter.Write(p[:n])
		written += m
		w.sent += m
		p = p[m:]
		if flush, ok := w.ResponseWriter.(http.Flusher); ok {
			flush.Flush()
		}
		if err != nil {
			return written, err
		}
		if m != n {
			return written, io.ErrShortWrite
		}
	}
	return written, nil
}

func partialSourceHandler(root string) http.Handler {
	content := partialSourceContent()
	var lock sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/partial-active.bin" && r.URL.Path != "/partial-paused.bin" {
			http.NotFound(w, r)
			return
		}
		released := func() bool { _, err := os.Stat(filepath.Join(root, "release")); return err == nil }
		lock.Lock()
		f, err := os.OpenFile(filepath.Join(root, "requests.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
		if err == nil {
			err = json.NewEncoder(f).Encode(map[string]any{"file": r.URL.Path, "method": r.Method, "range": r.Header.Get("Range"), "released": released()})
			f.Close()
		}
		lock.Unlock()
		if err != nil {
			http.Error(w, "fixture observation unavailable", 503)
			return
		}
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, sha256.Sum256(content)))
		http.ServeContent(&partialSourceWriter{ResponseWriter: w, ctx: r.Context(), released: released}, r, strings.TrimPrefix(r.URL.Path, "/"), time.Unix(1, 0), bytes.NewReader(content))
	})
}

func partialResumeObserved(root string) bool {
	body, err := os.ReadFile(filepath.Join(root, "requests.jsonl"))
	if err != nil {
		return false
	}
	for _, line := range bytes.Split(body, []byte{'\n'}) {
		var row struct {
			File     string `json:"file"`
			Method   string `json:"method"`
			Range    string `json:"range"`
			Released bool   `json:"released"`
		}
		if json.Unmarshal(line, &row) != nil || row.File != "/partial-active.bin" || row.Method != "GET" || !row.Released || !strings.HasPrefix(row.Range, "bytes=") {
			continue
		}
		begin, _, ok := strings.Cut(strings.TrimPrefix(row.Range, "bytes="), "-")
		offset, e := strconv.ParseInt(begin, 10, 64)
		if ok && e == nil && offset > 0 && offset < partialFileSize {
			return true
		}
	}
	return false
}

// TEST_CASES: GPD-T-015
func TestPartialHTTPSourceRangeAndCancellation(t *testing.T) {
	dir := t.TempDir()
	h := partialSourceHandler(dir)
	if os.WriteFile(filepath.Join(dir, "release"), nil, 0600) != nil {
		t.Fatal("release fixture")
	}
	r := httptest.NewRequest("GET", "http://fixture/partial-active.bin", nil)
	r.Header.Set("Range", "bytes=65536-131071")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 206 || !bytes.Equal(w.Body.Bytes(), partialSourceContent()[65536:131072]) || !partialResumeObserved(dir) {
		t.Fatal("Range contents or independent log mismatch")
	}
	if os.Remove(filepath.Join(dir, "release")) != nil {
		t.Fatal("reset fixture")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r = httptest.NewRequest("GET", "http://fixture/partial-paused.bin", nil).WithContext(ctx)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Body.Len() != 64<<10 {
		t.Fatal("cancellation did not stop bounded body", w.Body.Len())
	}
}
