package main

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

func sameOrigin(r *http.Request, origin string) bool {
	return len(r.Header.Values("Origin")) == 1 && r.Header.Get("Origin") == origin
}
func validCSRF(token, value string) bool {
	return subtle.ConstantTimeCompare([]byte(ledger.CSRF(token)), []byte(value)) == 1
}
func uploadError(err error) error {
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		return ledger.ErrTooLarge
	}
	return ledger.ErrInvalid
}

func readUpload(w http.ResponseWriter, r *http.Request, token string, limit int64) (string, []byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, limit+(64<<10))
	reader, err := r.MultipartReader()
	if err != nil {
		return "", nil, ledger.ErrInvalid
	}
	var name, csrf string
	var body []byte
	seenCSRF := false
	seenFile := false
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", nil, uploadError(err)
		}
		switch part.FormName() {
		case "csrf":
			if seenCSRF || part.FileName() != "" {
				part.Close()
				return "", nil, ledger.ErrInvalid
			}
			seenCSRF = true
			value, err := io.ReadAll(io.LimitReader(part, 129))
			if err != nil {
				part.Close()
				return "", nil, uploadError(err)
			}
			if len(value) > 128 {
				part.Close()
				return "", nil, ledger.ErrInvalid
			}
			csrf = string(value)
		case "file":
			if seenFile || part.FileName() == "" {
				part.Close()
				return "", nil, ledger.ErrInvalid
			}
			seenFile = true
			name = part.FileName()
			body, err = io.ReadAll(io.LimitReader(part, limit+1))
			if err != nil {
				part.Close()
				return "", nil, uploadError(err)
			}
			if int64(len(body)) > limit {
				part.Close()
				return "", nil, ledger.ErrTooLarge
			}
		default:
			part.Close()
			return "", nil, ledger.ErrInvalid
		}
		if err := part.Close(); err != nil {
			return "", nil, uploadError(err)
		}
	}
	if !seenFile || !seenCSRF || !validCSRF(token, csrf) || len(body) == 0 {
		return "", nil, ledger.ErrInvalid
	}
	return name, body, nil
}
func materialFailure(w http.ResponseWriter, r *http.Request, err error) {
	if !strings.HasPrefix(r.URL.Path, "/materials") {
		fail(w, err)
		return
	}
	status, text := 503, "暂时无法处理，请稍后重试。"
	switch {
	case errors.Is(err, ledger.ErrTooLarge):
		status, text = 413, "文件超过当前大小上限。"
	case errors.Is(err, ledger.ErrInvalid):
		status, text = 400, "文件格式、完整性或确认信息无效，请返回后重试。"
	case errors.Is(err, ledger.ErrInUse):
		status, text = 409, "原件仍有引用，不能删除，内容与引用均已保留。"
	case errors.Is(err, ledger.ErrNotFound):
		status, text = 404, "无法访问这份原件。"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = materialErrorPage.Execute(w, text)
}
func (h *handler) materialRoutes(w http.ResponseWriter, r *http.Request, s ledger.Session, token string) bool {
	switch r.Method + " " + r.URL.Path {
	case "GET /materials", "GET /api/materials":
		items, err := h.store.Originals(r.Context(), s.LedgerID, 100)
		if err != nil {
			materialFailure(w, r, err)
			return true
		}
		if r.URL.Path == "/api/materials" {
			reply(w, 200, items)
			return true
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = materialListPage.Execute(w, struct {
			Items    []ledger.OriginalInfo
			CSRF     string
			Limit    int64
			LimitMiB string
		}{items, ledger.CSRF(token), h.config.originalLimit(), fmt.Sprintf("%.2f", float64(h.config.originalLimit())/(1<<20))})
		return true
	case "POST /materials/upload", "POST /api/materials":
		if !sameOrigin(r, h.config.URL) {
			materialFailure(w, r, ledger.ErrInvalid)
			return true
		}
		name, body, err := readUpload(w, r, token, h.config.originalLimit())
		if err != nil {
			materialFailure(w, r, err)
			return true
		}
		contentType, err := uploadType(name, body)
		if err != nil {
			materialFailure(w, r, err)
			return true
		}
		id := ledger.NewID()
		m := ledger.Material{ID: id, Origin: "upload", Name: name, MediaType: contentType, SourceLocator: "upload:" + id}
		info, err := h.store.SaveOriginal(r.Context(), s.LedgerID, m, body, h.config.originalLimit())
		if err != nil {
			materialFailure(w, r, err)
			return true
		}
		if r.URL.Path == "/api/materials" {
			reply(w, 201, info)
		} else {
			http.Redirect(w, r, "/materials/"+id, http.StatusSeeOther)
		}
		return true
	}
	api := strings.HasPrefix(r.URL.Path, "/api/materials/")
	ui := strings.HasPrefix(r.URL.Path, "/materials/")
	if !api && !ui {
		return false
	}
	prefix := "/materials/"
	if api {
		prefix = "/api/materials/"
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if len(parts) < 1 || !ledger.ValidID(parts[0]) {
		return false
	}
	id := parts[0]
	if r.Method == "GET" && len(parts) == 2 && parts[1] == "content" && api {
		m, body, err := h.store.Original(r.Context(), s.LedgerID, id)
		if err != nil {
			fail(w, err)
			return true
		}
		contentType, _, err := mime.ParseMediaType(m.MediaType)
		if err != nil {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": m.Name}))
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(200)
		_, _ = w.Write(body)
		return true
	}
	if r.Method == "GET" && ((ui && len(parts) == 1) || (api && len(parts) == 2 && parts[1] == "usage")) {
		info, err := h.store.OriginalInfo(r.Context(), s.LedgerID, id)
		if err != nil {
			materialFailure(w, r, err)
			return true
		}
		if api {
			reply(w, 200, info)
			return true
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = materialDetailPage.Execute(w, struct {
			Item ledger.OriginalInfo
			CSRF string
		}{info, ledger.CSRF(token)})
		return true
	}
	if r.Method == "POST" && len(parts) == 2 && parts[1] == "delete" {
		if !sameOrigin(r, h.config.URL) {
			materialFailure(w, r, ledger.ErrInvalid)
			return true
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil || len(r.PostForm["csrf"]) != 1 || len(r.PostForm["confirm"]) != 1 || r.PostForm.Get("confirm") != id || !validCSRF(token, r.PostForm.Get("csrf")) {
			materialFailure(w, r, ledger.ErrInvalid)
			return true
		}
		if err := h.store.DeleteOriginal(r.Context(), s.LedgerID, id); err != nil {
			materialFailure(w, r, err)
			return true
		}
		if api {
			w.WriteHeader(204)
		} else {
			http.Redirect(w, r, "/materials", http.StatusSeeOther)
		}
		return true
	}
	return false
}

const materialHeader = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/assets/bookkeeping.css"><title>原件与上传 · 个人记账</title><main><nav><a href="/">个人账目</a> / <a href="/materials">原件与上传</a></nav>`

var materialListPage = template.Must(template.New("materials").Parse(materialHeader + `<h1>原件与上传</h1><section><h2>保存新原件</h2><p>支持 XLSX 对账文件及 PDF、JPEG、PNG 收据。当前每份上限 {{.LimitMiB}} MiB（{{.Limit}} 字节）。原件保存后等待识别。</p><form method="post" enctype="multipart/form-data" action="/materials/upload"><input type="hidden" name="csrf" value="{{.CSRF}}"><label>选择文件 <input required type="file" name="file" accept=".xlsx,.pdf,.jpg,.jpeg,.png"></label><button>上传并保存</button></form></section><h2>最近保存的原件</h2><p>最多显示最近 100 份。</p><table><thead><tr><th>文件</th><th>取得途径</th><th>大小（字节）</th><th>引用数</th></tr></thead><tbody>{{range .Items}}<tr><td><a href="/materials/{{.ID}}">{{.Name}}</a></td><td>{{if eq .Origin "upload"}}用户上传{{else}}{{.MailboxAlias}}{{end}}</td><td>{{.SizeBytes}}</td><td>{{.References}}</td></tr>{{else}}<tr><td colspan="4">尚未保存原件。</td></tr>{{end}}</tbody></table></main></html>`))
var materialDetailPage = template.Must(template.New("material").Parse(materialHeader + `<h1>{{.Item.Name}}</h1><p>{{.Item.SizeBytes}} 字节 · {{if eq .Item.Origin "upload"}}用户上传{{else}}{{.Item.MailboxAlias}}{{end}}</p><p><a class="button" href="/api/materials/{{.Item.ID}}/content">下载已保存原件</a></p><section><h2>删除原件</h2>{{if .Item.References}}<p>当前有 {{.Item.References}} 处引用，禁止删除。原件与现有引用继续保留。</p>{{else}}<p>当前无引用。确认后将删除这份原件，不能从本应用恢复。</p><form method="post" action="/materials/{{.Item.ID}}/delete"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="confirm" value="{{.Item.ID}}"><button class="danger">确认删除原件</button></form>{{end}}</section></main></html>`))
var materialErrorPage = template.Must(template.New("error").Parse(materialHeader + `<h1>操作未完成</h1><p role="alert">{{.}}</p><p><a href="/materials">返回原件列表</a></p></main></html>`))

const materialCSS = `:root{font:16px/1.6 system-ui,sans-serif;color:#172330;background:#f3f5f8}body{margin:0}main{max-width:920px;margin:36px auto;padding:24px;background:white;border-radius:12px}nav{color:#526475}a{color:#1458a0}h1{font-size:1.8rem}section{background:#f5f8fc;padding:20px;border-radius:8px;margin:24px 0}label{display:block}input[type=file]{max-width:100%;margin:12px 0}button,.button{display:inline-block;padding:9px 16px;border:0;border-radius:6px;color:white;background:#1458a0;cursor:pointer;font:inherit;text-decoration:none}.danger{background:#a32932}table{width:100%;border-collapse:collapse}td,th{text-align:left;padding:12px 8px;border-bottom:1px solid #dce3eb;overflow-wrap:anywhere}@media(max-width:600px){main{margin:0;padding:18px;border-radius:0}td,th{padding:9px 4px;font-size:.9rem}}`
