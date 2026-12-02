//go:build linux

package hostaction

import (
	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/runtimeguard"
)

// Administrative requests bind the complete policy. A live fence binds only
// this instance, so another user's change cannot invalidate an otherwise
// unchanged running instance.
func runtimeFenceMatches(limits *deployment.RuntimeLimits, instance, generation string, status runtimeguard.Status) bool {
	digest, err := limits.InstanceDigest(instance)
	return err == nil && generation != "" && status.Generation == generation && status.LimitsDigest == digest && status.Running && status.Released && status.SpaceOK
}
