//go:build !linux

package fileaccess

import "os"

func OpenPreparedSource(RuntimeBinding, string) (*os.File, error) { return nil, ErrUnsupported }
func VerifyPreparedDirectory(*os.File, RuntimeBinding) error      { return ErrUnsupported }
