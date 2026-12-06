//go:build linux

package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/deployment"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/config"
)

// The host keeps no speed limits; only the gateway's file-serve rate remains.
func configureBandwidthLimits(*deployment.RuntimeLimits) {}

func configureBandwidthPolicy(c *config.Config) {
	c.GlobalFileServeBPS = 192 << 10
	c.DefaultUserPolicy.FileServeBPS = 128 << 10
	b := c.Users["second"]
	serve := int64(96 << 10)
	b.Overrides.FileServeBPS = &serve
	c.Users["second"] = b
}

func serveBandwidthFixture(t *testing.T) {
	t.Helper()
	if os.Args[0] != "/fixture-test" || !bandwidthFixture() {
		t.Fatal("not fixed bandwidth source")
	}
	s := newBandwidthSource("/bandwidth-source")
	l, e := net.Listen("tcp", "0.0.0.0:16882")
	if e != nil {
		t.Fatal(e)
	}
	go s.serve(t.Context(), l)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/bw/") {
			s.ServeHTTP(w, r)
			return
		}
		http.ServeContent(w, r, "admission.bin", time.Unix(1, 0), bytes.NewReader(admissionContent()))
	})
	srv := &http.Server{Addr: "0.0.0.0:18080", Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	t.Fatal(srv.ListenAndServe())
}

func TestGopeedInstalledBandwidth(t *testing.T) {
	if !bandwidthFixture() || !adUIFixture() || !llngUIFixture() || !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("new isolated native bandwidth guest required")
	}
	t.Skip("host speed shaping removed (GPD-R-059); engine speed limits are measured after the v2 engine migration")
	runGopeedInstalledCoreHostdAdmission(t, true)
}

type bandwidthAPI struct {
	http  *http.Client
	token string
}

func (c bandwidthAPI) call(ctx context.Context, method, path string, body any, target any) error {
	if !(method == "GET" && (path == "info" || path == "config" || strings.HasPrefix(path, "tasks/")) || method == "POST" && path == "tasks") {
		return errBandwidthEvidence
	}
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	r, e := http.NewRequestWithContext(ctx, method, "http://gopeed.invalid/api/v1/"+path, bytes.NewReader(raw))
	if e != nil {
		return e
	}
	r.Header.Set("X-Api-Token", c.token)
	r.Header.Set("Content-Type", "application/json")
	v, e := c.http.Do(r)
	if e != nil {
		return e
	}
	defer v.Body.Close()
	raw, e = io.ReadAll(io.LimitReader(v.Body, 65537))
	var reply struct {
		Code int
		Data json.RawMessage
	}
	if e != nil || len(raw) > 65536 || v.StatusCode != 200 || json.Unmarshal(raw, &reply) != nil || reply.Code != 0 {
		return errBandwidthEvidence
	}
	return json.Unmarshal(reply.Data, target)
}

type bandwidthTask struct {
	ID, Status string
	Uploading  bool
	Progress   struct{ Downloaded int64 }
}

// Host speed shaping was removed (GPD-R-059). Engine speed limits are
// measured again after the v2 engine migration; until then this guest step
// reports itself as not run instead of measuring an unlimited engine.
func exerciseGopeedBandwidth(t *testing.T, _ string, _ *engineRuntime.Client, _ map[string]any) {
	t.Helper()
	t.Skip("engine speed limits not yet available; host shaping removed")
}
