//go:build linux

package dms

import (
	"net"
	"os"
	"syscall"
)

func proofPeer(conn net.Conn, uid int) bool {
	unix, ok := conn.(*net.UnixConn)
	if !ok {
		return false
	}
	raw, err := unix.SyscallConn()
	if err != nil {
		return false
	}
	valid := false
	err = raw.Control(func(fd uintptr) {
		peer, e := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		valid = e == nil && peer.Pid > 0 && int(peer.Uid) == uid
	})
	return err == nil && valid
}

func lockNativeProof(file *os.File) error {
	return syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}
