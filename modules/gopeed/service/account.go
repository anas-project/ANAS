package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

const accountPath = "/_anas/account"

//go:embed account.js
var accountScript []byte

// No owner selector. The only identity comes from the current session.
type accountState struct {
	Usage     userinstance.HomeUsage `json:"usage"`
	Active    int                    `json:"active"`
	Ceiling   ownerLimit             `json:"ceiling"`
	Selected  ownerLimit             `json:"selected"`
	Running   bool                   `json:"running"`
	Current   *native.Rates          `json:"current,omitempty"`
	Effective *ownerLimit            `json:"effective,omitempty"`
}

func (s *instances) account(w http.ResponseWriter, r *http.Request, a string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	deny := func(code int) { http.Error(w, http.StatusText(code), code) }
	if s.check == nil || s.check(ctx, a) != nil {
		deny(403)
		return
	}
	if r.URL.RawQuery != "" {
		deny(400)
		return
	}
	write := r.URL.Path == accountPath+"/limit"
	if write && r.Method != "POST" || !write && r.Method != "GET" {
		deny(405)
		return
	}
	switch r.URL.Path {
	case accountPath:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>我的下载设置 · Gopeed</title><link rel="stylesheet" href="/_anas/status.css"></head>
<body><main><div class="brand">ANAS / Gopeed</div><h1>我的下载设置</h1>
<p id="status" role="status">正在读取设置…</p><p id="speed"></p><p id="usage"></p>
<form hidden><fieldset><legend>个人设置</legend>
<p>速度单位为字节每秒。填 0 表示跟随管理员上限。</p>
<label>下载限速 <input name="download" type="number" min="0" required></label>
<label>上传限速 <input name="upload" type="number" min="0" required></label>
<label>并发任务数 <input name="tasks" type="number" min="1" required></label>
<p id="ceiling"></p><button>保存设置</button></fieldset></form>
<nav class="actions"><button class="secondary" id="refresh">刷新</button><a href="/">查看任务</a><a href="/_anas/seeding">做种管理</a></nav>
<script src="/_anas/account.js"></script></main></body></html>`)
	case accountPath + ".js":
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(accountScript)
	case accountPath + "/state", accountPath + "/limit":
		maxTasks := policyUser(s.cfg, a).Overrides.Apply(s.cfg.Policy.DefaultUserPolicy).MaxRunningTasks
		if maxTasks < 1 {
			deny(503)
			return
		}
		if write {
			if r.Header.Get("Origin") != s.cfg.Origin || !auth.ValidCSRF(ctx, r.Header.Get("X-CSRF-Token")) {
				deny(403)
				return
			}
			var q ownerLimit
			b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 512))
			if e != nil || actionabi.DecodeTypedObject(b, &q) != nil {
				deny(400)
				return
			}
			if code := s.setOwnerLimit(a, q, maxTasks, ratePath); code != 204 {
				deny(code)
				return
			}
			w.WriteHeader(204)
			return
		}
		state, e := s.accountSnapshot(ctx, a, maxTasks)
		if e != nil {
			deny(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(state)
	default:
		deny(404)
	}
}

func (s *instances) accountSnapshot(ctx context.Context, a string, maxTasks int64) (accountState, error) {
	s.rateMu.Lock()
	p, err := s.policy()
	if err != nil {
		s.rateMu.Unlock()
		return accountState{}, err
	}
	state := accountState{Ceiling: ownerLimit{Rate: p.personal(a), Tasks: maxTasks}, Selected: p.effective(a, maxTasks)}
	// Keep the follow-administrator selection visible when editing another field.
	if p.Preferences[a].Rate.Download == 0 {
		state.Selected.Rate.Download = 0
	}
	if p.Preferences[a].Rate.Upload == 0 {
		state.Selected.Rate.Upload = 0
	}
	r := s.get(a)
	if r != nil && s.lifecycle.Ready(a) {
		state.Running = true
		state.Effective = &ownerLimit{Rate: r.applied, Tasks: r.appliedTasks}
	}
	s.rateMu.Unlock()
	if state.Running {
		if speed, count, e := r.observer.TransferSummary(ctx); e == nil {
			state.Active = count
			state.Current = &speed
		}
	}
	state.Usage = s.homeUsage(ctx, a)
	return state, ctx.Err()
}

func (s *instances) setOwnerLimit(a string, v ownerLimit, maxTasks int64, path string) int {
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	if !userinstance.ValidAnchor(a) || !v.Rate.Valid() || v.Tasks < 1 || v.Tasks > maxTasks {
		return 400
	}
	p, err := s.policyAt(path)
	if err != nil {
		return 503
	}
	limit := p.personal(a)
	if limit.Download > 0 && v.Rate.Download > limit.Download || limit.Upload > 0 && v.Rate.Upload > limit.Upload {
		return 400
	}
	if p.Preferences == nil {
		p.Preferences = map[string]ownerLimit{}
	}
	p.Preferences[a] = v
	if s.savePolicy(p, path) != nil {
		return 503
	}
	return 204
}

// A failed observation must never look like an empty or unlimited Home.
func (s *instances) homeUsage(ctx context.Context, a string) userinstance.HomeUsage {
	r := s.get(a)
	if r == nil || s.readHome == nil || !userinstance.ValidID(r.id) {
		return userinstance.HomeUsage{}
	}
	child, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	v, e := s.readHome(child, r.id)
	if e != nil || !v.Valid() {
		return userinstance.HomeUsage{}
	}
	return v
}
