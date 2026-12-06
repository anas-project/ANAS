package auth

import (
	"bytes"
	"html/template"
	"net/http"
	"strings"

	"github.com/anas-project/ANAS/internal/appcatalog"
	shared "github.com/anas-project/ANAS/internal/userinstance/auth"
)

// Status pages replace bare protocol errors for top-level page loads. They
// carry no identity, path, other-user or backend diagnostic.
var statusTemplate = template.Must(template.ParseFS(recoveryAssets, "status.html"))

// Status kinds. The same names are sent as X-ANAS-Download-State so the
// account shell can explain API failures inside the official UI.
const (
	StatusStarting     = "starting"
	StatusCapacityFull = "capacity_full"
	StatusSpaceLow     = "space_low"
	StatusUnavailable  = "unavailable"
	StatusNotEnabled   = shared.StatusNotEnabled
	StatusLoginFailed  = shared.StatusLoginFailed
	StatusSignedOut    = shared.StatusSignedOut
)

type statusText struct{ Title, Body, Action, ActionHref string }

type statusLanguage struct {
	Language, NoScript string
	Pages              map[string]statusText
}

var statusTexts = map[string]statusLanguage{
	"en": {Language: "en", NoScript: "Enable JavaScript to start your download service, then reload this page.", Pages: map[string]statusText{
		StatusStarting:     {"Starting your download service", "Your download service is starting. This page opens Gopeed when it is ready; it usually takes under a minute.", "", ""},
		StatusCapacityFull: {"Download capacity is full", "The maximum number of active download services is reached. Your files and tasks are kept. Try again after another service becomes idle, or ask your administrator.", "Try again", "/"},
		StatusSpaceLow:     {"Download space is low", "The download disk is below its safety limit, so downloads are paused. Free some space or ask your administrator, then try again.", "Try again", "/"},
		StatusUnavailable:  {"Download service unavailable", "Your download service could not be started or reached. Your files and tasks are kept. Try again later; if it persists, ask your administrator.", "Try again", "/"},
		StatusNotEnabled:   {"No download service for this account", "You signed in, but this account has no Gopeed download service. Ask your administrator to enable it, or sign in with another account.", "Use another account", "/oidc/login?reauth=1"},
		StatusLoginFailed:  {"Sign-in was not completed", "The sign-in response could not be verified or has expired. Start sign-in again.", "Sign in", "/oidc/login"},
		StatusSignedOut:    {"Signed out", "You have signed out of Gopeed. Downloads and seeding already in progress continue in the background.", "Sign in again", "/oidc/login"},
	}},
	"zh-CN": {Language: "zh-CN", NoScript: "请启用 JavaScript 以启动下载服务，然后刷新本页。", Pages: map[string]statusText{
		StatusStarting:     {"正在启动下载服务", "你的下载服务正在启动，就绪后本页会自动打开 Gopeed，通常不到一分钟。", "", ""},
		StatusCapacityFull: {"下载容量已满", "同时运行的下载服务已达上限。你的文件和任务均已保留。请在其他服务空闲后重试，或联系管理员。", "重试", "/"},
		StatusSpaceLow:     {"下载空间不足", "下载磁盘低于安全余量，下载已暂停。请清理空间或联系管理员后重试。", "重试", "/"},
		StatusUnavailable:  {"下载服务暂不可用", "暂时无法启动或连接你的下载服务。文件和任务均已保留。请稍后重试；如持续出现，请联系管理员。", "重试", "/"},
		StatusNotEnabled:   {"此账号未开通下载服务", "你已登录，但该账号没有开通 Gopeed 下载服务。请联系管理员开通，或换一个账号登录。", "换一个账号", "/oidc/login?reauth=1"},
		StatusLoginFailed:  {"登录未完成", "登录回应无法核验或已过期，请重新登录。", "登录", "/oidc/login"},
		StatusSignedOut:    {"已退出", "你已退出 Gopeed。正在进行的下载和做种会在后台继续。", "重新登录", "/oidc/login"},
	}},
	"zh-TW": {Language: "zh-TW", NoScript: "請啟用 JavaScript 以啟動下載服務，然後重新載入本頁。", Pages: map[string]statusText{
		StatusStarting:     {"正在啟動下載服務", "你的下載服務正在啟動，就緒後本頁會自動開啟 Gopeed，通常不到一分鐘。", "", ""},
		StatusCapacityFull: {"下載容量已滿", "同時執行的下載服務已達上限。你的檔案和任務均已保留。請在其他服務閒置後重試，或聯絡管理員。", "重試", "/"},
		StatusSpaceLow:     {"下載空間不足", "下載磁碟低於安全餘量，下載已暫停。請清理空間或聯絡管理員後重試。", "重試", "/"},
		StatusUnavailable:  {"下載服務暫不可用", "暫時無法啟動或連線你的下載服務。檔案和任務均已保留。請稍後重試；如持續出現，請聯絡管理員。", "重試", "/"},
		StatusNotEnabled:   {"此帳號未開通下載服務", "你已登入，但該帳號沒有開通 Gopeed 下載服務。請聯絡管理員開通，或改用其他帳號登入。", "改用其他帳號", "/oidc/login?reauth=1"},
		StatusLoginFailed:  {"登入未完成", "登入回應無法核驗或已過期，請重新登入。", "登入", "/oidc/login"},
		StatusSignedOut:    {"已登出", "你已登出 Gopeed。正在進行的下載和做種會在背景繼續。", "重新登入", "/oidc/login"},
	}},
}

// Navigation reports a top-level page load; only those receive an HTML page.
// API, asset and file requests keep plain-text errors with the state header.
func Navigation(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	if mode := r.Header.Get("Sec-Fetch-Mode"); mode != "" {
		return mode == "navigate"
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// WriteStatus writes a localized page for a known kind. The starting page
// also embeds the wake-failure messages for its script.
func WriteStatus(w http.ResponseWriter, r *http.Request, code int, kind string) {
	language := appcatalog.SelectLanguage("", r.Header.Get("Accept-Language"), "en")
	texts, ok := statusTexts[language]
	if !ok {
		texts = statusTexts["en"]
	}
	page, ok := texts.Pages[kind]
	if !ok {
		page = texts.Pages[StatusUnavailable]
	}
	data := struct {
		Language, NoScript string
		statusText
		Wake   bool
		States map[string]string
	}{Language: texts.Language, NoScript: texts.NoScript, statusText: page, Wake: kind == StatusStarting}
	if data.Wake {
		data.States = map[string]string{}
		for _, state := range []string{StatusCapacityFull, StatusSpaceLow, StatusUnavailable} {
			data.States[state] = texts.Pages[state].Body
		}
	}
	var body bytes.Buffer
	if statusTemplate.Execute(&body, data) != nil {
		http.Error(w, http.StatusText(code), code)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Add("Vary", "Accept-Language")
	w.Header().Set("Content-Language", texts.Language)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = w.Write(body.Bytes())
}
