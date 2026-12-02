//go:build !linux

package fileaccess

import "context"

func VerifyProcess(context.Context, int, []RuntimeBinding) error { return ErrUnsupported }
