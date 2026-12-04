// TEST_CASES: MAILMOD-T-116
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/internal/serviceauth"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

const transferTestUUID = "10000000-0000-4000-8000-000000000001"

type transferCallbackStore struct {
	addressTransferStore
	material            store.AddressTransferMaterial
	reads, historyReads int
	failAt              int
	changedVersion      bool
}

func (f *transferCallbackStore) AddressTransferAuthority(_ context.Context, q directorymail.TransferAuthorityRequest) (store.AddressTransferCallback, error) {
	f.reads++
	if f.failAt == f.reads {
		return store.AddressTransferCallback{}, store.ErrSessionDenied
	}
	v := f.material
	if f.changedVersion && f.reads == 2 {
		v.View.Version++
	}
	return store.AddressTransferCallback{Material: v, AuthenticatedAt: time.Now().Add(-time.Minute), Issuer: fixtureIssuer}, nil
}
func (f *transferCallbackStore) ReadAddressTransfer(context.Context, store.SetupVerificationAuthority, string) (store.AddressTransferMaterial, error) {
	f.historyReads++
	return f.material, nil
}

type transferCallbackDirectory struct {
	addressTransferDirectory
	guid  string
	calls int
	after func()
}

func (f *transferCallbackDirectory) TransferActorGUID(context.Context, string) (string, error) {
	f.calls++
	if f.after != nil {
		f.after()
	}
	return f.guid, nil
}

type transferCallbackHost struct {
	calls int
	err   error
	after func()
}

func (f *transferCallbackHost) TransferTicket(context.Context, serviceauth.MailTransferEnvelope) (serviceauth.MailTransferTicketResult, error) {
	panic("GET/callback must not mint forward authority")
}
func (f *transferCallbackHost) ConsumeTransferAuthority(_ context.Context, v serviceauth.MailTransferEnvelope, _ string) (serviceauth.MailTransferMachineBinding, error) {
	f.calls++
	if f.after != nil {
		f.after()
	}
	return serviceauth.MailTransferMachineBinding{MailTransferEnvelope: v}, f.err
}

type transferTestWriter struct {
	*httptest.ResponseRecorder
	deadline time.Time
}

func (w *transferTestWriter) SetWriteDeadline(v time.Time) error { w.deadline = v; return nil }
func transferCallbackFixture(t *testing.T) (*addressTransferHandler, *transferCallbackStore, *setupHTTPDirectory, *transferCallbackDirectory, *transferCallbackHost) {
	t.Helper()
	login, data, dir, _ := ledgerHTTPFixture(t)
	data.httpStore.session.AuthenticatedAt = time.Now()
	storeFake := &transferCallbackStore{material: store.AddressTransferMaterial{View: store.AddressTransferView{ID: transferTestUUID, Version: 3, Phase: "claim-transferred", Review: directorymail.TransferReview{Actor: fixtureAnchor, ActorGUID: transferTestUUID, MailConfigVersion: strings.Repeat("c", 64)}, Effects: []store.AddressTransferEffectView{}}, SessionID: "private-original-session", Group: "private-group", ReviewSHA: strings.Repeat("d", 64)}}
	actual := &transferCallbackDirectory{guid: transferTestUUID}
	host := &transferCallbackHost{}
	h := &addressTransferHandler{login: login, data: storeFake, directory: actual, host: host, configVersion: strings.Repeat("c", 64)}
	login.transfers = h
	return h, storeFake, dir, actual, host
}
func TestPublicListenerExposesOnlyTransferCallback(t *testing.T) {
	for _, target := range []struct{ method, path string }{
		{"GET", transferAuthorityPath}, {"POST", transferAuthorityPath + "/"}, {"POST", transferAuthorityPath + "/extra"},
		{"POST", "/internal"}, {"POST", "/internal/"}, {"POST", "/internal/protocol/introspect"},
		{"POST", "/internal/protocol/sender"}, {"POST", "/internal/webmail/redeem"}, {"POST", "/internal/directory/search"},
	} {
		reached := false
		login := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
		w := httptest.NewRecorder()
		handler(nil, login).ServeHTTP(w, httptest.NewRequest(target.method, "https://mail.example.test"+target.path, nil))
		if reached || w.Code != http.StatusNotFound {
			t.Fatal("internal route reached through the public listener", target.method, target.path, w.Code)
		}
	}
}

