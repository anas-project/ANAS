//go:build !linux

package runner

import "errors"

func publishRegisteredTree(stage, target string) error {
	return errors.ErrUnsupported
}
