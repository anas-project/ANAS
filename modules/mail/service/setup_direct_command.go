package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type setupDirectCommandInput struct {
	OperationID string `json:"operation_id"`
	Revision    int64  `json:"revision,omitempty"`
	Version     int64  `json:"version,omitempty"`
	Session     string `json:"session"`
	MailboxID   string `json:"mailbox_id,omitempty"`
	Address     string `json:"address,omitempty"`
	Mode        string `json:"stimulus_mode,omitempty"`
	MessageFile string `json:"message_file,omitempty"`
}

func (setupDirectCommandInput) String() string     { return "[private direct verification command]" }
func (c setupDirectCommandInput) GoString() string { return c.String() }
func readSetupDirectCommand(action, path string) (setupDirectCommandInput, error) {
	var in setupDirectCommandInput
	if !filepath.IsAbs(path) {
		return in, errSetupDirect
	}
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil || resolved != filepath.Clean(path) {
		return in, errSetupDirect
	}
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return in, errSetupDirect
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() < 1 || info.Size() > 8192 {
		return in, errSetupDirect
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) || st.Nlink != 1 {
		return in, errSetupDirect
	}
	raw, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || len(raw) > 8192 {
		return in, errSetupDirect
	}
	defer clear(raw)
	keys := "operation_id version session"
	if action == "prepare" {
		keys = "operation_id revision session mailbox_id address stimulus_mode message_file"
	} else if action != "observe" {
		return in, errSetupDirect
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var extra any
	if !uniqueInstallJSON(raw, keys) || decoder.Decode(&in) != nil || decoder.Decode(&extra) != io.EOF || !store.VerificationOperationValid(in.OperationID) || len(in.Session) < 1 || len(in.Session) > 256 {
		return setupDirectCommandInput{}, errSetupDirect
	}
	if action == "prepare" && (in.Revision < 1 || in.Version != 0 || in.Mode != store.InboundDirectExternalEML || !installSourceID.MatchString(in.MailboxID) || in.Address == "" || !filepath.IsAbs(in.MessageFile)) {
		return setupDirectCommandInput{}, errSetupDirect
	}
	if action == "observe" && (in.Version < 1 || in.Revision != 0 || in.Mode != "" || in.MailboxID != "" || in.Address != "" || in.MessageFile != "") {
		return setupDirectCommandInput{}, errSetupDirect
	}
	return in, nil
}
func nativeDirectPolicy(c *dms.NativeInboundConfig) (sourceproof.DirectPolicy, error) {
	if c == nil || c.Validate() != nil || c.ReceivingMode != "direct" {
		return sourceproof.DirectPolicy{}, errSetupDirect
	}
	p := sourceproof.DirectPolicy{Generation: c.Generation, SMTPHost: c.SMTPHost, ConfigurationSHA256: sourceproof.NativeConfigurationDigest(c)}
	if !p.Valid() {
		return p, errSetupDirect
	}
	return p, nil
}

type setupDirectStore interface {
	StartSetupVerification(context.Context, store.SetupVerificationAuthority, store.SetupVerificationRequest) (store.SetupVerificationView, bool, error)
	ClaimSetupVerification(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupVerificationClaim, error)
	RecordSetupVerificationBinding(context.Context, store.SetupVerificationAuthority, store.SetupVerificationClaim, application.MailVerificationBindingResult) (store.SetupVerificationView, error)
	FailSetupVerification(context.Context, store.SetupVerificationClaim, string) error
	PrepareSetupDirect(context.Context, store.SetupVerificationAuthority, string, int64, sourceproof.DirectPolicy, sourceproof.DirectPublic) (store.SetupDirectClaim, error)
	ClaimSetupDirectObservation(context.Context, store.SetupVerificationAuthority, string, int64) (store.SetupDirectClaim, error)
	RecordSetupDirect(context.Context, store.SetupVerificationAuthority, store.SetupDirectClaim, sourceproof.DirectReceipt, sourceproof.DirectPublic, sourceproof.DirectRuntimeObservation, application.MailVerificationBindingResult, application.MailPublicationBindingResult) error
	FailSetupDirect(context.Context, store.SetupDirectClaim) error
}

func directAuthority(ctx context.Context, h *loginHandler, session string, a store.SetupVerificationAuthority, mailbox string, epoch int64) error {
	fresh, e := receiverAuthority(ctx, h, session)
	if e != nil || fresh != a || h.protocol == nil {
		return errSetupDirect
	}
	db, done := context.WithTimeout(ctx, 3*time.Second)
	grant, e := h.protocol.store.MailboxForSession(db, a.Session, mailbox)
	done()
	if e != nil {
		return errSetupDirect
	}
	read, finish := context.WithTimeout(ctx, 10*time.Second)
	grant, e = h.freshGrant(read, grant)
	finish()
	if e != nil || grant.OwnerAnchor != a.Owner || grant.MailboxID != mailbox || epoch > 0 && grant.AuthorizationEpoch != epoch {
		return errSetupDirect
	}
	return nil
}
func prepareSetupDirect(ctx context.Context, h *loginHandler, in setupDirectCommandInput) (store.SetupDirectClaim, error) {
	var zero store.SetupDirectClaim
	data, ok := h.store.(setupDirectStore)
	if !ok {
		return zero, errSetupDirect
	}
	host, ok := h.install.(verificationHost)
	if !ok {
		return zero, errSetupDirect
	}
	p, e := nativeDirectPolicy(h.nativeInbound)
	if e != nil {
		return zero, e
	}
	a, e := receiverAuthority(ctx, h, in.Session)
	if e != nil || directAuthority(ctx, h, in.Session, a, in.MailboxID, 0) != nil {
		return zero, errSetupDirect
	}
	request := store.SetupVerificationRequest{OperationID: in.OperationID, Revision: in.Revision, MailboxID: in.MailboxID, Address: in.Address, Effects: []store.SetupVerificationConsent{{Kind: "inbound-canary", Sender: in.Address, Recipient: in.Address, StimulusMode: store.InboundDirectExternalEML}}}
	var view store.SetupVerificationView
	var created bool
	e = inboundDB(ctx, func(db context.Context) error {
		var e error
		view, created, e = data.StartSetupVerification(db, a, request)
		return e
	})
	if e != nil || !created {
		return zero, errSetupDirect
	}
	var c store.SetupVerificationClaim
	e = inboundDB(ctx, func(db context.Context) error {
		var e error
		c, e = data.ClaimSetupVerification(db, a, in.OperationID, view.Version)
		return e
	})
	if e != nil {
		return zero, errSetupDirect
	}
	captured := false
	defer func() {
		if !captured {
			failure, done := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer done()
			_ = data.FailSetupVerification(failure, c, "observation_unavailable")
		}
	}()
	work, done := context.WithTimeout(ctx, 25*time.Second)
	binding, e := host.ObserveMailVerificationBinding(work, application.MailVerificationBindingRequest{Action: c.Action, Actor: a.Owner, OperationID: c.OperationID, Receipt: c.Receipt})
	done()
	if e != nil || !store.SetupVerificationBindingResultValid(binding, time.Now().UTC()) || binding.State != "complete" || binding.Binding == nil || binding.Binding.MailOrigin != h.origin.String() || binding.Binding.NativeDirect == nil || binding.Binding.NativeDirect.Generation != p.Generation || binding.Binding.NativeDirect.SMTPHost != p.SMTPHost || len(binding.Binding.Sources) != 0 || directAuthority(ctx, h, in.Session, a, in.MailboxID, 0) != nil {
		return zero, errSetupDirect
	}
	e = inboundDB(ctx, func(db context.Context) error {
		var e error
		view, e = data.RecordSetupVerificationBinding(db, a, c, binding)
		return e
	})
	if e != nil || view.State != "waiting-producers" {
		return zero, errSetupDirect
	}
	captured = true
	// The actual fixed public DNS/CA observations precede emission of the EML.
	var public sourceproof.DirectPublic
	_, domain, domainOK := strings.Cut(request.Address, "@")
	if !domainOK || !sourceproof.PublicHostname(domain) {
		return zero, errSetupDirect
	}
	work, done = context.WithTimeout(ctx, 25*time.Second)
	public, e = observeSetupDirectPublic(work, domain, p.SMTPHost)
	done()
	// Domain selection comes from the exact target, never an arbitrary endpoint.
	if e != nil || directAuthority(ctx, h, in.Session, a, in.MailboxID, 0) != nil {
		return zero, errSetupDirect
	}
	var out store.SetupDirectClaim
	e = inboundDB(ctx, func(db context.Context) error {
		var e error
		out, e = data.PrepareSetupDirect(db, a, in.OperationID, view.Version, p, public)
		return e
	})
	if e != nil {
		return zero, errSetupDirect
	}
	if directAuthority(ctx, h, in.Session, a, out.Query.Pin.MailboxID, out.Query.Pin.Epoch) != nil {
		return zero, errSetupDirect
	}
	if h.dms == nil || h.dms.RegisterDirect(ctx, out.Query) != nil {
		return zero, errSetupDirect
	}
	return out, nil
}
func observeSetupDirect(ctx context.Context, h *loginHandler, in setupDirectCommandInput) (time.Time, error) {
	data, ok := h.store.(setupDirectStore)
	if !ok || h.dms == nil {
		return time.Time{}, errSetupDirect
	}
	host, ok := h.install.(verificationHost)
	if !ok {
		return time.Time{}, errSetupDirect
	}
	publication, ok := h.install.(publicationHost)
	if !ok {
		return time.Time{}, errSetupDirect
	}
	a, e := receiverAuthority(ctx, h, in.Session)
	if e != nil {
		return time.Time{}, errSetupDirect
	}
	var c store.SetupDirectClaim
	e = inboundDB(ctx, func(db context.Context) error {
		var e error
		c, e = data.ClaimSetupDirectObservation(db, a, in.OperationID, in.Version)
		return e
	})
	if e != nil {
		return time.Time{}, errSetupDirect
	}
	success := false
	defer func() {
		if !success {
			tail, done := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer done()
			_ = data.FailSetupDirect(tail, c)
		}
	}()
	live, stop := context.WithDeadline(ctx, c.Deadline)
	defer stop()
	policy, e := nativeDirectPolicy(h.nativeInbound)
	if e != nil || policy != c.Query.Policy {
		return time.Time{}, errSetupDirect
	}
	auth := func() error { return directAuthority(live, h, in.Session, a, c.Query.Pin.MailboxID, c.Query.Pin.Epoch) }
	if auth() != nil {
		return time.Time{}, errSetupDirect
	}
	work, done := context.WithTimeout(live, 25*time.Second)
	before, e := host.ObserveMailVerificationBinding(work, application.MailVerificationBindingRequest{Action: "revalidate", Actor: a.Owner, OperationID: c.Host.OperationID, Receipt: c.Host.Receipt})
	done()
	if e != nil || !store.SetupVerificationCanaryHostValid(c.Host, before, time.Now().UTC()) || before.Binding.MailOrigin != h.origin.String() {
		return time.Time{}, errSetupDirect
	}
	work, done = context.WithTimeout(live, 20*time.Second)
	native, e := h.dms.ReadNativeDirectCanary(work, c.Query)
	done()
	if e != nil {
		return time.Time{}, errSetupDirect
	}
	work, done = context.WithTimeout(live, 25*time.Second)
	public, e := observeSetupDirectPublic(work, c.BeforePublic.Domain, policy.SMTPHost)
	done()
	if e != nil {
		return time.Time{}, errSetupDirect
	}
	work, done = context.WithTimeout(live, 20*time.Second)
	nativeCurrent, e := h.dms.ReadNativeDirectRuntime(work, native.RuntimeQuery())
	done()
	if e != nil {
		return time.Time{}, errSetupDirect
	}
	work, done = context.WithTimeout(live, 25*time.Second)
	bound, e := publication.ObserveMailPublicationBinding(work, application.MailPublicationBindingRequest{Action: "bind", Mode: "nas-direct", Actor: a.Owner, OperationID: c.Host.OperationID, Receipt: c.Host.Receipt})
	done()
	if e != nil || !publicationHostResultValid(bound, application.MailPublicationBindingRequest{Action: "bind", Mode: "nas-direct", Actor: a.Owner, OperationID: c.Host.OperationID, Receipt: c.Host.Receipt}, time.Now().UTC()) || auth() != nil {
		return time.Time{}, errSetupDirect
	}
	e = inboundDB(live, func(db context.Context) error {
		return data.RecordSetupDirect(db, a, c, native, public, nativeCurrent, before, bound)
	})
	if e != nil {
		return time.Time{}, errSetupDirect
	}
	success = true
	if auth() != nil {
		return time.Time{}, errSetupDirect
	}
	return native.CheckedAt, nil
}
func writeDirectEML(path string, raw []byte) error {
	parent := filepath.Dir(path)
	resolved, e := filepath.EvalSymlinks(parent)
	if e != nil || resolved != parent {
		return errSetupDirect
	}
	info, e := os.Stat(parent)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return errSetupDirect
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) {
		return errSetupDirect
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return errSetupDirect
	}
	n, e := f.Write(raw)
	syncErr := f.Sync()
	closeErr := f.Close()
	if e != nil || n != len(raw) || syncErr != nil || closeErr != nil {
		return errSetupDirect
	}
	return nil
}

