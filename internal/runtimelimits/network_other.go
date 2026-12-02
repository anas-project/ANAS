//go:build !linux

package runtimelimits

import "context"

func ApplyNetwork(context.Context, Network, func(context.Context) error) error { return ErrUnavailable }
func VerifyNetwork(context.Context, Network) error                             { return ErrUnavailable }

func CheckNetworkTools(context.Context) error { return ErrUnavailable }

func HostVeth(int, string) (string, error) { return "", ErrUnavailable }
func AttachNetwork(context.Context, Network, func(context.Context) error) error {
	return ErrUnavailable
}
