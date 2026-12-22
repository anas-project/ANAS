// Package client prepares and observes the pinned native Gopeed API over a
// fixed private Unix socket. Browser input never selects authority or backend.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/modules/gopeed/control"
)

const engineVersion = "2.0.0-beta.4"

var ErrObservation = errors.New("Gopeed work observation unavailable")
var tokenPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Client struct {
	http  *http.Client
	token string
	// All native configuration writers for one instance share this client.
	// Personal seeding edits must not race administrator preparation updates.
	configMu sync.Mutex
}

func New(socket, token string) (*Client, error) {
	if !filepath.IsAbs(socket) || filepath.Clean(socket) != socket || len(socket) > 107 || !tokenPattern.MatchString(token) {
		return nil, ErrObservation
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: 2 * time.Second}
		return d.DialContext(ctx, "unix", socket)
	}, ResponseHeaderTimeout: 2 * time.Second, MaxResponseHeaderBytes: 16384, MaxIdleConnsPerHost: 1, MaxConnsPerHost: 2, IdleConnTimeout: 30 * time.Second}
	return &Client{http: &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return ErrObservation }}, token: token}, nil
}
func (c *Client) Close() { c.http.CloseIdleConnections() }

func object(raw []byte) (map[string]json.RawMessage, error) {
	var out map[string]json.RawMessage
	// Reuse the generic bounded duplicate/depth/UTF-8 checker. Native data is
	// inspected by exact map keys; unknown upstream fields are never aliases.
	if actionabi.DecodeTypedObject(raw, &out) != nil || out == nil {
		return nil, ErrObservation
	}
	return out, nil
}
func field(m map[string]json.RawMessage, key string, out any) error {
	raw, ok := m[key]
	if !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, out) != nil {
		return ErrObservation
	}
	return nil
}
func (c *Client) get(ctx context.Context, path string) (json.RawMessage, error) {
	return c.request(ctx, "GET", path, nil)
}
func (c *Client) request(ctx context.Context, method, path string, payload []byte) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, method, "http://gopeed.invalid/api/v1/"+path, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrObservation
	}
	req.Header.Set("X-Api-Token", c.token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, ErrObservation
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, ErrObservation
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, actionabi.MaxFrameBytes+1))
	if err != nil || len(body) >= actionabi.MaxFrameBytes {
		return nil, ErrObservation
	}
	envelope, err := object(body)
	if err != nil || len(envelope) != 3 {
		return nil, ErrObservation
	}
	var code int
	var message string
	if field(envelope, "code", &code) != nil || code != 0 || field(envelope, "msg", &message) != nil {
		return nil, ErrObservation
	}
	data, ok := envelope["data"]
	if !ok {
		return nil, ErrObservation
	}
	return data, nil
}

// Prepare is a bounded wake operation, not a periodic configuration scan.
// Preserve protocol/default settings while applying administrator-owned fields
// through the native API. Direct browser config writes remain denied.
func (c *Client) Prepare(ctx context.Context, maxRunning int64) error {
	return c.prepare(ctx, maxRunning, nil)
}

// PrepareLimited applies the entire policy under the same lock as seeding.
func (c *Client) PrepareLimited(ctx context.Context, maxRunning int64, limit Rates) error {
	if !limit.Valid() {
		return ErrObservation
	}
	return c.prepare(ctx, maxRunning, &limit)
}
func (c *Client) prepare(ctx context.Context, maxRunning int64, limit *Rates) error {
	c.configMu.Lock()
	defer c.configMu.Unlock()
	if maxRunning <= 0 {
		return ErrObservation
	}
	raw, err := c.get(ctx, "info")
	if err != nil {
		return err
	}
	info, err := object(raw)
	var version string
	if err != nil || field(info, "version", &version) != nil || version != engineVersion {
		return ErrObservation
	}
	raw, err = c.get(ctx, "config")
	if err != nil {
		return err
	}
	cfg, err := object(raw)
	if err != nil {
		return err
	}
	var current int64
	var directory string
	if field(cfg, "maxRunning", &current) == nil && field(cfg, "downloadDir", &directory) == nil && current == maxRunning && directory == "/downloads" && limit == nil {
		return nil
	}
	if limit != nil {
		if !hasSpeedFields(cfg) {
			return ErrObservation
		}
		cfg["downloadSpeedLimit"], _ = json.Marshal(limit.Download)
		cfg["uploadSpeedLimit"], _ = json.Marshal(limit.Upload)
	}
	cfg["maxRunning"], _ = json.Marshal(maxRunning)
	cfg["downloadDir"], _ = json.Marshal("/downloads")
	raw, err = json.Marshal(cfg)
	if err != nil {
		return ErrObservation
	}
	if _, err = c.request(ctx, "PUT", "config", raw); err != nil {
		return err
	}
	raw, err = c.get(ctx, "config")
	if err != nil {
		return err
	}
	cfg, err = object(raw)
	if err != nil || field(cfg, "maxRunning", &current) != nil || current != maxRunning || field(cfg, "downloadDir", &directory) != nil || directory != "/downloads" || limit != nil && !limit.matches(cfg) {
		return ErrObservation
	}
	return nil
}

