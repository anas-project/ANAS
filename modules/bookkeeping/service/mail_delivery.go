package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
	"github.com/anas-project/ANAS/modules/mail/access"
)

type deliveryRepository interface {
	EnqueueMail(context.Context, access.Event) error
	MailBindings(context.Context) ([]ledger.MailBinding, error)
	MailProgress(context.Context, ledger.MailBinding, string, int64) (string, int64, error)
	EnqueueMailPage(context.Context, ledger.MailBinding, string, int64, []access.Event, string, int64) error
	ResetMailProgress(context.Context, ledger.MailBinding, string) error
	ClaimMail(context.Context) (ledger.MailReceipt, error)
	FinishMail(context.Context, ledger.MailReceipt, string) error
	MailSourceExists(context.Context, string, string, string) (bool, error)
	SaveMailSource(context.Context, ledger.MailReceipt, io.Reader, int64, string) error
	OpenMailSource(context.Context, string, string, string) (io.ReadCloser, ledger.MailSource, error)
	MailReceipts(context.Context, string) ([]ledger.MailReceipt, error)
	RetryMail(context.Context, string, string, string) error
}

func (h *handler) deliveryRequest(ctx context.Context, path string, stream bool) (*http.Response, error) {
	c := h.config.MailAccess
	if c == nil || h.mailClient == nil {
		return nil, errMail
	}
	r, err := http.NewRequestWithContext(ctx, "GET", c.BaseURL+path, nil)
	if err != nil {
		return nil, errMail
	}
	r.SetBasicAuth(c.ApplicationID, c.ApplicationSecret)
	client := *h.mailClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if stream {
		client.Timeout = 0
	}
	response, err := client.Do(r)
	if err != nil {
		return nil, errMail
	}
	if response.StatusCode != 200 {
		response.Body.Close()
		if response.StatusCode == 401 || response.StatusCode == 403 {
			return nil, ledger.ErrUnauthorized
		}
		if response.StatusCode == 409 {
			return nil, ledger.ErrConflict
		}
		return nil, errMail
	}
	return response, nil
}
func (h *handler) deliveryJSON(ctx context.Context, path string, out any) error {
	r, err := h.deliveryRequest(ctx, path, false)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, (16<<20)+1))
	if err != nil || len(raw) > 16<<20 || json.Unmarshal(raw, out) != nil {
		return errMail
	}
	return nil
}
func (h *handler) currentMailEvent(ctx context.Context, e access.Event) (access.Event, error) {
	var current access.Event
	if e.Validate() != nil || h.config.MailAccess == nil {
		return current, ledger.ErrUnauthorized
	}
	c := h.config.MailAccess
	if e.ApplicationID != c.ApplicationID || e.IdentityDomain != c.IdentityDomain {
		return current, ledger.ErrUnauthorized
	}
	path := "/subscriptions/" + e.SubscriptionID + "/events/" + e.EventID + "/status"
	if err := h.deliveryJSON(ctx, path, &current); err != nil {
		return current, err
	}
	if current.Validate() != nil || current.ProviderID != e.ProviderID || current.ApplicationID != e.ApplicationID || current.IdentityDomain != e.IdentityDomain || current.OwnerAnchor != e.OwnerAnchor || current.MailboxID != e.MailboxID || current.MessageID != e.MessageID || current.EventID != e.EventID || current.SubscriptionID != e.SubscriptionID || current.AuthorizationVersion != e.AuthorizationVersion || current.Sequence != e.Sequence {
		return current, ledger.ErrUnauthorized
	}
	return current, nil
}
func mailDeliverySupported(discovery mailDiscovery) bool {
	if discovery.EventVersion != access.Version || !discovery.Capabilities["content"] || !discovery.Capabilities["webhooks"] || !discovery.Capabilities["pagination"] {
		return false
	}
	for _, required := range []string{"message_content", "attachments", "raw_mime", "pagination"} {
		if !slices.Contains(discovery.Interfaces, required) {
			return false
		}
	}
	return true
}
func (h *handler) mailDeliveryReady(ctx context.Context) error {
	discovery, err := h.discoverMail(ctx)
	if err != nil || !mailDeliverySupported(discovery) {
		return errMail
	}
	return nil
}
func (h *handler) receiveMail(w http.ResponseWriter, r *http.Request) {
	data, ok := h.store.(deliveryRepository)
	if !ok || !h.config.ANAS || h.config.MailAccess == nil || len(r.Header.Values("Cookie")) != 0 || len(r.Header.Values("Origin")) != 0 || len(r.Header.Values("Authorization")) != 0 {
		fail(w, errMail)
		return
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		fail(w, ledger.ErrInvalid)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<20))
	if err != nil {
		fail(w, ledger.ErrInvalid)
		return
	}
	var e access.Event
	if access.Decode(raw, &e) != nil || e.Validate() != nil {
		fail(w, ledger.ErrInvalid)
		return
	}
	c := h.config.MailAccess
	if e.ApplicationID != c.ApplicationID || e.IdentityDomain != c.IdentityDomain {
		fail(w, ledger.ErrUnauthorized)
		return
	}
	if err = h.mailDeliveryReady(r.Context()); err != nil {
		fail(w, err)
		return
	}
	var keys struct {
		ProviderID    string            `json:"provider_id"`
		ApplicationID string            `json:"application_id"`
		Keys          map[string]string `json:"keys"`
	}
	if err = h.deliveryJSON(r.Context(), "/application/signing-keys", &keys); err != nil {
		fail(w, err)
		return
	}
	if keys.ProviderID != e.ProviderID || keys.ApplicationID != e.ApplicationID {
		fail(w, ledger.ErrUnauthorized)
		return
	}
	pub, err := base64.RawURLEncoding.DecodeString(keys.Keys[r.Header.Get("X-ANAS-Mail-Key")])
	if err != nil {
		fail(w, ledger.ErrUnauthorized)
		return
	}
	if _, err = access.Verify(r.Header, h.config.URL+"/api/mail/webhook", time.Now(), ed25519.PublicKey(pub), raw); err != nil {
		fail(w, ledger.ErrUnauthorized)
		return
	}
	if _, err = h.currentMailEvent(r.Context(), e); err != nil {
		fail(w, err)
		return
	}
	if err = data.EnqueueMail(r.Context(), e); err != nil {
		fail(w, err)
		return
	}
	reply(w, 202, map[string]string{"status": "durably_received", "original_status": "pending"})
}
func (h *handler) mailDeliveryLoop(ctx context.Context, data deliveryRepository) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		if h.mailDeliveryReady(ctx) == nil {
			h.pollMailPages(ctx, data)
			for i := 0; i < 20; i++ {
				r, err := data.ClaimMail(ctx)
				if errors.Is(err, ledger.ErrNotFound) {
					break
				}
				if err != nil {
					break
				}
				h.saveReceivedMail(ctx, data, r)
			}

		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (h *handler) pollMailPages(ctx context.Context, data deliveryRepository) {
	bindings, err := data.MailBindings(ctx)
	if err != nil {
		return
	}
	c := h.config.MailAccess
	for _, b := range bindings {
		if b.ApplicationID != c.ApplicationID || b.IdentityDomain != c.IdentityDomain {
			continue
		}
		var response struct {
			Subscriptions []struct {
				ID string `json:"id"`
				ledger.MailBinding
				Version int64 `json:"version"`
				Revoked bool  `json:"revoked"`
			} `json:"subscriptions"`
		}
		if h.mailCall(ctx, "/application/subscriptions", map[string]string{"identity_domain": b.IdentityDomain, "owner_anchor": b.OwnerAnchor}, &response) != nil {
			continue
		}
		for _, sub := range response.Subscriptions {
			if sub.Revoked || sub.ProviderID != b.ProviderID || sub.ApplicationID != b.ApplicationID || sub.IdentityDomain != b.IdentityDomain || sub.OwnerAnchor != b.OwnerAnchor || !ledger.ValidMailID(sub.ID) || sub.Version < 1 {
				continue
			}
			cursor, _, err := data.MailProgress(ctx, b, sub.ID, sub.Version)
			if err != nil {
				continue
			}
			q := url.Values{}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			var page struct {
				ProviderID    string         `json:"provider_id"`
				ApplicationID string         `json:"application_id"`
				Domain        string         `json:"identity_domain"`
				Owner         string         `json:"owner_anchor"`
				Subscription  string         `json:"subscription_id"`
				Version       int64          `json:"authorization_version"`
				Items         []access.Event `json:"items"`
				Next          string         `json:"next_cursor"`
				Resume        string         `json:"resume_cursor"`
				Through       int64          `json:"through_sequence"`
				Complete      bool           `json:"complete"`
				Backfill      string         `json:"backfill_status"`
			}
			path := "/subscriptions/" + sub.ID + "/messages"
			if len(q) > 0 {
				path += "?" + q.Encode()
			}
			if err = h.deliveryJSON(ctx, path, &page); err != nil {
				if errors.Is(err, ledger.ErrConflict) {
					_ = data.ResetMailProgress(ctx, b, sub.ID)
				}
				continue
			}
			if page.ProviderID != b.ProviderID || page.ApplicationID != b.ApplicationID || page.Domain != b.IdentityDomain || page.Owner != b.OwnerAnchor || page.Subscription != sub.ID || page.Version != sub.Version || page.Items == nil || page.Complete != (page.Next == "") {
				continue
			}
			next := page.Next
			if page.Complete {
				next = page.Resume
				if next == "" {
					continue
				}
			}
			_ = data.EnqueueMailPage(ctx, b, sub.ID, sub.Version, page.Items, next, page.Through)
		}
	}
}
func (h *handler) saveReceivedMail(parent context.Context, data deliveryRepository, r ledger.MailReceipt) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	defer cancel()
	code := "fetch_failed"
	defer func() {
		finish, stop := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
		defer stop()
		_ = data.FinishMail(finish, r, code)
	}()
	current, err := h.currentMailEvent(ctx, r.Event)
	if err != nil {
		if errors.Is(err, ledger.ErrUnauthorized) {
			code = "authorization_denied"
		}
		return
	}
	exists, err := data.MailSourceExists(ctx, r.LedgerID, r.Event.ProviderID, r.Event.MessageID)
	if err != nil {
		return
	}
	if exists {
		code = ""
		return
	}
	path := "/subscriptions/" + r.Event.SubscriptionID + "/events/" + r.Event.EventID
	if current.RawURL != h.config.MailAccess.BaseURL+path+"/raw" {
		code = "raw_not_authorized"
		return
	}
	var source struct {
		ProviderID string `json:"provider_id"`
		MessageID  string `json:"message_id"`
		MailboxID  string `json:"mailbox_id"`
		Address    string `json:"mailbox_address"`
	}
	if err = h.deliveryJSON(ctx, path+"/source", &source); err != nil || source.ProviderID != r.Event.ProviderID || source.MessageID != r.Event.MessageID || source.MailboxID != r.Event.MailboxID || source.Address == "" {
		code = "source_unavailable"
		return
	}
	response, err := h.deliveryRequest(ctx, path+"/raw", true)
	if err != nil {
		return
	}
	defer response.Body.Close()
	if err = data.SaveMailSource(ctx, r, response.Body, h.config.originalLimit(), source.Address); err != nil {
		if errors.Is(err, ledger.ErrTooLarge) {
			code = "original_size_limit"
		}
		return
	}
	code = ""
}

