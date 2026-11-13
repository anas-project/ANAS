//go:build !linux

package dms

import (
	"net"
	"os"
)

// Fixed DMS is Linux. Other platforms can exercise pure message/storage tests
// but cannot enable an unverified peer-identity fallback.
func proofPeer(net.Conn, int) bool   { return false }
func lockNativeProof(*os.File) error { return ErrUnavailable }
