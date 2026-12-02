//go:build !linux

package fileaccess

import (
	"context"
	"errors"
)

func RebindRestored(context.Context, string, string) (int, error) {
	return 0, errors.New("ownership rebind requires Linux")
}
