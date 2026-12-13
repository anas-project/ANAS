package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// The public adapter accepts only a fixed request or one explicit child step.
// Core bindings, leases, provider receipts and ownership tuples stay private.
type ingressSwitchAPI interface {
	Start(context.Context, store.SetupVerificationAuthority, store.IngressSwitchRequest, func(context.Context) error) (store.IngressSwitchView, bool, error)
	Step(context.Context, store.SetupVerificationAuthority, store.IngressSwitchStepRequest, func(context.Context) error) (store.IngressSwitchView, bool, error)
	Read(context.Context, store.SetupVerificationAuthority, string) (store.IngressSwitchView, error)
	History(context.Context, store.SetupVerificationAuthority) ([]store.IngressSwitchView, error)
}

type ingressSwitchHandler struct {
	s       *loginHandler
	backend ingressSwitchAPI
}

func ingressSwitchPath(path string) bool {
	return path == "/api/ingress/switch" || path == "/api/ingress/switch/step" || path == "/api/ingress/switches"
}

// These HTTP windows cover only prepare/enqueue or DB-only reads. A detached
// worker keeps its original durable action deadline; an HTTP retry cannot
// renew it. No provider operation is squeezed into the HTTP response budget.
func ingressSwitchHTTPWindow(method string) (time.Duration, time.Duration) {
	if method == http.MethodGet {
		return 25 * time.Second, 30 * time.Second
	}
	return 80 * time.Second, 85 * time.Second
}

func ingressSwitchError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrSessionDenied):
		loginError(w, http.StatusUnauthorized, "session-unavailable")
	case errors.Is(err, store.ErrAdmissionGroupUnknown):
		loginError(w, http.StatusForbidden, "administrator-required")
	case errors.Is(err, store.ErrSetupVerificationInvalid):
		loginError(w, http.StatusBadRequest, "invalid-source-switch")
	case errors.Is(err, store.ErrIngressSwitchNotFound):
		loginError(w, http.StatusNotFound, "source-switch-unavailable")
	case errors.Is(err, store.ErrIngressSwitchUnknown):
		loginError(w, http.StatusConflict, "source-switch-outcome-unknown")
	case errors.Is(err, store.ErrIngressSwitchConflict), errors.Is(err, store.ErrIngressSwitchRequired), errors.Is(err, store.ErrIngressChanged), errors.Is(err, store.ErrIngressActivationRequired):
		// Four internal causes share this reply; the log keeps which one.
		log.Printf("mail: source switch refused: %v", err)
		loginError(w, http.StatusConflict, "source-switch-precondition-changed")
	default:
		log.Printf("mail: source switch unavailable: %v", err)
		loginError(w, http.StatusServiceUnavailable, "source-switch-unavailable")
	}
}

func ingressSwitchBody(w http.ResponseWriter, r *http.Request, fields string, limit int64, target any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" || len(r.Header.Values("Content-Type")) != 1 {
		loginError(w, 400, "invalid-source-switch")
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	defer clear(raw)
	if err != nil || !uniqueInstallJSON(raw, fields) {
		loginError(w, 400, "invalid-source-switch")
		return false
	}
	var present map[string]json.RawMessage
	if json.Unmarshal(raw, &present) != nil || len(present) != len(strings.Fields(fields)) {
		loginError(w, 400, "invalid-source-switch")
		return false
	}
	for _, name := range strings.Fields(fields) {
		value, ok := present[name]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			loginError(w, 400, "invalid-source-switch")
			return false
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(target) != nil || decoder.Decode(&extra) != io.EOF {
		loginError(w, 400, "invalid-source-switch")
		return false
	}
	return true
}

func ingressSwitchAddressInput(address string) bool {
	return len(address) >= 3 && len(address) <= 254 && address == strings.ToLower(address) && strings.Count(address, "@") == 1 && !strings.ContainsAny(address, " <>\t\r\n\x00")
}

func ingressSwitchStartInput(input store.IngressSwitchRequest) bool {
	if !store.VerificationOperationValid(input.OperationID) || !installSourceID.MatchString(input.FromSource) || !installSourceID.MatchString(input.FromGeneration) || !installSourceID.MatchString(input.TargetSource) || !installSourceID.MatchString(input.TargetGeneration) || input.FromSource == input.TargetSource || len(input.Addresses) < 1 || len(input.Addresses) > store.IngressSwitchMaximumAddresses {
		return false
	}
	seen := make(map[string]bool, len(input.Addresses))
	for _, address := range input.Addresses {
		if !ingressSwitchAddressInput(address) || seen[address] {
			return false
		}
		seen[address] = true
	}
	return true
}

func ingressSwitchStepInput(input store.IngressSwitchStepRequest) bool {
	if !store.VerificationOperationValid(input.OperationID) || !store.VerificationOperationValid(input.StepOperationID) || input.Version < 1 || input.Version >= 9007199254740991 || !ingressSwitchAddressInput(input.Address) {
		return false
	}
	switch input.Action {
	case "target-local", "destination", "close-old-public", "target-public", "verify-public", "close-old-local", "reconcile":
		return true
	}
	return false
}

func ingressSwitchReply(w http.ResponseWriter, status int, view store.IngressSwitchView) {
	reply(w, status, struct {
		Schema string                  `json:"schema"`
		Switch store.IngressSwitchView `json:"switch"`
	}{Schema: "anas.mail-source-switch/v1", Switch: view})
}

// This sink is used only for a new live LDAP/session check inside an already
// accepted worker. Its errors are deliberately not copied to logs or ledgers.
type ingressSwitchAuthoritySink struct{ header http.Header }

func (s *ingressSwitchAuthoritySink) Header() http.Header       { return s.header }
func (*ingressSwitchAuthoritySink) WriteHeader(int)             {}
func (*ingressSwitchAuthoritySink) Write(p []byte) (int, error) { return len(p), nil }

func (h *ingressSwitchHandler) reauthorize(r *http.Request, authority store.SetupVerificationAuthority) func(context.Context) error {
	// Keep the original session only. A request body, bearer token or provider
	// material is never retained by the detached action worker.
	request := r.Clone(context.Background())
	request.Body, request.GetBody = nil, nil
	request.Header = make(http.Header)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: authority.Session})
	return func(ctx context.Context) error {
		sink := &ingressSwitchAuthoritySink{header: make(http.Header)}
		current, ok := h.s.checksAuthority(sink, request.WithContext(ctx))
		if !ok || current != authority {
			return store.ErrAdmissionGroupUnknown
		}
		return nil
	}
}

