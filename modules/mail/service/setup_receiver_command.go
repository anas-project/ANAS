package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type setupReceiverCommandInput struct {
	OperationID string                   `json:"operation_id"`
	Version     int64                    `json:"version"`
	Session     string                   `json:"session"`
	Receiver    setupReceiverCredentials `json:"receiver"`
}

func (setupReceiverCommandInput) String() string     { return "[private receiver command input]" }
func (v setupReceiverCommandInput) GoString() string { return v.String() }

func readSetupReceiverCommand(path string) (setupReceiverCommandInput, error) {
	var out setupReceiverCommandInput
	if !filepath.IsAbs(path) {
		return out, errSetupReceiver
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != filepath.Clean(path) {
		return out, errSetupReceiver
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return out, errSetupReceiver
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() < 1 || info.Size() > 16384 {
		return out, errSetupReceiver
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) || st.Nlink != 1 {
		return out, errSetupReceiver
	}
	raw, err := io.ReadAll(io.LimitReader(f, 16385))
	if err != nil || len(raw) > 16384 || !uniqueInstallJSON(raw, "operation_id version session receiver") {
		return out, errSetupReceiver
	}
	defer clear(raw)
	var envelope struct {
		Receiver json.RawMessage `json:"receiver"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !uniqueInstallJSON(envelope.Receiver, "host account mailbox authentication password access_token") {
		return out, errSetupReceiver
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var extra any
	if d.Decode(&out) != nil || d.Decode(&extra) != io.EOF || !store.VerificationOperationValid(out.OperationID) || out.Version < 1 || len(out.Session) < 1 || len(out.Session) > 256 {
		return setupReceiverCommandInput{}, errSetupReceiver
	}
	return out, nil
}

type receiverAuthorityResponse struct {
	header http.Header
	status int
}

func (w *receiverAuthorityResponse) Header() http.Header            { return w.header }
func (w *receiverAuthorityResponse) WriteHeader(status int)         { w.status = status }
func (w *receiverAuthorityResponse) Write(body []byte) (int, error) { return len(body), nil }

func receiverAuthority(ctx context.Context, h *loginHandler, session string) (store.SetupVerificationAuthority, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, h.origin.String()+"/api/setup/verification/canary", nil)
	if err != nil {
		return store.SetupVerificationAuthority{}, errSetupReceiver
	}
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
	w := &receiverAuthorityResponse{header: http.Header{}}
	a, ok := h.checksAuthority(w, r)
	if !ok {
		return store.SetupVerificationAuthority{}, errSetupReceiver
	}
	return a, nil
}

type setupReceiverStore interface {
	PrepareSetupReceiver(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupReceiverClaim, error)
	OutboundDeliveryProofForSubmission(context.Context, store.OutboundDeliveryProofLookup) (store.OutboundDeliveryProof, error)
	RecordSetupReceiver(context.Context, store.SetupVerificationAuthority, store.SetupReceiverClaim, store.SetupReceiverObservation, application.MailVerificationBindingResult, application.MailVerificationBindingResult) error
}

func collectSetupReceiver(ctx context.Context, h *loginHandler, input setupReceiverCommandInput, nativeHost string) (time.Time, error) {
	data, ok := h.store.(setupReceiverStore)
	if !ok || h.protocol == nil {
		return time.Time{}, errSetupReceiver
	}
	host, ok := h.install.(verificationHost)
	if !ok {
		return time.Time{}, errSetupReceiver
	}
	a, err := receiverAuthority(ctx, h, input.Session)
	if err != nil {
		return time.Time{}, errSetupReceiver
	}
	work, done := context.WithTimeout(ctx, 3*time.Second)
	claim, err := data.PrepareSetupReceiver(work, a, input.OperationID, input.Version)
	done()
	if err != nil {
		return time.Time{}, errSetupReceiver
	}
	if !input.Receiver.valid(claim, nativeHost) {
		return time.Time{}, errSetupReceiver
	}
	live, cancel := context.WithDeadline(ctx, claim.Deadline)
	defer cancel()
	currentAuthority := func() error {
		current, err := receiverAuthority(live, h, input.Session)
		if err != nil || current != a {
			return errSetupReceiver
		}
		grantCtx, stop := context.WithTimeout(live, 3*time.Second)
		grant, err := h.protocol.store.MailboxForSession(grantCtx, a.Session, claim.Target.MailboxID)
		stop()
		if err != nil {
			return errSetupReceiver
		}
		freshCtx, finish := context.WithTimeout(live, 10*time.Second)
		grant, err = h.freshGrant(freshCtx, grant)
		finish()
		if err != nil || grant.OwnerAnchor != a.Owner || grant.MailboxID != claim.Target.MailboxID || grant.AuthorizationEpoch != claim.Target.AuthorizationEpoch {
			return errSetupReceiver
		}
		return nil
	}
	observeHost := func() (application.MailVerificationBindingResult, error) {
		bounded, stop := context.WithTimeout(live, 25*time.Second)
		defer stop()
		proof, err := host.ObserveMailVerificationBinding(bounded, application.MailVerificationBindingRequest{Action: "revalidate", Actor: a.Owner, OperationID: claim.Host.OperationID, Receipt: claim.Host.Receipt})
		if err != nil || !store.SetupVerificationCanaryHostValid(claim.Host, proof, time.Now().UTC()) || proof.Binding.MailOrigin != h.origin.String() {
			return application.MailVerificationBindingResult{}, errSetupReceiver
		}
		return proof, nil
	}
	if currentAuthority() != nil {
		return time.Time{}, errSetupReceiver
	}
	before, err := observeHost()
	if err != nil {
		return time.Time{}, errSetupReceiver
	}
	if currentAuthority() != nil {
		return time.Time{}, errSetupReceiver
	}
	nativeCtx, stop := context.WithTimeout(live, 3*time.Second)
	native, err := data.OutboundDeliveryProofForSubmission(nativeCtx, claim.Lookup)
	stop()
	if err != nil || !store.SetupReceiverNativeProofCurrent(claim, native, time.Now().UTC()) {
		return time.Time{}, errSetupReceiver
	}
	// No send or writable receiver method is reachable from this command.
	received, err := observeSetupReceiver(live, input.Receiver, claim, nativeHost)
	if err != nil {
		return time.Time{}, errSetupReceiver
	}
	if currentAuthority() != nil {
		return time.Time{}, errSetupReceiver
	}
	after, err := observeHost()
	if err != nil {
		return time.Time{}, errSetupReceiver
	}
	if currentAuthority() != nil {
		return time.Time{}, errSetupReceiver
	}
	commit, finish := context.WithTimeout(live, 3*time.Second)
	err = data.RecordSetupReceiver(commit, a, claim, received, before, after)
	finish()
	if err != nil {
		return time.Time{}, errSetupReceiver
	}
	if final, err := receiverAuthority(ctx, h, input.Session); err != nil || final != a {
		return time.Time{}, errSetupReceiver
	}
	return received.CheckedAt, nil
}

// This uses the existing executable's private maintenance-command boundary,
// like mail-access-provider. Input is an owned0600 file and still needs the
// existing actual administrator session, LDAP grant and original host receipt.
// Nothing is exposed on HTTP; no incoming success boolean/report can be used.
func setupReceiverCommand(args []string, out io.Writer) error {
	if len(args) != 2 || args[0] != "observe" {
		return errors.New("invalid mail receiver observation command")
	}
	input, err := readSetupReceiverCommand(args[1])
	if err != nil {
		return errSetupReceiver
	}
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	cfg, err := readLoginConfig()
	if err != nil || cfg == nil || cfg.DMS == nil {
		return errSetupReceiver
	}
	trust, native, err := prepareLoginConfig(*cfg)
	if err != nil {
		return errSetupReceiver
	}
	nativeURL, err := url.Parse(cfg.DMS.URL)
	if err != nil {
		return errSetupReceiver
	}
	db, err := database()
	if err != nil {
		return errSetupReceiver
	}
	defer db.Close()
	// Match service startup. The bootstrap identity can read the private
	// configuration, but the runtime identity owns the host client token.
	if err := dropPrivileges(); err != nil {
		return errSetupReceiver
	}
	// Schema deployment belongs to normal service startup, not this read-only
	// observation command. In particular this command does not migrate/restart.
	login, err := loginFromPrepared(ctx, *cfg, store.Store{DB: db}, trust, native)
	if err != nil {
		return errSetupReceiver
	}
	h, ok := login.(*loginHandler)
	if !ok {
		return errSetupReceiver
	}
	at, err := collectSetupReceiver(ctx, h, input, nativeURL.Hostname())
	if err != nil {
		return errSetupReceiver
	}
	return json.NewEncoder(out).Encode(map[string]any{"schema": "anas.mail-receiver-observation/v1", "state": "observed", "checked_at": at, "mail_sent": false, "receiver_modified": false})
}
