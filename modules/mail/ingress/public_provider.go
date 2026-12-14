package ingress

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"github.com/anas-project/ANAS/modules/mail/cloudflare"
	"io"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

const publicCloudflareAPI = "https://api.cloudflare.com/client/v4/"
const publicProviderListTimeout = 45 * time.Second
const publicProviderReadTimeout = 30 * time.Second

type publicReadError struct{ state, reason string }

func (e publicReadError) Error() string { return e.reason }

func providerFailure(start time.Time, err error) sourceproof.Fact {
	if e, ok := err.(publicReadError); ok {
		return unavailableFact(start, e.state, e.reason)
	}
	return unavailableFact(start, "unknown", "provider-unconfirmed")
}
func providerUnknown() error  { return publicReadError{"unknown", "provider-unconfirmed"} }
func providerConflict() error { return publicReadError{"conflict", "provider-conflict"} }

type publicProvider struct {
	http      *http.Client
	transport *http.Transport
}

func newPublicProvider(roots *x509.CertPool, dns *publicDNS) *publicProvider {
	dialer := &net.Dialer{Timeout: publicProviderReadTimeout}
	transport := &http.Transport{Proxy: nil, DisableCompression: true, ForceAttemptHTTP2: false,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "api.cloudflare.com"},
		TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 10 * time.Second,
		MaxResponseHeaderBytes: 32 << 10, IdleConnTimeout: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "api.cloudflare.com:443" || network != "tcp" {
			return nil, providerUnknown()
		}
		records, _, err := dns.addresses(ctx, "api.cloudflare.com")
		if err != nil || len(records) == 0 {
			return nil, providerUnknown()
		}
		// The only API host is resolved through the same fixed public DoH
		// channel. No proxy, hosts file, private CA or default resolver.
		return dialer.DialContext(ctx, "tcp", net.JoinHostPort(records[0].Address.String(), "443"))
	}
	return &publicProvider{http: &http.Client{Transport: cloudflare.RetryGET(transport), Timeout: publicProviderReadTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, transport: transport}
}
func (p *publicProvider) close() {
	if p != nil && p.transport != nil {
		p.transport.CloseIdleConnections()
	}
}

