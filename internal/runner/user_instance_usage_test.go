package runner

import (
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/hostaction"
	"github.com/anas-project/ANAS/internal/userinstance"
	"testing"
)

func TestInstanceHomeUsageAuthorization(t *testing.T) {
	const id = "u-11111111111111111111111111111111"
	const other = "22222222-2222-4222-8222-222222222222"
	reg := userinstance.Registry{People: map[string]userinstance.Record{fileAccessTestAnchor: {ID: id, Stage: "ready", TokenDigest: "recorded"}}}
	for _, test := range []struct {
		actor          string
		admin, allowed bool
	}{{fileAccessTestAnchor, false, true}, {other, false, false}, {other, true, true}} {
		owner, e := authorizedUsageOwner(reg, userinstance.UsageRequest{Anchor: test.actor, Instance: id}, 2, func(admin bool) error {
			if admin != (test.actor != fileAccessTestAnchor) {
				t.Fatal("wrong role requested")
			}
			if admin && !test.admin {
				return fileaccess.ErrUnverified
			}
			return nil
		})
		if (e == nil) != test.allowed || test.allowed && owner != fileAccessTestAnchor {
			t.Fatal(test, owner, e)
		}
	}
	reg.People[fileAccessTestAnchor] = userinstance.Record{ID: id, Stage: "directory"}
	if _, e := authorizedUsageOwner(reg, userinstance.UsageRequest{Anchor: other, Instance: id}, 2, func(bool) error { t.Fatal("role lookup for unfinished instance"); return nil }); e == nil {
		t.Fatal("unprepared owner accepted")
	}
}

func TestInstanceHomeUsageAccounting(t *testing.T) {
	r := hostaction.UserdataLimitResult{Schema: hostaction.UserdataLimitActionSchema, Kind: hostaction.UserdataLimitHome, Anchor: fileAccessTestAnchor}
	if v, e := projectHomeUsage(fileAccessTestAnchor, r); e != nil || v.Known {
		t.Fatal(v, e)
	}
	r.Supported, r.Btrfs, r.QuotaEnabled, r.UsageKnown, r.HasLimit = true, true, true, true, true
	r.UsedBytes, r.LimitBytes = 90, 100
	if v, e := projectHomeUsage(fileAccessTestAnchor, r); e != nil || !v.Known || !v.HasLimit || v.UsedBytes != 90 || v.LimitBytes != 100 {
		t.Fatal(v, e)
	}
	if _, e := projectHomeUsage("other", r); e == nil {
		t.Fatal("foreign result accepted")
	}
	r.Rescanning = true
	if v, e := projectHomeUsage(fileAccessTestAnchor, r); e != nil || v != (userinstance.HomeUsage{}) {
		t.Fatal(v, e)
	}
}
