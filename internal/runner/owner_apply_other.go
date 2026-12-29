//go:build !linux

package runner

import (
	"context"
	"os"
)

const OwnerApplyFlag = "--workspace-owner-apply"

func RunOwnerApply() error { return os.ErrPermission }

func (s *workspaceDeploymentPlanApplication) runAsOwner(context.Context, int, int, ownerApplyInput) (ownerApplyEvent, error) {
	return ownerApplyEvent{}, os.ErrPermission
}
