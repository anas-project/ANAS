package runner

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/anas-project/ANAS/internal/hostaction"
)

type fakeLimitHost struct {
	supported bool
	used      uint64
	limits    map[string]uint64
	applied   []int64
	fail      bool
}

func (f *fakeLimitHost) key(p hostaction.UserdataLimitParameters) string { return p.Kind + "/" + p.Anchor + p.Share }
func (f *fakeLimitHost) result(p hostaction.UserdataLimitParameters) hostaction.UserdataLimitResult {
	r := hostaction.UserdataLimitResult{Schema: hostaction.UserdataLimitActionSchema, Kind: p.Kind, Anchor: p.Anchor, Share: p.Share, Supported: f.supported, Btrfs: true, QuotaEnabled: f.supported}
	if p.Kind == hostaction.UserdataQuota {
		return r
	}
	if f.supported {
		r.UsageKnown, r.UsedBytes = true, f.used
		if v, ok := f.limits[f.key(p)]; ok {
			r.HasLimit, r.LimitBytes = true, v
		}
	}
	return r
}
func (f *fakeLimitHost) ReadUserdataLimit(_ context.Context, p hostaction.UserdataLimitParameters) (hostaction.UserdataLimitResult, error) {
	return f.result(p), nil
}
func (f *fakeLimitHost) ApplyUserdataLimit(_ context.Context, p hostaction.UserdataLimitParameters) (hostaction.UserdataLimitResult, error) {
	if f.fail {
		return hostaction.UserdataLimitResult{}, hostaction.ErrUnavailable
	}
	if p.Kind == hostaction.UserdataQuota {
		f.supported = p.Enabled
		if !p.Enabled {
			f.limits = map[string]uint64{}
		}
		return f.result(p), nil
	}
	f.applied = append(f.applied, p.LimitBytes)
	if p.LimitBytes == 0 {
		delete(f.limits, f.key(p))
	} else {
		f.limits[f.key(p)] = uint64(p.LimitBytes)
	}
	return f.result(p), nil
}

const testAnchor = "00000000-0000-4000-8000-000000000001"

func newLimitFixture(t *testing.T, host *fakeLimitHost) *UserdataLimits {
	t.Helper()
	ws := t.TempDir()
	if err := os.MkdirAll(stateDir(ws), 0700); err != nil {
		t.Fatal(err)
	}
	return NewUserdataLimits(ws, "main", host)
}

func TestUserdataLimitsRecordOnlyConfirmedHomeLimits(t *testing.T) {
	host := &fakeLimitHost{supported: true, used: 100, limits: map[string]uint64{}}
	u := newLimitFixture(t, host)
	ctx := context.Background()
	if _, err := u.SetLimit(ctx, hostaction.UserdataLimitHome, testAnchor, 50); !errors.Is(err, ErrUserdataLimitBelowUsage) {
		t.Fatal("limit below usage accepted", err)
	}
	usage, err := u.SetLimit(ctx, hostaction.UserdataLimitHome, testAnchor, 1000)
	if err != nil || usage.ConfiguredBytes != 1000 || usage.EnforcedBytes != 1000 || usage.UsedBytes != 100 {
		t.Fatal("limit not applied and recorded", usage, err)
	}
	read, err := u.Usage(ctx, hostaction.UserdataLimitHome, testAnchor)
	if err != nil || read.ConfiguredBytes != 1000 || !read.HasLimit {
		t.Fatal("recorded limit not read back", read, err)
	}
	host.fail = true
	if _, err := u.SetLimit(ctx, hostaction.UserdataLimitHome, testAnchor, 2000); err == nil {
		t.Fatal("failed host apply reported success")
	}
	if read, _ := u.Usage(ctx, hostaction.UserdataLimitHome, testAnchor); read.ConfiguredBytes != 1000 {
		t.Fatal("unconfirmed limit was recorded", read)
	}
	host.fail = false
	if usage, err := u.SetLimit(ctx, hostaction.UserdataLimitHome, testAnchor, 0); err != nil || usage.ConfiguredBytes != 0 || usage.HasLimit {
		t.Fatal("limit removal", usage, err)
	}
	if _, err := u.SetLimit(ctx, hostaction.UserdataLimitHome, "bob", 10); err == nil {
		t.Fatal("non-anchor accepted")
	}
}

func TestUserdataLimitsRefuseUnsupportedButAllowRemoval(t *testing.T) {
	host := &fakeLimitHost{supported: false, limits: map[string]uint64{}}
	u := newLimitFixture(t, host)
	ctx := context.Background()
	if usage, err := u.SetLimit(ctx, hostaction.UserdataLimitHome, testAnchor, 1000); !errors.Is(err, ErrUserdataLimitUnsupported) || usage.Supported {
		t.Fatal("positive limit accepted without quota support", usage, err)
	}
	if _, err := u.SetLimit(ctx, hostaction.UserdataLimitHome, testAnchor, 0); err != nil {
		t.Fatal("explicit no-limit refused", err)
	}
	if len(host.applied) != 1 || host.applied[0] != 0 {
		t.Fatal("unexpected host writes", host.applied)
	}
}

func TestUserdataQuotaToggleAndRecordedLimitsComeBack(t *testing.T) {
	host := &fakeLimitHost{supported: true, used: 10, limits: map[string]uint64{}}
	u := newLimitFixture(t, host)
	ctx := context.Background()
	if _, err := u.SetLimit(ctx, hostaction.UserdataLimitHome, testAnchor, 500); err != nil {
		t.Fatal(err)
	}
	if state, err := u.SetQuota(ctx, false); err != nil || state.QuotaEnabled {
		t.Fatal("quota disable", state, err)
	}
	if read, err := u.Usage(ctx, hostaction.UserdataLimitHome, testAnchor); err != nil || read.Supported || read.ConfiguredBytes != 500 {
		t.Fatal("record lost or limit claimed while quotas are off", read, err)
	}
	if state, err := u.SetQuota(ctx, true); err != nil || !state.QuotaEnabled {
		t.Fatal("quota enable", state, err)
	}
	read, err := u.Usage(ctx, hostaction.UserdataLimitHome, testAnchor)
	if err != nil || !read.HasLimit || read.EnforcedBytes != 500 {
		t.Fatal("recorded limit not written again after quotas came back", read, err)
	}
}
