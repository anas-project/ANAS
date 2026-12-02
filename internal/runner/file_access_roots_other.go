//go:build !linux && !darwin

package runner

import "github.com/anas-project/ANAS/internal/fileaccess"

func prepareFileApplicationRoots([3]string) ([3]fileaccess.ObjectReference, error) {
	return [3]fileaccess.ObjectReference{}, fileaccess.ErrUnsupported
}
