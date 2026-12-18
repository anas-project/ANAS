package main

import (
	"crypto/subtle"
	"errors"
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
func (h *handler) materialRoutes(w http.ResponseWriter, r *http.Request, s ledger.Session, token string) bool {
	switch r.Method + " " + r.URL.Path {
	case "GET /materials", "GET /api/materials":
		items, err := h.store.Originals(r.Context(), s.LedgerID, 100)
		if err != nil {
			pageFailure(w, r, token, err)
			return true
		}
		if r.URL.Path == "/api/materials" {
			reply(w, 200, items)
			return true
		}
		p := newPage(r, token, "nav_originals")
		render(w, 200, materialListPage, p.Lang, struct {
			page
			Items    []ledger.OriginalInfo
			Limit    int64
			LimitMiB string
		}{p, items, h.config.originalLimit(), limitMiB(h.config.originalLimit())})
		return true
	case "POST /materials/upload", "POST /api/materials":
		if !sameOrigin(r, h.config.URL) {
			pageFailure(w, r, token, ledger.ErrInvalid)
			return true
		}
		name, body, err := readUpload(w, r, token, h.config.originalLimit())
		if err != nil {
			pageFailure(w, r, token, err)
			return true
		}
		contentType, err := uploadType(name, body)
		if err != nil {
			pageFailure(w, r, token, err)
			return true
		}
		id := ledger.NewID()
		m := ledger.Material{ID: id, Origin: "upload", Name: name, MediaType: contentType, SourceLocator: "upload:" + id}
		info, err := h.store.SaveOriginal(r.Context(), s.LedgerID, m, body, h.config.originalLimit())
		if err != nil {
			pageFailure(w, r, token, err)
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
			pageFailure(w, r, token, err)
			return true
		}
		if api {
			reply(w, 200, info)
			return true
		}
		p := newPage(r, token, "nav_originals")
		p.Title = info.Name
		render(w, 200, materialDetailPage, p.Lang, struct {
			page
			Item ledger.OriginalInfo
		}{p, info})
		return true
	}
	if r.Method == "POST" && len(parts) == 2 && parts[1] == "delete" {
		if !sameOrigin(r, h.config.URL) {
			pageFailure(w, r, token, ledger.ErrInvalid)
			return true
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil || len(r.PostForm["csrf"]) != 1 || len(r.PostForm["confirm"]) != 1 || r.PostForm.Get("confirm") != id || !validCSRF(token, r.PostForm.Get("csrf")) {
			pageFailure(w, r, token, ledger.ErrInvalid)
			return true
		}
		if err := h.store.DeleteOriginal(r.Context(), s.LedgerID, id); err != nil {
			pageFailure(w, r, token, err)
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

const materialCSS = `:root{color-scheme:light dark;font:16px/1.6 system-ui,sans-serif;--bg:#f5f7fa;--surface:#fff;--text:#172333;--muted:#506174;--line:#d3dfe7;--accent:#0f5c58;--on:#fff;--danger:#9d2932;--alert:#96212a}
@media(prefers-color-scheme:dark){:root{--bg:#0e1623;--surface:#152234;--text:#eff5fa;--muted:#bdccdc;--line:#394e67;--accent:#2dd4bf;--on:#062d2b;--alert:#ffacac}}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text);overflow-wrap:anywhere}
header,main{width:min(100% - 32px,1040px);margin:auto}
header,header nav{display:flex;align-items:center;flex-wrap:wrap;gap:6px 18px}
header{padding:16px 0;border-bottom:1px solid var(--line)}
header form{margin-left:auto}
.brand{font-weight:750;font-size:1.1rem;color:var(--text)}
header a{display:inline-flex;align-items:center;min-height:44px;text-decoration:none}
.languages{width:100%;font-size:.875rem;gap:4px 14px}
.languages a[aria-current]{font-weight:650;box-shadow:inset 0 -3px var(--accent)}
main{margin-block:28px}
a{color:var(--accent);text-underline-offset:4px}
a:hover{text-decoration:underline}
h1{font-size:clamp(1.45rem,4vw,2rem);line-height:1.3}
h2{font-size:1.15rem;margin-top:0}
h1+p,.trail{color:var(--muted)}
section,main>form,table{background:var(--surface);padding:clamp(16px,3vw,24px);border:1px solid var(--line);border-radius:14px;margin:20px 0}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,270px),1fr));gap:16px}
.cards section{margin:0;min-width:0}
.cards ul{padding-inline-start:1.25rem}
[role=alert]{color:var(--alert)}
label{display:block}
input[type=file]{display:block;width:100%;padding:18px;border:1px dashed var(--muted);border-radius:10px;margin:12px 0}
input,button,.button{max-width:100%;font:inherit}
button,.button{display:inline-flex;align-items:center;justify-content:center;min-height:44px;padding:8px 16px;border:0;border-radius:8px;color:var(--on);background:var(--accent);cursor:pointer;text-decoration:none}
.ghost{color:var(--accent);background:transparent;border:1px solid var(--line)}
.danger{background:var(--danger);color:white}
:focus-visible{outline:3px solid var(--accent);outline-offset:3px}
table{width:100%;border-spacing:0;padding:0}
td,th{text-align:left;padding:12px;border-bottom:1px solid var(--line)}
th{color:var(--muted)}
tr:last-child td{border:0}
@media(max-width:680px){
  header{gap:4px 12px}
  header nav:not(.languages){order:2;width:100%}
  .languages{order:3}
  header nav{gap:4px 12px}
  table,tbody,tr,td{display:block}
  thead{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)}
  tr{padding:12px;border-bottom:1px solid var(--line)}
  td{padding:4px;border:0}
  td[data-label]{display:grid;grid-template-columns:32% minmax(0,1fr);gap:8px}
  td[data-label]::before{content:attr(data-label);color:var(--muted)}
}`
