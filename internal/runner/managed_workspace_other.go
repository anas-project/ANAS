//go:build !linux

package runner

import (
	"context"
	"os"
	"syscall"
)

func (a *app) readFileAccessRuntimeState(path string, limit int64) ([]byte, error) {
	return readFileAccessPrivateFile(path, limit)
}
func (a *app) fileControllerUID() (uint32, error) { return uint32(os.Geteuid()), nil }
func acquireManagedRuntimeLock(ctx context.Context, workspace string) (func(), func() error, error) {
	unlock, err := acquireRuntimeLockModeContext(ctx, stateDir(workspace), syscall.LOCK_EX)
	return unlock, func() error { return nil }, err
}
