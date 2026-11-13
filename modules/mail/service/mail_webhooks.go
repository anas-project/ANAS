package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
	"github.com/go-ldap/ldap/v3"
)

const webhookLinkCookie = "__Host-mail-webhook-link"
const webhookReturnCookie = "__Host-mail-webhook-return"

type webhookStore interface {
	WebhookProviderID(context.Context) (string, error)
	AuthenticateWebhookApplication(context.Context, string, string) (store.WebhookApplication, error)
	CreateWebhookLink(context.Context, string, string, string, string, string) (store.WebhookLink, error)
	WebhookLinkApplication(context.Context, string, string, string) (store.WebhookApplication, error)
	WebhookApplications(context.Context, string, string) ([]store.WebhookApplication, error)
	WebhookSubscriptions(context.Context, string, string, string) ([]store.WebhookSubscription, error)
	SaveWebhookSubscription(context.Context, store.MailboxGrant, string, string, store.SaveWebhookSubscription) (store.WebhookSubscription, string, error)
	RevokeWebhookSubscription(context.Context, string, string, int64) error
}

// The domain describes the shared directory namespace, not an RP's OIDC sub or
// issuer. It comes exclusively from the private directory installation binding.
func mailAccessIdentityDomain(baseDN string) (string, error) {
	dn, err := ldap.ParseDN(baseDN)
	if err != nil || len(dn.RDNs) == 0 {
		return "", errors.New("mail access directory identity domain unavailable")
	}
	return "ldap-dn:" + strings.ToLower(dn.String()), nil
}
func (s *loginHandler) webhookData(w http.ResponseWriter) (webhookStore, bool) {
	data, ok := s.store.(webhookStore)
	if !ok || s.protocol == nil || s.mailIdentityDomain == "" {
		loginError(w, 503, "mail-api-unavailable")
		return nil, false
	}
	return data, true
}
func (s *loginHandler) webhookDiscovery(w http.ResponseWriter, r *http.Request) {
	data, ok := s.store.(webhookStore)
	if !ok {
		loginError(w, 503, "mail-api-unavailable")
		return
	}
	id, err := data.WebhookProviderID(r.Context())
	if err != nil {
		mailAPIError(w, err)
		return
	}
	configured := s.protocol != nil && s.mailIdentityDomain != ""
	delivering := s.delivery != nil
	status := "pending_implementation"
	if delivering {
		status = "available"
	}
	reply(w, 200, map[string]any{"api_version": "anas.mail/v1", "contract": "mail_access", "provider_id": id, "identity_domain": s.mailIdentityDomain, "base_url": s.origin.String() + "/api/mail/v1", "configuration_url": s.origin.String() + "/mail-access/settings", "authentication": "application-secret-and-mail-session", "event_version": "anas.mail.event/v1", "capabilities": map[string]bool{"application_registry": true, "identity_binding": configured, "subscription_configuration": configured, "mailbox_delegation": false, "content": delivering, "webhooks": delivering, "pagination": delivering, "imap": false, "installation_contract": true, "address_filtering": delivering, "source_navigation": false}, "configuration_delivery_modes": []string{"notification", "body"}, "configuration_interfaces": []string{"message_content", "attachments", "raw_mime", "pagination"}, "delivery_status": status})
}
func (s *loginHandler) webhookAPI(w http.ResponseWriter, r *http.Request) {
	data, ok := s.webhookData(w)
	if !ok {
		return
	}
	if r.URL.Path == "/api/mail/v1/link-requests" || r.URL.Path == "/api/mail/v1/application/subscriptions" {
		if r.Method != "POST" || len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("Cookie")) != 0 || len(r.Header.Values("Origin")) != 0 {
			loginError(w, 401, "application-authentication-required")
			return
		}
		app, secret, ok := r.BasicAuth()
		if !ok {
			loginError(w, 401, "application-authentication-required")
			return
		}
		a, err := data.AuthenticateWebhookApplication(r.Context(), app, secret)
		if err != nil {
			mailAPIError(w, err)
			return
		}
		if a.Declaration.IdentityDomain != s.mailIdentityDomain {
			mailAPIError(w, store.ErrMailAPIDenied)
			return
		}
		var req struct {
			IdentityDomain string `json:"identity_domain"`
			OwnerAnchor    string `json:"owner_anchor"`
			State          string `json:"state,omitempty"`
		}
		if !decodeWebhook(w, r, &req) {
			return
		}
		if req.IdentityDomain != s.mailIdentityDomain {
			mailAPIError(w, store.ErrMailAPIDenied)
			return
		}
		if r.URL.Path == "/api/mail/v1/link-requests" {
			link, err := data.CreateWebhookLink(r.Context(), app, secret, req.IdentityDomain, req.OwnerAnchor, req.State)
			if err != nil {
				mailAPIError(w, err)
				return
			}
			reply(w, 201, map[string]any{"configuration_url": s.origin.String() + "/mail-access/settings?link_request=" + url.QueryEscape(link.Request), "expires_at": link.Expires, "provider_id": a.ProviderID, "application_id": a.ID})
			return
		}
		if req.State != "" {
			loginError(w, 400, "invalid-request")
			return
		}
		// The application must derive this identity from its verified local user;
		// this endpoint returns only its own subscription configuration, no content.
		person, err := s.directory.Person(r.Context(), req.OwnerAnchor)
		if err != nil || person.Anchor != req.OwnerAnchor {
			if err == nil {
				err = store.ErrMailAPIDenied
			}
			mailAPIError(w, err)
			return
		}
		subs, err := data.WebhookSubscriptions(r.Context(), req.IdentityDomain, req.OwnerAnchor, a.ID)
		if err != nil {
			mailAPIError(w, err)
			return
		}
		if _, err = data.AuthenticateWebhookApplication(r.Context(), app, secret); err != nil {
			mailAPIError(w, err)
			return
		}
		if !s.describeSubscriptions(w, r, subs) {
			return
		}
		reply(w, 200, map[string]any{"subscriptions": subs})
		return
	}
	if len(r.Header.Values("Authorization")) != 0 || (r.Method != "GET" && (len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != s.origin.String())) {
		loginError(w, 403, "invalid-origin")
		return
	}
	actor, ok := s.currentPerson(w, r)
	if !ok {
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "POST /api/mail/v1/configuration":
		var req struct {
			DiscardLink bool `json:"discard_link,omitempty"`
		}
		if !decodeWebhook(w, r, &req) {
			return
		}
		if req.DiscardLink {
			setLoginCookie(w, webhookLinkCookie, "", -1)
		}
		apps, err := data.WebhookApplications(r.Context(), s.mailIdentityDomain, actor.Anchor)
		if err != nil {
			mailAPIError(w, err)
			return
		}
		linked := ""
		if link, ok := uniqueCookie(r, webhookLinkCookie); ok && !req.DiscardLink {
			a, err := data.WebhookLinkApplication(r.Context(), link, s.mailIdentityDomain, actor.Anchor)
			if err != nil {
				mailAPIError(w, err)
				return
			}
			linked = a.ID
		}
		subs, err := data.WebhookSubscriptions(r.Context(), s.mailIdentityDomain, actor.Anchor, "")
		if err != nil {
			mailAPIError(w, err)
			return
		}
		if !s.describeSubscriptions(w, r, subs) {
			return
		}
		status := "pending_implementation"
		if s.delivery != nil {
			status = "available"
		}
		reply(w, 200, map[string]any{"applications": apps, "linked_application_id": linked, "subscriptions": subs, "identity_domain": s.mailIdentityDomain, "owner_anchor": actor.Anchor, "language": s.language, "delivery_status": status})
	case "POST /api/mail/v1/subscriptions":
		var req store.SaveWebhookSubscription
		if !decodeWebhook(w, r, &req) {
			return
		}
		cookie, _ := uniqueCookie(r, sessionCookie)
		g, err := s.protocol.store.MailboxForSession(r.Context(), cookie, req.MailboxID)
		if err == nil && g.OwnerAnchor != actor.Anchor {
			err = store.ErrMailAPIDenied
		}
		if err == nil {
			g, err = s.freshGrant(r.Context(), g)
		}
		if err != nil {
			mailAPIError(w, err)
			return
		}
		link, _ := uniqueCookie(r, webhookLinkCookie)
		entry := ""
		if link != "" {
			a, err := data.WebhookLinkApplication(r.Context(), link, s.mailIdentityDomain, actor.Anchor)
			if err != nil {
				mailAPIError(w, err)
				return
			}
			entry = a.Declaration.ConfigurationEntryURI
		}
		if s.delivery != nil {
			req.Boundary, err = s.delivery.boundary(r.Context(), g.OwnerAnchor, g.MailboxID, req.Configuration.History)
			if err != nil {
				loginError(w, 503, "source-boundary-unavailable")
				return
			}
		}
		sub, state, err := data.SaveWebhookSubscription(r.Context(), g, s.mailIdentityDomain, link, req)
		if err != nil {
			mailAPIError(w, err)
			return
		}
		// A callback hint is not an access credential. Fixed registered origin/path,
		// opaque state and scoped server-side readback protect account switching.
		callback := ""
		if link != "" {
			u, _ := url.Parse(entry)
			u.RawQuery = url.Values{"state": {state}, "subscription_id": {sub.ID}}.Encode()
			callback = u.String()
			setLoginCookie(w, webhookLinkCookie, "", -1)
		}
		if s.delivery != nil {
			if err = s.delivery.store.DescribeDelivery(r.Context(), &sub); err != nil {
				mailAPIError(w, err)
				return
			}
		}
		reply(w, 200, map[string]any{"subscription": sub, "return_url": callback})
	case "GET /api/mail/v1/subscriptions":
		subs, err := data.WebhookSubscriptions(r.Context(), s.mailIdentityDomain, actor.Anchor, "")
		if err != nil {
			mailAPIError(w, err)
			return
		}
		if !s.describeSubscriptions(w, r, subs) {
			return
		}
		reply(w, 200, map[string]any{"subscriptions": subs})
	case "POST /api/mail/v1/subscriptions/retry":
		var req struct {
			ID      string `json:"id"`
			Version int64  `json:"version"`
		}
		if !decodeWebhook(w, r, &req) {
			return
		}
		if s.delivery == nil {
			loginError(w, 503, "content-unavailable")
			return
		}
		if err := s.delivery.store.RetryDelivery(r.Context(), actor.Anchor, req.ID, req.Version); err != nil {
			mailAPIError(w, err)
			return
		}
		reply(w, 200, map[string]string{"status": "pending"})
	case "POST /api/mail/v1/subscriptions/revoke":
		var req struct {
			ID      string `json:"id"`
			Version int64  `json:"version"`
		}
		if !decodeWebhook(w, r, &req) {
			return
		}
		if err := data.RevokeWebhookSubscription(r.Context(), actor.Anchor, req.ID, req.Version); err != nil {
			mailAPIError(w, err)
			return
		}
		if s.delivery != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Duration(s.delivery.limits.RevocationSeconds)*time.Second)
			defer cancel()
			if !s.delivery.cancelSubscription(cleanup, req.ID) {
				reply(w, 202, map[string]string{"status": "revoked", "cleanup_status": "pending"})
				return
			}
			if err := s.delivery.store.CleanupDeliverySnapshots(cleanup); err != nil {
				reply(w, 202, map[string]string{"status": "revoked", "cleanup_status": "pending"})
				return
			}
			if err := s.delivery.store.CompleteDeliveryCleanup(cleanup, req.ID, req.Version+1); err != nil {
				reply(w, 202, map[string]string{"status": "revoked", "cleanup_status": "pending"})
				return
			}
			reply(w, 200, map[string]string{"status": "revoked", "cleanup_status": "complete"})
			return
		}
		reply(w, 200, map[string]string{"status": "revoked", "delivery_status": "not_started"})
	default:
		loginError(w, 404, "not-found")
	}
}
func (s *loginHandler) webhookPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.webhookData(w); !ok {
		return
	}
	// A single known lang only selects the interface language and carries no
	// authority, so the page renders it like the plain address.
	languageOnly := false
	if q, err := url.ParseQuery(r.URL.RawQuery); err == nil && len(q) == 1 && len(q["lang"]) == 1 && uiLanguages[q.Get("lang")] {
		languageOnly = true
	}
	if !languageOnly && (r.URL.RawQuery != "" || r.URL.ForceQuery) {
		q, err := url.ParseQuery(r.URL.RawQuery)
		// Link IDs confer no mailbox permission and are removed before rendering.
		value := q.Get("link_request")
		if err != nil || len(q) != 1 || len(q["link_request"]) != 1 || len(value) != 68 || !strings.HasPrefix(value, "mwl_") {
			loginError(w, 400, "invalid-request")
			return
		}
		if _, err := hex.DecodeString(value[4:]); err != nil {
			loginError(w, 400, "invalid-request")
			return
		}
		setLoginCookie(w, webhookLinkCookie, value, 300)
		http.Redirect(w, r, "/mail-access/settings", 303)
		return
	}
	cookie, ok := uniqueCookie(r, sessionCookie)
	if !ok {
		setLoginCookie(w, webhookReturnCookie, "settings", 300)
		http.Redirect(w, r, "/login", 303)
		return
	}
	if _, err := s.store.Session(r.Context(), cookie); err != nil {
		if errors.Is(err, store.ErrSessionDenied) {
			setLoginCookie(w, webhookReturnCookie, "settings", 300)
			http.Redirect(w, r, "/login", 303)
		} else {
			mailAPIError(w, err)
		}
		return
	}
	if _, ok := s.currentPerson(w, r); !ok {
		return
	}
	raw, _ := mailUI.ReadFile("ui/mail-access.html")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	w.Write(raw)
}

