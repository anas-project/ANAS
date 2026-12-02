//go:build !linux

package dms

import "net"

// Source/protocol tests on other platforms cannot mint a native runtime witness.
func nativeMasterIdentity() (nativeProcessIdentity, error) {
	return nativeProcessIdentity{}, ErrNativeAdmission
}
func nativePeerIdentity(net.Conn, int) (nativeQueuePeer, error) {
	return nativeQueuePeer{}, ErrNativeAdmission
}

func nativeExecutableHash(string) (string, error) { return "", ErrNativeAdmission }
func nativeMasterListeners(nativeProcessIdentity) ([]nativeListenerIdentity, error) {
	return nil, ErrNativeAdmission
}

func nativeProtectedFile(string, int64) ([]byte, nativeFileIdentity, error) {
	return nil, nativeFileIdentity{}, ErrNativeAdmission
}
func nativeBootFence() (uint64, error) { return 0, ErrNativeAdmission }
func nativePostfixStopped() error      { return ErrNativeAdmission }
func nativeWorkersMatch(nativeProcessIdentity, nativeHookSeal, map[string]string, string, string) error {
	return ErrNativeAdmission
}
