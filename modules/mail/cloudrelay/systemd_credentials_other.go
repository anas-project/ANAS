//go:build !linux

package cloudrelay

import "os"

func openSystemdCredentialDir(string) (*os.File, error) {
	return nil, ErrRuntimeConfiguration
}

func loadSystemdRuntimeConfig(*os.File) (RuntimeConfig, error) {
	return RuntimeConfig{}, ErrRuntimeConfiguration
}
