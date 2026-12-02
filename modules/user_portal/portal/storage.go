package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Home and shared-directory usage limits. Core keeps the limits and the host
// enforces them; the portal decides who is an administrator and shows usage.
// Everyone sees their own Home; only administrators see or change others and
// the shared directory.

type storageUsage struct {
	Kind            string `json:"kind"`
	Anchor          string `json:"anchor,omitempty"`
	ConfiguredBytes int64  `json:"configured_bytes"`
	Supported       bool   `json:"supported"`
	Btrfs           bool   `json:"btrfs"`
	QuotaEnabled    bool   `json:"quota_enabled"`
	Rescanning      bool   `json:"rescanning"`
	UsageKnown      bool   `json:"usage_known"`
	UsedBytes       uint64 `json:"used_bytes"`
	HasLimit        bool   `json:"has_limit"`
	EnforcedBytes   uint64 `json:"enforced_bytes"`
}

// storageCall posts one request to Core and returns the problem code for a
// refusal Core explains (unsupported, below usage).
func (s *Server) storageCall(ctx context.Context, apply bool, payload map[string]any) (storageUsage, string, error) {
	var result storageUsage
	if s.config.ServiceAPIURL == "" || s.config.ServiceAPITokenFile == "" {
		return result, "storage_unavailable", errDenied
	}
	token, err := readServiceToken(s.config.ServiceAPITokenFile)
	if err != nil {
		return result, "storage_unavailable", errDenied
	}
	operation := "read"
	if apply {
		operation = "apply"
	}
	body, _ := json.Marshal(payload)
	endpoint := strings.TrimRight(s.config.ServiceAPIURL, "/") + "/api/v1/service/workspaces/" + url.PathEscape(s.config.ServiceAPIWorkspace) + "/userdata-limits/" + operation
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client := *s.oidc.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return result, "storage_unavailable", errDenied
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		response, err := client.Do(req)
		if err != nil {
			return result, "storage_unavailable", errDenied
		}
		raw, readErr := io.ReadAll(io.LimitReader(response.Body, (16<<10)+1))
		response.Body.Close()
		if response.StatusCode == http.StatusUnauthorized && attempt == 0 {
			if next, e := readServiceToken(s.config.ServiceAPITokenFile); e == nil && next != token {
				token = next
				continue
			}
		}
		if response.StatusCode == http.StatusConflict {
			var problem struct {
				Code string `json:"code"`
			}
			if json.Unmarshal(raw, &problem) == nil && (problem.Code == "usage_limit_unsupported" || problem.Code == "usage_limit_below_usage") {
				return result, problem.Code, errDenied
			}
		}
		if response.StatusCode != http.StatusOK || readErr != nil || len(raw) > 16<<10 || json.Unmarshal(raw, &result) != nil {
			return storageUsage{}, "storage_unavailable", errDenied
		}
		return result, "", nil
	}
	return result, "storage_unavailable", errDenied
}

func (s *Server) myStorage(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.current(w, r)
	if !ok {
		return
	}
	usage, code, err := s.storageCall(r.Context(), false, map[string]any{"actor": actor.Anchor, "kind": "home", "anchor": actor.Anchor})
	if err != nil {
		failure(w, 503, code)
		return
	}
	respond(w, 200, usage)
}

// storageTarget resolves a managed person an administrator may manage.
func (s *Server) storageTarget(w http.ResponseWriter, r *http.Request) (Session, Person, Person, bool) {
	v, actor, _, ok := s.current(w, r)
	if !ok {
		return v, actor, Person{}, false
	}
	target, err := s.directory.Person(r.PathValue("anchor"))
	if err != nil || !s.managedPerson(target) || !s.administrator(actor) {
		failure(w, 403, "access_denied")
		return v, actor, target, false
	}
	return v, actor, target, true
}

func (s *Server) userStorage(w http.ResponseWriter, r *http.Request) {
	_, actor, target, ok := s.storageTarget(w, r)
	if !ok {
		return
	}
	usage, code, err := s.storageCall(r.Context(), false, map[string]any{"actor": actor.Anchor, "kind": "home", "anchor": target.Anchor})
	if err != nil {
		failure(w, 503, code)
		return
	}
	respond(w, 200, usage)
}

func (s *Server) setUserStorage(w http.ResponseWriter, r *http.Request) {
	v, actor, target, ok := s.storageTarget(w, r)
	if !ok {
		return
	}
	s.applyStorage(w, r, v, actor, target.Anchor, map[string]any{"kind": "home", "anchor": target.Anchor})
}

