package main

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

// Every HTML page shares one layout. Texts come only from page.T by named key.
const pageTop = `{{define "top"}}<!doctype html><html lang="{{.Lang}}"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/assets/bookkeeping.css"><title>{{if .Title}}{{.Title}} · {{end}}{{.T.app_title}}</title><header><a class="brand" href="/">{{.T.app_title}}</a>{{if .Signed}}<nav aria-label="{{.T.sections}}"><a href="/">{{.T.nav_home}}</a><a href="/materials">{{.T.nav_originals}}</a><a href="/settings/mail">{{.T.nav_mail}}</a></nav><form method="post" action="/logout"><input type="hidden" name="csrf" value="{{.CSRF}}"><button class="ghost">{{.T.sign_out}}</button></form>{{end}}<nav class="languages" aria-label="{{.T.language}}">{{range .Languages}}<a href="{{.URL}}" lang="{{.Code}}" hreflang="{{.Code}}"{{if .Current}} aria-current="true"{{end}}>{{.Name}}</a>{{end}}{{if .LocalLanguage}}<a href="{{.FollowPortal}}">{{.T.language_follow_portal}}</a>{{end}}</nav></header><main>{{end}}`
const pageBottom = `{{define "bottom"}}</main></html>{{end}}`

func pageTemplate(name, body string) *template.Template {
	return template.Must(template.New(name).Parse(pageTop + pageBottom + body))
}

var anonymousPage = pageTemplate("anonymous", `{{template "top" .}}<h1>{{.T.app_title}}</h1><p>{{.T.sign_in_intro}}</p><p><a class="button" href="/login">{{.T.sign_in}}</a></p>{{template "bottom" .}}`)

var homePage = pageTemplate("home", `{{template "top" .}}<h1>{{.T.app_title}}</h1><p>{{.T.home_intro}}</p><div class="cards">
<section aria-labelledby="originals"><h2 id="originals">{{.T.originals_heading}}</h2>{{if .OriginalsFailed}}<p role="alert">{{.T.originals_failed}}</p>{{else if .Recent}}<p>{{if .MoreOriginals}}{{printf .T.originals_count_more .OriginalCount}}{{else}}{{printf .T.originals_count .OriginalCount}}{{end}}</p><p><strong>{{.T.originals_latest}}</strong> <a href="/materials/{{(index .Recent 0).ID}}">{{(index .Recent 0).Name}}</a> · {{(index .Recent 0).CreatedAt.UTC.Format "2006-01-02 15:04"}} UTC</p><ul>{{range .Recent}}<li><a href="/materials/{{.ID}}">{{.Name}}</a></li>{{end}}</ul>{{else}}<p>{{.T.originals_empty}}</p>{{end}}<p><a class="button" href="/materials">{{.T.originals_open}}</a></p></section>
<section aria-labelledby="mail"><h2 id="mail">{{.T.mail_heading}}</h2>{{with .Mail}}{{if eq .Status "disabled"}}<p>{{$.T.mail_disabled}}</p>{{else if eq .Status "account"}}<p>{{$.T.mail_account}}</p>{{else if eq .Status "unavailable"}}<p role="alert">{{$.T.mail_unavailable}}</p>{{else if eq .Status "none"}}<p>{{$.T.mail_none}}</p>{{else}}<p>{{printf $.T.mail_bound .Active}}{{if .Revoked}} {{printf $.T.mail_revoked .Revoked}}{{end}}{{if .Pending}} {{printf $.T.mail_pending .Pending}}{{end}}</p>{{if .Attention}}<p role="alert">{{$.T.mail_attention}}</p>{{end}}{{end}}{{if .ReceiptsKnown}}<p>{{printf $.T.mail_received .Received .Saved}}</p>{{end}}{{if ne .Status "disabled"}}<p><a class="button" href="/settings/mail">{{$.T.mail_open}}</a></p>{{end}}{{end}}</section>
<section aria-labelledby="entries"><h2 id="entries">{{.T.tx_heading}}</h2>{{if .EntriesFailed}}<p role="alert">{{.T.tx_failed}}</p>{{else}}<ul>{{range .Entries}}<li>{{if .Description}}{{.Description}}{{else}}{{$.T.tx_untitled}}{{end}}</li>{{else}}<li>{{.T.tx_empty}}</li>{{end}}</ul>{{end}}</section></div>{{template "bottom" .}}`)

