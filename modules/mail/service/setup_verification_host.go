package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/store"
)

var errVerificationHost = errors.New("mail runtime binding unavailable")

type verificationHost interface {
	ObserveMailVerificationBinding(context.Context, application.MailVerificationBindingRequest) (application.MailVerificationBindingResult, error)
}

// The same configured host transport retains TLS verification, no proxy and
// the optional restricted Unix socket. This operation adds no fallback, retry,
// redirect, permission elevation, config write or message-producing action.
func (c *hostWorkerInstaller) ObserveMailVerificationBinding(ctx context.Context, input application.MailVerificationBindingRequest) (application.MailVerificationBindingResult, error) {
	var empty application.MailVerificationBindingResult
	if c == nil || c.client == nil || !store.VerificationOperationValid(input.OperationID) || !installSourceID.MatchString(input.Actor) || input.Action != "capture" && input.Action != "revalidate" || input.Action == "capture" && input.Receipt != "" || input.Action == "revalidate" && (len(input.Receipt) != 68 || !strings.HasPrefix(input.Receipt, "mvr-")) {
		return empty, errVerificationHost
	}
	token, e := installToken(c.tokenFile)
	if e != nil {
		return empty, errVerificationHost
	}
	raw, e := json.Marshal(input)
	if e != nil || len(raw) > 2048 {
		return empty, errVerificationHost
	}
	defer clear(raw)
	work, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	endpoint := c.origin + "/api/v1/service/workspaces/" + url.PathEscape(c.workspace) + "/applications/mail/mail-verification-binding"
	req, e := http.NewRequestWithContext(work, http.MethodPost, endpoint, bytes.NewReader(raw))
	if e != nil {
		return empty, errVerificationHost
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := *c.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, e := client.Do(req)
	if e != nil {
		return empty, errVerificationHost
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return empty, errVerificationHost
	}
	body, e := io.ReadAll(io.LimitReader(response.Body, 65537))
	if e != nil || len(body) > 65536 {
		return empty, errVerificationHost
	}
	defer clear(body)
	var result application.MailVerificationBindingResult
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(&result) != nil || decoder.Decode(&extra) != io.EOF || !verificationHostJSON(body, result) || !store.SetupVerificationBindingResultValid(result, time.Now().UTC()) {
		return empty, errVerificationHost
	}
	if input.Action == "revalidate" && result.State == "complete" && result.Receipt != input.Receipt {
		return empty, errVerificationHost
	}
	return result, nil
}

// Reject duplicate/case-alias keys, omitted required fields and scalar nulls at
// every depth. The canonical typed DTO supplies the exact shape; it never lets
// an untrusted response add raw error text or private configuration fields.
func verificationHostJSON(raw []byte, typed any) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var walk func(int) bool
	walk = func(depth int) bool {
		if depth > 8 {
			return false
		}
		token, e := decoder.Token()
		if e != nil {
			return false
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return true
		}
		switch delimiter {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				key, e := decoder.Token()
				name, ok := key.(string)
				lower := strings.ToLower(name)
				if e != nil || !ok || seen[lower] {
					return false
				}
				seen[lower] = true
				if !walk(depth + 1) {
					return false
				}
			}
			end, e := decoder.Token()
			return e == nil && end == json.Delim('}')
		case '[':
			for decoder.More() {
				if !walk(depth + 1) {
					return false
				}
			}
			end, e := decoder.Token()
			return e == nil && end == json.Delim(']')
		default:
			return false
		}
	}
	if !walk(0) {
		return false
	}
	if _, e := decoder.Token(); e != io.EOF {
		return false
	}
	canonical, e := json.Marshal(typed)
	if e != nil {
		return false
	}
	var actual, expected any
	if json.Unmarshal(raw, &actual) != nil || json.Unmarshal(canonical, &expected) != nil {
		return false
	}
	var shape func(any, any) bool
	shape = func(a, b any) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		switch x := a.(type) {
		case map[string]any:
			y, ok := b.(map[string]any)
			if !ok || len(x) != len(y) {
				return false
			}
			for k, v := range x {
				other, ok := y[k]
				if !ok || !shape(v, other) {
					return false
				}
			}
			return true
		case []any:
			y, ok := b.([]any)
			if !ok || len(x) != len(y) {
				return false
			}
			for i := range x {
				if !shape(x[i], y[i]) {
					return false
				}
			}
			return true
		default:
			switch b.(type) {
			case map[string]any, []any:
				return false
			}
			return true
		}
	}
	return shape(actual, expected)
}
