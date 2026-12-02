//go:build !linux

package fileaccess

import "errors"

func EnsureShareVolume(string, string) error {
	return errors.New("shared directory preparation requires Linux")
}
