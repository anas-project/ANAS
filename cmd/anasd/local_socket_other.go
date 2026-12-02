//go:build !linux

package main

import (
	"errors"
	"net"
)

// The terminal socket is Linux-only; elsewhere no peer is ever allowed.
func socketPeerUID(net.Conn) (uint32, error) {
	return 0, errors.New("socket peer credentials are only read on Linux")
}
