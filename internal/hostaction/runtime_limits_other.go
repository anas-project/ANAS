//go:build !linux

package hostaction

import "context"

func executeLocalRuntimeLimits(context.Context, string, RuntimeLimitsParameters) (RuntimeLimitsResult, error) {
	return RuntimeLimitsResult{}, ErrUnavailable
}

func authorizeRuntimeWorkspace(string, uint32) error { return ErrUnavailable }
