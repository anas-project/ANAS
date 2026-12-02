//go:build !linux

package hostaction

import "context"

func executeLocalUserdataLimit(context.Context, string, UserdataLimitParameters) (UserdataLimitResult, error) {
	return UserdataLimitResult{}, ErrUnavailable
}
