package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

const adminPath = "/_anas/admin"

//go:embed administrator.js
var adminScript []byte

// No task, path, credential, or engine response can cross this boundary.
type adminRow struct {
	Owner     string        `json:"owner"`
	Running   bool          `json:"running"`
	Limit     native.Rates  `json:"limit"`
	Current   *native.Rates `json:"current,omitempty"`
	Effective *native.Rates `json:"effective,omitempty"`
}

func (s *instances) administrator(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	deny := func(code int) { http.Error(w, http.StatusText(code), code) }
	if s.verifyAdmin == nil || s.verifyAdmin(ctx) != nil {
		deny(403)
		return
	}
	switch r.URL.Path {
	case adminPath:
		if r.Method != "GET" {
			deny(405)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Gopeed 下载管理</title><link rel="stylesheet" href="/_anas/status.css"></head>
<body><main><div class="brand">ANAS / Gopeed</div><h1>下载管理</h1>
<p>速度和限额单位为字节每秒。个人限额填 0 表示只受全局限制。</p>
<button class="secondary" id="reload">刷新</button><p role="status" id="message"></p>
<div id="owners"></div><nav><a href="/">返回我的下载</a></nav></main>
<script src="/_anas/admin.js"></script></body></html>`)
	case adminPath + ".js":
		if r.Method != "GET" {
			deny(405)
			return
		}
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(adminScript)
	case adminPath + "/usage":
		if r.Method != "GET" {
			deny(405)
			return
		}
		q := r.URL.Query()
		owner := q.Get("owner")
		if len(q) != 1 || len(q["owner"]) != 1 || !userinstance.ValidAnchor(owner) {
			deny(400)
			return
		}
		v := s.homeUsage(ctx, owner)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	case adminPath + "/state":
		if r.Method != "GET" {
			deny(405)
			return
		}
		rows, e := s.adminRows(ctx)
		if e != nil {
			deny(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rows)
	case adminPath + "/pause", adminPath + "/limit":
		if r.Method != "POST" {
			deny(405)
			return
		}
		if r.Header.Get("Origin") != s.cfg.Origin || !auth.ValidCSRF(ctx, r.Header.Get("X-CSRF-Token")) {
			deny(403)
			return
		}
		var q struct {
			Owner string        `json:"owner"`
			Limit *native.Rates `json:"limit,omitempty"`
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 512))
		pause := r.URL.Path == adminPath+"/pause"
		if e != nil || actionabi.DecodeTypedObject(b, &q) != nil || !userinstance.ValidAnchor(q.Owner) || pause != (q.Limit == nil) || q.Limit != nil && !q.Limit.Valid() {
			deny(400)
			return
		}
		route := s.get(q.Owner)
		if route == nil {
			deny(404)
			return
		}
		if pause {
			if !s.lifecycle.Ready(q.Owner) {
				deny(409)
				return
			}
			if route.observer.PauseDownloads(ctx) != nil {
				deny(503)
				return
			}
		} else if s.setPersonalRate(q.Owner, *q.Limit, ratePath) != nil {
			deny(503)
			return
		}
		w.WriteHeader(204)
	default:
		deny(404)
	}
}

func (s *instances) adminRows(ctx context.Context) ([]adminRow, error) {
	s.rateMu.Lock()
	p, e := s.policy()
	if e != nil {
		s.rateMu.Unlock()
		return nil, e
	}
	rows := []adminRow{}
	s.routes.Range(func(k, v any) bool {
		a := k.(string)
		row := adminRow{Owner: a, Limit: p.personal(a), Running: s.lifecycle.Ready(a)}
		if row.Running {
			rate := v.(*route).applied
			row.Effective = &rate
		}
		rows = append(rows, row)
		return true
	})
	s.rateMu.Unlock()
	sort.Slice(rows, func(i, j int) bool { return rows[i].Owner < rows[j].Owner })
	for i, row := range rows {
		if row.Running {
			if speed, e := s.get(row.Owner).observer.Throughput(ctx); e == nil {
				rows[i].Current = &speed
			}
		}
	}
	return rows, ctx.Err()
}

func (s *instances) setPersonalRate(anchor string, limit native.Rates, path string) error {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	if !limit.Valid() || !userinstance.ValidAnchor(anchor) {
		return native.ErrObservation
	}
	p, e := s.policyAt(path)
	if e != nil {
		return e
	}
	if p.Users == nil {
		p.Users = map[string]native.Rates{}
	}
	p.Users[anchor] = limit
	return s.savePolicy(p, path)
}

func (s *instances) savePolicy(p ratePolicy, path string) error {
	if p.Users == nil {
		p.Users = map[string]native.Rates{}
	}
	body, e := json.Marshal(p)
	if e != nil || len(body) > 65536 {
		return native.ErrObservation
	}
	if e = securefs.ReplaceFile(filepath.Dir(path), filepath.Base(path), body); e != nil {
		return e
	}
	s.havePolicy = true
	return nil
}
