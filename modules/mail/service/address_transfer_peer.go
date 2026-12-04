package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/serviceauth"
)

var errAddressTransfer = errors.New("mail transfer current authority or observation unavailable")

var errTransferPortalReview = errors.New("mail transfer review is not bound in portal")

// errPortalRefused is a definite Portal refusal (404/409), not an outage. It
// still matches errAddressTransfer, so other callers keep failing closed.
var errPortalRefused = fmt.Errorf("mail transfer refused by portal: %w", errAddressTransfer)

type addressTransferHost interface {
	TransferTicket(context.Context, serviceauth.MailTransferEnvelope) (serviceauth.MailTransferTicketResult, error)
	ConsumeTransferAuthority(context.Context, serviceauth.MailTransferEnvelope, string) (serviceauth.MailTransferMachineBinding, error)
}
type addressTransferPeer interface {
	Call(context.Context, string, directorymail.TransferPeerRequest) (directorymail.TransferPeerResult, error)
}
type portalTransferClient struct {
	origin string
	client *http.Client
	host   addressTransferHost
}

func newPortalTransferClient(origin string, trust *tls.Config, host addressTransferHost) (*portalTransferClient, error) {
	if _, e := loginOrigin(origin); e != nil || trust == nil || host == nil {
		return nil, errAddressTransfer
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.TLSClientConfig = trust.Clone()
	return &portalTransferClient{origin, &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, host}, nil
}
func (c *hostWorkerInstaller) transferCore(ctx context.Context, path string, input any, out any) error {
	if c == nil || c.client == nil {
		return errAddressTransfer
	}
	token, e := installToken(c.tokenFile)
	if e != nil {
		return errAddressTransfer
	}
	raw, e := json.Marshal(input)
	if e != nil || len(raw) > 2048 {
		return errAddressTransfer
	}
	work, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	request, e := http.NewRequestWithContext(work, "POST", c.origin+"/api/v1/service/workspaces/"+url.PathEscape(c.workspace)+"/applications/mail/"+path, bytes.NewReader(raw))
	if e != nil {
		return errAddressTransfer
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response, e := c.client.Do(request)
	if e != nil {
		return errAddressTransfer
	}
	defer response.Body.Close()
	body, e := io.ReadAll(io.LimitReader(response.Body, 4097))
	if e != nil || len(body) > 4096 || response.StatusCode != 200 || directorymail.CanonicalTransferJSON(bytes.TrimSpace(body), out) != nil {
		return errAddressTransfer
	}
	return nil
}
func (c *hostWorkerInstaller) TransferTicket(ctx context.Context, env serviceauth.MailTransferEnvelope) (serviceauth.MailTransferTicketResult, error) {
	var out serviceauth.MailTransferTicketResult
	if !env.Valid() || env.Action == "authority" {
		return out, errAddressTransfer
	}
	e := c.transferCore(ctx, "mail-address-transfer-ticket", env, &out)
	if e != nil || out.Schema != "anas.mail-address-transfer-ticket/v1" || out.MailTransferEnvelope != env || out.Workspace != c.workspace || !strings.HasPrefix(out.Ticket, "mat1-") || len(out.Ticket) != 69 || !time.Now().Before(out.ExpiresAt) || out.ExpiresAt.Sub(out.IssuedAt) > 15*time.Second {
		return serviceauth.MailTransferTicketResult{}, errAddressTransfer
	}
	return out, nil
}
func (c *hostWorkerInstaller) ConsumeTransferAuthority(ctx context.Context, env serviceauth.MailTransferEnvelope, ticket string) (serviceauth.MailTransferMachineBinding, error) {
	var out serviceauth.MailTransferMachineBinding
	if !env.Valid() || env.Action != "authority" || len(ticket) != 69 || !strings.HasPrefix(ticket, "mat1-") {
		return out, errAddressTransfer
	}
	input := struct {
		serviceauth.MailTransferEnvelope
		Ticket string `json:"ticket"`
	}{env, ticket}
	e := c.transferCore(ctx, "mail-address-transfer-authority-ticket/consume", input, &out)
	if e != nil || out.Schema != "anas.mail-address-transfer-machine/v1" || out.MailTransferEnvelope != env || out.Workspace != c.workspace || out.SourceClientID == "" || out.TargetClientID == "" || out.SourceClientID == out.TargetClientID || out.CheckedAt.IsZero() || time.Since(out.CheckedAt) > 10*time.Second || out.CheckedAt.After(time.Now().Add(time.Second)) {
		return serviceauth.MailTransferMachineBinding{}, errAddressTransfer
	}
	return out, nil
}
func (c *portalTransferClient) Call(ctx context.Context, action string, in directorymail.TransferPeerRequest) (directorymail.TransferPeerResult, error) {
	var out directorymail.TransferPeerResult
	if c == nil || !in.Valid(action, time.Now()) {
		return out, errAddressTransfer
	}
	raw, e := json.Marshal(in)
	if e != nil || len(raw) > 16384 {
		return out, errAddressTransfer
	}
	sum := sha256.Sum256(raw)
	env := serviceauth.MailTransferEnvelope{Source: "mail", Target: "user_portal", Action: action, BodySHA256: hex.EncodeToString(sum[:])}
	ticket, e := c.host.TransferTicket(ctx, env)
	if e != nil {
		return out, e
	}
	request, e := http.NewRequestWithContext(ctx, "POST", c.origin+"/internal/mail-address-transfer/"+action, bytes.NewReader(raw))
	if e != nil {
		return out, errAddressTransfer
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-ANAS-Mail-Transfer-Ticket", ticket.Ticket)
	response, e := c.client.Do(request)
	if e != nil {
		return out, errAddressTransfer
	}
	defer response.Body.Close()
	body, e := io.ReadAll(io.LimitReader(response.Body, 16385))
	if e == nil && (response.StatusCode == 404 || response.StatusCode == 409) {
		return directorymail.TransferPeerResult{}, errPortalRefused
	}
	if e != nil || len(body) > 16384 || response.StatusCode != 200 || directorymail.CanonicalTransferJSON(bytes.TrimSpace(body), &out) != nil {
		return directorymail.TransferPeerResult{}, errAddressTransfer
	}
	if out.Schema != "anas.mail-address-transfer-result/v1" || out.PreparationID != in.PreparationID || out.Revision < 1 || out.Preparation == nil || !out.Preparation.Valid() || out.Preparation.ID != in.PreparationID || out.Preparation.ActorGUID != in.ActorGUID || out.Authority == nil || !out.Authority.Valid(time.Now()) || out.Authority.ActorGUID != in.ActorGUID || out.Authority.PreparationID != in.PreparationID || out.Authority.PortalConfigVersion != out.Preparation.PortalConfigVersion || out.Authority.ExpiresAt.After(in.MailExpiresAt) || action != "inspect" && out.Authority.ID != in.AuthorizationID {
		return directorymail.TransferPeerResult{}, errAddressTransfer
	}
	return out, nil
}
