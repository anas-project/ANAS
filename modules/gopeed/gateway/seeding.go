package gateway

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"mime"
	"net/http"

	"github.com/anas-project/ANAS/internal/actionabi"
	"github.com/anas-project/ANAS/internal/appcatalog"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

//go:embed seeding.html seeding.js seeding.css
var seedingAssets embed.FS
var seedingTemplate = template.Must(template.ParseFS(seedingAssets, "seeding.html"))

type seedAction struct {
	operation string
	settings  native.SeedingSettings
	id        string
}

// Parse and reject untrusted input before Acquire: malformed or unauthorized
// requests must not consume runtime capacity or touch another person's engine.
func (g *Gateway) parseSeedAction(r *http.Request) (*seedAction, int) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		return nil, 400
	}
	a := &seedAction{}
	switch r.URL.Path {
	case "/_anas/seeding/state":
		if r.Method != http.MethodGet {
			return nil, 405
		}
		a.operation = "state"
		return a, 0
	case "/_anas/seeding/settings":
		if r.Method != http.MethodPut {
			return nil, 405
		}
		a.operation = "settings"
	case "/_anas/seeding/stop":
		if r.Method != http.MethodPost {
			return nil, 405
		}
		a.operation = "stop"
	default:
		return nil, 404
	}
	if g.origin == "" || r.Header.Get("Origin") != g.origin || !auth.ValidCSRF(r.Context(), r.Header.Get("X-CSRF-Token")) {
		return nil, 403
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || r.Header.Get("Content-Encoding") != "" {
		return nil, 415
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1025))
	if err != nil || len(body) > 1024 {
		return nil, 400
	}
	if a.operation == "settings" {
		a.settings, err = native.ParseSeedingSettings(body)
	} else {
		var v struct {
			ID string `json:"task_id"`
		}
		err = actionabi.DecodeTypedObject(body, &v)
		if !native.ValidSeedTaskID(v.ID) {
			return nil, 400
		}
		a.id = v.ID
	}
	if err != nil {
		return nil, 400
	}
	return a, 0
}

