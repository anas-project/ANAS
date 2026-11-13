package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

type MailAccessConfig struct {
	BaseURL           string `json:"base_url"`
	IdentityDomain    string `json:"identity_domain"`
	ApplicationID     string `json:"application_id"`
	ApplicationSecret string `json:"application_secret"`
}

func (c MailAccessConfig) validate() error {
	u, ok := secureURL(c.BaseURL)
	if !ok || u.Path != "/api/mail/v1" || u.RawPath != "" || !ledger.ValidMailID(c.ApplicationID) || !strings.HasPrefix(c.IdentityDomain, "ldap-dn:") || len(c.IdentityDomain) <= 8 || len(c.IdentityDomain) > 512 || strings.ContainsAny(c.IdentityDomain, "\x00\r\n") || len(c.ApplicationSecret) != 68 || !strings.HasPrefix(c.ApplicationSecret, "mwa_") {
		return errConfig
	}
	if _, e := hex.DecodeString(c.ApplicationSecret[4:]); e != nil {
		return errConfig
	}
	return nil
}

type mailDiscovery struct {
	Version          string          `json:"api_version"`
	EventVersion     string          `json:"event_version"`
	Interfaces       []string        `json:"configuration_interfaces"`
	Contract         string          `json:"contract"`
	ProviderID       string          `json:"provider_id"`
	Domain           string          `json:"identity_domain"`
	BaseURL          string          `json:"base_url"`
	ConfigurationURL string          `json:"configuration_url"`
	Capabilities     map[string]bool `json:"capabilities"`
}
type mailSubscription struct {
	ID string `json:"id"`
	ledger.MailBinding
	Revoked        bool   `json:"revoked"`
	DeliveryStatus string `json:"delivery_status"`
	BackfillStatus string `json:"backfill_status"`
	Pending        int64  `json:"pending_events"`
	LastError      string `json:"delivery_error"`
}
type mailFlows interface {
	BeginMailFlow(context.Context, string, ledger.MailBinding) (string, error)
	CompleteMailFlow(context.Context, string, string, ledger.MailBinding) error
}

var errMail = errors.New("mail configuration unavailable")

