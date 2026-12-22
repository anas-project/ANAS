//go:build !linux

package fileaccess

import (
	"context"
	"fmt"

	access "github.com/anas-project/ANAS/internal/fileaccess"
)

func newDirectoryPreparer(PreparationConfig) (*DirectoryPreparer, error) {
	return nil, fmt.Errorf("%w: directory preparation requires Linux", access.ErrUnsupported)
}

func (*DirectoryPreparer) prepare(context.Context, Candidate, string, bool) (DirectoryObservation, error) {
	return DirectoryObservation{}, fmt.Errorf("%w: directory preparation requires Linux", access.ErrUnsupported)
}

func (*DirectoryPreparer) ReconcileHome(context.Context, Candidate) error {
	return access.ErrUnsupported
}