func (g *Gateway) executeSeedAction(w http.ResponseWriter, r *http.Request, c *native.Client, a *seedAction) {
	var result any
	var err error
	switch a.operation {
	case "state":
		result, err = c.Seeding(r.Context())
	case "settings":
		err = c.SetSeeding(r.Context(), a.settings)
	case "stop":
		err = c.StopSeed(r.Context(), a.id)
	default:
		err = native.ErrObservation
	}
	// Revocation may cancel while the backend is replying. Never publish a
	// success or task/config result under a canceled lease or browser session.
	_, live := auth.Current(r.Context())
	if r.Context().Err() != nil || !live {
		http.Error(w, "Unauthorized", 401)
		return
	}
	if err != nil {
		status := 503
		if errors.Is(err, native.ErrSeedTask) {
			status = 409
		}
		if errors.Is(err, native.ErrSeedingInput) {
			status = 400
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if result == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (g *Gateway) seedingPage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method Not Allowed", 405)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path != "/_anas/seeding" {
		name, typ := "seeding.js", "text/javascript; charset=utf-8"
		if r.URL.Path == "/_anas/seeding.css" {
			name, typ = "seeding.css", "text/css; charset=utf-8"
		}
		body, err := seedingAssets.ReadFile(name)
		if err != nil {
			http.Error(w, "Service Unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", typ)
		_, _ = w.Write(body)
		return
	}
	language := appcatalog.SelectLanguage(r.URL.Query().Get("lang"), r.Header.Get("Accept-Language"), "en")
	text, ok := seedingTexts[language]
	if !ok {
		text = seedingTexts["en"]
	}
	var page bytes.Buffer
	if seedingTemplate.Execute(&page, text) != nil {
		http.Error(w, "Service Unavailable", 503)
		return
	}
	w.Header().Add("Vary", "Accept-Language")
	w.Header().Set("Content-Language", text.Language)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page.Bytes())
}

type seedingText struct {
	Language, Title, Introduction, Load, Open, Recovery, Settings, Keep, Ratio, Seconds, Save, Conditions, Applies, Tasks, Empty, Reason, Stopped, Stop, Confirm, Idle, Loading, Ready, Saved, Failed, Expired, Resume, Capacity, Space, Invalid, NoScript string
}

var seedingTexts = map[string]seedingText{
	"en":    {Language: "en", Title: "Seeding controls", Introduction: "Only your own download service is affected. This page does not start it. Loading your settings may start it; ordinary sign-out does not stop background uploads.", Load: "Load my service", Open: "Open Gopeed", Recovery: "Access recovery", Settings: "My seeding defaults", Keep: "Keep seeding until I stop it", Ratio: "Upload / download ratio", Seconds: "Seeding time (seconds)", Save: "Save settings", Conditions: "When continuous seeding is off, at least one condition must be positive. Zero disables that condition. Reaching either enabled condition stops uploading; continuous seeding ignores both.", Applies: "These defaults apply when a BT worker is next initialized. Saving does not restart paused tasks or change an already-running seed. Stop an existing upload individually below. Administrator limits remain in force.", Tasks: "My completed BT tasks", Empty: "No completed BT tasks.", Reason: "This task is still seeding. Its service stays running even without peers or upload traffic.", Stopped: "Seeding stopped; task and file retained.", Stop: "Stop seeding", Confirm: "Stop uploading this completed task? The saved task and file will be kept.", Idle: "Press Load my service to inspect your settings and tasks.", Loading: "Checking your service…", Ready: "Current settings loaded.", Saved: "Settings saved and read back. Running seeds retain their existing conditions.", Failed: "The operation could not be confirmed. Refresh before retrying; files are not deleted.", Expired: "Your session or access changed. Sign in again or complete access recovery.", Resume: "Your access must be confirmed on the recovery page before these controls can be used. Your files and tasks are kept.", Capacity: "Capacity is full. Retry after an active instance stops.", Space: "Download space is below its safety limit.", Invalid: "Choose continuous seeding or at least one positive, finite condition.", NoScript: "Enable JavaScript to use these controls. No service has been started."},
	"zh-CN": {Language: "zh-CN", Title: "做种管理", Introduction: "操作只影响本人的下载服务。打开本页不会启动服务；加载设置时可能唤醒服务。普通退出登录不会停止后台上传。", Load: "加载我的服务", Open: "打开 Gopeed", Recovery: "恢复访问", Settings: "我的默认做种策略", Keep: "持续做种，直到我手动停止", Ratio: "上传／下载比率", Seconds: "做种时长（秒）", Save: "保存设置", Conditions: "关闭持续做种时，至少一项停止条件须大于零。零表示禁用该条件；达到任一启用条件即停止上传。持续做种会忽略这两个条件。", Applies: "默认策略在 BT 工作器下一次初始化时生效。保存不会继续手动暂停的任务，也不会改变已经运行的种子；请在下方单独停止现有上传。管理员资源限制始终生效。", Tasks: "我的已完成 BT 任务", Empty: "暂无已完成的 BT 任务。", Reason: "此任务仍需做种，即使暂无接收方或上传流量，服务也会保持运行。", Stopped: "已停止做种，任务与文件保留。", Stop: "停止做种", Confirm: "停止上传这个已完成任务？已保存的任务和文件将保留。", Idle: "点击“加载我的服务”，查看本人的设置和任务。", Loading: "正在核对下载服务…", Ready: "已读取当前设置。", Saved: "设置已保存并读回核对。运行中的种子继续使用原有条件。", Failed: "暂时无法确认操作结果，请刷新核对后再重试。文件不会被删除。", Expired: "会话或访问权限发生变化，请重新登录或完成恢复确认。", Resume: "需要先在“恢复访问”页面确认后才能使用这些操作。文件和任务均已保留。", Capacity: "运行容量已满，请在活跃实例停止后重试。", Space: "下载空间低于安全余量。", Invalid: "请选择持续做种，或填写至少一项有效的正数停止条件。", NoScript: "请启用 JavaScript 使用这些操作。当前没有启动下载服务。"},
	"zh-TW": {Language: "zh-TW", Title: "做種管理", Introduction: "操作只影響本人的下載服務。開啟本頁不會啟動服務；載入設定時可能喚醒服務。一般登出不會停止背景上傳。", Load: "載入我的服務", Open: "開啟 Gopeed", Recovery: "恢復存取", Settings: "我的預設做種策略", Keep: "持續做種，直到我手動停止", Ratio: "上傳／下載比率", Seconds: "做種時長（秒）", Save: "儲存設定", Conditions: "關閉持續做種時，至少一項停止條件須大於零。零表示停用該條件；達到任一啟用條件即停止上傳。持續做種會忽略這兩個條件。", Applies: "預設策略在 BT 工作者下一次初始化時生效。儲存不會繼續手動暫停的任務，也不會改變已經執行的種子；請在下方單獨停止現有上傳。管理員資源限制始終生效。", Tasks: "我的已完成 BT 任務", Empty: "暫無已完成的 BT 任務。", Reason: "此任務仍需做種，即使暫無接收方或上傳流量，服務也會保持執行。", Stopped: "已停止做種，任務與檔案保留。", Stop: "停止做種", Confirm: "停止上傳這個已完成任務？已儲存的任務和檔案將保留。", Idle: "點擊「載入我的服務」，查看本人的設定和任務。", Loading: "正在核對下載服務…", Ready: "已讀取目前設定。", Saved: "設定已儲存並讀回核對。執行中的種子繼續使用原有條件。", Failed: "暫時無法確認操作結果，請重新載入核對後再重試。檔案不會被刪除。", Expired: "工作階段或存取權限發生變化，請重新登入或完成恢復確認。", Resume: "需要先在「恢復存取」頁面確認後才能使用這些操作。檔案和任務均已保留。", Capacity: "執行容量已滿，請在活躍執行個體停止後重試。", Space: "下載空間低於安全餘量。", Invalid: "請選擇持續做種，或填寫至少一項有效的正數停止條件。", NoScript: "請啟用 JavaScript 使用這些操作。目前沒有啟動下載服務。"},
}
