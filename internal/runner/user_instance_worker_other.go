//go:build !linux

package runner

import "context"

const RegistryWorkerFlag = "--user-instance-registry"

func RunRegistryWorker(string) error { return errInstanceRegistry }

func registryAccess(_ context.Context, workspace, module string, change registryChange) ([]byte, error) {
	return registryLocal(workspace, module, change)
}
