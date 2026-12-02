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

const materialCSS = `:root{font:16px/1.6 system-ui,sans-serif;color:#172330;background:#f3f5f8}body{margin:0}header{display:flex;flex-wrap:wrap;gap:8px 20px;align-items:center;max-width:920px;margin:0 auto;padding:16px 24px}header form{margin:0}.brand{font-weight:600;color:#172330;text-decoration:none}header nav{display:flex;flex-wrap:wrap;gap:4px 14px}.languages{width:100%;font-size:.85rem}.languages a[aria-current]{font-weight:600;color:#172330;text-decoration:none}main{max-width:920px;margin:0 auto 36px;padding:24px;background:white;border-radius:12px;box-sizing:border-box}nav.trail{color:#526475}a{color:#1458a0}h1{font-size:1.8rem}section{background:#f5f8fc;padding:20px;border-radius:8px;margin:24px 0}.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:16px}.cards section{margin:0}[role=alert]{color:#8a1f27}label{display:block}input[type=file]{max-width:100%;margin:12px 0}button,.button{display:inline-block;padding:9px 16px;border:0;border-radius:6px;color:white;background:#1458a0;cursor:pointer;font:inherit;text-decoration:none}.ghost{padding:6px 12px;color:#1458a0;background:transparent;border:1px solid #b9c7d6}.danger{background:#a32932}table{width:100%;border-collapse:collapse}td,th{text-align:left;padding:12px 8px;border-bottom:1px solid #dce3eb;overflow-wrap:anywhere}@media(max-width:600px){header{padding:12px 16px}main{margin:0;padding:18px 16px;border-radius:0}td,th{padding:9px 4px;font-size:.9rem}}`
