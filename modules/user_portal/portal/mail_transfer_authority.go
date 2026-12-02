package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

// The callback's destination is the one module-owned Mail catalog origin. A
// browser, a ticket body or a journal field cannot supply a URL or proxy.
func (s *Server) transferMailOrigin() (string, error) {
	origin := ""
	for _, app := range s.catalog.Applications {
		if app.Name != "mail" {
			continue
		}
		if origin != "" || !app.Enabled || app.Hidden || app.Source.Kind != "module" || app.Source.Module != "mail" || app.Kind != "user" || app.Access.Mode != "iam" || app.Access.Client != "mail" {
			return "", errDenied
		}
		u, e := url.Parse(app.URL)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || app.URL != "https://"+u.Host {
			return "", errDenied
		}
		origin = app.URL
	}
	if origin == "" {
		return "", errDenied
	}
	return origin, nil
}
func (s *Server) transferPrivatePOST(ctx context.Context, endpoint string, body []byte, authorization, ticket string, limit int64) ([]byte, error) {
	request, e := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if e != nil {
		return nil, errDenied
	}
	request.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		request.Header.Set("Authorization", "Bearer "+authorization)
	}
	if ticket != "" {
		request.Header.Set("X-ANAS-Mail-Transfer-Ticket", ticket)
	}
	client := *s.oidc.client
	client.Jar = nil
	client.Timeout = 0
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, e := client.Do(request)
	if e != nil {
		return nil, errDenied
	}
	defer response.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if e != nil || int64(len(raw)) > limit || response.StatusCode != 200 {
		return nil, errDenied
	}
	return bytes.TrimSpace(raw), nil
}

// Called before each actual LDAP effect. This is a fresh authenticated callback
// into Mail's original operation/session, not an age test on old Mail authority.
func (s *Server) checkCurrentMailTransferAuthority(ctx context.Context, record transferJournalRecord, request directorymail.TransferPeerRequest) error {
	if !s.transferReviewConfirmed(record, request.AuthorizationID) || record.Review == nil || request.Review == nil || request.EffectID == "" {
		return errDenied
	}
	origin, e := s.transferMailOrigin()
	if e != nil {
		return e
	}
	review, _ := json.Marshal(record.Review)
	digest := sha256.Sum256(review)
	s.transfers.mu.Lock()
	binding, ok := s.transfers.authority[record.ID]
	s.transfers.mu.Unlock()
	if !ok || binding.ID != request.AuthorizationID {
		return errDenied
	}
	until := request.MailExpiresAt
	if binding.Expires.Before(until) {
		until = binding.Expires
	}
	input := directorymail.TransferAuthorityRequest{Schema: "anas.mail-address-transfer-authority-request/v1", OperationID: record.Review.OperationID, EffectID: request.EffectID, Step: request.Step, ActorGUID: record.ActorGUID, PreparationID: record.ID, PortalAuthorizationID: binding.ID, ReviewSHA256: hex.EncodeToString(digest[:]), ExpiresAt: until}
	if !input.Valid(time.Now()) {
		return errDenied
	}
	raw, e := json.Marshal(input)
	if e != nil {
		return errDenied
	}
	sum := sha256.Sum256(raw)
	env := serviceauth.MailTransferEnvelope{Source: "user_portal", Target: "mail", Action: "authority", BodySHA256: hex.EncodeToString(sum[:]), NotAfter: until.UTC().Format(time.RFC3339Nano)}
	body, _ := json.Marshal(env)
	token, e := readServiceToken(s.config.ServiceAPITokenFile)
	if e != nil {
		return errDenied
	}
	issue, done := context.WithTimeout(ctx, 10*time.Second)
	ticketRaw, e := s.transferPrivatePOST(issue, strings.TrimRight(s.config.ServiceAPIURL, "/")+"/api/v1/service/workspaces/"+url.PathEscape(s.config.ServiceAPIWorkspace)+"/applications/mail/mail-address-transfer-authority-ticket", body, token, "", 4096)
	done()
	if e != nil {
		return e
	}
	var ticket serviceauth.MailTransferTicketResult
	if directorymail.CanonicalTransferJSON(ticketRaw, &ticket) != nil || ticket.Schema != "anas.mail-address-transfer-ticket/v1" || ticket.MailTransferEnvelope != env || ticket.Workspace != s.config.ServiceAPIWorkspace || len(ticket.Ticket) != 69 || !strings.HasPrefix(ticket.Ticket, "mat1-") || !time.Now().Before(ticket.ExpiresAt) || ticket.ExpiresAt.After(until) || ticket.ExpiresAt.Sub(ticket.IssuedAt) > 15*time.Second {
		return errDenied
	}
	work, done := context.WithTimeout(ctx, 45*time.Second)
	result, e := s.transferPrivatePOST(work, origin+"/internal/mail-address-transfer-authority", raw, "", ticket.Ticket, 4096)
	done()
	if e != nil {
		return e
	}
	var proof directorymail.TransferAuthorityResult
	if directorymail.CanonicalTransferJSON(result, &proof) != nil || !proof.Matches(input, time.Now().UTC()) {
		return errDenied
	}
	// Session closure or a new authorization while the callback ran cannot revive
	// this old operation. No proof is cached or used for another LDAP effect.
	s.transfers.mu.Lock()
	latest, ok := s.transfers.authority[record.ID]
	s.transfers.mu.Unlock()
	session, alive := s.store.get(binding.SessionID)
	if !ok || latest != binding || !alive || session.Anonymous || session.Subject != binding.Actor || session.DirectoryGUID != binding.ActorGUID || !s.recentSession(session) || ctx.Err() != nil {
		return errDenied
	}
	return nil
}
