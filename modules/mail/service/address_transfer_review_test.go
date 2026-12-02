// TEST_CASES: MAILMOD-T-116
package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/store"
)

func transferReviewID(n byte) string {
	return "20000000-0000-4000-8000-0000000000" + string([]byte{'0' + n/10, '0' + n%10})
}

type transferReviewStore struct {
	*transferCallbackStore
	trace         *[]string
	view          store.AddressTransferView
	confirmations int
}

func (f *transferReviewStore) CreateAddressTransfer(_ context.Context, _ store.SetupVerificationAuthority, r directorymail.TransferReview, _ directorymail.TransferClaimFact, _ directorymail.AccountIntent) (store.AddressTransferView, error) {
	*f.trace = append(*f.trace, "store")
	if f.view.ID != "" && !reflect.DeepEqual(f.view.Review, r) {
		return store.AddressTransferView{}, store.ErrTransferChanged
	}
	f.view = store.AddressTransferView{ID: r.OperationID, Version: 1, Phase: "review", Review: r, Effects: []store.AddressTransferEffectView{}}
	f.material.View, f.material.ReviewSHA = f.view, store.TransferReviewDigest(r)
	return f.view, nil
}
func (f *transferReviewStore) ConfirmAddressTransfer(context.Context, store.SetupVerificationAuthority, string, int64, directorymail.TransferPeerAuthority, ...string) (store.AddressTransferView, error) {
	f.confirmations++
	return f.view, nil
}

type transferReviewDirectory struct {
	*transferCallbackDirectory
	fact directorymail.TransferClaimFact
}

func (f *transferReviewDirectory) TransferClaim(context.Context, string, string, string) (directorymail.TransferClaimFact, error) {
	return f.fact, nil
}
func (f *transferReviewDirectory) TransferTargetIntent(context.Context, directorymail.TransferPreparation) (directorymail.AccountIntent, error) {
	return directorymail.AccountIntent{}, nil
}

type transferReviewPeer struct {
	trace       *[]string
	preparation directorymail.TransferPreparation
	review      *directorymail.TransferReview
	authority   string
	mode        string
	invalid     bool
	onReview    func()
}

func (f *transferReviewPeer) Call(_ context.Context, action string, in directorymail.TransferPeerRequest) (directorymail.TransferPeerResult, error) {
	*f.trace = append(*f.trace, action)
	f.invalid = f.invalid || !in.Valid(action, time.Now()) || action != "inspect" && in.AuthorizationID != f.authority
	if action == "review" {
		if f.onReview != nil {
			f.onReview()
		}
		if f.mode == "down" {
			return directorymail.TransferPeerResult{}, errAddressTransfer
		}
		v := *in.Review
		f.review = &v
		if f.mode == "lost-response" {
			return directorymail.TransferPeerResult{}, errAddressTransfer
		}
	}
	p, sha := f.preparation, ""
	if f.review != nil {
		sha = store.TransferReviewDigest(*f.review)
	}
	if action == "review" && f.mode == "wrong-digest" {
		sha = strings.Repeat("0", 64)
	}
	return directorymail.TransferPeerResult{Preparation: &p, Review: f.review, ReviewSHA256: sha, Authority: &directorymail.TransferPeerAuthority{ID: f.authority}}, nil
}

type transferReviewFixture struct {
	h       *addressTransferHandler
	data    *transferReviewStore
	dir     *setupHTTPDirectory
	records *transferReviewDirectory
	peer    *transferReviewPeer
	trace   []string
}

func newTransferReviewFixture(t *testing.T) *transferReviewFixture {
	t.Helper()
	h, data, dir, identity, _ := transferCallbackFixture(t)
	f := &transferReviewFixture{h: h, dir: dir}
	f.data = &transferReviewStore{transferCallbackStore: data, trace: &f.trace}
	p := directorymail.TransferPreparation{Schema: directorymail.TransferPreparationSchema, ID: transferReviewID(1), Version: 3, ActorGUID: transferTestUUID, Address: "old@example.test", ToOwner: transferReviewID(2), ToMailbox: transferReviewID(3), ToCreationOperation: transferReviewID(4), ToMailboxVersion: transferReviewID(5), PortalConfigVersion: strings.Repeat("f", 64), Username: "new", DisplayName: "New", Stage: "prepared", CreatedAt: time.Now().UTC()}
	f.peer = &transferReviewPeer{trace: &f.trace, preparation: p, authority: transferReviewID(6)}
	f.records = &transferReviewDirectory{transferCallbackDirectory: identity, fact: directorymail.TransferClaimFact{Address: p.Address, Owner: transferReviewID(7), PersonGUID: transferReviewID(8), Mailbox: directorymail.MailboxFact{ID: transferReviewID(9), Version: transferReviewID(10), DefaultAddress: "keep@example.test"}, ClaimVersion: transferReviewID(11), ClaimKind: "alias", ClaimState: "active", ManagementVersion: transferReviewID(12), DefaultClaimVersion: transferReviewID(13)}}
	h.data, h.directory, h.peer = f.data, f.records, f.peer
	return f
}
func (f *transferReviewFixture) post(operation string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.h.review(w, receivingControllerRequest(f.h, map[string]any{"operation_id": operation, "preparation_id": f.peer.preparation.ID, "from_owner": f.records.fact.Owner, "address": f.peer.preparation.Address, "replacement_default": ""}))
	return w
}
func (f *transferReviewFixture) confirm() *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	f.h.confirm(w, receivingControllerRequest(f.h, map[string]any{"operation_id": f.data.view.ID, "version": 1, "confirmed": true, "receiving_configuration_version": f.h.configVersion}))
	return w
}
func (f *transferReviewFixture) count(action string) int {
	n := 0
	for _, v := range f.trace {
		if v == action {
			n++
		}
	}
	return n
}

