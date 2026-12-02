// TEST_CASES: MAILMOD-T-116
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type receivingConfigurationStore struct {
	*transferCallbackStore
	confirmed     string
	confirmations int
}

func (f *receivingConfigurationStore) ConfirmAddressTransfer(_ context.Context, _ store.SetupVerificationAuthority, _ string, version int64, _ directorymail.TransferPeerAuthority, current ...string) (store.AddressTransferView, error) {
	if version != f.material.View.Version || len(current) != 1 {
		return store.AddressTransferView{}, store.ErrTransferChanged
	}
	f.confirmed = current[0]
	f.confirmations++
	f.material.ReceivingConfigVersion = current[0]
	f.material.View.Version++
	return f.material.View, nil
}

type receivingConfigurationPeer struct{ data *receivingConfigurationStore }

func (p receivingConfigurationPeer) Call(_ context.Context, action string, in directorymail.TransferPeerRequest) (directorymail.TransferPeerResult, error) {
	m := p.data.material
	prep := m.View.Review.Preparation
	return directorymail.TransferPeerResult{Preparation: &prep, Review: &m.View.Review, ReviewSHA256: m.ReviewSHA, Authority: &directorymail.TransferPeerAuthority{ID: transferTestUUID, ActorGUID: m.View.Review.ActorGUID, PreparationID: prep.ID, PortalConfigVersion: prep.PortalConfigVersion, CheckedAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Minute)}}, nil
}
func receivingControllerRequest(h *addressTransferHandler, data map[string]any) *http.Request {
	raw, _ := json.Marshal(data)
	r := httptest.NewRequest("POST", "https://mail.example.test/api/address-transfers/confirm", strings.NewReader(string(raw)))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", h.login.origin.String())
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session-secret"})
	return r
}
func TestAddressTransferReceivingConfigurationMigration(t *testing.T) {
	h, old, _, _, _ := transferCallbackFixture(t)
	data := &receivingConfigurationStore{transferCallbackStore: old}
	h.data = data
	h.peer = receivingConfigurationPeer{data}
	h.baseConfigVersion = h.configVersion
	h.configVersion = strings.Repeat("e", 64)
	h.login.nativeInbound = &dms.NativeInboundConfig{Generation: transferTestUUID, Domains: []string{"example.test"}, SMTPDServices: []string{"smtp/inet"}}
	data.material.View.Review.Preparation = directorymail.TransferPreparation{ID: transferTestUUID, ToOwner: transferTestUUID, ToMailbox: transferTestUUID, PortalConfigVersion: strings.Repeat("f", 64)}
	originalReview, originalSHA := data.material.View.Review, data.material.ReviewSHA
	input := map[string]any{"operation_id": transferTestUUID, "version": data.material.View.Version, "action": "create"}
	if _, _, _, _, ok := h.input(httptest.NewRecorder(), receivingControllerRequest(h, input), false); ok {
		t.Fatal("legacy review alone granted after configuration change")
	}
	input["action"] = "recover"
	if _, _, _, _, ok := h.input(httptest.NewRecorder(), receivingControllerRequest(h, input), false); !ok {
		t.Fatal("same-base original readback became unreachable")
	}
	confirm := map[string]any{"operation_id": transferTestUUID, "version": data.material.View.Version, "confirmed": true, "receiving_configuration_version": h.baseConfigVersion}
	denied := httptest.NewRecorder()
	h.confirm(denied, receivingControllerRequest(h, confirm))
	if denied.Code != http.StatusPreconditionFailed || data.confirmations != 0 {
		t.Fatal("unprotected confirmation version accepted", denied.Code)
	}
	confirm["receiving_configuration_version"] = h.configVersion
	allowed := httptest.NewRecorder()
	h.confirm(allowed, receivingControllerRequest(h, confirm))
	if allowed.Code != 200 || data.confirmations != 1 || data.confirmed != h.configVersion || !h.configurationCurrent(data.material) {
		t.Fatal("existing explicit dual confirmation cannot migrate same operation", allowed.Code)
	}
	if data.material.View.Review != originalReview || data.material.ReviewSHA != originalSHA {
		t.Fatal("immutable original Portal/Mail review changed")
	}
	h.configVersion = strings.Repeat("a", 64)
	if h.configurationCurrent(data.material) || !h.configurationCompatible(data.material) {
		t.Fatal("new receiving generation retained old confirmation or lost original recovery")
	}
}
