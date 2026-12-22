package auth

import (
	"context"
	"html/template"
	"net/http"
	"strings"

	"github.com/anas-project/ANAS/internal/userinstance"
)

// ConsoleAction receives the authenticated owner, never a form-supplied ID.
// Status is read-only, including for users who haven't enrolled yet.
type ConsolePolicy func(context.Context, string, string) (userinstance.Preferences, error)

type ConsoleAction func(ctx context.Context, anchor, action string) (string, error)

const ConsolePath = "/_anas/instance"

var consolePage = template.Must(template.New("instance").Parse(`<!doctype html>
<html lang="{{.Language}}"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}}</title>
<style>
body{margin:0;color:#172d35;background:#f2f6f6;font:16px/1.6 system-ui,sans-serif}main{max-width:32rem;margin:10vh auto;padding:2rem;background:white;border:1px solid #dce5e6;border-radius:16px}h1{font-size:1.45rem;margin:0}p{margin:.6rem 0 1.5rem}form,nav{display:flex;flex-wrap:wrap;gap:.8rem}button{font:inherit;color:#114945;background:#fff;border:1px solid #afc8c6;border-radius:8px;padding:.55rem 1.1rem;cursor:pointer}button:first-child{background:#136861;color:#fff;border-color:#136861}fieldset{margin:1.6rem 0 0;padding:1rem;border:1px solid #dce5e6;border-radius:8px;flex:1}label{display:block;margin-bottom:.7rem}nav{margin-top:1.6rem}a{color:#136861;text-underline-offset:.2em}
</style>
<main><h1>{{.Title}}</h1><p role="status">{{.State}}</p>
<form method="post" action="/_anas/instance"><input type="hidden" name="csrf" value="{{.CSRF}}">
{{if .Running}}<button name="action" value="restart">{{.Restart}}</button><button name="action" value="stop">{{.Stop}}</button>{{else}}<button name="action" value="start">{{.Start}}</button>{{end}}
</form>
{{if .Choices}}<form method="post" action="/_anas/instance"><input type="hidden" name="csrf" value="{{.CSRF}}">
<fieldset><legend>{{.Policy}}</legend>{{range .Choices}}<label><input type="radio" name="action" value="{{.Value}}" {{if .Checked}}checked{{end}}> {{.Label}}</label>{{end}}<button>{{.Save}}</button></fieldset>
</form>{{end}}
<nav><a href="/">{{.Open}}</a>{{if .Extension}}<a href="{{.Extension}}">{{.Settings}}</a>{{end}}</nav></main></html>`))

func (s *Server) console(w http.ResponseWriter, r *http.Request, v *session) {
	// With no-referrer, browsers send Origin: null on a native form POST.
	// Preserve the same-origin check without sending referrers off site.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
	if r.URL.RawQuery != "" || r.URL.RawPath != "" {
		deny(w, 400)
		return
	}
	action := "status"
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if r.ParseForm() != nil || len(r.PostForm) != 2 || len(r.PostForm["action"]) != 1 || len(r.PostForm["csrf"]) != 1 || !ValidCSRF(r.Context(), r.PostForm.Get("csrf")) {
			deny(w, 403)
			return
		}
		action = r.PostForm.Get("action")
		if s.options.Pages.Policy != nil && userinstance.ValidPolicy(action) {
			if _, err := s.options.Pages.Policy(r.Context(), v.identity.Anchor, action); err != nil {
				deny(w, 403)
				return
			}
			http.Redirect(w, r, ConsolePath, http.StatusSeeOther)
			return
		}
		if action != "start" && action != "stop" && action != "restart" {
			deny(w, 400)
			return
		}
	default:
		deny(w, 405)
		return
	}
	state, err := s.options.Pages.Console(r.Context(), v.identity.Anchor, action)
	if err != nil {
		deny(w, 503)
		return
	}
	if action != "status" {
		http.Redirect(w, r, ConsolePath, http.StatusSeeOther)
		return
	}
	type choice struct {
		Value, Label string
		Checked      bool
	}
	data := struct {
		Policy, Save                                                                  string
		Choices                                                                       []choice
		Language, Title, State, Start, Stop, Restart, Open, Settings, Extension, CSRF string
		Running                                                                       bool
	}{
		Language: "en", Title: "My instance", State: "Not set up", Start: "Start", Stop: "Stop", Restart: "Restart", Open: "Open app", Settings: "App settings", Extension: s.options.Pages.Views[s.options.Pages.SettingsView], CSRF: v.csrf, Running: state == "running",
	}
	zh := strings.HasPrefix(strings.ToLower(r.Header.Get("Accept-Language")), "zh")
	if zh {
		data.Language, data.Title, data.State = "zh-CN", "我的实例", "尚未开通"
		data.Start, data.Stop, data.Restart, data.Open, data.Settings = "启动", "停止", "重启", "打开应用", "应用设置"
	}
	if state != "new" && s.options.Pages.Policy != nil {
		p, err := s.options.Pages.Policy(r.Context(), v.identity.Anchor, "read")
		if err != nil || !p.Valid() {
			deny(w, 503)
			return
		}
		labels := map[string]string{"always": "Always on", "background": "Keep running during background work", "idle": "Stop when idle"}
		data.Policy, data.Save = "Run policy", "Save"
		if zh {
			data.Policy, data.Save = "运行策略", "保存"
			labels = map[string]string{"always": "常驻", "background": "有后台工作时保持运行", "idle": "空闲时停止"}
		}
		for _, key := range p.Allowed {
			data.Choices = append(data.Choices, choice{key, labels[key], key == p.Policy})
		}
	}
	switch state {
	case "new":
	case "running":
		data.State = "Running"
		if zh {
			data.State = "运行中"
		}
	case "stopped":
		data.State = "Stopped"
		if zh {
			data.State = "已停止"
		}
	default:
		deny(w, 503)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = consolePage.Execute(w, data)
}
