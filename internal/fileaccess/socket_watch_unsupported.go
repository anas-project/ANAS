//go:build !linux

package fileaccess

import "context"

func WatchSocketController(context.Context, string, uint32) (<-chan error, error) {
	return nil, ErrUnsupported
}
