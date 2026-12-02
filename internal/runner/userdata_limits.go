package runner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/anas-project/ANAS/internal/dotenv"
	"github.com/anas-project/ANAS/internal/hostaction"
	"golang.org/x/sys/unix"
)

// Home and shared-directory usage limits. Core keeps the intended limits in
// one record under the workspace state; the kernel quota is the enforcement.
// A change is written to the kernel first and recorded after it is read back.

const userdataLimitsSchema = "anas.userdata-limits/v1"

var (
	ErrUserdataLimitUnsupported = errors.New("usage limits need Btrfs with quotas enabled")
	ErrUserdataLimitBelowUsage  = errors.New("limit is below current usage")
	ErrUserdataLimitUnavailable = errors.New("usage limit is unavailable")
	userdataAnchorPattern       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

type userdataLimitsRecord struct {
	Schema     string           `json:"schema"`
	ShareBytes int64            `json:"share_bytes"`
	Homes      map[string]int64 `json:"homes"`
}

// UserdataLimitHost is the daemon's host-action executor.
type UserdataLimitHost interface {
	ApplyUserdataLimit(context.Context, hostaction.UserdataLimitParameters) (hostaction.UserdataLimitResult, error)
	ReadUserdataLimit(context.Context, hostaction.UserdataLimitParameters) (hostaction.UserdataLimitResult, error)
}

// UserdataUsage is what the portal shows. ConfiguredBytes is Core's record
// (0 means no limit); the rest is the kernel's readback. Supported false means
// limits are not available here, which is different from "unlimited".
type UserdataUsage struct {
	Kind            string `json:"kind"`
	Anchor          string `json:"anchor,omitempty"`
	ConfiguredBytes int64  `json:"configured_bytes"`
	Supported       bool   `json:"supported"`
	Btrfs           bool   `json:"btrfs"`
	QuotaEnabled    bool   `json:"quota_enabled"`
	Rescanning      bool   `json:"rescanning"`
	UsageKnown      bool   `json:"usage_known"`
	UsedBytes       uint64 `json:"used_bytes"`
	HasLimit        bool   `json:"has_limit"`
	EnforcedBytes   uint64 `json:"enforced_bytes"`
}

type UserdataLimits struct {
	workspace, workspaceID string
	host                   UserdataLimitHost
}

func NewUserdataLimits(workspace, workspaceID string, host UserdataLimitHost) *UserdataLimits {
	return &UserdataLimits{workspace: workspace, workspaceID: workspaceID, host: host}
}

func (u *UserdataLimits) recordPath() string {
	return filepath.Join(stateDir(u.workspace), "userdata-limits.json")
}

func (u *UserdataLimits) load() (userdataLimitsRecord, error) {
	record := userdataLimitsRecord{Schema: userdataLimitsSchema, Homes: map[string]int64{}}
	body, err := os.ReadFile(u.recordPath())
	if os.IsNotExist(err) {
		return record, nil
	}
	if err != nil || len(body) > 4<<20 {
		return record, ErrUserdataLimitUnavailable
	}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&record) != nil || record.Schema != userdataLimitsSchema || record.ShareBytes < 0 {
		return record, ErrUserdataLimitUnavailable
	}
	if record.Homes == nil {
		record.Homes = map[string]int64{}
	}
	for anchor, limit := range record.Homes {
		if !userdataAnchorPattern.MatchString(anchor) || limit <= 0 {
			return record, ErrUserdataLimitUnavailable
		}
	}
	return record, nil
}

func (u *UserdataLimits) save(record userdataLimitsRecord) error {
	body, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(u.recordPath(), append(body, '\n'), 0600)
}

// lock serializes changes to the record; reads take no lock.
func (u *UserdataLimits) lock() (func(), error) {
	file, err := os.OpenFile(filepath.Join(stateDir(u.workspace), "userdata-limits.lock"), os.O_RDWR|os.O_CREATE|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, ErrUserdataLimitUnavailable
	}
	if unix.Flock(int(file.Fd()), unix.LOCK_EX) != nil {
		file.Close()
		return nil, ErrUserdataLimitUnavailable
	}
	return func() { _ = unix.Flock(int(file.Fd()), unix.LOCK_UN); file.Close() }, nil
}

// shareName reads the running samba_fs deployment's shared directory name.
func (u *UserdataLimits) shareName() (string, error) {
	active, err := loadActiveState(stateDir(u.workspace))
	if err != nil || active.ActiveDeployment == "" || validateDeploymentID(active.ActiveDeployment) != nil {
		return "", ErrUserdataLimitUnavailable
	}
	env, err := dotenv.ParseFile(filepath.Join(deploymentArtifactDir(stateDir(u.workspace), active.ActiveDeployment), "modules", "samba_fs", ".env"))
	if err != nil || env["SHARE_DIR_NAME"] == "" {
		return "", ErrUserdataLimitUnavailable
	}
	return env["SHARE_DIR_NAME"], nil
}

func (u *UserdataLimits) parameters(kind, anchor string) (hostaction.UserdataLimitParameters, error) {
	p := hostaction.UserdataLimitParameters{Schema: hostaction.UserdataLimitActionSchema, WorkspaceID: u.workspaceID, Kind: kind, Anchor: anchor}
	if kind == hostaction.UserdataQuota {
		if anchor != "" {
			return p, ErrUserdataLimitUnavailable
		}
	} else if kind == hostaction.UserdataLimitShare {
		name, err := u.shareName()
		if err != nil {
			return p, err
		}
		p.Share = name
	} else if !userdataAnchorPattern.MatchString(anchor) {
		return p, ErrUserdataLimitUnavailable
	}
	return p, nil
}