// Match the service's other configuration APIs: ambiguous JSON keys must not
// depend on parser order or case-insensitive aliases.
func decodeWebhook(w http.ResponseWriter, r *http.Request, v any) bool {
	allowed := map[string]string{
		"/api/mail/v1/link-requests":             "identity_domain owner_anchor state",
		"/api/mail/v1/application/subscriptions": "identity_domain owner_anchor state",
		"/api/mail/v1/configuration":             "discard_link",
		"/api/mail/v1/subscriptions":             "id version application_id mailbox_id configuration",
		"/api/mail/v1/subscriptions/revoke":      "id version",
		"/api/mail/v1/subscriptions/retry":       "id version",
	}[r.URL.Path]
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	valid := err == nil && allowed != "" && uniqueInstallJSON(raw, allowed)
	if valid {
		var fields map[string]json.RawMessage
		valid = json.Unmarshal(raw, &fields) == nil
		for key, value := range fields {
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				valid = false
			}
			if key == "configuration" {
				if !uniqueInstallJSON(value, "delivery_mode interfaces address_scope addresses history history_since") {
					valid = false
					continue
				}
				var config map[string]json.RawMessage
				if json.Unmarshal(value, &config) != nil {
					valid = false
					continue
				}
				for _, item := range config {
					if bytes.Equal(bytes.TrimSpace(item), []byte("null")) {
						valid = false
					}
				}
			}
		}
	}
	if !valid {
		loginError(w, 400, "invalid-request")
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return decodeMailAPI(w, r, v)
}

func (s *loginHandler) describeSubscriptions(w http.ResponseWriter, r *http.Request, subs []store.WebhookSubscription) bool {
	if s.delivery != nil {
		for i := range subs {
			if err := s.delivery.store.DescribeDelivery(r.Context(), &subs[i]); err != nil {
				mailAPIError(w, err)
				return false
			}
		}
	}
	return true
}