func (h *handler) receivedMailRoutes(w http.ResponseWriter, r *http.Request, s ledger.Session, token string) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/mail/received") {
		return false
	}
	data, ok := h.store.(deliveryRepository)
	if !ok {
		fail(w, errMail)
		return true
	}
	if r.Method == "GET" && r.URL.Path == "/api/mail/received" {
		items, err := data.MailReceipts(r.Context(), s.LedgerID)
		if err != nil {
			fail(w, err)
		} else {
			reply(w, 200, map[string]any{"receipts": items})
		}
		return true
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/mail/received/"), "/")
	if len(parts) != 3 || !ledger.ValidMailID(parts[0]) || !ledger.ValidMailID(parts[1]) {
		fail(w, ledger.ErrInvalid)
		return true
	}
	if r.Method == "POST" && parts[2] == "retry" {
		if !validMailRetryForm(w, r, h.config.URL, token) {
			fail(w, ledger.ErrUnauthorized)
			return true
		}
		if err := data.RetryMail(r.Context(), s.LedgerID, parts[0], parts[1]); err != nil {
			fail(w, err)
		} else {
			reply(w, 200, map[string]string{"status": "pending"})
		}
		return true
	}
	if r.Method == "GET" && parts[2] == "raw" {
		raw, info, err := data.OpenMailSource(r.Context(), s.LedgerID, parts[0], parts[1])
		if err != nil {
			fail(w, err)
			return true
		}
		defer raw.Close()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
		stop := context.AfterFunc(r.Context(), func() { _ = http.NewResponseController(w).SetWriteDeadline(time.Now()) })
		defer stop()
		w.Header().Set("Content-Type", "message/rfc822")
		w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.MessageID + ".eml"}))
		if _, err = io.Copy(w, raw); err != nil {
			panic(http.ErrAbortHandler)
		}
		return true
	}
	fail(w, ledger.ErrNotFound)
	return true
}

func validMailRetryForm(w http.ResponseWriter, r *http.Request, origin, token string) bool {
	if !sameOrigin(r, origin) {
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if r.ParseForm() != nil || len(r.PostForm) != 1 || len(r.PostForm["csrf"]) != 1 {
		return false
	}
	return validCSRF(token, r.PostForm.Get("csrf"))
}