// Same private maintenance boundary as receiver observation. It never sends
// mail, changes DNS, opens port25, imports a receipt or modifies a mailbox.
func setupDirectCommand(args []string, out io.Writer) error {
	if len(args) != 2 || args[0] != "prepare" && args[0] != "observe" {
		return errSetupDirect
	}
	in, e := readSetupDirectCommand(args[0], args[1])
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	cfg, e := readLoginConfig()
	if e != nil || cfg == nil || cfg.DMS == nil || cfg.NativeInbound == nil || cfg.NativeInbound.ReceivingMode != "direct" || len(cfg.Sources) != 0 {
		return errSetupDirect
	}
	trust, native, e := prepareLoginConfig(*cfg)
	if e != nil {
		return errSetupDirect
	}
	db, e := database()
	if e != nil {
		return errSetupDirect
	}
	defer db.Close()
	// As in service startup, use the runtime identity for the host token.
	if e = dropPrivileges(); e != nil {
		return errSetupDirect
	}
	login, e := loginFromPrepared(ctx, *cfg, store.Store{DB: db}, trust, native)
	if e != nil {
		return errSetupDirect
	}
	h, ok := login.(*loginHandler)
	if !ok {
		return errSetupDirect
	}
	if args[0] == "prepare" {
		c, e := prepareSetupDirect(ctx, h, in)
		if e != nil {
			return e
		}
		if e = writeDirectEML(in.MessageFile, c.Query.Raw); e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(map[string]any{"schema": "anas.mail-direct-manual-stimulus/v1", "operation_id": in.OperationID, "version": c.Host.Version, "state": "prepared", "expires_at": c.Query.ExpiresAt, "mail_sent": false, "external_stimulus_required": true})
	}
	at, e := observeSetupDirect(ctx, h, in)
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(map[string]any{"schema": "anas.mail-direct-observation/v1", "state": "observed", "checked_at": at, "mail_sent": false, "server_receiving_observation": true, "external_client_certificate_validation_claimed": false})
}