func TestAddressTransferReviewStoresThenBindsAndRetries(t *testing.T) {
	for _, mode := range []string{"", "down", "lost-response", "wrong-digest"} {
		t.Run("first-"+mode, func(t *testing.T) {
			f := newTransferReviewFixture(t)
			f.peer.mode = mode
			w := f.post(transferReviewID(20))
			if !reflect.DeepEqual(f.trace, []string{"inspect", "store", "review"}) || f.peer.invalid {
				t.Fatal("review order or peer request changed", f.trace)
			}
			if mode == "" {
				if w.Code != 200 {
					t.Fatal("published review rejected", w.Code, w.Body.String())
				}
			} else if w.Code != 409 || !strings.Contains(w.Body.String(), "transfer-portal-review-required") {
				t.Fatal("unconfirmed binding reported success", w.Code, w.Body.String())
			}
			if mode == "down" {
				w = f.confirm()
				if w.Code != 409 || !strings.Contains(w.Body.String(), "transfer-portal-review-required") || f.count("authorize") != 0 || f.data.confirmations != 0 {
					t.Fatal("unbound confirmation reached authorization", w.Code, f.trace)
				}
			}
			saved := f.data.view.Review
			f.peer.mode = ""
			if w = f.post(transferReviewID(20)); w.Code != 200 || f.peer.review == nil || !reflect.DeepEqual(*f.peer.review, saved) || f.peer.invalid {
				t.Fatal("same operation could not finish binding", w.Code, w.Body.String())
			}
			if w = f.confirm(); w.Code != 200 || f.count("authorize") != 1 || f.data.confirmations != 1 {
				t.Fatal("bound review could not proceed", w.Code, w.Body.String())
			}
		})
	}
}

func TestAddressTransferReviewConflictsDoNotOverwrite(t *testing.T) {
	for _, mode := range []string{"other-operation", "changed-directory", "changed-unbound"} {
		t.Run(mode, func(t *testing.T) {
			f := newTransferReviewFixture(t)
			if mode == "changed-unbound" {
				f.peer.mode = "down"
			}
			f.post(transferReviewID(20))
			f.peer.mode = ""
			saved, stores, reviews := f.data.view, f.count("store"), f.count("review")
			operation := transferReviewID(20)
			if mode == "other-operation" {
				operation = transferReviewID(21)
			} else {
				f.records.fact.ManagementVersion = transferReviewID(30)
			}
			w := f.post(operation)
			var body map[string]string
			_ = json.Unmarshal(w.Body.Bytes(), &body)
			if w.Code != 409 || body["error"] != "transfer-changed" || f.count("review") != reviews || !reflect.DeepEqual(f.data.view, saved) {
				t.Fatal("changed review overwrote saved state", w.Code, body, f.trace)
			}
			if mode != "changed-unbound" && f.count("store") != stores {
				t.Fatal("conflicting bound review created another operation")
			}
			if mode == "other-operation" {
				other := *f.peer.review
				other.RemainingDefault = "different@example.test"
				f.peer.review = &other
				if w = f.confirm(); w.Code != 409 || f.count("authorize") != 0 {
					t.Fatal("different Portal review reached authorization")
				}
			}
		})
	}
}

func TestAddressTransferReviewRechecksMailAuthority(t *testing.T) {
	f := newTransferReviewFixture(t)
	f.dir.httpDirectory.afterRead = func() {
		if f.count("store") > 0 {
			f.dir.admin = false
		}
	}
	if w := f.post(transferReviewID(20)); w.Code == 200 || f.count("store") != 1 || f.count("review") != 0 {
		t.Fatal("revoked Mail authority published review", w.Code, f.trace)
	}
	f = newTransferReviewFixture(t)
	f.peer.onReview = func() { f.dir.admin = false }
	if w := f.post(transferReviewID(20)); w.Code == 200 || f.count("review") != 1 {
		t.Fatal("authority revoked during binding still returned review", w.Code, f.trace)
	}
}