var materialListPage = pageTemplate("materials", `{{template "top" .}}<h1>{{.T.nav_originals}}</h1><section><h2>{{.T.upload_heading}}</h2><p>{{printf .T.upload_help .LimitMiB .Limit}}</p><form method="post" enctype="multipart/form-data" action="/materials/upload"><input type="hidden" name="csrf" value="{{.CSRF}}"><label>{{.T.upload_choose}} <input required type="file" name="file" accept=".xlsx,.pdf,.jpg,.jpeg,.png"></label><button>{{.T.upload_submit}}</button></form></section><h2>{{.T.recent_heading}}</h2><p>{{.T.recent_help}}</p><table><thead><tr><th>{{.T.col_file}}</th><th>{{.T.col_origin}}</th><th>{{.T.col_saved}}</th><th>{{.T.col_size}}</th><th>{{.T.col_refs}}</th></tr></thead><tbody>{{range .Items}}<tr><td data-label="{{$.T.col_file}}"><a href="/materials/{{.ID}}">{{.Name}}</a></td><td data-label="{{$.T.col_origin}}">{{if eq .Origin "upload"}}{{$.T.origin_upload}}{{else}}{{.MailboxAlias}}{{end}}</td><td data-label="{{$.T.col_saved}}">{{.CreatedAt.UTC.Format "2006-01-02 15:04"}}</td><td data-label="{{$.T.col_size}}">{{.SizeBytes}}</td><td data-label="{{$.T.col_refs}}">{{.References}}</td></tr>{{else}}<tr><td colspan="5">{{.T.originals_none}}</td></tr>{{end}}</tbody></table>{{template "bottom" .}}`)

var materialDetailPage = pageTemplate("material", `{{template "top" .}}<nav class="trail"><a href="/materials">{{.T.nav_originals}}</a></nav><h1>{{.Item.Name}}</h1><p>{{printf .T.material_size .Item.SizeBytes}} · {{if eq .Item.Origin "upload"}}{{.T.origin_upload}}{{else}}{{.Item.MailboxAlias}}{{end}} · {{printf .T.material_saved (.Item.CreatedAt.UTC.Format "2006-01-02 15:04")}}</p><p><a class="button" href="/api/materials/{{.Item.ID}}/content">{{.T.material_download}}</a></p><section><h2>{{.T.delete_heading}}</h2>{{if .Item.References}}<p>{{printf .T.delete_in_use .Item.References}}</p>{{else}}<p>{{.T.delete_help}}</p><form method="post" action="/materials/{{.Item.ID}}/delete"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="confirm" value="{{.Item.ID}}"><button class="danger">{{.T.delete_submit}}</button></form>{{end}}</section>{{template "bottom" .}}`)

var mailSettings = pageTemplate("mail", `{{template "top" .}}<h1>{{.T.nav_mail}}</h1><p>{{.T.mail_intro}}</p><p>{{if .Ready}}{{.T.mail_ready}}{{else}}{{.T.mail_not_ready}}{{end}}</p><form method="post" action="/settings/mail/connect"><input type="hidden" name="csrf" value="{{.CSRF}}"><button>{{.T.mail_configure}}</button></form><h2>{{.T.subscriptions_heading}}</h2><ul>{{range .Subscriptions}}<li><strong>{{printf $.T.subscription .ID}}</strong> {{if .Revoked}}{{$.T.subscription_revoked}}{{else}}{{$.State .DeliveryStatus}} · {{$.T.subscription_backfill}} {{$.State .BackfillStatus}} · {{$.T.subscription_pending}} {{.Pending}} {{$.Failure .LastError}}{{end}}</li>{{else}}<li>{{.T.subscriptions_none}}</li>{{end}}</ul><h2>{{.T.receipts_heading}}</h2><ul>{{range .Receipts}}<li><strong>{{printf $.T.receipt .Event.MessageID}}</strong> {{$.State .Status}} {{$.Failure .Error}}{{if eq .Status "saved"}} <a href="/api/mail/received/{{.Event.ProviderID}}/{{.Event.MessageID}}/raw">{{$.T.receipt_download}}</a>{{else}}<form method="post" action="/api/mail/received/{{.Event.ProviderID}}/{{.Event.EventID}}/retry"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button>{{$.T.receipt_retry}}</button></form>{{end}}</li>{{else}}<li>{{.T.receipts_none}}</li>{{end}}</ul>{{template "bottom" .}}`)

var errorPage = pageTemplate("error", `{{template "top" .}}<h1>{{.T.error_title}}</h1><p role="alert">{{index .T .Message}}</p><p>{{if .Login}}<a class="button" href="/login">{{.T.sign_in}}</a>{{else}}<a href="{{.Back}}">{{index .T .BackLabel}}</a>{{end}}</p>{{template "bottom" .}}`)

func render(w http.ResponseWriter, status int, t *template.Template, lang string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Language", lang)
	w.WriteHeader(status)
	_ = t.Execute(w, data)
}

// htmlPage reports whether a failure should be shown as a page rather than as
// the JSON error code of the API.
func htmlPage(r *http.Request) bool {
	p := r.URL.Path
	return p == "/" || p == "/materials" || strings.HasPrefix(p, "/materials/") || strings.HasPrefix(p, "/settings/mail")
}

