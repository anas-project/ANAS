//go:build !linux

package fileaccess

import "context"

func PrepareApplication(context.Context, ApplicationPlan) error { return ErrUnsupported }
func AllowSocketController(string, uint32) error                { return ErrUnsupported }
