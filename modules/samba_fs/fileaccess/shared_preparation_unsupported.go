//go:build !linux

package fileaccess

import (
	"context"
	access "github.com/anas-project/ANAS/internal/fileaccess"
)

func (*DirectoryPreparer) EnsureShared(context.Context, Candidate, SharedPolicy, string) (DirectoryObservation, error) {
	return DirectoryObservation{}, access.ErrUnsupported
}
func (*DirectoryPreparer) InspectShared(context.Context, Candidate, SharedPolicy, string) (DirectoryObservation, error) {
	return DirectoryObservation{}, access.ErrUnsupported
}