func (s *Server) shareStorage(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.current(w, r)
	if !ok {
		return
	}
	if !s.administrator(actor) {
		failure(w, 403, "access_denied")
		return
	}
	usage, code, err := s.storageCall(r.Context(), false, map[string]any{"actor": actor.Anchor, "kind": "share"})
	if err != nil {
		failure(w, 503, code)
		return
	}
	respond(w, 200, usage)
}

func (s *Server) setShareStorage(w http.ResponseWriter, r *http.Request) {
	v, actor, _, ok := s.current(w, r)
	if !ok {
		return
	}
	if !s.administrator(actor) {
		failure(w, 403, "access_denied")
		return
	}
	s.applyStorage(w, r, v, actor, "share", map[string]any{"kind": "share"})
}

func (s *Server) quotaStorage(w http.ResponseWriter, r *http.Request) {
	_, actor, _, ok := s.current(w, r)
	if !ok {
		return
	}
	if !s.administrator(actor) {
		failure(w, 403, "access_denied")
		return
	}
	usage, code, err := s.storageCall(r.Context(), false, map[string]any{"actor": actor.Anchor, "kind": "quota"})
	if err != nil {
		failure(w, 503, code)
		return
	}
	respond(w, 200, usage)
}

// setQuotaStorage turns usage limits on or off. Off is Btrfs quota disable:
// every kernel limit is dropped, Core keeps the recorded limits, and they are
// written again when limits are turned back on.
func (s *Server) setQuotaStorage(w http.ResponseWriter, r *http.Request) {
	v, actor, _, ok := s.current(w, r)
	if !ok {
		return
	}
	if !s.administrator(actor) {
		failure(w, 403, "access_denied")
		return
	}
	if !s.csrf(r, v) {
		failure(w, 403, "csrf_rejected")
		return
	}
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if !decode(r, &body) || body.Enabled == nil {
		failure(w, 400, "invalid_request")
		return
	}
	record := Record{ID: randomID(), Time: time.Now().UTC(), Phase: "intent", Actor: actor.Anchor, Target: "quota", Action: "storage.quota.update", Rule: "platform_admin", ConfigDigest: s.digest}
	if err := s.audit.append(record); err != nil {
		failure(w, 503, "audit_unavailable")
		return
	}
	usage, code, err := s.storageCall(r.Context(), true, map[string]any{"actor": actor.Anchor, "kind": "quota", "enabled": *body.Enabled})
	record.Phase, record.Time, record.Service = "result", time.Now().UTC(), "applied"
	if err != nil {
		record.Service = "refused"
	}
	if auditErr := s.audit.append(record); auditErr != nil {
		failure(w, 503, "audit_unavailable")
		return
	}
	if err != nil {
		status := 503
		if code == "usage_limit_unsupported" {
			status = 409
		}
		failure(w, status, code)
		return
	}
	respond(w, 200, usage)
}

func (s *Server) applyStorage(w http.ResponseWriter, r *http.Request, v Session, actor Person, auditTarget string, payload map[string]any) {
	const action = "storage.limit.update"
	if !s.csrf(r, v) {
		failure(w, 403, "csrf_rejected")
		return
	}
	var body struct {
		LimitBytes *int64 `json:"limit_bytes"`
	}
	if !decode(r, &body) || body.LimitBytes == nil || *body.LimitBytes < 0 {
		failure(w, 400, "invalid_request")
		return
	}
	payload["actor"] = actor.Anchor
	payload["limit_bytes"] = *body.LimitBytes
	record := Record{ID: randomID(), Time: time.Now().UTC(), Phase: "intent", Actor: actor.Anchor, Target: auditTarget, Action: action, Rule: "platform_admin", ConfigDigest: s.digest}
	if err := s.audit.append(record); err != nil {
		failure(w, 503, "audit_unavailable")
		return
	}
	usage, code, err := s.storageCall(r.Context(), true, payload)
	record.Phase, record.Time, record.Service = "result", time.Now().UTC(), "applied"
	if err != nil {
		record.Service = "refused"
	}
	if auditErr := s.audit.append(record); auditErr != nil {
		failure(w, 503, "audit_unavailable")
		return
	}
	if err != nil {
		status := 503
		if code == "usage_limit_unsupported" || code == "usage_limit_below_usage" {
			status = 409
		}
		failure(w, status, code)
		return
	}
	respond(w, 200, usage)
}
