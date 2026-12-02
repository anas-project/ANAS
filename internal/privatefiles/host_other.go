//go:build !linux

package privatefiles

import (
	"context"
	"os"
)

func OpenHostVolume(string, string, Grant, uint32) (*os.File, VolumePolicy, error) {
	return nil, VolumePolicy{}, ErrUnavailable
}

func RecordHostVolumeLimit(context.Context, string, string, Grant, uint32, int64) error {
	return ErrUnavailable
}

func PrepareHostVolume(context.Context, string, string, Grant, uint32, int64, func() error) error {
	return ErrUnavailable
}
