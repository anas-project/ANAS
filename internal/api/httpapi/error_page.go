package httpapi

// REQUIREMENTS: CONSOLEUX-R-052

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/anas-project/ANAS/internal/appcatalog"
)

// browserNavigation reports a top-level page load. The browser shows that
// response body as the page, so a problem has to be rendered as HTML; API
// calls from the console keep the JSON problem they parse.
func browserNavigation(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	if destination := r.Header.Get("Sec-Fetch-Dest"); destination != "" {
		return destination == "document"
	}
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

// problemPageWriter passes every response through except a JSON problem,
// which it holds back so finish can render it as an error page.
type problemPageWriter struct {
	http.ResponseWriter
	request *http.Request
	held    bool
	status  int
	body    bytes.Buffer
	started bool
}

func (w *problemPageWriter) WriteHeader(status int) {
	if w.started || w.held {
		return
	}
	if strings.HasPrefix(w.Header().Get("Content-Type"), "application/problem+json") {
		w.held, w.status = true, status
		return
	}
	w.started = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *problemPageWriter) Write(body []byte) (int, error) {
	if !w.started && !w.held {
		w.WriteHeader(http.StatusOK)
	}
	if w.held {
		return w.body.Write(body)
	}
	return w.ResponseWriter.Write(body)
}

func (w *problemPageWriter) finish() {
	if !w.held {
		return
	}
	var parsed problem
	_ = json.Unmarshal(w.body.Bytes(), &parsed)
	writeProblemPage(w.ResponseWriter, w.request, w.status, parsed.Code)
}

const problemPageStyle = `:root{color-scheme:light dark;--bg:#f5f7fa;--fg:#172333;--muted:#506174;--card:#fff;--line:#dbe4ec;--accent:#0f5c58}
@media (prefers-color-scheme:dark){:root{--bg:#0e1623;--fg:#eff5fa;--muted:#bdccdc;--card:#152234;--line:#2b4058;--accent:#2dd4bf}}
body{margin:0;min-height:100vh;display:grid;place-items:center;background:var(--bg);color:var(--fg);font:16px/1.6 system-ui,-apple-system,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif}
main{box-sizing:border-box;width:min(560px,calc(100vw - 32px));padding:clamp(18px,5vw,32px);overflow-wrap:anywhere;background:var(--card);border:1px solid var(--line);border-radius:12px}
.status{margin:0;color:var(--accent);font-weight:700;font-size:16px;font-variant-numeric:tabular-nums}
h1{margin:4px 0 12px;font-size:22px;line-height:1.3}
p{margin:0 0 20px;color:var(--muted)}
code{font:13px ui-monospace,SFMono-Regular,Menlo,monospace;overflow-wrap:anywhere}
a{display:inline-flex;align-items:center;min-height:44px;color:var(--accent);font-weight:600;text-decoration:none}
a:hover{text-decoration:underline}`

var problemPageStyleSource = func() string {
	sum := sha256.Sum256([]byte(problemPageStyle))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

var problemPageTemplate = template.Must(template.New("problem").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Status}} · ANAS</title>
<style>{{.Style}}</style>
</head>
<body>
<main data-problem-page>
<p class="status">{{.Status}} {{.StatusText}}</p>
<h1>{{.Title}}</h1>
<p>{{.Hint}}{{if .Code}}<br><code>{{.Code}}</code>{{end}}</p>
<a href="/">{{.Home}}</a>
</main>
</body>
</html>
`))

type problemPageText struct {
	title, notFound, request, server, home string
}

// problemPageTexts follows the console languages (CONSOLEUX-R-044); the page
// is served before the console script loads, so it carries its own words.
var problemPageTexts = map[string]problemPageText{
	"zh-CN": {"无法打开此页面", "地址不存在，或控制台当前所处的阶段不提供这个页面。", "请求未被接受。请从控制台首页重新进入。", "控制台暂时无法处理请求，请稍后重试。", "返回控制台首页"},
	"zh-TW": {"無法開啟此頁面", "位址不存在，或主控台目前所處的階段不提供這個頁面。", "請求未被接受。請從主控台首頁重新進入。", "主控台暫時無法處理請求，請稍後再試。", "返回主控台首頁"},
	"en":    {"This page cannot be opened", "The address does not exist, or the console does not offer this page at its current stage.", "The request was not accepted. Open the console from its home page again.", "The console cannot handle the request right now. Try again shortly.", "Back to the console home page"},
	"ja":    {"このページを開けません", "アドレスが存在しないか、コンソールの現在の段階ではこのページを提供していません。", "リクエストは受け付けられませんでした。コンソールのホームから開き直してください。", "コンソールは現在リクエストを処理できません。しばらくしてから再試行してください。", "コンソールのホームに戻る"},
	"ko":    {"이 페이지를 열 수 없습니다", "주소가 없거나 콘솔의 현재 단계에서는 이 페이지를 제공하지 않습니다.", "요청이 받아들여지지 않았습니다. 콘솔 홈에서 다시 여세요.", "콘솔이 지금은 요청을 처리할 수 없습니다. 잠시 후 다시 시도하세요.", "콘솔 홈으로 돌아가기"},
	"fr":    {"Impossible d’ouvrir cette page", "L’adresse n’existe pas, ou la console ne propose pas cette page à son étape actuelle.", "La requête n’a pas été acceptée. Rouvrez la console depuis sa page d’accueil.", "La console ne peut pas traiter la requête pour le moment. Réessayez dans un instant.", "Retour à l’accueil de la console"},
	"de":    {"Diese Seite kann nicht geöffnet werden", "Die Adresse existiert nicht, oder die Konsole bietet diese Seite in ihrem aktuellen Stadium nicht an.", "Die Anfrage wurde nicht angenommen. Öffnen Sie die Konsole erneut über ihre Startseite.", "Die Konsole kann die Anfrage gerade nicht bearbeiten. Versuchen Sie es gleich noch einmal.", "Zurück zur Startseite der Konsole"},
	"es":    {"No se puede abrir esta página", "La dirección no existe o la consola no ofrece esta página en su etapa actual.", "La solicitud no se aceptó. Vuelva a abrir la consola desde su página de inicio.", "La consola no puede atender la solicitud ahora. Inténtelo de nuevo en breve.", "Volver al inicio de la consola"},
}

// writeProblemPage renders a problem for a page load. The page has no script
// and allows only its own stylesheet, so the code is shown as text only.
func writeProblemPage(w http.ResponseWriter, r *http.Request, status int, code string) {
	lang := appcatalog.SelectLanguage("", r.Header.Get("Accept-Language"), "")
	text, ok := problemPageTexts[lang]
	if !ok {
		lang, text = "en", problemPageTexts["en"]
	}
	hint := text.request
	switch {
	case status == http.StatusNotFound:
		hint = text.notFound
	case status >= 500:
		hint = text.server
	}
	var page bytes.Buffer
	if err := problemPageTemplate.Execute(&page, map[string]any{
		"Lang": lang, "Status": status, "StatusText": http.StatusText(status),
		"Title": text.title, "Hint": hint, "Code": code, "Home": text.home,
		"Style": template.CSS(problemPageStyle),
	}); err != nil {
		page.Reset()
		page.WriteString(http.StatusText(status))
	}
	writeStaticPage(w, r, status, &page)
}

func writeStaticPage(w http.ResponseWriter, r *http.Request, status int, page *bytes.Buffer) {
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Content-Security-Policy", "default-src 'none'; style-src "+problemPageStyleSource+"; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	header.Set("Content-Length", strconv.Itoa(page.Len()))
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(page.Bytes())
	}
}
