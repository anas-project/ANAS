package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/store"
)

var errPublicationHost = errors.New("mail publication runtime unavailable")
var publicationHandlePattern = regexp.MustCompile(`^mpb-[a-f0-9]{64}$`)
var publicationReceiptPattern = regexp.MustCompile(`^mvr-[a-f0-9]{64}$`)

type publicationHost interface {
	ObserveMailPublicationBinding(context.Context, application.MailPublicationBindingRequest) (application.MailPublicationBindingResult, error)
}

func publicationHostRequestValid(input application.MailPublicationBindingRequest) bool {
	if !store.VerificationOperationValid(input.OperationID) || !(input.Mode == "" && installSourceID.MatchString(input.SourceID) && installSourceID.MatchString(input.Generation) || input.Mode == "nas-direct" && input.SourceID == "" && input.Generation == "") {
		return false
	}
	if input.Action == "bind" {
		return installSourceID.MatchString(input.Actor) && publicationReceiptPattern.MatchString(input.Receipt) && input.Handle == ""
	}
	return input.Action == "observe" && input.Actor == "" && input.Receipt == "" && publicationHandlePattern.MatchString(input.Handle)
}

func publicationHostResultValid(result application.MailPublicationBindingResult, input application.MailPublicationBindingRequest, now time.Time) bool {
	if result.Schema != "anas.mail-publication-binding/v1" || !application.MailPublicationBindingReason(result.Reason) ||
		result.CheckedAt.IsZero() || result.CheckedAt.After(now.Add(2*time.Second)) || now.Sub(result.CheckedAt) > 5*time.Second {
		return false
	}
	if result.State == "unknown" || result.State == "mismatch" {
		return result.Reason != "bound" && result.Handle == "" && result.ExpiresAt == nil && result.Binding == nil && result.Verification == nil
	}
	if result.State != "complete" || result.Reason != "bound" || !publicationHandlePattern.MatchString(result.Handle) ||
		result.ExpiresAt == nil || !result.ExpiresAt.Equal(result.CheckedAt.Add(60*time.Second)) || !result.ExpiresAt.After(now) || result.Binding == nil {
		return false
	}
	count, matches := 0, 0
	for _, source := range result.Binding.Sources {
		if source.ID == input.SourceID {
			count++
			if source.Generation == input.Generation {
				matches++
			}
		}
	}
	if input.Mode == "nas-direct" {
		if input.SourceID != "" || input.Generation != "" || result.Binding.NativeDirect == nil || len(result.Binding.Sources) != 0 {
			return false
		}
	} else if input.Mode != "" || count != 1 || matches != 1 {
		return false
	}
	if !store.ValidateSetupVerificationBinding(result.Binding) {
		return false
	}
	if input.Action == "observe" {
		return result.Handle == input.Handle && result.Verification == nil
	}
	v := result.Verification
	return input.Action == "bind" && v != nil && store.SetupVerificationBindingResultValid(*v, now) &&
		v.State == "complete" && v.Reason == "bound" && v.Receipt == input.Receipt &&
		reflect.DeepEqual(v.Binding, result.Binding) && !v.CheckedAt.After(result.CheckedAt) && result.CheckedAt.Sub(v.CheckedAt) <= 5*time.Second
}

// This is the same normally configured restricted host transport used by A.
// No custom CA, proxy, redirect, alternate host or retry is introduced here.
func (c *hostWorkerInstaller) ObserveMailPublicationBinding(ctx context.Context, input application.MailPublicationBindingRequest) (application.MailPublicationBindingResult, error) {
	var empty application.MailPublicationBindingResult
	if c == nil || c.client == nil || !publicationHostRequestValid(input) {
		return empty, errPublicationHost
	}
	token, err := installToken(c.tokenFile)
	if err != nil {
		return empty, errPublicationHost
	}
	raw, err := json.Marshal(input)
	if err != nil || len(raw) > 2048 {
		return empty, errPublicationHost
	}
	defer clear(raw)
	work, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	endpoint := c.origin + "/api/v1/service/workspaces/" + url.PathEscape(c.workspace) + "/applications/mail/mail-publication-binding"
	req, err := http.NewRequestWithContext(work, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return empty, errPublicationHost
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := *c.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		return empty, errPublicationHost
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return empty, errPublicationHost
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil || len(body) > 65536 {
		return empty, errPublicationHost
	}
	defer clear(body)
	var result application.MailPublicationBindingResult
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(&result) != nil || decoder.Decode(&extra) != io.EOF || !verificationHostJSON(body, result) || !publicationHostResultValid(result, input, time.Now().UTC()) {
		return empty, errPublicationHost
	}
	return result, nil
}
