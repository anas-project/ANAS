package installer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// ErrRoutingDenied means the provider explicitly refused read access. It does
// not distinguish a wrong token from a missing grant or disabled account.
var ErrRoutingDenied = errors.New("cloud routing read access denied")

// ErrObservationDenied means the provider refused a read the observation token
// must be able to make (zone or Worker scripts).
var ErrObservationDenied = errors.New("cloud observation read access denied")

var routingTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{20,256}$`)

// preflightRouting observes one bounded page using only the routing token.
// Read access does not establish write access, zone/domain ownership, or mail
// delivery. No provider error body or credential is returned to the caller.
func (c *Cloudflare) preflightRouting(ctx context.Context, zone, token, proxy string) error {
	if c == nil || !accountID.MatchString(zone) || !routingTokenPattern.MatchString(token) || token == c.token {
		return ErrJournal
	}
	result, err := c.preflightRead(ctx, "zones/"+zone+"/email/routing/rules?per_page=5&page=1", token, proxy, ErrRoutingDenied)
	if err != nil {
		return err
	}
	var rows []json.RawMessage
	if json.Unmarshal(result, &rows) != nil || rows == nil || len(rows) > 5 {
		return ErrUnknown
	}
	return nil
}

// preflightObservation checks the two reads public ingress observation needs
// with the read-only observation token: the zone and the account's Worker
// scripts. It does not prove the token lacks write access.
func (c *Cloudflare) preflightObservation(ctx context.Context, account, zone, token, proxy string) error {
	if c == nil || !accountID.MatchString(account) || !accountID.MatchString(zone) || !routingTokenPattern.MatchString(token) || token == c.token {
		return ErrJournal
	}
	result, err := c.preflightRead(ctx, "zones/"+zone, token, proxy, ErrObservationDenied)
	if err != nil {
		return err
	}
	var z struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(result, &z) != nil || z.ID != zone {
		return ErrUnknown
	}
	result, err = c.preflightRead(ctx, "accounts/"+account+"/workers/scripts", token, proxy, ErrObservationDenied)
	if err != nil {
		return err
	}
	var scripts []json.RawMessage
	if json.Unmarshal(result, &scripts) != nil || scripts == nil {
		return ErrUnknown
	}
	return nil
}

// preflightRead performs one bounded GET and returns the envelope result.
func (c *Cloudflare) preflightRead(ctx context.Context, path, token, proxy string, denied error) (json.RawMessage, error) {
	if c.http == nil {
		return nil, ErrJournal
	}
	client := c.http
	if proxy != "" {
		p, err := url.Parse(proxy)
		if err != nil || p.Hostname() == "" || p.Scheme != "http" && p.Scheme != "https" && p.Scheme != "socks5" && p.Scheme != "socks5h" || p.Path != "" || p.RawQuery != "" || p.ForceQuery || p.Fragment != "" || strings.ContainsAny(proxy, "\x00\r\n") {
			return nil, ErrJournal
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = http.ProxyURL(p)
		defer transport.CloseIdleConnections()
		client = &http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.cloudflare.com/client/v4/"+path, nil)
	if err != nil {
		return nil, ErrJournal
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrUnknown
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return nil, denied
	}
	if res.StatusCode != http.StatusOK {
		return nil, ErrUnknown
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, ErrUnknown
	}
	var envelope struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.Success {
		return nil, ErrUnknown
	}
	return envelope.Result, nil
}
