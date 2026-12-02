//go:build !linux

package fileaccess

import (
	"context"
	"fmt"
)

func VerifySelf(context.Context, []RuntimeBinding) error {
	return fmt.Errorf("%w: runtime file identity inspection requires Linux", ErrUnsupported)
}
