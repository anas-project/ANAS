//go:build !linux

package fileaccess

import "errors"

var ErrHomeUnknown = errors.New("Home has no ownership record")

func ReadHomeClaim(string, string) (HomeClaim, error) {
	return HomeClaim{}, errors.New("Home lookup requires Linux")
}
