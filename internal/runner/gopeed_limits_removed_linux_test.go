//go:build linux

package runner

import (
	"testing"

	"github.com/anas-project/ANAS/internal/consolejobs"
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/jobexecutor"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

// The host speed-limit policy and shared-pool recovery scenarios were removed
// with host speed shaping (GPD-R-059). Their fixtures can no longer be
// selected, so the admission harness never reaches these steps.
func limitsRecoveryFixture() bool { return false }
func limitsPolicyFixture() bool   { return false }

type limitsPolicyCheckpointState struct {
	Sequence int
	Previous string
}

func serviceLimitsRecoveryPrepare(t *testing.T, _ string, _ *int, _ *jobexecutor.HostActionService, _ *consolejobs.Store, _ hostaction.RuntimeLimitsParameters, _ func() (string, error)) {
	t.Fatal("host speed-limit recovery scenario was removed")
}

func exerciseGopeedLimitsRecovery(t *testing.T, _ string, _ *engineRuntime.Client) {
	t.Fatal("host speed-limit recovery scenario was removed")
}

func serviceLimitsPolicyStep(t *testing.T, _ string, _ *app, _ *limitsPolicyCheckpointState, _ *jobexecutor.HostActionService, _ *consolejobs.Store, _ hostaction.RuntimeLimitsParameters, _ *deployment.RuntimeLimits) {
	t.Fatal("host speed-limit policy scenario was removed")
}

func exerciseGopeedLimitsPolicy(t *testing.T, _ string, _ *engineRuntime.Client) {
	t.Fatal("host speed-limit policy scenario was removed")
}
