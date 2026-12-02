//go:build !linux

package hostaction

import "context"

type localSetupBackend struct{}

func (localSetupBackend) Check(context.Context, SetupPolicy, SetupCheckParameters) (SetupCheckResult, error) {
	return SetupCheckResult{}, ErrUnavailable
}

func (localSetupBackend) PlanPackages(context.Context, SetupPolicy, SetupPackagesRequest) (SetupPackagesPlan, error) {
	return SetupPackagesPlan{}, ErrUnavailable
}

func (localSetupBackend) InstallPackages(context.Context, SetupPolicy, SetupPackagesRequest, SetupBinding, setupLog) (SetupPackagesResult, error) {
	return SetupPackagesResult{}, ErrUnavailable
}

func (localSetupBackend) PlanWorkspace(context.Context, SetupPolicy, SetupWorkspaceRequest) (SetupWorkspacePlan, error) {
	return SetupWorkspacePlan{}, ErrUnavailable
}

func (localSetupBackend) CreateWorkspace(context.Context, SetupPolicy, SetupWorkspaceRequest, SetupBinding, setupLog) (SetupWorkspaceResult, error) {
	return SetupWorkspaceResult{}, ErrUnavailable
}

type nullSetupLog struct{ phase func(string) error }

func (nullSetupLog) Write(p []byte) (int, error) { return len(p), nil }
func (l nullSetupLog) Phase(name string) error   { return l.phase(name) }
func (nullSetupLog) Close() error                { return nil }

func openSetupLog(_ string, phase func(string) error) nullSetupLog { return nullSetupLog{phase: phase} }