func TestAddressTransferCallbackRequiresLiveOriginalAuthority(t *testing.T) {
	for _, mode := range []string{"exact", "cookie", "origin", "duplicate-body", "expired", "machine-rejected", "admin-revoked-before", "admin-revoked-at-machine", "original-session-revoked", "changed-version", "changed-guid", "changed-config", "database-revoked-after-read"} {
		t.Run(mode, func(t *testing.T) {
			h, data, dir, identity, host := transferCallbackFixture(t)
			q := directorymail.TransferAuthorityRequest{Schema: "anas.mail-address-transfer-authority-request/v1", OperationID: transferTestUUID, EffectID: transferTestUUID, Step: "create", ActorGUID: transferTestUUID, PreparationID: transferTestUUID, PortalAuthorizationID: transferTestUUID, ReviewSHA256: data.material.ReviewSHA, ExpiresAt: time.Now().UTC().Add(60 * time.Second)}
			if mode == "expired" {
				q.ExpiresAt = time.Now().Add(-time.Second)
			}
			raw, _ := json.Marshal(q)
			switch mode {
			case "duplicate-body":
				raw = append(raw[:len(raw)-1], []byte(`,"step":"create"}`)...)
			case "machine-rejected":
				host.err = errors.New("private machine error")
			case "admin-revoked-before":
				dir.admin = false
			case "admin-revoked-at-machine":
				host.after = func() { dir.admin = false }
			case "original-session-revoked":
				data.failAt = 1
			case "changed-version":
				data.changedVersion = true
			case "changed-guid":
				identity.guid = "20000000-0000-4000-8000-000000000002"
			case "changed-config":
				h.configVersion = strings.Repeat("e", 64)
			case "database-revoked-after-read":
				data.failAt = 2
			}
			r := httptest.NewRequest("POST", "https://mail.example.test/internal/mail-address-transfer-authority", strings.NewReader(string(raw)))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-ANAS-Mail-Transfer-Ticket", "mat1-"+strings.Repeat("a", 64))
			if mode == "cookie" {
				r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "private-original-session"})
			}
			if mode == "origin" {
				r.Header.Set("Origin", "https://mail.example.test")
			}
			w := &transferTestWriter{ResponseRecorder: httptest.NewRecorder()}
			// Portal reaches this callback through Mail's public listener.
			handler(nil, h.login).ServeHTTP(w, r)
			if mode == "exact" {
				if w.Code != 200 || host.calls != 1 || data.reads != 2 || identity.calls != 1 {
					t.Fatal("live independent callback absent", w.Code)
				}
				var got directorymail.TransferAuthorityResult
				if json.Unmarshal(w.Body.Bytes(), &got) != nil || !got.Matches(q, time.Now().UTC()) {
					t.Fatal("short exact purpose result missing")
				}
			} else if w.Code == 200 {
				t.Fatal("unproven personnel authority returned")
			}
			if mode == "cookie" || mode == "origin" || mode == "duplicate-body" || mode == "expired" {
				if host.calls != 0 || data.reads != 0 {
					t.Fatal("browser-supplied request reached machine producer")
				}
			}
			for _, value := range []string{"private-original-session", "private-group", "private machine error", "mat1-"} {
				if strings.Contains(w.Body.String(), value) {
					t.Fatal("private authority exposed")
				}
			}
			if w.deadline.IsZero() || time.Until(w.deadline) > 46*time.Second {
				t.Fatal("callback used general long write budget")
			}
		})
	}
}
func TestAddressTransferHistoryIsLedgerReadWithFreshAuthorization(t *testing.T) {
	for _, mode := range []string{"exact", "not-admin", "extra-query", "body", "revoked-after-read"} {
		t.Run(mode, func(t *testing.T) {
			h, data, dir, _, host := transferCallbackFixture(t)
			path := "/api/address-transfers?operation_id=" + transferTestUUID
			body := ""
			if mode == "not-admin" {
				dir.admin = false
			}
			if mode == "extra-query" {
				path += "&proof=true"
			}
			if mode == "body" {
				body = "x"
			}
			if mode == "revoked-after-read" {
				dir.httpDirectory.afterRead = func() {
					if data.historyReads > 0 {
						dir.admin = false
					}
				}
			}
			r := httptest.NewRequest("GET", "https://mail.example.test"+path, strings.NewReader(body))
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
			w := &transferTestWriter{ResponseRecorder: httptest.NewRecorder()}
			h.login.ServeHTTP(w, r)
			if mode == "exact" {
				if w.Code != 200 || data.historyReads != 1 {
					t.Fatal("history unavailable", w.Code)
				}
			} else if w.Code == 200 {
				t.Fatal("denied history returned")
			}
			if host.calls != 0 || data.reads != 0 {
				t.Fatal("history caused reverse machine observation")
			}
			for _, value := range []string{"private-original-session", "private-group", "session-secret", data.material.ReviewSHA} {
				if strings.Contains(w.Body.String(), value) {
					t.Fatal("private history material exposed")
				}
			}
		})
	}
}

type transferTestPeer struct {
	result directorymail.TransferPeerResult
	after  func()
	calls  int
}

