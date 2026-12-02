//go:build !unix

package dms

import "os"

func openOutboundObservationLog(string) (*os.File, string, int64, error) {
	return nil, "", 0, ErrUnavailable
}

func verifyOutboundObservationLog(*os.File, string, string, int64) error {
	return ErrUnavailable
}