// pageFailure keeps the status code of fail but explains it in the page language.
func pageFailure(w http.ResponseWriter, r *http.Request, token string, err error) {
	if !htmlPage(r) {
		fail(w, err)
		return
	}
	materials := strings.HasPrefix(r.URL.Path, "/materials")
	data := struct {
		page
		Message, Back, BackLabel string
		Login                    bool
	}{page: newPage(r, token, "error_title"), Message: "err_unavailable", Back: "/", BackLabel: "back_home"}
	if materials {
		data.Back, data.BackLabel = "/materials", "back_originals"
	} else if r.URL.Path != "/" {
		data.Back, data.BackLabel = "/settings/mail", "back_mail"
	}
	status := 503
	switch {
	case errors.Is(err, ledger.ErrUnauthorized):
		status, data.Message, data.Login, data.page.Signed = 401, "err_unauthorized", true, false
	case errors.Is(err, ledger.ErrTooLarge):
		status, data.Message = 413, "err_too_large"
	case errors.Is(err, ledger.ErrInvalid):
		status, data.Message = 400, "err_invalid"
		if materials {
			data.Message = "err_invalid_file"
		}
	case errors.Is(err, ledger.ErrInUse), errors.Is(err, ledger.ErrConflict):
		status, data.Message = 409, "err_in_use"
	case errors.Is(err, ledger.ErrNotFound):
		status, data.Message = 404, "err_not_found"
		if !materials {
			data.Message = "err_invalid"
		}
	case errors.Is(err, errMail):
		data.Message = "err_mail"
		if r.URL.Path == "/settings/mail" {
			data.Back, data.BackLabel = "/", "back_home"
		}
	}
	render(w, status, errorPage, data.Lang, data)
}

// homeOriginalLimit bounds the originals read for the home summary; reaching
// it is shown as "at least" rather than an exact total.
const homeOriginalLimit = 100

type mailSummary struct {
	Status                   string // disabled, account, unavailable, none, bound
	Active, Revoked          int
	Pending                  int64
	Attention, ReceiptsKnown bool
	Received, Saved          int
}

// summarizeMail reads the same subscription state as /settings/mail, with a
// shorter timeout so an unavailable Mail never blocks the home page.
func (h *handler) summarizeMail(ctx context.Context, s ledger.Session) mailSummary {
	if h.config.MailAccess == nil || !h.config.ANAS {
		return mailSummary{Status: "disabled"}
	}
	if !ledger.ValidMailID(s.Subject) {
		return mailSummary{Status: "account"}
	}
	var m mailSummary
	if data, ok := h.store.(deliveryRepository); ok {
		if receipts, err := data.MailReceipts(ctx, s.LedgerID); err == nil {
			m.ReceiptsKnown, m.Received = true, len(receipts)
			for _, r := range receipts {
				if r.Status == "saved" {
					m.Saved++
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	d, err := h.discoverMail(ctx)
	var subs []mailSubscription
	if err == nil {
		subs, err = h.mailSubscriptions(ctx, d, s)
	}
	if err != nil {
		m.Status = "unavailable"
		return m
	}
	for _, sub := range subs {
		if sub.Revoked {
			m.Revoked++
			continue
		}
		m.Active++
		m.Pending += sub.Pending
		if sub.LastError != "" || sub.DeliveryStatus == "blocked" || sub.DeliveryStatus == "stopped" || sub.BackfillStatus == "gap" || sub.BackfillStatus == "needs_boundary" {
			m.Attention = true
		}
	}
	m.Status = "bound"
	if m.Active == 0 {
		m.Status = "none"
	}
	return m
}

func (h *handler) home(w http.ResponseWriter, r *http.Request, s ledger.Session, token string) {
	data := struct {
		page
		OriginalCount                  int
		MoreOriginals, OriginalsFailed bool
		Recent                         []ledger.OriginalInfo
		Mail                           mailSummary
		Entries                        []ledger.Transaction
		EntriesFailed                  bool
	}{page: newPage(r, token, "nav_home")}
	data.Title = ""
	if items, err := h.store.Originals(r.Context(), s.LedgerID, homeOriginalLimit); err != nil {
		data.OriginalsFailed = true
	} else {
		data.OriginalCount, data.MoreOriginals = len(items), len(items) >= homeOriginalLimit
		data.Recent = items[:min(5, len(items))]
	}
	if items, err := h.store.List(r.Context(), s.LedgerID, 100); err != nil {
		data.EntriesFailed = true
	} else {
		data.Entries = items
	}
	data.Mail = h.summarizeMail(r.Context(), s)
	render(w, 200, homePage, data.Lang, data)
}

func (h *handler) anonymous(w http.ResponseWriter, r *http.Request) {
	p := newPage(r, "", "")
	render(w, 200, anonymousPage, p.Lang, p)
}

func limitMiB(limit int64) string { return fmt.Sprintf("%.2f", float64(limit)/(1<<20)) }
