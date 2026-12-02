// TEST_CASES: MAILMOD-T-106
package cloudrelay

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
)

func retirementRequest(t *testing.T, store *OriginalStore, message ingress.SourceMessage, raw, authorized bool) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := NewSourceHandler(store, strings.Repeat("a", 64), strings.Repeat("b", 64), nil)
	if err != nil {
		t.Fatal(err)
	}
	path := "/v1/messages/" + message.Metadata.MessageID
	if raw {
		path += "/raw"
	}
	request := httptest.NewRequest(http.MethodGet, "https://source.example"+path+"?target="+message.Metadata.MailboxID, nil)
	token := strings.Repeat("a", 64)
	if !authorized {
		token = strings.Repeat("b", 64)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertRetirementResponse(t *testing.T, response *httptest.ResponseRecorder, message ingress.SourceMessage, reason string, at *time.Time) {
	t.Helper()
	var observed map[string]any
	var occurred any
	if at != nil {
		occurred = at.UTC().Format(time.RFC3339Nano)
	}
	want := map[string]any{"schema": "anas.mail-source-error/v1", "source_id": routeSource, "generation": routeGeneration,
		"message_id": message.Metadata.MessageID, "mailbox_id": message.Metadata.MailboxID,
		"error": "copy-expired", "reason": reason, "occurred_at": occurred}
	if response.Code != http.StatusGone || response.Header().Get("Content-Type") != "application/json" ||
		json.Unmarshal(response.Body.Bytes(), &observed) != nil || !reflect.DeepEqual(observed, want) {
		t.Fatal("retirement response must have exactly the authenticated eight bound fields")
	}
}

func TestSourceRetirementReasonSurvivesRestartAndBindsTarget(t *testing.T) {
	for _, pressure := range []bool{false, true} {
		name := "retention"
		if pressure {
			name = "pressure"
		}
		t.Run(name, func(t *testing.T) {
			_, store, dir := originalFixture(t, routeMax+10000)
			reservation, err := store.Store(routeOp2, "", []string{"alice@example.test"}, []byte("original"))
			if err != nil {
				t.Fatal(err)
			}
			message := ackReservation(t, store, reservation, 0)
			at := time.Now().UTC().Add(8 * 24 * time.Hour)
			reason := "retention-window-elapsed"
			if pressure {
				at = time.Now().UTC().Add(time.Minute)
				reason = "capacity-pressure"
			}
			var removed bool
			err = store.sourceLocked(func(root, raw int, disk routeDisk) (routeDisk, error) {
				var e error
				disk, removed, e = store.maintainLocked(root, raw, disk, at, pressure)
				return disk, e
			})
			if err != nil || !removed {
				t.Fatalf("cleanup decision: removed=%v err=%v", removed, err)
			}
			for _, raw := range []bool{false, true} {
				assertRetirementResponse(t, retirementRequest(t, store, message, raw, true), message, reason, &at)
				if response := retirementRequest(t, store, message, raw, false); response.Code != http.StatusUnauthorized || bytes.Contains(response.Body.Bytes(), []byte("occurred_at")) {
					t.Fatal("unauthorized reader observed a private retirement decision")
				}
				other := message
				other.Metadata.MailboxID = routeOp3
				if response := retirementRequest(t, store, other, raw, true); response.Code != http.StatusNotFound || bytes.Contains(response.Body.Bytes(), []byte("occurred_at")) {
					t.Fatal("retired receipt was exposed to a different immutable target")
				}
			}
			path := filepath.Join(dir, "originals", "retired-"+reservation.ID)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			ledger, err := OpenRouteLedger(dir, routeSource, routeGeneration, []string{"example.test"})
			if err != nil {
				t.Fatal(err)
			}
			reopened, err := OpenOriginalStore(ledger, routeMax+10000, 7)
			if err != nil {
				t.Fatal(err)
			}
			assertRetirementResponse(t, retirementRequest(t, reopened, message, true, true), message, reason, &at)
			var ack sourceAck
			ack.SourceID, ack.Generation = routeSource, routeGeneration
			ack.Receipt.ID, ack.Receipt.MailboxID = message.Metadata.Key(), message.Metadata.MailboxID
			ack.Receipt.SHA256, ack.Receipt.State = message.Metadata.SHA256, "stored"
			if delivery, e := reopened.sourceAck(message.Metadata.MessageID, message.Metadata.MailboxID, ack); e != nil || delivery.ReceiptID != ack.Receipt.ID || delivery.SHA256 != ack.Receipt.SHA256 {
				t.Fatal("new reason changed the original idempotent retained ACK")
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("read/restart/ACK changed the persisted retirement decision")
			}
		})
	}
}

func TestSourceRetirementRecoveryDoesNotReclassifyLegacyOrPressure(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		name := "persisted-pressure"
		if legacy {
			name = "legacy-unknown"
		}
		t.Run(name, func(t *testing.T) {
			ledger, store, dir := originalFixture(t, routeMax+10000)
			reservation, err := store.Store(routeOp2, "", []string{"alice@example.test"}, []byte("original"))
			if err != nil {
				t.Fatal(err)
			}
			message := ackReservation(t, store, reservation, 0)
			firstDecision := time.Now().UTC().Add(time.Minute)
			err = store.sourceLocked(func(root, _ int, disk routeDisk) (routeDisk, error) {
				disk.Reservations[0].State = "purging"
				if !legacy {
					disk.Reservations[0].Retirement = &retirementDecision{Reason: "capacity-pressure", OccurredAt: firstDecision}
				}
				return disk, ledger.write(root, disk)
			})
			if err != nil {
				t.Fatal(err)
			}
			reason := "capacity-pressure"
			at := &firstDecision
			if legacy {
				reason, at = "unknown", nil
			}
			// The exact purging target is already unavailable, before raw unlink.
			assertRetirementResponse(t, retirementRequest(t, store, message, false, true), message, reason, at)
			before, err := os.ReadFile(filepath.Join(dir, "routes.json"))
			if err != nil {
				t.Fatal(err)
			}
			reopenedLedger, err := OpenRouteLedger(dir, routeSource, routeGeneration, []string{"example.test"})
			if err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(filepath.Join(dir, "routes.json"))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("opening a canonical old intent rewrote history")
			}
			reopened, err := OpenOriginalStore(reopenedLedger, routeMax+10000, 7)
			if err != nil {
				t.Fatal(err)
			}
			// Later retention eligibility must not replace the first pressure reason,
			// nor invent a decision for an intent written by the old implementation.
			if removed, err := reopened.Maintain(time.Now().Add(9 * 24 * time.Hour)); err != nil || !removed {
				t.Fatalf("recovery: removed=%v err=%v", removed, err)
			}
			assertRetirementResponse(t, retirementRequest(t, reopened, message, true, true), message, reason, at)
			if _, err := os.Stat(filepath.Join(dir, "originals", "raw-"+reservation.ID)); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("recovery failed to finish the original purge")
			}
			if legacy {
				body, err := os.ReadFile(filepath.Join(dir, "originals", "retired-"+reservation.ID))
				if err != nil || bytes.Contains(body, []byte(`"retirement"`)) {
					t.Fatal("legacy unknown decision was synthesized")
				}
			}
		})
	}
}

