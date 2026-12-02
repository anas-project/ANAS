package privatefiles

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"

	"github.com/anas-project/ANAS/internal/securefs"
)

// VolumePolicy is retained with ownership even after consumer grants are
// removed. It records the administrator's last accepted directory hard limit,
// not a subvolume ID or another identity mapping.
type VolumePolicy struct {
	Module     string `json:"module"`
	QuotaBytes int64  `json:"quota_bytes"`
	Preparing  bool   `json:"preparing,omitempty"`
}
type RegisteredVolume struct {
	OwnerAnchor string
	StorageID   string
	Directory   string
	Policy      VolumePolicy
}

// RecordVolume is a trusted lifecycle operation, never a render/request API.
// The caller must have stopped every writer and verified the authorized
// directory is the prepared private subvolume with this actual kernel limit.
// This only persists the recovery policy; it creates no subvolume or quota.
func RecordVolume(ctx context.Context, userRoot, module string, g Grant, quota int64) error {
	if quota < 0 || g.Access != "write" || !namePattern.MatchString(module) || (&Declaration{Schema: Schema, Grants: []Grant{g}}).Validate() != nil {
		return ErrInvalid
	}
	if _, err := Resolve(userRoot, module, g); err != nil {
		return err
	}
	root, err := rootPath(userRoot)
	if err != nil {
		return err
	}
	meta := filepath.Join(root, ".anas")
	lock, err := securefs.OpenExistingNamedFile(filepath.Join(meta, "registry.lock"), "private-file registry lock")
	if err != nil {
		return ErrUnavailable
	}
	defer lock.Close()
	if securefs.Lock(ctx, nil, lock, ErrUnavailable) != nil {
		return ErrUnavailable
	}
	defer securefs.Unlock(lock)
	c, exists, err := readCatalog(root)
	if err != nil || !exists {
		return ErrUnavailable
	}
	o, exists := c.Owners[g.OwnerAnchor]
	if !exists || o.StorageID != g.StorageID || o.Grants[module+"/"+g.Directory] != "write" {
		return ErrUnavailable
	}
	if prior, exists := o.Volumes[g.Directory]; exists && prior.Module != module {
		return ErrUnavailable
	}
	if o.Volumes == nil {
		o.Volumes = map[string]VolumePolicy{}
	}
	o.Volumes[g.Directory] = VolumePolicy{Module: module, QuotaBytes: quota}
	c.Owners[g.OwnerAnchor] = o
	c.Schema = volumeCatalogSchema
	raw, err := json.Marshal(c)
	if err != nil || len(raw) > 4<<20 || securefs.ReplaceFile(meta, "registry.json", raw) != nil {
		return ErrUnavailable
	}
	return nil
}

// RegisteredVolumes reads the same ownership registry as grants. Retired
// consumers remain here so canceled access cannot make retained files vanish
// from the next backup. It does not grant access or infer an owner from disk.
func RegisteredVolumes(userRoot string) ([]RegisteredVolume, error) {
	root, err := rootPath(userRoot)
	if err != nil {
		return nil, err
	}
	// An ordinary, unrelated userdata/private tree is not a platform registry.
	// Once platform metadata exists, missing ownership is still an error.
	if _, err := os.Lstat(filepath.Join(root, ".anas")); os.IsNotExist(err) {
		return []RegisteredVolume{}, nil
	} else if err != nil {
		return nil, ErrUnavailable
	}
	c, _, err := readCatalog(root)
	if err != nil {
		return nil, err
	}
	result := []RegisteredVolume{}
	for anchor, o := range c.Owners {
		if len(o.Volumes) > 0 {
			info, err := os.Lstat(filepath.Join(root, o.StorageID))
			if err != nil || securefs.ValidateDirectoryInfo(info, "private-file owner directory") != nil {
				return nil, ErrUnavailable
			}
		}
		for dir, policy := range o.Volumes {
			if policy.Preparing {
				return nil, ErrUnavailable
			}
			result = append(result, RegisteredVolume{anchor, o.StorageID, dir, policy})
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].StorageID != result[j].StorageID {
			return result[i].StorageID < result[j].StorageID
		}
		return result[i].Directory < result[j].Directory
	})
	return result, nil
}
