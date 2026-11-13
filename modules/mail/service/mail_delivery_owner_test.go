// TEST_CASES: MAILACCESS-T-025 MAILACCESS-T-029 MAILACCESS-T-033
package main

import (
	"context"
	"testing"

	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type ownerChangeStore struct {
	projectionStore
	previous             store.Projection
	withheld             bool
	readinessInvalidated bool
	staged               bool
	failed               string
}

func (s *ownerChangeStore) MailboxProjection(context.Context, string) (store.Projection, error) {
	return s.previous, nil
}
func (s *ownerChangeStore) WithholdMailbox(context.Context, string) error {
	s.withheld = true
	return nil
}
func (s *ownerChangeStore) ProjectionFailed(_ context.Context, _, _, reason string) error {
	s.failed = reason
	return nil
}
func (s *ownerChangeStore) StageMailbox(context.Context, identity.MailboxResource, string) (store.Projection, error) {
	s.staged = true
	return store.Projection{}, store.ErrProjectionConflict
}

func TestMailboxOwnerChangeWithdrawsBeforeStaging(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	old := identity.MailboxResource{ID: id, OwnerAnchor: "22222222-2222-4222-8222-222222222222", Kind: "additional", DefaultAddress: "extra@example.test", State: "active", Version: id, OperationID: id, OperationState: "complete", Addresses: []identity.AddressResource{{Address: "extra@example.test", Kind: "additional", State: "active", Version: id, OperationID: id, OperationState: "complete"}}}
	current := old
	current.OwnerAnchor = "33333333-3333-4333-8333-333333333333"
	data := &ownerChangeStore{previous: store.Projection{Mailbox: store.Mailbox{ID: old.ID, OwnerAnchor: old.OwnerAnchor}, Resource: old, Revision: id, Applied: true}}
	c := mailCoordinator{store: data, directory: &syncDirectory{resource: current}, dms: &syncDMS{}}
	err := c.reconcileMailbox(t.Context(), identity.MailboxReference{ID: id, OwnerAnchor: current.OwnerAnchor})
	if err == nil || err.Error() != "directory-owner-changed" || !data.withheld || data.failed != "directory-owner-changed" || data.staged {
		t.Fatalf("ownership change left old grants active or tried to reassign storage: error=%v withheld=%v failed=%s staged=%v", err, data.withheld, data.failed, data.staged)
	}
}

func (s *ownerChangeStore) InvalidateMailboxProjection(context.Context, string) error {
	s.readinessInvalidated = true
	return nil
}

func TestDMSReadbackLossWithdrawsReadinessWithoutRevokingConsent(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	resource := identity.MailboxResource{ID: id, OwnerAnchor: "22222222-2222-4222-8222-222222222222", Kind: "additional", DefaultAddress: "extra@example.test", State: "active", Version: id, OperationID: id, OperationState: "complete", Addresses: []identity.AddressResource{{Address: "extra@example.test", Kind: "additional", State: "active", Version: id, OperationID: id, OperationState: "complete"}}}
	fingerprint, _, err := store.ProjectionFingerprint(resource)
	if err != nil {
		t.Fatal(err)
	}
	data := &ownerChangeStore{previous: store.Projection{Mailbox: store.Mailbox{ID: id, OwnerAnchor: resource.OwnerAnchor, State: "active"}, Resource: resource, Fingerprint: fingerprint, Revision: id, Applied: true}}
	coordinator := mailCoordinator{store: data, directory: &syncDirectory{resource: resource}, dms: &syncDMS{down: true}}
	_ = coordinator.reconcileMailbox(t.Context(), identity.MailboxReference{ID: id, OwnerAnchor: resource.OwnerAnchor})
	if data.withheld || !data.readinessInvalidated || !data.staged {
		t.Fatalf("transient DMS readback used permanent withdrawal: withheld=%v readiness_invalidated=%v staged=%v", data.withheld, data.readinessInvalidated, data.staged)
	}
}
