// Package runtimequota implements Btrfs-first download-directory quotas. A
// caller must authorize the directory through the frozen platform grant and
// stop its writers before changing limits. Other filesystems support explicit
// unlimited (zero); positive hard quotas fail rather than becoming warnings.
package runtimequota

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
)

var (
	ErrUnavailable  = errors.New("directory quota observation unavailable")
	ErrUnsupported  = errors.New("directory hard quota unsupported or not enabled")
	ErrSubvolume    = errors.New("directory quota requires an authorized private Btrfs subvolume")
	ErrInconsistent = errors.New("Btrfs quota accounting is inconsistent or rescanning")
	ErrLimit        = errors.New("quota limit is below referenced usage or invalid")
)

type Usage struct {
	Backend         string `json:"backend"`
	SubvolumeID     uint64 `json:"subvolume_id"`
	ReferencedBytes uint64 `json:"referenced_bytes"`
	ExclusiveBytes  uint64 `json:"exclusive_bytes"`
	LimitBytes      uint64 `json:"limit_bytes"`
	HasLimit        bool   `json:"has_limit"`
	UsageKnown      bool   `json:"usage_known"`
	Enforced        bool   `json:"enforced"`
}

// item reads quota-tree records; sync commits before lower-limit checks and
// after mutation. set changes ONLY max_rfer for this descriptor's own 0/id.
// There is no quota-on/off, rescan, arbitrary qgroup id, mount or mkfs method.
type volume interface {
	id() uint64
	item(uint32, uint64) ([]byte, error)
	sync() error
	set(uint64) error
}

const (
	statusKey = 240
	infoKey   = 242
	limitKey  = 244
)

// The qgroup status item is 32 bytes; kernels since 6.7 append enable_gen and
// write 40 bytes. The fields read here sit in the common prefix.
func statusItemSize(n int) bool { return n == 32 || n == 40 }

func inspect(v volume) (Usage, error) {
	status, err := v.item(statusKey, 0)
	if errors.Is(err, ErrUnsupported) || err == nil && status == nil {
		return Usage{Backend: "none", SubvolumeID: v.id()}, nil
	}
	if err != nil || !statusItemSize(len(status)) {
		return Usage{}, ErrUnavailable
	}
	le := binary.LittleEndian
	flags := le.Uint64(status[16:24])
	if le.Uint64(status[:8]) != 1 || flags & ^uint64(7) != 0 {
		return Usage{}, ErrUnsupported
	}
	if flags&1 == 0 {
		return Usage{Backend: "none", SubvolumeID: v.id()}, nil
	}
	if flags&6 != 0 {
		return Usage{}, ErrInconsistent
	}
	info, err := v.item(infoKey, v.id())
	if err != nil || len(info) != 40 {
		return Usage{}, ErrUnavailable
	}
	limit, err := v.item(limitKey, v.id())
	if err != nil || limit != nil && len(limit) != 40 {
		return Usage{}, ErrUnavailable
	}
	u := Usage{Backend: "btrfs_qgroup", SubvolumeID: v.id(), ReferencedBytes: le.Uint64(info[8:16]), ExclusiveBytes: le.Uint64(info[24:32]), UsageKnown: true, Enforced: true}
	if u.ExclusiveBytes > u.ReferencedBytes {
		return Usage{}, ErrUnavailable
	}
	if limit != nil {
		flags := le.Uint64(limit[:8])
		if flags & ^uint64(15) != 0 {
			return Usage{}, ErrUnsupported
		}
		if flags&1 != 0 {
			u.HasLimit = true
			u.LimitBytes = le.Uint64(limit[8:16])
		}
	}
	return u, nil
}
func Inspect(directory *os.File) (Usage, error) {
	v, err := openVolume(directory)
	if errors.Is(err, ErrUnsupported) || errors.Is(err, ErrSubvolume) {
		return Usage{Backend: "none"}, nil
	}
	if err != nil {
		return Usage{}, err
	}
	return inspect(v)
}

// VerifyLimit reads the actual directory limit. Explicit unlimited must also
// be proved: a stale positive cap cannot be presented as an unlimited policy.
func VerifyLimit(directory *os.File, limit int64) (Usage, error) {
	if limit < 0 {
		return Usage{}, ErrLimit
	}
	u, err := Inspect(directory)
	if err != nil {
		return Usage{}, err
	}
	if limit == 0 && !u.HasLimit {
		return u, nil
	}
	if limit > 0 && u.Enforced && u.UsageKnown && u.HasLimit && u.LimitBytes == uint64(limit) {
		return u, nil
	}
	return Usage{}, ErrLimit
}
func SetLimit(directory *os.File, limit int64) (Usage, error) {
	if limit < 0 {
		return Usage{}, ErrLimit
	}
	v, err := openVolume(directory)
	if limit == 0 && (errors.Is(err, ErrUnsupported) || errors.Is(err, ErrSubvolume)) {
		return Usage{Backend: "none"}, nil
	}
	if err != nil {
		return Usage{}, err
	}
	return changeLimit(v, limit)
}
func changeLimit(v volume, limit int64) (Usage, error) {
	if limit < 0 {
		return Usage{}, ErrLimit
	}
	before, err := inspect(v)
	if err != nil {
		return Usage{}, err
	}
	if !before.Enforced {
		if limit == 0 {
			return before, nil
		}
		return Usage{}, ErrUnsupported
	}
	// TREE_SEARCH reads committed metadata. Do not compare a requested lower
	// limit to stale on-disk usage; the caller already stopped all writers.
	if v.sync() != nil {
		return Usage{}, ErrUnavailable
	}
	before, err = inspect(v)
	if err != nil || !before.Enforced {
		return Usage{}, ErrUnavailable
	}
	if limit > 0 && uint64(limit) < before.ReferencedBytes {
		return Usage{}, ErrLimit
	}
	value := uint64(limit)
	if limit == 0 {
		value = math.MaxUint64
	} // UAPI CLEAR_VALUE, not a numeric infinity.
	if v.set(value) != nil || v.sync() != nil {
		return Usage{}, ErrUnavailable
	}
	observed, err := inspect(v)
	if err != nil || !observed.Enforced || observed.HasLimit != (limit > 0) || limit > 0 && observed.LimitBytes != uint64(limit) {
		return Usage{}, ErrUnavailable
	}
	return observed, nil
}
