// TEST_CASES: MAILACCESS-T-022
package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

func TestDeliveryConsentChangesCannotExpandOldEvents(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	all := store.WebhookConfiguration{History: "all", AddressScope: "mailbox", DeliveryMode: "body", Interfaces: []string{"raw_mime", "attachments", "message_content"}}
	address := all
	address.AddressScope = "addresses"
	address.Addresses = []string{"a@example.test"}
	since := all
	cutoff := now.Add(time.Second)
	since.History = "since"
	since.HistorySince = &cutoff
	notice := all
	notice.DeliveryMode = "notification"
	notice.Interfaces = []string{}
	for _, tc := range []struct {
		name         string
		old, current store.WebhookConfiguration
		allowed      bool
		interfaces   []string
	}{
		{"address expansion preserves event original scope", address, all, false, nil},
		{"address narrowing immediately excludes queued content", all, address, false, nil},
		{"history narrowing excludes old content", all, since, false, nil},
		{"history expansion cannot enlarge old event", since, all, false, nil},
		{"new content permissions do not apply to old notification", notice, all, true, []string{}},
		{"removing content permissions takes effect immediately", all, notice, true, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scope := store.DeliveryScope{Subscription: store.WebhookSubscription{Configuration: tc.current}}
			event := store.DeliveryEvent{Consent: tc.old, Message: store.DeliveryMessage{Received: now, Facts: store.MessageFacts{GUID: strings.Repeat("a", 32), AddressFactsKnown: true, Addresses: []string{"b@example.test"}, SourceSHA256: strings.Repeat("b", 64)}}}
			if allowed := deliveryAllowed(scope, event); allowed != tc.allowed {
				t.Fatalf("allowed=%v want %v", allowed, tc.allowed)
			}
			if tc.allowed && !slices.Equal(deliveryInterfaces(scope, event), tc.interfaces) {
				t.Fatal("old event acquired new content permissions")
			}
			// A later new-only selection cannot expose a message in its frozen inventory.
			scope.Subscription.Configuration = all
			scope.Subscription.Configuration.History = "none"
			scope.Boundary, _ = json.Marshal(deliveryBoundary{At: now, ExistingGUIDs: []string{event.Message.Facts.GUID}})
			if deliveryAllowed(scope, event) {
				t.Fatal("new-only narrowing allowed existing source mail")
			}
		})
	}
}