func usageOf(r hostaction.UserdataLimitResult, configured int64) UserdataUsage {
	return UserdataUsage{Kind: r.Kind, Anchor: r.Anchor, ConfiguredBytes: configured, Supported: r.Supported, Btrfs: r.Btrfs, QuotaEnabled: r.QuotaEnabled, Rescanning: r.Rescanning,
		UsageKnown: r.UsageKnown, UsedBytes: r.UsedBytes, HasLimit: r.HasLimit, EnforcedBytes: r.LimitBytes}
}

func configuredLimit(record userdataLimitsRecord, kind, anchor string) int64 {
	if kind == hostaction.UserdataLimitShare {
		return record.ShareBytes
	}
	return record.Homes[anchor]
}

// Usage reads one Home (kind "home") or the shared directory (kind "share").
func (u *UserdataLimits) Usage(ctx context.Context, kind, anchor string) (UserdataUsage, error) {
	if u == nil || u.host == nil {
		return UserdataUsage{}, ErrUserdataLimitUnavailable
	}
	p, err := u.parameters(kind, anchor)
	if err != nil {
		return UserdataUsage{}, err
	}
	record, err := u.load()
	if err != nil {
		return UserdataUsage{}, err
	}
	r, err := u.host.ReadUserdataLimit(ctx, p)
	if err != nil {
		return UserdataUsage{}, ErrUserdataLimitUnavailable
	}
	configured := configuredLimit(record, kind, anchor)
	// A recorded limit the kernel does not enforce (quotas were turned back
	// on, or the subvolume was restored) is written again here.
	if kind != hostaction.UserdataQuota && configured > 0 && r.Supported && !r.Rescanning && (!r.HasLimit || r.LimitBytes != uint64(configured)) {
		if unlock, err := u.lock(); err == nil {
			apply := p
			apply.LimitBytes = configured
			if fixed, err := u.host.ApplyUserdataLimit(ctx, apply); err == nil {
				r = fixed
			}
			unlock()
		}
	}
	return usageOf(r, configured), nil
}

// SetQuota turns quota accounting on or off for the userdata filesystem.
// Turning it off drops every kernel limit; the record is kept, and each limit
// is written again the next time it is read after quotas are back on.
func (u *UserdataLimits) SetQuota(ctx context.Context, enabled bool) (UserdataUsage, error) {
	if u == nil || u.host == nil {
		return UserdataUsage{}, ErrUserdataLimitUnavailable
	}
	unlock, err := u.lock()
	if err != nil {
		return UserdataUsage{}, err
	}
	defer unlock()
	p, _ := u.parameters(hostaction.UserdataQuota, "")
	current, err := u.host.ReadUserdataLimit(ctx, p)
	if err != nil {
		return UserdataUsage{}, ErrUserdataLimitUnavailable
	}
	if !current.Btrfs {
		return usageOf(current, 0), ErrUserdataLimitUnsupported
	}
	p.Enabled = enabled
	r, err := u.host.ApplyUserdataLimit(ctx, p)
	if err != nil || r.QuotaEnabled != enabled {
		return usageOf(current, 0), ErrUserdataLimitUnavailable
	}
	return usageOf(r, 0), nil
}

// SetLimit writes a new limit (0 removes it). It refuses a positive limit
// where limits are unsupported or below current usage, and never records a
// limit the kernel did not confirm.
func (u *UserdataLimits) SetLimit(ctx context.Context, kind, anchor string, limit int64) (UserdataUsage, error) {
	if u == nil || u.host == nil || limit < 0 || kind == hostaction.UserdataQuota {
		return UserdataUsage{}, ErrUserdataLimitUnavailable
	}
	p, err := u.parameters(kind, anchor)
	if err != nil {
		return UserdataUsage{}, err
	}
	unlock, err := u.lock()
	if err != nil {
		return UserdataUsage{}, err
	}
	defer unlock()
	record, err := u.load()
	if err != nil {
		return UserdataUsage{}, err
	}
	current, err := u.host.ReadUserdataLimit(ctx, p)
	if err != nil {
		return UserdataUsage{}, ErrUserdataLimitUnavailable
	}
	if limit > 0 && !current.Supported {
		return usageOf(current, configuredLimit(record, kind, anchor)), ErrUserdataLimitUnsupported
	}
	if limit > 0 && current.Rescanning {
		return usageOf(current, configuredLimit(record, kind, anchor)), ErrUserdataLimitUnavailable
	}
	if limit > 0 && current.UsageKnown && current.UsedBytes > uint64(limit) {
		return usageOf(current, configuredLimit(record, kind, anchor)), ErrUserdataLimitBelowUsage
	}
	apply := p
	apply.LimitBytes = limit
	r, err := u.host.ApplyUserdataLimit(ctx, apply)
	if err != nil {
		return usageOf(current, configuredLimit(record, kind, anchor)), ErrUserdataLimitUnavailable
	}
	if limit > 0 && (!r.HasLimit || r.LimitBytes != uint64(limit)) || limit == 0 && r.HasLimit {
		return usageOf(r, configuredLimit(record, kind, anchor)), ErrUserdataLimitUnavailable
	}
	previous := configuredLimit(record, kind, anchor)
	if kind == hostaction.UserdataLimitShare {
		record.ShareBytes = limit
	} else if limit == 0 {
		delete(record.Homes, anchor)
	} else {
		record.Homes[anchor] = limit
	}
	if err := u.save(record); err != nil {
		// Do not leave an enforced limit Core does not know about.
		revert := p
		revert.LimitBytes = previous
		_, _ = u.host.ApplyUserdataLimit(context.WithoutCancel(ctx), revert)
		return usageOf(current, previous), ErrUserdataLimitUnavailable
	}
	return usageOf(r, limit), nil
}