func (h *ingressSwitchHandler) serve(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.s == nil || h.backend == nil {
		loginError(w, 503, "source-switch-unavailable")
		return
	}
	if r.URL.RawPath != "" || !ingressSwitchPath(r.URL.Path) {
		loginError(w, 400, "invalid-source-switch")
		return
	}
	if r.Method == http.MethodGet {
		h.read(w, r)
		return
	}
	if r.Method != http.MethodPost || r.URL.Path == "/api/ingress/switches" {
		loginError(w, 405, "method-not-allowed")
		return
	}
	// Secure SameSite session cookies, exact Origin and JSON-only bodies are
	// the existing Mail CSRF boundary. No forwarded header selects the origin.
	if !h.s.verificationOrigin(w, r) {
		return
	}
	var start store.IngressSwitchRequest
	var step store.IngressSwitchStepRequest
	if r.URL.Path == "/api/ingress/switch" {
		if !ingressSwitchBody(w, r, "operation_id from_source_id from_generation target_source_id target_generation addresses", 2<<20, &start) {
			return
		}
		if !ingressSwitchStartInput(start) {
			loginError(w, 400, "invalid-source-switch")
			return
		}
	} else {
		if !ingressSwitchBody(w, r, "operation_id version address action step_operation_id", 2048, &step) {
			return
		}
		if !ingressSwitchStepInput(step) {
			loginError(w, 400, "invalid-source-switch")
			return
		}
	}
	authority, ok := h.s.checksAuthority(w, r)
	if !ok {
		return
	}
	check := h.reauthorize(r, authority)
	var view store.IngressSwitchView
	var created bool
	var err error
	if r.URL.Path == "/api/ingress/switch" {
		view, created, err = h.backend.Start(r.Context(), authority, start, check)
	} else {
		view, created, err = h.backend.Step(r.Context(), authority, step, check)
	}
	if err != nil {
		ingressSwitchError(w, err)
		return
	}
	if !h.s.checksAuthoritySame(w, r, authority) {
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusAccepted
	}
	ingressSwitchReply(w, status, view)
}

func (h *ingressSwitchHandler) read(w http.ResponseWriter, r *http.Request) {
	var operation string
	history := r.URL.Path == "/api/ingress/switches"
	if history {
		if r.URL.RawQuery != "" || r.URL.ForceQuery || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			loginError(w, 400, "invalid-source-switch")
			return
		}
	} else {
		if r.URL.Path != "/api/ingress/switch" {
			loginError(w, 405, "method-not-allowed")
			return
		}
		var err error
		operation, err = parseVerificationQuery(r)
		if err != nil {
			loginError(w, 400, "invalid-source-switch")
			return
		}
	}
	authority, ok := h.s.checksAuthority(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if history {
		views, err := h.backend.History(ctx, authority)
		if err != nil {
			ingressSwitchError(w, err)
			return
		}
		if !h.s.checksAuthoritySame(w, r, authority) {
			return
		}
		if views == nil {
			views = []store.IngressSwitchView{}
		}
		reply(w, 200, struct {
			Schema   string                    `json:"schema"`
			Switches []store.IngressSwitchView `json:"switches"`
		}{"anas.mail-source-switch-history/v1", views})
		return
	}
	view, err := h.backend.Read(ctx, authority, operation)
	if err != nil {
		ingressSwitchError(w, err)
		return
	}
	if h.s.checksAuthoritySame(w, r, authority) {
		ingressSwitchReply(w, 200, view)
	}
}
