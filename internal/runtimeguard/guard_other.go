//go:build !linux

package runtimeguard

import (
	"context"
	"net"
)

func verifyServer(*net.UnixConn, int, uint32) error               { return ErrGuard }
func Run(context.Context, string, string, string, []string) error { return ErrGuard }

func RunWithObserver(context.Context, string, string, string, []string, uint32, ...string) error {
	return ErrGuard
}

func socketAddress(string) (string, func(), error) { return "", nil, ErrGuard }

func verifyStatusServer(*net.UnixConn, uint32) error { return ErrGuard }