// Check JSON structure before decoding typed fields. Unknown fields are then
// rejected at the specific provider object boundary; duplicate keys at any
// depth cannot overwrite an earlier provider identity or permission state.
func exactPublicJSON(raw []byte) bool {
	if len(raw) == 0 || len(raw) > 2<<20 {
		return false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	items := 0
	var value func(int) bool
	value = func(depth int) bool {
		items++
		if depth > 16 || items > 50000 {
			return false
		}
		token, err := d.Token()
		if err != nil {
			return false
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return true
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				token, err := d.Token()
				key, ok := token.(string)
				if err != nil || !ok || seen[key] || len(key) > 256 {
					return false
				}
				seen[key] = true
				if !value(depth + 1) {
					return false
				}
			}
			end, err := d.Token()
			return err == nil && end == json.Delim('}')
		case '[':
			for d.More() {
				if !value(depth + 1) {
					return false
				}
			}
			end, err := d.Token()
			return err == nil && end == json.Delim(']')
		default:
			return false
		}
	}
	if !value(0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

type publicProviderResponse struct{ result, info json.RawMessage }

func (p *publicProvider) get(ctx context.Context, path, token string, limit int64) (publicProviderResponse, error) {
	if p == nil || p.http == nil || !cloudflareToken.MatchString(token) || limit < 1 || limit > 2<<20 ||
		!strings.HasPrefix(path, "zones/") && !strings.HasPrefix(path, "accounts/") ||
		strings.ContainsAny(path, "\r\n\x00#\\") || strings.Contains(path, "..") {
		return publicProviderResponse{}, providerUnknown()
	}
	readCtx, cancel := context.WithTimeout(ctx, publicProviderReadTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(readCtx, http.MethodGet, publicCloudflareAPI+path, nil)
	if err != nil || request.URL.Host != "api.cloudflare.com" || request.URL.Scheme != "https" || request.URL.User != nil {
		return publicProviderResponse{}, providerUnknown()
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	response, err := p.http.Do(request)
	if err != nil {
		return publicProviderResponse{}, providerUnknown()
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return publicProviderResponse{}, publicReadError{"forbidden", "provider-forbidden"}
	case http.StatusNotFound:
		return publicProviderResponse{}, publicReadError{"missing", "provider-missing"}
	case http.StatusTooManyRequests:
		return publicProviderResponse{}, publicReadError{"unknown", "provider-rate-limited"}
	default:
		return publicProviderResponse{}, providerUnknown()
	}
	media, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || response.Header.Get("Content-Encoding") != "" || response.ContentLength > limit {
		return publicProviderResponse{}, providerUnknown()
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(raw)) > limit || !exactPublicJSON(raw) {
		return publicProviderResponse{}, providerUnknown()
	}
	fields, ok := strictObject(raw, map[string]bool{"success": true, "result": true, "result_info": true, "errors": true, "messages": true})
	if !ok {
		return publicProviderResponse{}, providerUnknown()
	}
	var success bool
	if json.Unmarshal(fields["success"], &success) != nil || !success || len(fields["result"]) == 0 || bytes.Equal(bytes.TrimSpace(fields["result"]), []byte("null")) {
		return publicProviderResponse{}, providerUnknown()
	}
	if rawErrors, exists := fields["errors"]; exists {
		var errors []json.RawMessage
		if json.Unmarshal(rawErrors, &errors) != nil || len(errors) != 0 {
			return publicProviderResponse{}, providerUnknown()
		}
	}
	return publicProviderResponse{fields["result"], fields["result_info"]}, nil
}
func publicObject(raw []byte, names ...string) (map[string]json.RawMessage, error) {
	allowed := map[string]bool{}
	for _, name := range names {
		allowed[name] = true
	}
	fields, ok := strictObject(raw, allowed)
	if !ok {
		return nil, providerUnknown()
	}
	return fields, nil
}
func publicString(fields map[string]json.RawMessage, name string) (string, error) {
	var value string
	raw, ok := fields[name]
	if !ok || json.Unmarshal(raw, &value) != nil {
		return "", providerUnknown()
	}
	return value, nil
}
func publicInt(fields map[string]json.RawMessage, name string) (int64, error) {
	var value int64
	raw, ok := fields[name]
	if !ok || json.Unmarshal(raw, &value) != nil {
		return 0, providerUnknown()
	}
	return value, nil
}
func publicBool(fields map[string]json.RawMessage, name string) (bool, error) {
	var value bool
	raw, ok := fields[name]
	if !ok || json.Unmarshal(raw, &value) != nil {
		return false, providerUnknown()
	}
	return value, nil
}

// Complete pagination is a bounded observation, never permission to adopt an
// unrecorded rule. Each page must agree about totals and carry unique IDs.
func (p *publicProvider) list(ctx context.Context, path, token string) ([]json.RawMessage, error) {
	listCtx, cancel := context.WithTimeout(ctx, publicProviderListTimeout)
	defer cancel()
	rows := []json.RawMessage{}
	seen := map[string]bool{}
	total := -1
	for page := 1; page <= 100; page++ {
		separator := "?"
		if strings.Contains(path, "?") {
			separator = "&"
		}
		response, err := p.get(listCtx, path+separator+"per_page=50&page="+strconv.Itoa(page), token, 2<<20)
		if err != nil {
			return nil, err
		}
		info, err := publicObject(response.info, "page", "count", "per_page", "total_count", "total_pages")
		if err != nil {
			return nil, err
		}
		gotPage, e1 := publicInt(info, "page")
		count, e2 := publicInt(info, "count")
		perPage, e3 := publicInt(info, "per_page")
		n, e4 := publicInt(info, "total_count")
		var batch []json.RawMessage
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || gotPage != int64(page) || perPage != 50 || n < 0 || n > 5000 ||
			json.Unmarshal(response.result, &batch) != nil || batch == nil || len(batch) > 50 || count != int64(len(batch)) {
			return nil, providerUnknown()
		}
		if total < 0 {
			total = int(n)
		} else if total != int(n) {
			return nil, providerUnknown()
		}
		pages := (total + 49) / 50
		if pages == 0 {
			pages = 1
		}
		if _, present := info["total_pages"]; present {
			value, err := publicInt(info, "total_pages")
			if err != nil || value != int64(pages) && !(total == 0 && value == 0) {
				return nil, providerUnknown()
			}
		}
		for _, raw := range batch {
			var identity struct {
				ID  string `json:"id"`
				Tag string `json:"tag"`
			}
			if json.Unmarshal(raw, &identity) != nil {
				return nil, providerUnknown()
			}
			id := identity.ID
			if id == "" {
				id = identity.Tag
			}
			if !cloudflareID.MatchString(id) || identity.Tag != "" && identity.Tag != id || seen[id] {
				return nil, providerUnknown()
			}
			seen[id] = true
			rows = append(rows, raw)
		}
		if page >= pages {
			if len(rows) != total {
				return nil, providerUnknown()
			}
			return rows, nil
		}
	}
	return nil, providerUnknown()
}