func TestSourceRetirementRejectsInvalidIntentAndProtectsUnconfirmed(t *testing.T) {
	for _, kind := range []string{"ready-decision", "unconfirmed", "unknown-reason", "zero-time", "before-ack"} {
		t.Run(kind, func(t *testing.T) {
			ledger, store, dir := originalFixture(t, routeMax+10000)
			reservation, err := store.Store(routeOp2, "", []string{"alice@example.test"}, []byte("original"))
			if err != nil {
				t.Fatal(err)
			}
			if kind != "unconfirmed" {
				ackReservation(t, store, reservation, 0)
			}
			original, err := os.ReadFile(filepath.Join(dir, "routes.json"))
			if err != nil {
				t.Fatal(err)
			}
			err = store.sourceLocked(func(root, _ int, disk routeDisk) (routeDisk, error) {
				e := &disk.Reservations[0]
				e.State = "purging"
				e.Retirement = &retirementDecision{Reason: "capacity-pressure", OccurredAt: time.Now().Add(time.Minute)}
				switch kind {
				case "ready-decision":
					e.State = "ready"
				case "unknown-reason":
					e.Retirement.Reason = "arbitrary-provider-text"
				case "zero-time":
					e.Retirement.OccurredAt = time.Time{}
				case "before-ack":
					e.Retirement.OccurredAt = e.Recipients[0].Delivery.AcknowledgedAt.Add(-time.Second)
				}
				return disk, ledger.write(root, disk)
			})
			if !errors.Is(err, ErrRouteState) {
				t.Fatalf("invalid retirement intent not rejected: %v", err)
			}
			after, err := os.ReadFile(filepath.Join(dir, "routes.json"))
			if err != nil || !bytes.Equal(original, after) {
				t.Fatal("invalid decision changed the durable ledger")
			}
			body, err := os.ReadFile(filepath.Join(dir, "originals", "raw-"+reservation.ID))
			if err != nil || string(body) != "original" {
				t.Fatal("invalid decision removed an original")
			}
			message := store.entry(reservation, reservation.Recipients[0]).message
			if response := retirementRequest(t, store, message, true, true); response.Code != http.StatusOK {
				t.Fatal("rejected cleanup caused an unproven expired response")
			}
		})
	}
}

func TestSourceRetirementLegacyCanonicalEnvelopeBytes(t *testing.T) {
	_, store, _ := originalFixture(t, routeMax+10000)
	reservation, err := store.Store(routeOp2, "", []string{"alice@example.test"}, []byte("original"))
	if err != nil {
		t.Fatal(err)
	}
	// This is the frozen pre-change field order, including absent optional
	// recipient delivery/notice fields. An omitted decision must retain it.
	legacy := struct {
		ID           string              `json:"id"`
		State        string              `json:"state"`
		EnvelopeFrom string              `json:"envelope_from"`
		SHA256       string              `json:"sha256"`
		Bytes        int64               `json:"bytes"`
		ReceivedAt   time.Time           `json:"received_at"`
		Recipients   []EnvelopeRecipient `json:"recipients"`
	}{reservation.ID, reservation.State, reservation.EnvelopeFrom, reservation.SHA256, reservation.Bytes, reservation.ReceivedAt, reservation.Recipients}
	before, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(reservation)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("nil retirement changed canonical legacy envelope bytes")
	}
}
