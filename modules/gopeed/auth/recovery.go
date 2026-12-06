package auth

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
	"strings"

	"github.com/anas-project/ANAS/internal/appcatalog"
)

// This page is owned by the authorization boundary, not the per-user engine.
// Loading it, its assets, or session status must never acquire a backend.
//
//go:embed recovery.html recovery.js recovery.css shell.js status.html status.js
var recoveryAssets embed.FS

var recoveryTemplate = template.Must(template.ParseFS(recoveryAssets, "recovery.html"))

type recoveryText struct {
	Language, Title, Introduction, Consent, Pending, Ready, Loading string
	Resume, Check, Open, SignIn, Unavailable, Expired, JavaScript   string
	Seeding                                                         string
}

var recoveryTexts = map[string]recoveryText{
	"en": {
		Language: "en", Title: "Resume your downloads",
		Seeding:      "Seeding controls",
		Introduction: "Your access changed and your download service was stopped. Your files and saved tasks have been kept.",
		Consent:      "Confirm that you want to use your download service again. Confirmation alone does not start it. Opening Gopeed afterwards may continue unfinished tasks; tasks you paused stay paused.",
		Pending:      "The previous instance has not yet been confirmed stopped. Check again before resuming.",
		Ready:        "Access is ready. Open Gopeed when you are ready to continue your work.",
		Loading:      "Checking your current access…", Resume: "Confirm recovery", Check: "Check again",
		Open: "Open Gopeed", SignIn: "Sign in again", Unavailable: "Recovery could not be confirmed. Check again; your files and tasks have not been removed.",
		Expired: "Your session is no longer valid. Sign in again to check your access.", JavaScript: "Enable JavaScript to review your status and confirm recovery. No work has been started.",
	},
	"zh-CN": {
		Language: "zh-CN", Title: "恢复下载服务",
		Seeding:      "做种管理",
		Introduction: "你的访问权限曾发生变化，下载服务已停止。原文件和已保存的任务均予以保留。",
		Consent:      "请确认是否重新使用下载服务。确认本身不会启动服务；之后打开 Gopeed 时，未完成任务可能继续执行，手动暂停的任务保持暂停。",
		Pending:      "尚未确认原实例已停止，请稍后重新检查，再执行恢复。",
		Ready:        "访问已恢复。准备继续时，请主动打开 Gopeed。",
		Loading:      "正在核对当前访问状态…", Resume: "确认恢复", Check: "重新检查",
		Open: "打开 Gopeed", SignIn: "重新登录", Unavailable: "暂时无法确认恢复，请重新检查。你的文件和任务没有被删除。",
		Expired: "当前会话已失效，请重新登录以核对访问权限。", JavaScript: "请启用 JavaScript，查看状态并确认恢复。当前没有启动任何任务。",
	},
	"zh-TW": {
		Language: "zh-TW", Title: "恢復下載服務",
		Seeding:      "做種管理",
		Introduction: "你的存取權限曾發生變化，下載服務已停止。原檔案和已儲存的任務均予以保留。",
		Consent:      "請確認是否重新使用下載服務。確認本身不會啟動服務；之後開啟 Gopeed 時，未完成任務可能繼續執行，手動暫停的任務保持暫停。",
		Pending:      "尚未確認原執行個體已停止，請稍後重新檢查，再執行恢復。",
		Ready:        "存取已恢復。準備繼續時，請主動開啟 Gopeed。",
		Loading:      "正在核對目前存取狀態…", Resume: "確認恢復", Check: "重新檢查",
		Open: "開啟 Gopeed", SignIn: "重新登入", Unavailable: "暫時無法確認恢復，請重新檢查。你的檔案和任務沒有被刪除。",
		Expired: "目前工作階段已失效，請重新登入以核對存取權限。", JavaScript: "請啟用 JavaScript，查看狀態並確認恢復。目前沒有啟動任何任務。",
	},
}

// serveRecovery runs behind the shared server, which has already required GET
// and a fresh identity for the caller.
func serveRecovery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	w.Header().Set("X-Frame-Options", "DENY")
	switch r.URL.Path {
	case "/_anas/recovery.js", "/_anas/recovery.css":
		name, contentType := "recovery.js", "text/javascript; charset=utf-8"
		if r.URL.Path == "/_anas/recovery.css" {
			name, contentType = "recovery.css", "text/css; charset=utf-8"
		}
		body, err := recoveryAssets.ReadFile(name)
		if err != nil {
			deny(w, http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(body)
	default:
		language := appcatalog.SelectLanguage(r.URL.Query().Get("lang"), r.Header.Get("Accept-Language"), "en")
		text, ok := recoveryTexts[language]
		if !ok {
			text = recoveryTexts["en"]
		}
		var page bytes.Buffer
		if recoveryTemplate.Execute(&page, text) != nil {
			deny(w, http.StatusServiceUnavailable)
			return
		}
		w.Header().Add("Vary", "Accept-Language")
		w.Header().Set("Content-Language", text.Language)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page.Bytes())
	}
}

// serveShell serves the account menu (and the cold-start wake script) to any live
// session, including one that must resume first: sign-out stays reachable.
func serveShell(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		deny(w, http.StatusMethodNotAllowed)
		return
	}
	body, err := recoveryAssets.ReadFile(strings.TrimPrefix(r.URL.Path, "/_anas/"))
	if err != nil {
		deny(w, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(body)
}

// serveStatusStyle is public, static and identity-free: status pages without
// a session (signed out, not enabled) must still render styled.
func serveStatusStyle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		deny(w, http.StatusMethodNotAllowed)
		return
	}
	body, err := recoveryAssets.ReadFile("recovery.css")
	if err != nil {
		deny(w, http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(body)
}

func deny(w http.ResponseWriter, status int) { http.Error(w, http.StatusText(status), status) }