func (f *transferTestPeer) Call(context.Context, string, directorymail.TransferPeerRequest) (directorymail.TransferPeerResult, error) {
	f.calls++
	if f.after != nil {
		f.after()
	}
	return f.result, nil
}
func TestAddressTransferLocalWriteAuthorityIsCheckedAfterPeer(t *testing.T) {
	for _, mode := range []string{"current", "revoked-while-peer", "stale-portal", "different-guid", "session-revoked"} {
		t.Run(mode, func(t *testing.T) {
			h, data, dir, identity, _ := transferCallbackFixture(t)
			m := data.material
			m.ConsentUntil = time.Now().Add(time.Minute)
			m.PortalUntil = m.ConsentUntil
			m.PortalAuthority = transferTestUUID
			m.View.Review.Preparation = directorymail.TransferPreparation{ID: transferTestUUID, ToOwner: transferTestUUID, ToMailbox: transferTestUUID, ToCreationOperation: transferTestUUID, Address: "new@example.test", PortalConfigVersion: strings.Repeat("f", 64)}
			m.View.Review.Address = "new@example.test"
			p := m.View.Review.Preparation
			peer := &transferTestPeer{result: directorymail.TransferPeerResult{ReviewSHA256: m.ReviewSHA, Preparation: &p, Authority: &directorymail.TransferPeerAuthority{ID: m.PortalAuthority, CheckedAt: time.Now(), ExpiresAt: m.PortalUntil}}}
			h.peer = peer
			switch mode {
			case "revoked-while-peer":
				peer.after = func() { dir.admin = false }
			case "stale-portal":
				peer.result.Authority.CheckedAt = time.Now().Add(-6 * time.Second)
			case "different-guid":
				identity.guid = "20000000-0000-4000-8000-000000000002"
			case "session-revoked":
				peer.after = func() { h.login.store.(*ledgerHTTPStore).httpStore.sessionErr = store.ErrSessionDenied }
			}
			e := h.effectAuthority(context.Background(), store.SetupVerificationAuthority{Owner: fixtureAnchor, Session: "session-secret", Group: "private-group"}, transferTestUUID, m)
			if (e == nil) != (mode == "current") || peer.calls != 1 {
				t.Fatal("write guard reused stale Mail or Portal authority", mode, e)
			}
		})
	}
}

type transferSettleStore struct {
	addressTransferStore
	projections []store.Projection
	reads       int
	err         error
}

func (f *transferSettleStore) MailboxProjection(context.Context, string) (store.Projection, error) {
	i := min(f.reads, len(f.projections)-1)
	f.reads++
	return f.projections[i], f.err
}

func TestAddressTransferWaitsForAppliedClaimRemoval(t *testing.T) {
	m := store.AddressTransferMaterial{View: store.AddressTransferView{Review: directorymail.TransferReview{Address: "moved@example.test"}}}
	listed := store.Projection{Applied: true, Resource: identity.MailboxResource{Addresses: []identity.AddressResource{{Address: "moved@example.test", State: "retained"}}}}
	staged, settled := store.Projection{}, store.Projection{Applied: true}
	data := &transferSettleStore{projections: []store.Projection{listed, staged, settled}}
	if err := (&addressTransferHandler{data: data}).waitClaimSettled(t.Context(), m); err != nil || data.reads != 3 {
		t.Fatal("wait did not end at the applied projection without the address", data.reads, err)
	}
	for _, p := range []store.Projection{listed, staged} {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		err := (&addressTransferHandler{data: &transferSettleStore{projections: []store.Projection{p}}}).waitClaimSettled(ctx, m)
		cancel()
		if !errors.Is(err, store.ErrTransferPending) {
			t.Fatal("unsettled projection ended the wait", err)
		}
	}
	failed := &transferSettleStore{projections: []store.Projection{settled}, err: store.ErrProjectionConflict}
	if err := (&addressTransferHandler{data: failed}).waitClaimSettled(t.Context(), m); !errors.Is(err, store.ErrProjectionConflict) {
		t.Fatal("projection read failure was hidden", err)
	}
	w := httptest.NewRecorder()
	transferFailure(w, store.ErrTransferPending)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "transfer-mailbox-update-pending") {
		t.Fatal("retryable wait was reported as another failure", w.Code, w.Body.String())
	}
}

type transferRevocationStore struct {
	addressTransferStore
	pending []bool
	reads   int
	err     error
}

func (f *transferRevocationStore) AddressTransferRevocationPending(_ context.Context, mailbox, owner string) (bool, error) {
	if mailbox != "old-box" || owner != "old-owner" {
		return false, errors.New("wrong mailbox or owner")
	}
	i := min(f.reads, len(f.pending)-1)
	f.reads++
	return f.pending[i], f.err
}

func TestAddressTransferProofWaitsForOldSessionRevocation(t *testing.T) {
	m := store.AddressTransferMaterial{View: store.AddressTransferView{Review: directorymail.TransferReview{FromMailbox: "old-box", FromOwner: "old-owner"}}}
	data := &transferRevocationStore{pending: []bool{true, true, false}}
	if err := (&addressTransferHandler{data: data}).waitRevocationsDone(t.Context(), m); err != nil || data.reads != 3 {
		t.Fatal("wait did not end once revocations finished", data.reads, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := (&addressTransferHandler{data: &transferRevocationStore{pending: []bool{true}}}).waitRevocationsDone(ctx, m); !errors.Is(err, store.ErrTransferPending) {
		t.Fatal("unfinished revocation did not report the retryable pending error", err)
	}
	failed := &transferRevocationStore{pending: []bool{false}, err: store.ErrProjectionConflict}
	if err := (&addressTransferHandler{data: failed}).waitRevocationsDone(t.Context(), m); !errors.Is(err, store.ErrProjectionConflict) {
		t.Fatal("read failure was hidden", err)
	}
}
