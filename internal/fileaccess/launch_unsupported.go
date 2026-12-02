//go:build !linux

package fileaccess

import "context"

const RuntimeConfigurationPath = "/run/anas/file-access/runtime-binding.json"

func LoadRuntimeConfiguration() (RuntimeSet, error)  { return RuntimeSet{}, ErrUnsupported }
func LaunchVerified(context.Context, []string) error { return ErrUnsupported }

func ReadRuntimeConfiguration(string) (RuntimeSet, error) { return RuntimeSet{}, ErrUnsupported }
