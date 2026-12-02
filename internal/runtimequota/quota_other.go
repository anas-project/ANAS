//go:build !linux

package runtimequota

import "os"

func openVolume(directory *os.File) (volume, error) {
	if directory == nil {
		return nil, ErrUnavailable
	}
	info, err := directory.Stat()
	if err != nil || !info.IsDir() {
		return nil, ErrUnavailable
	}
	return nil, ErrUnsupported
}
func AvailableBytes(*os.File) (uint64, error) { return 0, ErrUnavailable }

func CheckBackend(*os.File) error                 { return ErrUnsupported }
func CreateSubvolume(*os.File, string) error      { return ErrUnsupported }
func IsBtrfs(*os.File) (bool, error)              { return false, nil }
func CreatePlainSubvolume(*os.File, string) error { return ErrUnsupported }

type QuotaState struct {
	Btrfs        bool `json:"btrfs"`
	Enabled      bool `json:"enabled"`
	Rescanning   bool `json:"rescanning"`
	Inconsistent bool `json:"inconsistent"`
}

func QuotaStatus(*os.File) (QuotaState, error) { return QuotaState{}, nil }
func SetQuota(*os.File, bool) error            { return ErrUnsupported }
