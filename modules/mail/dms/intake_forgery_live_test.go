// TEST_CASES: MAILMOD-T-007
package dms

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Regression for the historical counterexample: a mailbox trace alone cannot
// establish final processing. The disposable experiment has already delivered
// a changed synthetic message through its deliberately token-only listener.
func TestNativeStoredTraceForgeryObservation(t *testing.T) {
	if os.Getenv("MAIL_DMS_FORGERY_OBSERVE") != "1" || os.Getenv("MAIL_DMS_NATIVE_CONFIG") != "/input/native.json" {
		t.Skip("explicit isolated DMS forgery fixture required")
	}
	label := os.Getenv("MAIL_DMS_FORGERY_LABEL")
	if !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(label) {
		t.Fatal("invalid synthetic message identifier")
	}
	m := IntakeMetadata{SourceID: "11111111-1111-4111-8111-111111111111", MessageID: label, MailboxID: "22222222-2222-4222-8222-222222222222"}
	user := "mbx_" + strings.Repeat("a", 32) + "@" + ProtocolRealm
	if !nativeIntakeProtected(t.Context()) {
		t.Fatal("native protections unavailable")
	}
	if state, _ := nativeIntakeObserve(t.Context(), intakeRecord{Metadata: m, State: "queued"}, user); state == "stored" || state == "processed" {
		t.Fatal("forged mailbox trace was accepted as a final result", state)
	}
	t.Log("PASS: mailbox trace alone cannot establish a final result")
}
