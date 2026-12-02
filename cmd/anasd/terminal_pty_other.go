//go:build !linux

package main

import (
	"errors"
	"os"
	"syscall"
)

func openPTY() (master, slave *os.File, err error) {
	return nil, nil, errors.New("terminal commands are only run on Linux")
}

func setWindowSize(*os.File, uint16, uint16) error { return nil }

func terminalSysProcAttr(bool) *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