func (h *handler) mailCall(ctx context.Context, path string, input, output any) error {
	c := h.config.MailAccess
	if c == nil || h.mailClient == nil {
		return errMail
	}
	var body io.Reader
	method := "GET"
	if input != nil {
		raw, e := json.Marshal(input)
		if e != nil {
			return errMail
		}
		body = bytes.NewReader(raw)
		method = "POST"
	}
	req, e := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if e != nil {
		return errMail
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth(c.ApplicationID, c.ApplicationSecret)
	}
	resp, e := h.mailClient.Do(req)
	if e != nil {
		return errMail
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errMail
	}
	raw, e := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if e != nil || len(raw) > 1<<20 || json.Unmarshal(raw, output) != nil {
		return errMail
	}
	return nil
}
func (h *handler) discoverMail(ctx context.Context) (mailDiscovery, error) {
	var d mailDiscovery
	c := h.config.MailAccess
	if e := h.mailCall(ctx, "/discovery", nil, &d); e != nil {
		return d, e
	}
	origin, _ := url.Parse(c.BaseURL)
	if d.Version != "anas.mail/v1" || d.Contract != "mail_access" || !ledger.ValidMailID(d.ProviderID) || d.Domain != c.IdentityDomain || d.BaseURL != c.BaseURL || d.ConfigurationURL != origin.Scheme+"://"+origin.Host+"/mail-access/settings" || !d.Capabilities["identity_binding"] || !d.Capabilities["subscription_configuration"] {
		return d, errMail
	}
	return d, nil
}
func (h *handler) mailSubscriptions(ctx context.Context, d mailDiscovery, s ledger.Session) ([]mailSubscription, error) {
	var response struct {
		Subscriptions []mailSubscription `json:"subscriptions"`
	}
	c := h.config.MailAccess
	if e := h.mailCall(ctx, "/application/subscriptions", map[string]string{"identity_domain": c.IdentityDomain, "owner_anchor": s.Subject}, &response); e != nil {
		return nil, e
	}
	for _, sub := range response.Subscriptions {
		if !ledger.ValidMailID(sub.ID) || sub.ProviderID != d.ProviderID || sub.ApplicationID != c.ApplicationID || sub.IdentityDomain != c.IdentityDomain || sub.OwnerAnchor != s.Subject {
			return nil, errMail
		}
	}
	return response.Subscriptions, nil
}
func (h *handler) mailRoutes(w http.ResponseWriter, r *http.Request, s ledger.Session, token string) bool {
	if r.URL.Path != "/settings/mail" && r.URL.Path != "/settings/mail/connect" {
		return false
	}
	if r.Method != "GET" && r.Method != "POST" {
		fail(w, ledger.ErrNotFound)
		return true
	}
	if h.config.MailAccess == nil || !h.config.ANAS || !ledger.ValidMailID(s.Subject) {
		fail(w, errMail)
		return true
	}
	flows, ok := h.store.(mailFlows)
	if !ok {
		fail(w, errMail)
		return true
	}
	if r.Method == "POST" {
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if r.URL.Path != "/settings/mail/connect" || r.URL.RawQuery != "" || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != h.config.URL || r.ParseForm() != nil || len(r.PostForm) != 1 || len(r.PostForm["csrf"]) != 1 || subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(ledger.CSRF(token))) != 1 {
			fail(w, ledger.ErrInvalid)
			return true
		}
	} else if r.URL.Path != "/settings/mail" {
		fail(w, ledger.ErrNotFound)
		return true
	}
	d, err := h.discoverMail(r.Context())
	if err != nil {
		fail(w, err)
		return true
	}
	c := h.config.MailAccess
	b := ledger.MailBinding{ProviderID: d.ProviderID, ApplicationID: c.ApplicationID, IdentityDomain: c.IdentityDomain, OwnerAnchor: s.Subject}
	if r.Method == "POST" {
		state, e := flows.BeginMailFlow(r.Context(), token, b)
		if e != nil {
			fail(w, e)
			return true
		}
		var link struct {
			URL           string    `json:"configuration_url"`
			ProviderID    string    `json:"provider_id"`
			ApplicationID string    `json:"application_id"`
			Expires       time.Time `json:"expires_at"`
		}
		if e = h.mailCall(r.Context(), "/link-requests", map[string]string{"identity_domain": b.IdentityDomain, "owner_anchor": b.OwnerAnchor, "state": state}, &link); e != nil {
			fail(w, e)
			return true
		}
		u, e := url.Parse(link.URL)
		var q url.Values
		if e == nil {
			q, e = url.ParseQuery(u.RawQuery)
		}
		if e != nil || u.Fragment != "" || u.User != nil || u.Scheme+"://"+u.Host+u.EscapedPath() != d.ConfigurationURL || len(q) != 1 || len(q["link_request"]) != 1 || !strings.HasPrefix(q.Get("link_request"), "mwl_") || len(q.Get("link_request")) != 68 || link.ProviderID != b.ProviderID || link.ApplicationID != b.ApplicationID || !link.Expires.After(time.Now()) || link.Expires.After(time.Now().Add(6*time.Minute)) {
			fail(w, errMail)
			return true
		}
		if _, e = hex.DecodeString(q.Get("link_request")[4:]); e != nil {
			fail(w, errMail)
			return true
		}
		http.Redirect(w, r, link.URL, http.StatusSeeOther)
		return true
	}
	subs, err := h.mailSubscriptions(r.Context(), d, s)
	if err != nil {
		fail(w, err)
		return true
	}
	if r.URL.RawQuery != "" {
		q, e := url.ParseQuery(r.URL.RawQuery)
		if e != nil || len(q) != 2 || len(q["state"]) != 1 || len(q["subscription_id"]) != 1 || !ledger.ValidMailID(q.Get("subscription_id")) {
			fail(w, ledger.ErrInvalid)
			return true
		}
		found := false
		for _, sub := range subs {
			if sub.ID == q.Get("subscription_id") && !sub.Revoked {
				found = true
			}
		}
		if !found {
			fail(w, ledger.ErrUnauthorized)
			return true
		}
		if err = flows.CompleteMailFlow(r.Context(), token, q.Get("state"), b); err != nil {
			fail(w, err)
			return true
		}
		http.Redirect(w, r, "/settings/mail", http.StatusSeeOther)
		return true
	}
	var receipts []ledger.MailReceipt
	if data, ok := h.store.(deliveryRepository); ok {
		receipts, err = data.MailReceipts(r.Context(), s.LedgerID)
		if err != nil {
			fail(w, err)
			return true
		}
	}
	ready := mailDeliverySupported(d)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = mailSettings.Execute(w, struct {
		CSRF string
		Subscriptions []mailSubscription
		Receipts []ledger.MailReceipt
		Ready bool
	}{ledger.CSRF(token), subs, receipts, ready})
	return true
}

var mailSettings = template.Must(template.New("mail").Parse(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="stylesheet" href="/assets/bookkeeping.css"><title>邮件配置</title><main><h1>邮件配置</h1><p>在 Mail 中选择邮箱、过滤条件、正文模式和历史范围，保存后生效。无需额外授权弹窗。</p><p>{{if .Ready}}当前支持签名邮件接收、完整原文保存与遗漏恢复。{{else}}Provider 内容能力尚未就绪，投递尚未启用。{{end}}</p><form method="post" action="/settings/mail/connect"><input type="hidden" name="csrf" value="{{.CSRF}}"><button>前往 Mail 配置</button></form><ul>{{range .Subscriptions}}<li>订阅 {{.ID}}：{{if .Revoked}}已撤销{{else}}{{.DeliveryStatus}}，历史：{{.BackfillStatus}}，待处理：{{.Pending}} {{.LastError}}{{end}}</li>{{else}}<li>尚未配置订阅</li>{{end}}</ul><h2>邮件接收记录</h2><ul>{{range .Receipts}}<li>{{.Event.MessageID}}：{{.Status}} {{.Error}} <a href="/api/mail/received/{{.Event.ProviderID}}/{{.Event.MessageID}}/raw">下载已保存原文</a><form method="post" action="/api/mail/received/{{.Event.ProviderID}}/{{.Event.MessageID}}/retry"><input type="hidden" name="csrf" value="{{$.CSRF}}"><button>重新补取</button></form></li>{{else}}<li>暂无接收记录</li>{{end}}</ul><a href="/">返回账本</a></main></html>`))
