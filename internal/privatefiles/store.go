package privatefiles

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/anas-project/ANAS/internal/securefs"
)

type owner struct {
	StorageID string                  `json:"storage_id"`
	Grants    map[string]string       `json:"grants"`
	Volumes   map[string]VolumePolicy `json:"volumes,omitempty"`
}
type catalog struct {
	Schema string           `json:"schema"`
	Owners map[string]owner `json:"owners"`
}

const catalogSchema = "anas.private-files-registry/v1"
const volumeCatalogSchema = "anas.private-files-registry/v2"

func rootPath(userRoot string) (string, error) {
	if !filepath.IsAbs(userRoot) || filepath.Clean(userRoot) != userRoot || userRoot == string(filepath.Separator) || strings.ContainsAny(userRoot, "\x00\r\n$\\") {
		return "", ErrInvalid
	}
	return filepath.Join(userRoot, "private"), nil
}
func readCatalog(root string) (catalog, bool, error) {
	empty := catalog{Schema: catalogSchema, Owners: map[string]owner{}}
	info, err := os.Lstat(root)
	if errors.Is(err, os.ErrNotExist) {
		return empty, false, nil
	}
	if err != nil || securefs.ValidateDirectoryInfo(info, "private-file root") != nil {
		return empty, false, ErrUnavailable
	}
	meta := filepath.Join(root, ".anas")
	if info, err := os.Lstat(meta); err == nil {
		if securefs.ValidateDirectoryInfo(info, "private-file metadata") != nil {
			return empty, false, ErrUnavailable
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return empty, false, ErrUnavailable
	}
	f, err := securefs.OpenExistingNamedFileReadOnly(filepath.Join(meta, "registry.json"), "private-file registry")
	if errors.Is(err, os.ErrNotExist) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return empty, false, ErrUnavailable
		}
		for _, e := range entries {
			if e.Name() != ".anas" {
				return empty, false, ErrUnavailable
			}
		}
		return empty, false, nil
	}
	if err != nil {
		return empty, false, ErrUnavailable
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil {
		return empty, false, ErrUnavailable
	}
	return parseCatalog(raw)
}

func parseCatalog(raw []byte) (catalog, bool, error) {
	empty := catalog{Schema: catalogSchema, Owners: map[string]owner{}}
	var c catalog
	if len(raw) > 4<<20 || json.Unmarshal(raw, &c) != nil || (c.Schema != catalogSchema && c.Schema != volumeCatalogSchema) || c.Owners == nil {
		return empty, false, ErrUnavailable
	}
	canonical, err := json.Marshal(c)
	if err != nil || !bytes.Equal(raw, canonical) {
		return empty, false, ErrUnavailable
	}
	ids := map[string]bool{}
	for anchor, owner := range c.Owners {
		if !validAnchor(anchor) || !idPattern.MatchString(owner.StorageID) || ids[owner.StorageID] || owner.Grants == nil {
			return empty, false, ErrUnavailable
		}
		ids[owner.StorageID] = true
		for grant, access := range owner.Grants {
			module, dir, ok := strings.Cut(grant, "/")
			if !ok || !namePattern.MatchString(module) || !namePattern.MatchString(dir) || (access != "read" && access != "write") {
				return empty, false, ErrUnavailable
			}
		}
		if len(owner.Volumes) > 0 && c.Schema != volumeCatalogSchema {
			return empty, false, ErrUnavailable
		}
		for dir, policy := range owner.Volumes {
			if !namePattern.MatchString(dir) || !namePattern.MatchString(policy.Module) || policy.QuotaBytes < 0 || policy.Preparing && policy.QuotaBytes <= 0 {
				return empty, false, ErrUnavailable
			}
		}
	}
	return c, true, nil
}

// Propose is read-only. It reuses known ownership or proposes a random ID;
// only administrator Apply may register a new proposal. It never claims an
// existing unregistered directory. Concurrent renders may require rerendering.
func Propose(userRoot, anchor string) (string, error) {
	if !validAnchor(anchor) {
		return "", ErrInvalid
	}
	root, err := rootPath(userRoot)
	if err != nil {
		return "", err
	}
	c, _, err := readCatalog(root)
	if err != nil {
		return "", err
	}
	if owner, exists := c.Owners[anchor]; exists {
		return owner.StorageID, nil
	}
	var random [16]byte
	for range 8 {
		if _, err := rand.Read(random[:]); err != nil {
			return "", ErrUnavailable
		}
		id := hex.EncodeToString(random[:])
		if _, err := os.Lstat(filepath.Join(root, id)); errors.Is(err, os.ErrNotExist) {
			return id, nil
		}
	}
	return "", ErrUnavailable
}

// LookupOwner is for trusted administrator rendering, not user authorization.
// A retained application state requires this ownership to already exist.
func LookupOwner(userRoot, anchor string) (string, bool, error) {
	if !validAnchor(anchor) {
		return "", false, ErrInvalid
	}
	root, err := rootPath(userRoot)
	if err != nil {
		return "", false, err
	}
	c, _, err := readCatalog(root)
	if err != nil {
		return "", false, err
	}
	o, exists := c.Owners[anchor]
	return o.StorageID, exists, nil
}

func privateDir(path string) error {
	d, created, err := securefs.OpenDirectory(path, "private-file directory")
	if err != nil {
		return ErrUnavailable
	}
	defer d.Close()
	if securefs.SyncCreatedDirectoryEntries(created) != nil {
		return ErrUnavailable
	}
	return nil
}

