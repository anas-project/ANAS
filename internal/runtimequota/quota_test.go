package runtimequota

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"testing"
)

type fakeVolume struct {
	flags, used, exclusive, limit uint64
	hasLimit                      bool
	syncs, sets                   int
	ignoreSet, failSync           bool
}

func (f *fakeVolume) id() uint64 { return 300 }
func (f *fakeVolume) item(kind uint32, id uint64) ([]byte, error) {
	le := binary.LittleEndian
	size := 40
	if kind == statusKey {
		size = 32
	}
	out := make([]byte, size)
	switch kind {
	case statusKey:
		le.PutUint64(out, 1)
		le.PutUint64(out[16:], f.flags)
	case infoKey:
		le.PutUint64(out[8:], f.used)
		le.PutUint64(out[24:], f.exclusive)
	case limitKey:
		if f.hasLimit {
			le.PutUint64(out, 1)
			le.PutUint64(out[8:], f.limit)
		}
	default:
		return nil, ErrUnavailable
	}
	return out, nil
}
func (f *fakeVolume) sync() error {
	f.syncs++
	if f.failSync {
		return ErrUnavailable
	}
	return nil
}
func (f *fakeVolume) set(n uint64) error {
	f.sets++
	if !f.ignoreSet {
		f.hasLimit = n != math.MaxUint64
		f.limit = n
	}
	return nil
}
func TestReferencedQuotaCountsSharedExtentsAndRejectsLoweringBelowUsage(t *testing.T) {
	f := &fakeVolume{flags: 1, used: 8192, exclusive: 0, hasLimit: true, limit: 32768}
	if _, err := changeLimit(f, 4096); !errors.Is(err, ErrLimit) || f.sets != 0 {
		t.Fatal("snapshot sharing bypassed referenced accounting")
	}
	u, err := changeLimit(f, 16384)
	if err != nil || !u.HasLimit || u.LimitBytes != 16384 || f.sets != 1 || f.syncs < 2 {
		t.Fatal("quota mutation not verified", u, err)
	}
}
func TestQuotaZeroUsesKernelClearAndNeverEnablesQuotas(t *testing.T) {
	f := &fakeVolume{flags: 1, used: 8192, hasLimit: true, limit: 16384}
	u, err := changeLimit(f, 0)
	if err != nil || u.HasLimit || f.limit != math.MaxUint64 {
		t.Fatal("zero was a hard zero instead of explicit unlimited", u, err)
	}
	f = &fakeVolume{flags: 0}
	if _, err := changeLimit(f, 1024); !errors.Is(err, ErrUnsupported) || f.sets != 0 {
		t.Fatal("positive quota enabled missing backend")
	}
	if _, err := changeLimit(f, 0); err != nil || f.sets != 0 || f.syncs != 0 {
		t.Fatal("explicit unlimited modified an unconfigured filesystem")
	}
}
func TestUncertainOrInconsistentQuotaNeverReportsApplied(t *testing.T) {
	for _, f := range []*fakeVolume{{flags: 3}, {flags: 5}, {flags: 9}, {flags: 1, used: 4096, ignoreSet: true}, {flags: 1, failSync: true}} {
		if _, err := changeLimit(f, 8192); err == nil {
			t.Fatal("unverified quota reported applied", f)
		}
	}
}
func TestPortableZeroCompatibilityAndInvalidDirectory(t *testing.T) {
	if _, err := Inspect(nil); err == nil {
		t.Fatal("missing directory authority accepted")
	}
	if _, err := SetLimit(nil, 0); err == nil {
		t.Fatal("missing directory changed quota")
	}
	file, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	u, err := SetLimit(file, 0)
	if err != nil || u.HasLimit || u.UsageKnown {
		t.Fatal("ordinary directory lost zero-quota compatibility", u, err)
	}
	if _, err := SetLimit(file, 4096); err == nil {
		t.Fatal("ordinary directory claimed per-user hard quota")
	}
}
