// TEST_CASES: MAILMOD-T-115
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// This executes the registered migration order, including the exact real R074
// SQL35, without claiming that a PostgreSQL migration has been executed.
func TestCanaryIntegrationMigrationOrderAndSafeHistory(t *testing.T) {
	t.Run("actual-35-before-36", func(t *testing.T) {
		if len(migrations) < 36 || migrations[34] != outboundDeliverySchema || migrations[35] != setupVerificationCanarySchema {
			t.Fatal("actual migration order differs")
		}
		old := sha256.Sum256([]byte(strings.Join(migrations[:35], "\x00")))
		if hex.EncodeToString(old[:]) != "41db61275fb72c562bfae033d45888e8ef353f25ab1bd5698485adb93658d6d6" {
			t.Fatal("existing SQL1 through35 changed")
		}
		actual35 := sha256.Sum256([]byte(migrations[34]))
		if hex.EncodeToString(actual35[:]) != "f213de52d4b07961edb92cb6210f0f57586d789b37f270077ae0041ed6ab159a" {
			t.Fatal("actual R074 SQL35 missing")
		}
		actual36 := sha256.Sum256([]byte(migrations[35]))
		if hex.EncodeToString(actual36[:]) != "d431bab9bdffabce329eff2788be2eab86bf2265ceb162f77d37a6fcdd6fa76f" {
			t.Fatal("reviewed D SQL36 changed")
		}
	})
	for _, reason := range []string{"native-smtp-accepted", "native-smtp-rejected", "native-smtp-outcome-unknown", "native-smtp-unavailable", "native-tls-unverified", "native-auth-unavailable", "canary-input-invalid", "canary-dispatch-consumed", "canary-result-unconfirmed"} {
		t.Run(reason, func(t *testing.T) {
			if verificationReason(reason) != reason || verificationCanaryReason(reason) != reason {
				t.Fatal("durable safe canary category was lost in the B history projection")
			}
		})
	}
	t.Run("unknown-private-reason", func(t *testing.T) {
		if verificationReason("private-provider-detail") != "observation_unavailable" {
			t.Fatal("private failure reached public history")
		}
	})
}