// Apply adds administrator-frozen grants before creating stopped containers.
// It retains prior grants until activation succeeds, allowing compensation to
// restart the previous deployment. Reconcile removes obsolete grants later.
// Bootstrap must be false on restart/restore of an already managed file area.
func Apply(ctx context.Context, userRoot, module string, d *Declaration, bootstrap bool) error {
	if d.Validate() != nil || !namePattern.MatchString(module) {
		return ErrInvalid
	}
	root, err := rootPath(userRoot)
	if err != nil {
		return err
	}
	if !bootstrap {
		if _, exists, err := readCatalog(root); err != nil || !exists {
			return ErrUnavailable
		}
	}
	if privateDir(root) != nil {
		return ErrUnavailable
	}
	meta := filepath.Join(root, ".anas")
	if privateDir(meta) != nil {
		return ErrUnavailable
	}
	lock, _, err := securefs.OpenNamedFile(filepath.Join(meta, "registry.lock"), "private-file registry lock")
	if err != nil {
		return ErrUnavailable
	}
	defer lock.Close()
	if securefs.Lock(ctx, nil, lock, ErrUnavailable) != nil {
		return ErrUnavailable
	}
	defer securefs.Unlock(lock)
	c, exists, err := readCatalog(root)
	if err != nil || (!exists && !bootstrap) {
		return ErrUnavailable
	}
	used := map[string]string{}
	for anchor, o := range c.Owners {
		used[o.StorageID] = anchor
	}
	for _, g := range d.Grants {
		o, known := c.Owners[g.OwnerAnchor]
		if known && o.StorageID != g.StorageID {
			return ErrUnavailable
		}
		if !known {
			if used[g.StorageID] != "" {
				return ErrUnavailable
			}
			if _, err := os.Lstat(filepath.Join(root, g.StorageID)); !errors.Is(err, os.ErrNotExist) {
				return ErrUnavailable
			}
			o = owner{StorageID: g.StorageID, Grants: map[string]string{}}
			used[g.StorageID] = g.OwnerAnchor
		}
		key := module + "/" + g.Directory
		if o.Grants[key] != "write" {
			o.Grants[key] = g.Access
		}
		c.Owners[g.OwnerAnchor] = o
	}
	// Ownership is durable before any directory appears. An interrupted mkdir
	// is resumed from this same ownership, never guessed from a path.
	b, err := json.Marshal(c)
	if err != nil || len(b) > 4<<20 || securefs.ReplaceFile(meta, "registry.json", b) != nil {
		return ErrUnavailable
	}
	for _, g := range d.Grants {
		if privateDir(filepath.Join(root, g.StorageID)) != nil || privateDir(filepath.Join(root, g.StorageID, g.Directory)) != nil {
			return ErrUnavailable
		}
	}
	return nil
}

// Resolve is read-only authorization. Directory existence alone is never a
// grant, and a consumer gets only the granted leaf, not the private root.
func Resolve(userRoot, module string, g Grant) (string, error) {
	d := &Declaration{Schema: Schema, Grants: []Grant{g}}
	if d.Validate() != nil || !namePattern.MatchString(module) {
		return "", ErrInvalid
	}
	root, err := rootPath(userRoot)
	if err != nil {
		return "", err
	}
	c, exists, err := readCatalog(root)
	if err != nil || !exists {
		return "", ErrUnavailable
	}
	o, exists := c.Owners[g.OwnerAnchor]
	if !exists || o.StorageID != g.StorageID {
		return "", ErrUnavailable
	}
	if policy, ok := o.Volumes[g.Directory]; ok && policy.Preparing {
		return "", ErrUnavailable
	}
	access := o.Grants[module+"/"+g.Directory]
	if access != "write" && !(g.Access == "read" && access == "read") {
		return "", ErrUnavailable
	}
	for _, path := range []string{filepath.Join(root, g.StorageID), filepath.Join(root, g.StorageID, g.Directory)} {
		info, err := os.Lstat(path)
		if err != nil || securefs.ValidateDirectoryInfo(info, "private-file grant directory") != nil {
			return "", ErrUnavailable
		}
	}
	return filepath.Join(root, g.StorageID, g.Directory), nil
}

// Reconcile is called only after old consumers have stopped and activation has
// succeeded. It removes grants, never ownership or files. Existing mounts must
// already have been stopped/rebuilt by the lifecycle caller.
func Reconcile(ctx context.Context, userRoot, module string, d *Declaration) error {
	if d.Validate() != nil || !namePattern.MatchString(module) {
		return ErrInvalid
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
	desired := map[string]map[string]string{}
	for _, g := range d.Grants {
		if o, exists := c.Owners[g.OwnerAnchor]; !exists || o.StorageID != g.StorageID {
			return ErrUnavailable
		}
		if desired[g.OwnerAnchor] == nil {
			desired[g.OwnerAnchor] = map[string]string{}
		}
		key := module + "/" + g.Directory
		if desired[g.OwnerAnchor][key] != "write" {
			desired[g.OwnerAnchor][key] = g.Access
		}
	}
	for anchor, o := range c.Owners {
		for key := range o.Grants {
			if strings.HasPrefix(key, module+"/") {
				delete(o.Grants, key)
			}
		}
		for key, access := range desired[anchor] {
			o.Grants[key] = access
		}
		c.Owners[anchor] = o
	}
	b, err := json.Marshal(c)
	if err != nil || len(b) > 4<<20 || securefs.ReplaceFile(meta, "registry.json", b) != nil {
		return ErrUnavailable
	}
	return nil
}