// Observe never wakes an engine and never counts its own probes as user
// activity. Unsupported/missing/ambiguous work stays unknown, so it cannot
// justify stopping a container. Every response is bounded below 64 KiB.
func (c *Client) Observe(ctx context.Context) (control.Work, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	infoRaw, err := c.get(ctx, "info")
	if err != nil {
		return control.Work{}, err
	}
	info, err := object(infoRaw)
	var version string
	if err != nil || field(info, "version", &version) != nil || version != engineVersion {
		return control.Work{}, ErrObservation
	}
	raw, err := c.get(ctx, "config")
	if err != nil {
		return control.Work{}, err
	}
	cfg, err := object(raw)
	if err != nil {
		return control.Work{}, err
	}
	// Native scripts/webhooks/extensions can run without a task status. The
	// pinned API has no complete activity counter for them. Never infer idle.
	for _, entry := range []struct{ key, flag string }{{"webhook", "enable"}, {"script", "enable"}, {"autoTorrent", "enable"}, {"archive", "autoExtract"}} {
		nested, err := object(cfg[entry.key])
		var enabled bool
		if err != nil || field(nested, entry.flag, &enabled) != nil {
			return control.Work{}, ErrObservation
		}
		if enabled {
			return control.Work{OtherWork: true}, nil
		}
	}
	raw, err = c.get(ctx, "extensions")
	if err != nil {
		return control.Work{}, err
	}
	var extensions []json.RawMessage
	if json.Unmarshal(raw, &extensions) != nil {
		return control.Work{}, ErrObservation
	}
	if len(extensions) > 0 {
		return control.Work{OtherWork: true}, nil
	}
	raw, err = c.get(ctx, "tasks")
	if err != nil {
		return control.Work{}, err
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return control.Work{}, ErrObservation
	}
	var tasks []json.RawMessage
	if json.Unmarshal(raw, &tasks) != nil {
		return control.Work{}, ErrObservation
	}
	work := control.Work{Known: true}
	seen := map[string]bool{}
	for _, raw := range tasks {
		task, err := object(raw)
		var id, status, protocol string
		var uploading bool
		if err != nil || field(task, "id", &id) != nil || id == "" || seen[id] || field(task, "status", &status) != nil || field(task, "protocol", &protocol) != nil || field(task, "uploading", &uploading) != nil {
			return control.Work{}, ErrObservation
		}
		seen[id] = true
		if protocol != "http" && protocol != "bt" {
			return control.Work{}, ErrObservation
		}
		if uploading {
			if protocol != "bt" {
				return control.Work{}, ErrObservation
			}
			work.SeedingRequired = true
		}
		switch status {
		case "ready", "wait":
			work.Queued++
		case "running":
			work.Downloading++ // Includes native resolution/check phases.
		case "pause", "error", "done":
		default:
			return control.Work{}, ErrObservation
		}
		meta, err := object(task["meta"])
		if err != nil {
			return control.Work{}, err
		}
		opts, err := object(meta["opts"])
		if err != nil {
			return control.Work{}, err
		}
		if extra := opts["extra"]; len(extra) > 0 && !bytes.Equal(bytes.TrimSpace(extra), []byte("null")) {
			e, err := object(extra)
			if err != nil {
				return control.Work{}, err
			}
			for _, key := range []string{"autoExtract", "autoTorrent"} {
				if v, ok := e[key]; ok && !bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
					var enabled bool
					if field(e, key, &enabled) != nil {
						return control.Work{}, ErrObservation
					}
					if enabled {
						return control.Work{OtherWork: true}, nil
					}
				}
			}
		}
		// A ready task may have no progress yet; it already blocks idle.
		if status == "ready" || status == "wait" || status == "running" {
			continue
		}
		progress, err := object(task["progress"])
		var extract string
		if err != nil || field(progress, "extractStatus", &extract) != nil {
			return control.Work{}, ErrObservation
		}
		switch extract {
		case "queued", "waitingParts", "extracting":
			work.PostProcessing++
		case "", "done", "error":
		default:
			return control.Work{}, ErrObservation
		}
	}
	return work, nil
}

// PauseDownloads uses the engine's bulk operation without reading task content.
func (c *Client) PauseDownloads(ctx context.Context) error {
	_, err := c.request(ctx, http.MethodPut, "tasks/pause", nil)
	return err
}
