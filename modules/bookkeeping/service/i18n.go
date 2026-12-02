package main

import (
	"context"
	"net/http"
	"net/url"

	"github.com/anas-project/ANAS/internal/appcatalog"
	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

// Two remembered choices decide the page language:
//   - the in-app choice (?set_lang from the switcher here), kept only in this
//     application's cookie and never written back to the portal;
//   - the portal's language, passed on launch as ?lang and kept in a second
//     cookie so later pages inside this application keep using it.
//
// The in-app choice wins; "follow portal" (?set_lang=portal) clears it. After
// those come Accept-Language, the deployment default and English. An
// unsupported explicit choice resolves to English directly.
const languageCookie = "__Host-bookkeeping-lang"
const portalLanguageCookie = "__Host-bookkeeping-portal-lang"
const followPortal = "portal"

type languageKey struct{}
type languageChoice struct {
	Lang  string
	Local bool // an in-app choice is in effect
}

var languageNames = []struct{ Code, Name string }{
	{"zh-CN", "简体中文"}, {"zh-TW", "繁體中文"}, {"en", "English"}, {"ja", "日本語"},
	{"ko", "한국어"}, {"fr", "Français"}, {"de", "Deutsch"}, {"es", "Español"},
}

func languageCookieFor(w http.ResponseWriter, name, value string) {
	age := 365 * 24 * 3600
	if value == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
}

// withLanguage resolves the page language and removes ?lang and ?set_lang from
// the query so the strict query checks of the routes below never see them.
func (h *handler) withLanguage(w http.ResponseWriter, r *http.Request) *http.Request {
	local := readCookie(r, languageCookie)
	portal := readCookie(r, portalLanguageCookie)
	if r.Method == "GET" {
		if q, err := url.ParseQuery(r.URL.RawQuery); err == nil && (len(q["lang"]) > 0 || len(q["set_lang"]) > 0) {
			if value := q.Get("lang"); value != "" {
				portal = appcatalog.SelectLanguage(value, "", "")
				languageCookieFor(w, portalLanguageCookie, portal)
			}
			if value := q.Get("set_lang"); value == followPortal {
				local = ""
				languageCookieFor(w, languageCookie, "")
			} else if value != "" {
				local = appcatalog.SelectLanguage(value, "", "")
				languageCookieFor(w, languageCookie, local)
			}
			delete(q, "lang")
			delete(q, "set_lang")
			r.URL.RawQuery = q.Encode()
		}
	}
	choice := languageChoice{}
	switch {
	case appcatalog.SupportedKey(local):
		choice = languageChoice{Lang: local, Local: true}
	case appcatalog.SupportedKey(portal):
		choice.Lang = portal
	default:
		choice.Lang = appcatalog.SelectLanguage("", r.Header.Get("Accept-Language"), h.config.DefaultLanguage)
	}
	w.Header().Add("Vary", "Accept-Language, Cookie")
	return r.WithContext(context.WithValue(r.Context(), languageKey{}, choice))
}

func requestLanguage(r *http.Request) languageChoice {
	if choice, ok := r.Context().Value(languageKey{}).(languageChoice); ok {
		return choice
	}
	return languageChoice{Lang: "en"}
}

// page is the common data of every HTML page.
type page struct {
	Lang      string
	T         map[string]string
	Title     string
	CSRF      string
	Signed    bool
	Languages []languageLink
	// LocalLanguage is true while an in-app choice overrides the portal.
	LocalLanguage bool
	FollowPortal  string
}
type languageLink struct {
	Code, Name, URL string
	Current         bool
}

func newPage(r *http.Request, token, title string) page {
	choice := requestLanguage(r)
	lang := choice.Lang
	p := page{Lang: lang, T: words[lang], Signed: token != "", LocalLanguage: choice.Local, FollowPortal: r.URL.Path + "?set_lang=" + followPortal}
	p.Title = p.T[title]
	if token != "" {
		p.CSRF = ledger.CSRF(token)
	}
	for _, l := range languageNames {
		p.Languages = append(p.Languages, languageLink{Code: l.Code, Name: l.Name, URL: r.URL.Path + "?set_lang=" + l.Code, Current: l.Code == lang})
	}
	return p
}

func (p page) State(value string) string {
	switch value {
	case "active", "pending", "retry", "saved", "blocked", "stopped", "scanning", "complete", "gap", "needs_boundary":
		return p.T["state_"+value]
	}
	return p.T["state_waiting"]
}
func (p page) Failure(value string) string {
	switch value {
	case "":
		return ""
	case "original_size_limit", "source_unavailable", "capacity_exceeded", "retry_window_elapsed":
		return p.T["failure_"+value]
	case "authorization_denied", "raw_not_authorized":
		return p.T["failure_authorization"]
	}
	return p.T["failure_other"]
}

// words holds every page text by language, then by named key. Keys are the
// same in all eight languages (TestWordsComplete).
var words = map[string]map[string]string{
	"zh-CN": {
		"language_follow_portal": "跟随门户语言", "app_title": "个人记账", "nav_home": "首页", "nav_originals": "原件与上传", "nav_mail": "邮件配置", "sections": "页面", "language": "语言",
		"sign_in": "使用 IAM 登录", "sign_in_intro": "登录后可以保存、查看对账文件和收据原件。", "sign_out": "退出登录",
		"home_intro":        "原件保存后等待识别；自动生成账目的功能尚未开放。",
		"originals_heading": "原件", "originals_count": "已保存 %d 份原件。", "originals_count_more": "已保存至少 %d 份原件。",
		"originals_latest": "最近上传", "originals_empty": "尚未保存原件。上传对账文件或收据后会显示在这里。",
		"originals_failed": "暂时无法读取原件，请稍后刷新。", "originals_open": "上传或查看原件",
		"mail_heading": "邮件接入", "mail_disabled": "本应用未启用邮件接入。", "mail_account": "当前账号不是 ANAS 目录账号，不能绑定 Mail。",
		"mail_unavailable": "暂时无法读取 Mail 订阅状态，请稍后刷新或打开邮件配置检查。", "mail_none": "尚未绑定 Mail 订阅。",
		"mail_bound": "已绑定 %d 个订阅。", "mail_revoked": "已撤销 %d 个订阅。", "mail_pending": "待处理事件 %d 个。",
		"mail_attention": "有订阅尚未完成取件，请打开邮件配置查看。", "mail_received": "已接收 %d 封邮件，其中 %d 封原文已保存。", "mail_open": "打开邮件配置",
		"tx_heading": "账目", "tx_empty": "暂无账目。自动生成账目的功能尚未开放。", "tx_failed": "暂时无法读取账目，请稍后刷新。", "tx_untitled": "（无描述）",
		"upload_heading": "保存新原件", "upload_help": "支持 XLSX 对账文件及 PDF、JPEG、PNG 收据。当前每份上限 %s MiB（%d 字节）。原件保存后等待识别。",
		"upload_choose": "选择文件", "upload_submit": "上传并保存", "recent_heading": "最近保存的原件", "recent_help": "最多显示最近 100 份。",
		"col_file": "文件", "col_origin": "取得途径", "col_size": "大小（字节）", "col_refs": "引用数", "col_saved": "保存时间（UTC）",
		"origin_upload": "用户上传", "originals_none": "尚未保存原件。选择文件上传后会显示在这里。",
		"material_size": "%d 字节", "material_saved": "保存于 %s UTC", "material_download": "下载已保存原件", "delete_heading": "删除原件",
		"delete_in_use": "当前有 %d 处引用，禁止删除。原件与现有引用继续保留。", "delete_help": "当前无引用。确认后将删除这份原件，不能从本应用恢复。", "delete_submit": "确认删除原件",
		"error_title": "操作未完成", "back_home": "返回首页", "back_originals": "返回原件列表", "back_mail": "返回邮件配置",
		"err_unavailable": "暂时无法处理，请稍后重试。", "err_too_large": "文件超过当前大小上限。", "err_invalid_file": "文件格式、完整性或确认信息无效，请返回后重试。",
		"err_invalid": "请求无效，请返回页面后重试。", "err_in_use": "原件仍有引用，不能删除，内容与引用均已保留。", "err_not_found": "无法访问这份原件。",
		"err_unauthorized": "登录已失效或尚未登录，请重新登录。", "err_mail": "Mail 暂不可用或其配置未通过校验，请稍后重试；问题持续时请联系管理员。",
		"mail_intro":     "在 Mail 中选择邮箱、过滤条件、正文模式和历史范围，保存后生效。",
		"mail_ready":     "接收后先持久记录待补取任务，完整原文保存为邮件材料。页面重新加载可查看进度；邮件材料不等于已生成账单。",
		"mail_not_ready": "Provider 内容能力尚未就绪，订阅配置可以保留。", "mail_configure": "前往 Mail 配置", "subscriptions_heading": "订阅",
		"subscription": "订阅 %s", "subscription_revoked": "已撤销", "subscription_backfill": "历史扫描", "subscription_pending": "待处理",
		"subscriptions_none": "尚未配置订阅。点击“前往 Mail 配置”选择要接收的邮箱。", "receipts_heading": "邮件材料", "receipt": "邮件 %s",
		"receipt_download": "下载已保存原文", "receipt_retry": "重新补取", "receipts_none": "暂无接收记录。",
		"state_active": "已启用", "state_pending": "待补取", "state_retry": "等待重试", "state_saved": "原文已保存", "state_blocked": "取件授权已失效",
		"state_stopped": "自动重试已停止", "state_scanning": "正在扫描", "state_complete": "当前范围已扫描", "state_gap": "存在待恢复缺口",
		"state_needs_boundary": "需要重新保存历史范围", "state_waiting": "等待就绪",
		"failure_original_size_limit": "原文超过本应用保存限额，调整限额后可重新补取。", "failure_authorization": "Mail 当前未允许原文取件，请检查订阅后重试。",
		"failure_source_unavailable": "来源信息暂不可用，请检查 Mail 状态后重试。", "failure_capacity_exceeded": "Mail 临时快照容量不足，仍可按当前授权补取完整原文。",
		"failure_retry_window_elapsed": "已超过自动重试期限，可手动重试。", "failure_other": "尚未完成完整取件，可检查 Mail 状态后重试。",
	},
	"zh-TW": {
		"language_follow_portal": "跟隨入口網站語言", "app_title": "個人記帳", "nav_home": "首頁", "nav_originals": "原件與上傳", "nav_mail": "郵件設定", "sections": "頁面", "language": "語言",
		"sign_in": "使用 IAM 登入", "sign_in_intro": "登入後可以儲存、檢視對帳檔案和收據原件。", "sign_out": "登出",
		"home_intro":        "原件儲存後等待辨識；自動產生帳目的功能尚未開放。",
		"originals_heading": "原件", "originals_count": "已儲存 %d 份原件。", "originals_count_more": "已儲存至少 %d 份原件。",
		"originals_latest": "最近上傳", "originals_empty": "尚未儲存原件。上傳對帳檔案或收據後會顯示在這裡。",
		"originals_failed": "暫時無法讀取原件，請稍後重新整理。", "originals_open": "上傳或檢視原件",
		"mail_heading": "郵件接入", "mail_disabled": "本應用未啟用郵件接入。", "mail_account": "目前帳號不是 ANAS 目錄帳號，無法綁定 Mail。",
		"mail_unavailable": "暫時無法讀取 Mail 訂閱狀態，請稍後重新整理或開啟郵件設定檢查。", "mail_none": "尚未綁定 Mail 訂閱。",
		"mail_bound": "已綁定 %d 個訂閱。", "mail_revoked": "已撤銷 %d 個訂閱。", "mail_pending": "待處理事件 %d 個。",
		"mail_attention": "有訂閱尚未完成取件，請開啟郵件設定查看。", "mail_received": "已接收 %d 封郵件，其中 %d 封原文已儲存。", "mail_open": "開啟郵件設定",
		"tx_heading": "帳目", "tx_empty": "暫無帳目。自動產生帳目的功能尚未開放。", "tx_failed": "暫時無法讀取帳目，請稍後重新整理。", "tx_untitled": "（無描述）",
		"upload_heading": "儲存新原件", "upload_help": "支援 XLSX 對帳檔案及 PDF、JPEG、PNG 收據。目前每份上限 %s MiB（%d 位元組）。原件儲存後等待辨識。",
		"upload_choose": "選擇檔案", "upload_submit": "上傳並儲存", "recent_heading": "最近儲存的原件", "recent_help": "最多顯示最近 100 份。",
		"col_file": "檔案", "col_origin": "取得途徑", "col_size": "大小（位元組）", "col_refs": "引用數", "col_saved": "儲存時間（UTC）",
		"origin_upload": "使用者上傳", "originals_none": "尚未儲存原件。選擇檔案上傳後會顯示在這裡。",
		"material_size": "%d 位元組", "material_saved": "儲存於 %s UTC", "material_download": "下載已儲存原件", "delete_heading": "刪除原件",
		"delete_in_use": "目前有 %d 處引用，禁止刪除。原件與現有引用繼續保留。", "delete_help": "目前無引用。確認後將刪除這份原件，無法從本應用復原。", "delete_submit": "確認刪除原件",
		"error_title": "操作未完成", "back_home": "返回首頁", "back_originals": "返回原件列表", "back_mail": "返回郵件設定",
		"err_unavailable": "暫時無法處理，請稍後重試。", "err_too_large": "檔案超過目前大小上限。", "err_invalid_file": "檔案格式、完整性或確認資訊無效，請返回後重試。",
		"err_invalid": "請求無效，請返回頁面後重試。", "err_in_use": "原件仍有引用，無法刪除，內容與引用均已保留。", "err_not_found": "無法存取這份原件。",
		"err_unauthorized": "登入已失效或尚未登入，請重新登入。", "err_mail": "Mail 暫不可用或其設定未通過校驗，請稍後重試；問題持續時請聯絡管理員。",
		"mail_intro":     "在 Mail 中選擇信箱、篩選條件、內文模式和歷史範圍，儲存後生效。",
		"mail_ready":     "接收後先持久記錄待補取任務，完整原文儲存為郵件材料。重新載入頁面可查看進度；郵件材料不等於已產生帳單。",
		"mail_not_ready": "Provider 內容能力尚未就緒，訂閱設定可以保留。", "mail_configure": "前往 Mail 設定", "subscriptions_heading": "訂閱",
		"subscription": "訂閱 %s", "subscription_revoked": "已撤銷", "subscription_backfill": "歷史掃描", "subscription_pending": "待處理",
		"subscriptions_none": "尚未設定訂閱。點擊「前往 Mail 設定」選擇要接收的信箱。", "receipts_heading": "郵件材料", "receipt": "郵件 %s",
		"receipt_download": "下載已儲存原文", "receipt_retry": "重新補取", "receipts_none": "暫無接收紀錄。",
		"state_active": "已啟用", "state_pending": "待補取", "state_retry": "等待重試", "state_saved": "原文已儲存", "state_blocked": "取件授權已失效",
		"state_stopped": "自動重試已停止", "state_scanning": "正在掃描", "state_complete": "目前範圍已掃描", "state_gap": "存在待復原缺口",
		"state_needs_boundary": "需要重新儲存歷史範圍", "state_waiting": "等待就緒",
		"failure_original_size_limit": "原文超過本應用儲存限額，調整限額後可重新補取。", "failure_authorization": "Mail 目前未允許原文取件，請檢查訂閱後重試。",
		"failure_source_unavailable": "來源資訊暫不可用，請檢查 Mail 狀態後重試。", "failure_capacity_exceeded": "Mail 暫存快照容量不足，仍可依目前授權補取完整原文。",
		"failure_retry_window_elapsed": "已超過自動重試期限，可手動重試。", "failure_other": "尚未完成完整取件，可檢查 Mail 狀態後重試。",
	},
	"en": {
		"language_follow_portal": "Follow portal language", "app_title": "Personal bookkeeping", "nav_home": "Home", "nav_originals": "Originals and upload", "nav_mail": "Mail settings", "sections": "Pages", "language": "Language",
		"sign_in": "Sign in with IAM", "sign_in_intro": "Sign in to save and view original statements and receipts.", "sign_out": "Sign out",
		"home_intro":        "Saved originals wait for recognition; automatic creation of entries is not available yet.",
		"originals_heading": "Originals", "originals_count": "%d originals saved.", "originals_count_more": "At least %d originals saved.",
		"originals_latest": "Latest upload", "originals_empty": "No originals yet. Statements and receipts you upload appear here.",
		"originals_failed": "Originals cannot be read right now. Refresh later.", "originals_open": "Upload or view originals",
		"mail_heading": "Mail delivery", "mail_disabled": "Mail delivery is not enabled for this application.", "mail_account": "This account is not an ANAS directory account and cannot link Mail.",
		"mail_unavailable": "Mail subscription status is unavailable. Refresh later or check Mail settings.", "mail_none": "No Mail subscription is linked yet.",
		"mail_bound": "%d subscriptions linked.", "mail_revoked": "%d subscriptions revoked.", "mail_pending": "%d events pending.",
		"mail_attention": "A subscription has not finished fetching mail. Open Mail settings for details.", "mail_received": "%d messages received, %d with the original saved.", "mail_open": "Open Mail settings",
		"tx_heading": "Entries", "tx_empty": "No entries yet. Automatic creation of entries is not available yet.", "tx_failed": "Entries cannot be read right now. Refresh later.", "tx_untitled": "(no description)",
		"upload_heading": "Save a new original", "upload_help": "XLSX statements and PDF, JPEG or PNG receipts are accepted, up to %s MiB (%d bytes) each. Saved originals wait for recognition.",
		"upload_choose": "Choose file", "upload_submit": "Upload and save", "recent_heading": "Recently saved originals", "recent_help": "Shows up to the latest 100.",
		"col_file": "File", "col_origin": "Source", "col_size": "Size (bytes)", "col_refs": "References", "col_saved": "Saved (UTC)",
		"origin_upload": "Uploaded", "originals_none": "No originals yet. Files you upload appear here.",
		"material_size": "%d bytes", "material_saved": "Saved %s UTC", "material_download": "Download saved original", "delete_heading": "Delete original",
		"delete_in_use": "Referenced %d times, so it cannot be deleted. The original and its references are kept.", "delete_help": "No references. Confirming deletes this original; this application cannot restore it.", "delete_submit": "Delete original",
		"error_title": "Action not completed", "back_home": "Back to home", "back_originals": "Back to originals", "back_mail": "Back to Mail settings",
		"err_unavailable": "This cannot be processed right now. Try again later.", "err_too_large": "The file exceeds the current size limit.", "err_invalid_file": "The file format, integrity or confirmation is invalid. Go back and try again.",
		"err_invalid": "The request is invalid. Go back and try again.", "err_in_use": "The original is still referenced and cannot be deleted. Its content and references are kept.", "err_not_found": "This original cannot be accessed.",
		"err_unauthorized": "You are not signed in or your session has expired. Sign in again.", "err_mail": "Mail is unavailable or its configuration failed verification. Try again later, and contact your administrator if it persists.",
		"mail_intro":     "Choose mailboxes, filters, body mode and history range in Mail; they apply once saved.",
		"mail_ready":     "Received mail is first recorded as a pending fetch, then the full original is saved as mail material. Reload to see progress; mail material is not yet a bill.",
		"mail_not_ready": "The provider's content capability is not ready yet; subscription settings are kept.", "mail_configure": "Configure in Mail", "subscriptions_heading": "Subscriptions",
		"subscription": "Subscription %s", "subscription_revoked": "Revoked", "subscription_backfill": "History scan", "subscription_pending": "Pending",
		"subscriptions_none": "No subscription yet. Choose “Configure in Mail” to pick the mailboxes to receive.", "receipts_heading": "Mail material", "receipt": "Message %s",
		"receipt_download": "Download saved original", "receipt_retry": "Fetch again", "receipts_none": "Nothing received yet.",
		"state_active": "Active", "state_pending": "Waiting to fetch", "state_retry": "Waiting to retry", "state_saved": "Original saved", "state_blocked": "Fetch authorization revoked",
		"state_stopped": "Automatic retry stopped", "state_scanning": "Scanning", "state_complete": "Current range scanned", "state_gap": "Gap waiting for recovery",
		"state_needs_boundary": "History range must be saved again", "state_waiting": "Waiting until ready",
		"failure_original_size_limit": "The original exceeds this application's limit. Fetch again after raising the limit.", "failure_authorization": "Mail does not currently allow fetching the original. Check the subscription and retry.",
		"failure_source_unavailable": "Source information is unavailable. Check Mail and retry.", "failure_capacity_exceeded": "Mail's temporary snapshot is full; the full original can still be fetched under the current authorization.",
		"failure_retry_window_elapsed": "The automatic retry period has passed. You can retry manually.", "failure_other": "The full message has not been fetched yet. Check Mail and retry.",
	},
	"ja": {
		"language_follow_portal": "ポータルの言語に従う", "app_title": "個人の帳簿", "nav_home": "ホーム", "nav_originals": "原本とアップロード", "nav_mail": "メール設定", "sections": "ページ", "language": "言語",
		"sign_in": "IAM でサインイン", "sign_in_intro": "サインインすると、明細ファイルや領収書の原本を保存・閲覧できます。", "sign_out": "サインアウト",
		"home_intro":        "保存した原本は認識待ちです。仕訳の自動作成はまだ利用できません。",
		"originals_heading": "原本", "originals_count": "原本 %d 件を保存済みです。", "originals_count_more": "原本を少なくとも %d 件保存済みです。",
		"originals_latest": "最新のアップロード", "originals_empty": "原本はまだありません。明細や領収書をアップロードするとここに表示されます。",
		"originals_failed": "原本を読み込めません。しばらくしてから再読み込みしてください。", "originals_open": "原本をアップロード・閲覧",
		"mail_heading": "メール連携", "mail_disabled": "このアプリではメール連携が有効になっていません。", "mail_account": "このアカウントは ANAS ディレクトリのアカウントではないため、Mail と連携できません。",
		"mail_unavailable": "Mail の購読状態を読み込めません。後で再読み込みするか、メール設定を確認してください。", "mail_none": "Mail の購読はまだ連携されていません。",
		"mail_bound": "購読 %d 件を連携済みです。", "mail_revoked": "購読 %d 件は取り消されています。", "mail_pending": "未処理のイベントが %d 件あります。",
		"mail_attention": "取得が完了していない購読があります。メール設定で確認してください。", "mail_received": "%d 通を受信し、うち %d 通の原文を保存済みです。", "mail_open": "メール設定を開く",
		"tx_heading": "仕訳", "tx_empty": "仕訳はまだありません。仕訳の自動作成はまだ利用できません。", "tx_failed": "仕訳を読み込めません。しばらくしてから再読み込みしてください。", "tx_untitled": "（説明なし）",
		"upload_heading": "原本を保存", "upload_help": "XLSX の明細ファイルと PDF・JPEG・PNG の領収書に対応しています。1 件あたり上限 %s MiB（%d バイト）。保存した原本は認識待ちになります。",
		"upload_choose": "ファイルを選択", "upload_submit": "アップロードして保存", "recent_heading": "最近保存した原本", "recent_help": "最新の 100 件まで表示します。",
		"col_file": "ファイル", "col_origin": "入手経路", "col_size": "サイズ（バイト）", "col_refs": "参照数", "col_saved": "保存日時（UTC）",
		"origin_upload": "アップロード", "originals_none": "原本はまだありません。アップロードしたファイルがここに表示されます。",
		"material_size": "%d バイト", "material_saved": "%s UTC に保存", "material_download": "保存した原本をダウンロード", "delete_heading": "原本を削除",
		"delete_in_use": "%d 件の参照があるため削除できません。原本と参照はそのまま保持されます。", "delete_help": "参照はありません。確認するとこの原本を削除し、このアプリでは復元できません。", "delete_submit": "原本を削除する",
		"error_title": "操作は完了していません", "back_home": "ホームに戻る", "back_originals": "原本一覧に戻る", "back_mail": "メール設定に戻る",
		"err_unavailable": "現在処理できません。しばらくしてから再試行してください。", "err_too_large": "ファイルが現在のサイズ上限を超えています。", "err_invalid_file": "ファイル形式、整合性、または確認情報が無効です。戻ってやり直してください。",
		"err_invalid": "無効なリクエストです。ページに戻ってやり直してください。", "err_in_use": "原本はまだ参照されているため削除できません。内容と参照は保持されています。", "err_not_found": "この原本にはアクセスできません。",
		"err_unauthorized": "サインインしていないか、セッションの有効期限が切れました。もう一度サインインしてください。", "err_mail": "Mail が利用できないか、その設定の検証に失敗しました。後で再試行し、続く場合は管理者に連絡してください。",
		"mail_intro":     "Mail でメールボックス、フィルター、本文モード、履歴の範囲を選び、保存すると反映されます。",
		"mail_ready":     "受信したメールはまず取得待ちとして記録され、その後原文全体がメール資料として保存されます。再読み込みで進捗を確認できます。メール資料はまだ請求書ではありません。",
		"mail_not_ready": "プロバイダーのコンテンツ機能はまだ準備できていません。購読設定は保持されます。", "mail_configure": "Mail で設定", "subscriptions_heading": "購読",
		"subscription": "購読 %s", "subscription_revoked": "取り消し済み", "subscription_backfill": "履歴スキャン", "subscription_pending": "未処理",
		"subscriptions_none": "購読はまだありません。「Mail で設定」から受信するメールボックスを選んでください。", "receipts_heading": "メール資料", "receipt": "メール %s",
		"receipt_download": "保存した原文をダウンロード", "receipt_retry": "再取得", "receipts_none": "受信記録はまだありません。",
		"state_active": "有効", "state_pending": "取得待ち", "state_retry": "再試行待ち", "state_saved": "原文を保存済み", "state_blocked": "取得の許可が失効",
		"state_stopped": "自動再試行は停止", "state_scanning": "スキャン中", "state_complete": "現在の範囲をスキャン済み", "state_gap": "復旧待ちの欠落あり",
		"state_needs_boundary": "履歴の範囲を再保存してください", "state_waiting": "準備待ち",
		"failure_original_size_limit": "原文がこのアプリの保存上限を超えています。上限を変更してから再取得してください。", "failure_authorization": "Mail は現在原文の取得を許可していません。購読を確認して再試行してください。",
		"failure_source_unavailable": "送信元の情報を取得できません。Mail の状態を確認して再試行してください。", "failure_capacity_exceeded": "Mail の一時スナップショットの容量が不足しています。現在の許可で原文全体は取得できます。",
		"failure_retry_window_elapsed": "自動再試行の期限を過ぎました。手動で再試行できます。", "failure_other": "メール全体の取得はまだ完了していません。Mail の状態を確認して再試行してください。",
	},
	"ko": {
		"language_follow_portal": "포털 언어 따르기", "app_title": "개인 가계부", "nav_home": "홈", "nav_originals": "원본과 업로드", "nav_mail": "메일 설정", "sections": "페이지", "language": "언어",
		"sign_in": "IAM으로 로그인", "sign_in_intro": "로그인하면 명세서 파일과 영수증 원본을 저장하고 볼 수 있습니다.", "sign_out": "로그아웃",
		"home_intro":        "저장한 원본은 인식을 기다립니다. 항목 자동 생성은 아직 제공되지 않습니다.",
		"originals_heading": "원본", "originals_count": "원본 %d개를 저장했습니다.", "originals_count_more": "원본을 최소 %d개 저장했습니다.",
		"originals_latest": "최근 업로드", "originals_empty": "아직 원본이 없습니다. 명세서나 영수증을 올리면 여기에 표시됩니다.",
		"originals_failed": "지금은 원본을 읽을 수 없습니다. 잠시 후 새로 고치세요.", "originals_open": "원본 업로드 또는 보기",
		"mail_heading": "메일 연동", "mail_disabled": "이 애플리케이션에서는 메일 연동이 켜져 있지 않습니다.", "mail_account": "이 계정은 ANAS 디렉터리 계정이 아니어서 Mail과 연결할 수 없습니다.",
		"mail_unavailable": "Mail 구독 상태를 읽을 수 없습니다. 잠시 후 새로 고치거나 메일 설정을 확인하세요.", "mail_none": "아직 연결된 Mail 구독이 없습니다.",
		"mail_bound": "구독 %d개가 연결되어 있습니다.", "mail_revoked": "구독 %d개가 취소되었습니다.", "mail_pending": "대기 중인 이벤트 %d개.",
		"mail_attention": "메일 가져오기를 마치지 못한 구독이 있습니다. 메일 설정에서 확인하세요.", "mail_received": "메일 %d통을 받았고 그중 %d통의 원문을 저장했습니다.", "mail_open": "메일 설정 열기",
		"tx_heading": "항목", "tx_empty": "아직 항목이 없습니다. 항목 자동 생성은 아직 제공되지 않습니다.", "tx_failed": "지금은 항목을 읽을 수 없습니다. 잠시 후 새로 고치세요.", "tx_untitled": "(설명 없음)",
		"upload_heading": "새 원본 저장", "upload_help": "XLSX 명세서 파일과 PDF, JPEG, PNG 영수증을 지원합니다. 파일당 최대 %s MiB(%d바이트)입니다. 저장한 원본은 인식을 기다립니다.",
		"upload_choose": "파일 선택", "upload_submit": "업로드하고 저장", "recent_heading": "최근 저장한 원본", "recent_help": "최근 100개까지 표시합니다.",
		"col_file": "파일", "col_origin": "출처", "col_size": "크기(바이트)", "col_refs": "참조 수", "col_saved": "저장 시각(UTC)",
		"origin_upload": "직접 업로드", "originals_none": "아직 원본이 없습니다. 업로드한 파일이 여기에 표시됩니다.",
		"material_size": "%d바이트", "material_saved": "%s UTC에 저장", "material_download": "저장한 원본 다운로드", "delete_heading": "원본 삭제",
		"delete_in_use": "참조가 %d개 있어 삭제할 수 없습니다. 원본과 기존 참조는 유지됩니다.", "delete_help": "참조가 없습니다. 확인하면 이 원본이 삭제되며 이 애플리케이션에서 복구할 수 없습니다.", "delete_submit": "원본 삭제",
		"error_title": "작업을 완료하지 못했습니다", "back_home": "홈으로", "back_originals": "원본 목록으로", "back_mail": "메일 설정으로",
		"err_unavailable": "지금은 처리할 수 없습니다. 잠시 후 다시 시도하세요.", "err_too_large": "파일이 현재 크기 제한을 넘습니다.", "err_invalid_file": "파일 형식, 무결성 또는 확인 정보가 올바르지 않습니다. 돌아가서 다시 시도하세요.",
		"err_invalid": "잘못된 요청입니다. 페이지로 돌아가 다시 시도하세요.", "err_in_use": "원본이 아직 참조되고 있어 삭제할 수 없습니다. 내용과 참조는 유지됩니다.", "err_not_found": "이 원본에 접근할 수 없습니다.",
		"err_unauthorized": "로그인하지 않았거나 세션이 만료되었습니다. 다시 로그인하세요.", "err_mail": "Mail을 사용할 수 없거나 설정 검증에 실패했습니다. 잠시 후 다시 시도하고, 계속되면 관리자에게 문의하세요.",
		"mail_intro":     "Mail에서 메일함, 필터, 본문 모드, 기록 범위를 고르고 저장하면 적용됩니다.",
		"mail_ready":     "받은 메일은 먼저 가져오기 대기로 기록된 뒤 전체 원문이 메일 자료로 저장됩니다. 새로 고치면 진행 상황을 볼 수 있습니다. 메일 자료가 곧 청구서는 아닙니다.",
		"mail_not_ready": "제공자의 콘텐츠 기능이 아직 준비되지 않았습니다. 구독 설정은 유지됩니다.", "mail_configure": "Mail에서 설정", "subscriptions_heading": "구독",
		"subscription": "구독 %s", "subscription_revoked": "취소됨", "subscription_backfill": "기록 검사", "subscription_pending": "대기",
		"subscriptions_none": "아직 구독이 없습니다. ‘Mail에서 설정’을 눌러 받을 메일함을 고르세요.", "receipts_heading": "메일 자료", "receipt": "메일 %s",
		"receipt_download": "저장한 원문 다운로드", "receipt_retry": "다시 가져오기", "receipts_none": "아직 받은 기록이 없습니다.",
		"state_active": "사용 중", "state_pending": "가져오기 대기", "state_retry": "재시도 대기", "state_saved": "원문 저장됨", "state_blocked": "가져오기 권한 만료",
		"state_stopped": "자동 재시도 중지", "state_scanning": "검사 중", "state_complete": "현재 범위 검사 완료", "state_gap": "복구 대기 중인 누락 있음",
		"state_needs_boundary": "기록 범위를 다시 저장해야 함", "state_waiting": "준비 대기",
		"failure_original_size_limit": "원문이 이 애플리케이션의 저장 한도를 넘습니다. 한도를 바꾼 뒤 다시 가져오세요.", "failure_authorization": "Mail이 지금은 원문 가져오기를 허용하지 않습니다. 구독을 확인하고 다시 시도하세요.",
		"failure_source_unavailable": "출처 정보를 사용할 수 없습니다. Mail 상태를 확인하고 다시 시도하세요.", "failure_capacity_exceeded": "Mail 임시 스냅숏 용량이 부족합니다. 현재 권한으로 전체 원문은 가져올 수 있습니다.",
		"failure_retry_window_elapsed": "자동 재시도 기한이 지났습니다. 직접 다시 시도할 수 있습니다.", "failure_other": "전체 메일을 아직 가져오지 못했습니다. Mail 상태를 확인하고 다시 시도하세요.",
	},
	"fr": {
		"language_follow_portal": "Suivre la langue du portail", "app_title": "Comptabilité personnelle", "nav_home": "Accueil", "nav_originals": "Originaux et envoi", "nav_mail": "Réglages Mail", "sections": "Pages", "language": "Langue",
		"sign_in": "Se connecter avec l’IAM", "sign_in_intro": "Connectez-vous pour enregistrer et consulter les relevés et reçus originaux.", "sign_out": "Se déconnecter",
		"home_intro":        "Les originaux enregistrés attendent leur reconnaissance ; la création automatique d’écritures n’est pas encore disponible.",
		"originals_heading": "Originaux", "originals_count": "%d originaux enregistrés.", "originals_count_more": "Au moins %d originaux enregistrés.",
		"originals_latest": "Dernier envoi", "originals_empty": "Aucun original pour l’instant. Les relevés et reçus envoyés apparaissent ici.",
		"originals_failed": "Impossible de lire les originaux pour le moment. Actualisez plus tard.", "originals_open": "Envoyer ou consulter des originaux",
		"mail_heading": "Réception par Mail", "mail_disabled": "La réception par Mail n’est pas activée pour cette application.", "mail_account": "Ce compte n’est pas un compte de l’annuaire ANAS et ne peut pas être lié à Mail.",
		"mail_unavailable": "L’état des abonnements Mail est indisponible. Actualisez plus tard ou vérifiez les réglages Mail.", "mail_none": "Aucun abonnement Mail n’est encore lié.",
		"mail_bound": "%d abonnements liés.", "mail_revoked": "%d abonnements révoqués.", "mail_pending": "%d événements en attente.",
		"mail_attention": "Un abonnement n’a pas fini de récupérer le courrier. Ouvrez les réglages Mail pour en savoir plus.", "mail_received": "%d messages reçus, dont %d avec l’original enregistré.", "mail_open": "Ouvrir les réglages Mail",
		"tx_heading": "Écritures", "tx_empty": "Aucune écriture pour l’instant. La création automatique d’écritures n’est pas encore disponible.", "tx_failed": "Impossible de lire les écritures pour le moment. Actualisez plus tard.", "tx_untitled": "(sans description)",
		"upload_heading": "Enregistrer un nouvel original", "upload_help": "Relevés XLSX et reçus PDF, JPEG ou PNG acceptés, jusqu’à %s Mio (%d octets) chacun. Les originaux enregistrés attendent leur reconnaissance.",
		"upload_choose": "Choisir un fichier", "upload_submit": "Envoyer et enregistrer", "recent_heading": "Originaux enregistrés récemment", "recent_help": "Affiche au plus les 100 derniers.",
		"col_file": "Fichier", "col_origin": "Provenance", "col_size": "Taille (octets)", "col_refs": "Références", "col_saved": "Enregistré (UTC)",
		"origin_upload": "Envoyé", "originals_none": "Aucun original pour l’instant. Les fichiers envoyés apparaissent ici.",
		"material_size": "%d octets", "material_saved": "Enregistré le %s UTC", "material_download": "Télécharger l’original enregistré", "delete_heading": "Supprimer l’original",
		"delete_in_use": "Référencé %d fois, il ne peut pas être supprimé. L’original et ses références sont conservés.", "delete_help": "Aucune référence. La confirmation supprime cet original ; cette application ne peut pas le restaurer.", "delete_submit": "Supprimer l’original",
		"error_title": "Action non terminée", "back_home": "Retour à l’accueil", "back_originals": "Retour aux originaux", "back_mail": "Retour aux réglages Mail",
		"err_unavailable": "Traitement impossible pour le moment. Réessayez plus tard.", "err_too_large": "Le fichier dépasse la taille maximale actuelle.", "err_invalid_file": "Le format, l’intégrité ou la confirmation du fichier est invalide. Revenez en arrière et réessayez.",
		"err_invalid": "Requête invalide. Revenez à la page et réessayez.", "err_in_use": "L’original est encore référencé et ne peut pas être supprimé. Son contenu et ses références sont conservés.", "err_not_found": "Cet original est inaccessible.",
		"err_unauthorized": "Vous n’êtes pas connecté ou votre session a expiré. Reconnectez-vous.", "err_mail": "Mail est indisponible ou sa configuration n’a pas été validée. Réessayez plus tard et contactez l’administrateur si cela persiste.",
		"mail_intro":     "Choisissez dans Mail les boîtes, filtres, mode du corps et période d’historique ; ils s’appliquent une fois enregistrés.",
		"mail_ready":     "Le courrier reçu est d’abord noté comme récupération en attente, puis l’original complet est enregistré comme document de courrier. Actualisez pour voir la progression ; un document de courrier n’est pas encore une facture.",
		"mail_not_ready": "La capacité de contenu du fournisseur n’est pas encore prête ; les réglages d’abonnement sont conservés.", "mail_configure": "Configurer dans Mail", "subscriptions_heading": "Abonnements",
		"subscription": "Abonnement %s", "subscription_revoked": "Révoqué", "subscription_backfill": "Analyse de l’historique", "subscription_pending": "En attente",
		"subscriptions_none": "Aucun abonnement pour l’instant. Choisissez « Configurer dans Mail » pour sélectionner les boîtes à recevoir.", "receipts_heading": "Documents de courrier", "receipt": "Message %s",
		"receipt_download": "Télécharger l’original enregistré", "receipt_retry": "Récupérer à nouveau", "receipts_none": "Rien n’a encore été reçu.",
		"state_active": "Actif", "state_pending": "En attente de récupération", "state_retry": "En attente de nouvel essai", "state_saved": "Original enregistré", "state_blocked": "Autorisation de récupération révoquée",
		"state_stopped": "Nouveaux essais automatiques arrêtés", "state_scanning": "Analyse en cours", "state_complete": "Période actuelle analysée", "state_gap": "Lacune en attente de reprise",
		"state_needs_boundary": "La période d’historique doit être réenregistrée", "state_waiting": "En attente de disponibilité",
		"failure_original_size_limit": "L’original dépasse la limite de cette application. Récupérez-le à nouveau après avoir relevé la limite.", "failure_authorization": "Mail n’autorise pas actuellement la récupération de l’original. Vérifiez l’abonnement et réessayez.",
		"failure_source_unavailable": "Les informations de provenance sont indisponibles. Vérifiez Mail et réessayez.", "failure_capacity_exceeded": "L’instantané temporaire de Mail est plein ; l’original complet reste récupérable avec l’autorisation actuelle.",
		"failure_retry_window_elapsed": "La période de nouvel essai automatique est dépassée. Vous pouvez réessayer manuellement.", "failure_other": "Le message complet n’a pas encore été récupéré. Vérifiez Mail et réessayez.",
	},
	"de": {
		"language_follow_portal": "Sprache des Portals verwenden", "app_title": "Private Buchhaltung", "nav_home": "Start", "nav_originals": "Originale und Upload", "nav_mail": "Mail-Einstellungen", "sections": "Seiten", "language": "Sprache",
		"sign_in": "Mit IAM anmelden", "sign_in_intro": "Melden Sie sich an, um Kontoauszüge und Belege im Original zu speichern und anzusehen.", "sign_out": "Abmelden",
		"home_intro":        "Gespeicherte Originale warten auf die Erkennung; das automatische Anlegen von Buchungen ist noch nicht verfügbar.",
		"originals_heading": "Originale", "originals_count": "%d Originale gespeichert.", "originals_count_more": "Mindestens %d Originale gespeichert.",
		"originals_latest": "Zuletzt hochgeladen", "originals_empty": "Noch keine Originale. Hochgeladene Auszüge und Belege erscheinen hier.",
		"originals_failed": "Originale können gerade nicht gelesen werden. Bitte später neu laden.", "originals_open": "Originale hochladen oder ansehen",
		"mail_heading": "Mail-Empfang", "mail_disabled": "Der Mail-Empfang ist für diese Anwendung nicht aktiviert.", "mail_account": "Dieses Konto ist kein ANAS-Verzeichniskonto und kann nicht mit Mail verknüpft werden.",
		"mail_unavailable": "Der Status der Mail-Abonnements ist nicht verfügbar. Später neu laden oder die Mail-Einstellungen prüfen.", "mail_none": "Noch kein Mail-Abonnement verknüpft.",
		"mail_bound": "%d Abonnements verknüpft.", "mail_revoked": "%d Abonnements widerrufen.", "mail_pending": "%d Ereignisse ausstehend.",
		"mail_attention": "Ein Abonnement hat den Abruf noch nicht abgeschlossen. Details in den Mail-Einstellungen.", "mail_received": "%d Nachrichten empfangen, davon %d mit gespeichertem Original.", "mail_open": "Mail-Einstellungen öffnen",
		"tx_heading": "Buchungen", "tx_empty": "Noch keine Buchungen. Das automatische Anlegen von Buchungen ist noch nicht verfügbar.", "tx_failed": "Buchungen können gerade nicht gelesen werden. Bitte später neu laden.", "tx_untitled": "(ohne Beschreibung)",
		"upload_heading": "Neues Original speichern", "upload_help": "XLSX-Kontoauszüge sowie PDF-, JPEG- oder PNG-Belege bis je %s MiB (%d Byte). Gespeicherte Originale warten auf die Erkennung.",
		"upload_choose": "Datei wählen", "upload_submit": "Hochladen und speichern", "recent_heading": "Zuletzt gespeicherte Originale", "recent_help": "Zeigt höchstens die letzten 100.",
		"col_file": "Datei", "col_origin": "Herkunft", "col_size": "Größe (Byte)", "col_refs": "Verweise", "col_saved": "Gespeichert (UTC)",
		"origin_upload": "Hochgeladen", "originals_none": "Noch keine Originale. Hochgeladene Dateien erscheinen hier.",
		"material_size": "%d Byte", "material_saved": "Gespeichert am %s UTC", "material_download": "Gespeichertes Original herunterladen", "delete_heading": "Original löschen",
		"delete_in_use": "%d Verweise vorhanden, daher nicht löschbar. Original und Verweise bleiben erhalten.", "delete_help": "Keine Verweise. Nach Bestätigung wird dieses Original gelöscht und kann in dieser Anwendung nicht wiederhergestellt werden.", "delete_submit": "Original löschen",
		"error_title": "Aktion nicht abgeschlossen", "back_home": "Zur Startseite", "back_originals": "Zu den Originalen", "back_mail": "Zu den Mail-Einstellungen",
		"err_unavailable": "Das kann gerade nicht verarbeitet werden. Bitte später erneut versuchen.", "err_too_large": "Die Datei überschreitet die aktuelle Größenbegrenzung.", "err_invalid_file": "Dateiformat, Integrität oder Bestätigung ungültig. Bitte zurückgehen und erneut versuchen.",
		"err_invalid": "Ungültige Anfrage. Bitte zur Seite zurückgehen und erneut versuchen.", "err_in_use": "Das Original wird noch verwendet und kann nicht gelöscht werden. Inhalt und Verweise bleiben erhalten.", "err_not_found": "Auf dieses Original kann nicht zugegriffen werden.",
		"err_unauthorized": "Sie sind nicht angemeldet oder die Sitzung ist abgelaufen. Bitte erneut anmelden.", "err_mail": "Mail ist nicht verfügbar oder die Konfiguration wurde nicht bestätigt. Später erneut versuchen und bei anhaltendem Problem die Administration kontaktieren.",
		"mail_intro":     "Postfächer, Filter, Textmodus und Verlaufszeitraum werden in Mail gewählt und gelten nach dem Speichern.",
		"mail_ready":     "Empfangene Mail wird zuerst als ausstehender Abruf vermerkt, dann wird das vollständige Original als Mail-Unterlage gespeichert. Neu laden zeigt den Fortschritt; eine Mail-Unterlage ist noch keine Rechnung.",
		"mail_not_ready": "Die Inhaltsfunktion des Anbieters ist noch nicht bereit; Abonnement-Einstellungen bleiben erhalten.", "mail_configure": "In Mail einrichten", "subscriptions_heading": "Abonnements",
		"subscription": "Abonnement %s", "subscription_revoked": "Widerrufen", "subscription_backfill": "Verlaufsprüfung", "subscription_pending": "Ausstehend",
		"subscriptions_none": "Noch kein Abonnement. Mit „In Mail einrichten“ die zu empfangenden Postfächer wählen.", "receipts_heading": "Mail-Unterlagen", "receipt": "Nachricht %s",
		"receipt_download": "Gespeichertes Original herunterladen", "receipt_retry": "Erneut abrufen", "receipts_none": "Noch nichts empfangen.",
		"state_active": "Aktiv", "state_pending": "Abruf ausstehend", "state_retry": "Wartet auf erneuten Versuch", "state_saved": "Original gespeichert", "state_blocked": "Abrufberechtigung widerrufen",
		"state_stopped": "Automatische Wiederholung gestoppt", "state_scanning": "Wird geprüft", "state_complete": "Aktueller Zeitraum geprüft", "state_gap": "Lücke wartet auf Wiederherstellung",
		"state_needs_boundary": "Verlaufszeitraum muss erneut gespeichert werden", "state_waiting": "Wartet auf Bereitschaft",
		"failure_original_size_limit": "Das Original überschreitet die Grenze dieser Anwendung. Nach Anheben der Grenze erneut abrufen.", "failure_authorization": "Mail erlaubt derzeit keinen Abruf des Originals. Abonnement prüfen und erneut versuchen.",
		"failure_source_unavailable": "Herkunftsangaben sind nicht verfügbar. Mail prüfen und erneut versuchen.", "failure_capacity_exceeded": "Der temporäre Mail-Schnappschuss ist voll; das vollständige Original bleibt mit der aktuellen Berechtigung abrufbar.",
		"failure_retry_window_elapsed": "Die Frist für automatische Wiederholungen ist abgelaufen. Manuell erneut versuchen ist möglich.", "failure_other": "Die vollständige Nachricht wurde noch nicht abgerufen. Mail prüfen und erneut versuchen.",
	},
	"es": {
		"language_follow_portal": "Usar el idioma del portal", "app_title": "Contabilidad personal", "nav_home": "Inicio", "nav_originals": "Originales y subida", "nav_mail": "Ajustes de Mail", "sections": "Páginas", "language": "Idioma",
		"sign_in": "Iniciar sesión con IAM", "sign_in_intro": "Inicia sesión para guardar y consultar extractos y recibos originales.", "sign_out": "Cerrar sesión",
		"home_intro":        "Los originales guardados esperan su reconocimiento; la creación automática de asientos aún no está disponible.",
		"originals_heading": "Originales", "originals_count": "%d originales guardados.", "originals_count_more": "Al menos %d originales guardados.",
		"originals_latest": "Última subida", "originals_empty": "Aún no hay originales. Los extractos y recibos que subas aparecerán aquí.",
		"originals_failed": "Ahora no se pueden leer los originales. Actualiza más tarde.", "originals_open": "Subir o consultar originales",
		"mail_heading": "Recepción por Mail", "mail_disabled": "La recepción por Mail no está activada en esta aplicación.", "mail_account": "Esta cuenta no es del directorio ANAS y no puede vincularse con Mail.",
		"mail_unavailable": "El estado de las suscripciones de Mail no está disponible. Actualiza más tarde o revisa los ajustes de Mail.", "mail_none": "Aún no hay ninguna suscripción de Mail vinculada.",
		"mail_bound": "%d suscripciones vinculadas.", "mail_revoked": "%d suscripciones revocadas.", "mail_pending": "%d eventos pendientes.",
		"mail_attention": "Una suscripción no ha terminado de obtener el correo. Abre los ajustes de Mail para ver detalles.", "mail_received": "%d mensajes recibidos, %d con el original guardado.", "mail_open": "Abrir ajustes de Mail",
		"tx_heading": "Asientos", "tx_empty": "Aún no hay asientos. La creación automática de asientos aún no está disponible.", "tx_failed": "Ahora no se pueden leer los asientos. Actualiza más tarde.", "tx_untitled": "(sin descripción)",
		"upload_heading": "Guardar un original nuevo", "upload_help": "Se aceptan extractos XLSX y recibos PDF, JPEG o PNG de hasta %s MiB (%d bytes) cada uno. Los originales guardados esperan su reconocimiento.",
		"upload_choose": "Elegir archivo", "upload_submit": "Subir y guardar", "recent_heading": "Originales guardados recientemente", "recent_help": "Muestra como máximo los 100 más recientes.",
		"col_file": "Archivo", "col_origin": "Procedencia", "col_size": "Tamaño (bytes)", "col_refs": "Referencias", "col_saved": "Guardado (UTC)",
		"origin_upload": "Subido", "originals_none": "Aún no hay originales. Los archivos que subas aparecerán aquí.",
		"material_size": "%d bytes", "material_saved": "Guardado el %s UTC", "material_download": "Descargar el original guardado", "delete_heading": "Eliminar original",
		"delete_in_use": "Tiene %d referencias, así que no se puede eliminar. El original y sus referencias se conservan.", "delete_help": "Sin referencias. Al confirmar se elimina este original y esta aplicación no puede recuperarlo.", "delete_submit": "Eliminar original",
		"error_title": "Acción no completada", "back_home": "Volver al inicio", "back_originals": "Volver a los originales", "back_mail": "Volver a los ajustes de Mail",
		"err_unavailable": "Ahora no se puede procesar. Inténtalo más tarde.", "err_too_large": "El archivo supera el límite de tamaño actual.", "err_invalid_file": "El formato, la integridad o la confirmación del archivo no son válidos. Vuelve e inténtalo de nuevo.",
		"err_invalid": "La solicitud no es válida. Vuelve a la página e inténtalo de nuevo.", "err_in_use": "El original aún tiene referencias y no se puede eliminar. Su contenido y referencias se conservan.", "err_not_found": "No se puede acceder a este original.",
		"err_unauthorized": "No has iniciado sesión o la sesión ha caducado. Vuelve a iniciar sesión.", "err_mail": "Mail no está disponible o su configuración no superó la verificación. Inténtalo más tarde y contacta con el administrador si persiste.",
		"mail_intro":     "Elige en Mail los buzones, filtros, modo del cuerpo y periodo del historial; se aplican al guardarlos.",
		"mail_ready":     "El correo recibido se registra primero como obtención pendiente y después se guarda el original completo como material de correo. Actualiza para ver el progreso; el material de correo aún no es una factura.",
		"mail_not_ready": "La capacidad de contenido del proveedor aún no está lista; los ajustes de suscripción se conservan.", "mail_configure": "Configurar en Mail", "subscriptions_heading": "Suscripciones",
		"subscription": "Suscripción %s", "subscription_revoked": "Revocada", "subscription_backfill": "Revisión del historial", "subscription_pending": "Pendientes",
		"subscriptions_none": "Aún no hay suscripciones. Elige «Configurar en Mail» para seleccionar los buzones que recibir.", "receipts_heading": "Material de correo", "receipt": "Mensaje %s",
		"receipt_download": "Descargar el original guardado", "receipt_retry": "Obtener de nuevo", "receipts_none": "Aún no se ha recibido nada.",
		"state_active": "Activa", "state_pending": "Pendiente de obtener", "state_retry": "Esperando reintento", "state_saved": "Original guardado", "state_blocked": "Autorización de obtención revocada",
		"state_stopped": "Reintentos automáticos detenidos", "state_scanning": "Revisando", "state_complete": "Periodo actual revisado", "state_gap": "Hueco pendiente de recuperar",
		"state_needs_boundary": "Hay que volver a guardar el periodo del historial", "state_waiting": "Esperando a estar lista",
		"failure_original_size_limit": "El original supera el límite de esta aplicación. Vuelve a obtenerlo tras ampliar el límite.", "failure_authorization": "Mail no permite ahora obtener el original. Revisa la suscripción y vuelve a intentarlo.",
		"failure_source_unavailable": "La información de procedencia no está disponible. Revisa Mail y vuelve a intentarlo.", "failure_capacity_exceeded": "La instantánea temporal de Mail está llena; el original completo aún puede obtenerse con la autorización actual.",
		"failure_retry_window_elapsed": "Ha pasado el plazo de reintentos automáticos. Puedes reintentarlo manualmente.", "failure_other": "Aún no se ha obtenido el mensaje completo. Revisa Mail y vuelve a intentarlo.",
	},
}
