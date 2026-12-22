//go:build !linux

package runner

func removePrivateInstance(workspace, module, id string) error { return errInstanceRegistry }
