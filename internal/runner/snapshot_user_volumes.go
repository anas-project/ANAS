package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"

	"github.com/anas-project/ANAS/internal/privatefiles"
)

const snapshotVolumesAPIVersion = "anas.dev/snapshot/v2"
const backupVolumesAPIVersion = "anas.dev/backup/v2"

var snapshotVolumeID = regexp.MustCompile(`^[0-9a-f]{32}$`)
var snapshotVolumeDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
var snapshotVolumeModule = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type snapshotUserVolume struct {
	ID             string `yaml:"id" json:"id"`
	OwnerAnchor    string `yaml:"owner_anchor" json:"owner_anchor"`
	StorageID      string `yaml:"storage_id" json:"storage_id"`
	Directory      string `yaml:"directory" json:"directory"`
	Module         string `yaml:"module" json:"module"`
	QuotaBytes     int64  `yaml:"quota_bytes" json:"quota_bytes"`
	Digest         string `yaml:"digest" json:"digest"`
	TransferDigest string `yaml:"transfer_digest,omitempty" json:"transfer_digest,omitempty"`
	TransferBytes  int64  `yaml:"transfer_bytes,omitempty" json:"transfer_bytes,omitempty"`
	// Path is set for a nested subvolume found in userdata, such as a Samba
	// Home. It has no owner or quota record here: usage limits are kept by
	// Core's limit record and written again after a restore.
	Path string `yaml:"path,omitempty" json:"path,omitempty"`
}

func (v snapshotUserVolume) relativePath() string {
	if v.Path != "" {
		return filepath.FromSlash(v.Path)
	}
	return filepath.Join("private", v.StorageID, v.Directory)
}

func pathVolumeID(path string) string {
	s := sha256.Sum256([]byte("path\x00" + path))
	return hex.EncodeToString(s[:16])
}

// snapshotVolumes lists every subvolume under userRoot that a parent snapshot
// would omit: registered private volumes and any other nested subvolume.
func snapshotVolumes(ctx context.Context, userRoot string) ([]snapshotUserVolume, error) {
	registered, err := registeredSnapshotVolumes(userRoot)
	if err != nil {
		return nil, err
	}
	nested, err := discoverNestedVolumes(ctx, userRoot, registered)
	if err != nil {
		return nil, err
	}
	result := append(registered, nested...)
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

// discoverNestedVolumes walks a Btrfs userdata tree without privileged
// ioctls: on Btrfs every subvolume root directory has inode 256.
func discoverNestedVolumes(ctx context.Context, userRoot string, registered []snapshotUserVolume) ([]snapshotUserVolume, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, err := os.Lstat(userRoot); os.IsNotExist(err) {
		return nil, nil
	}
	btrfs, err := filesystemIsBtrfs(userRoot)
	if err != nil || !btrfs {
		return nil, err
	}
	known := map[string]bool{}
	for _, v := range registered {
		known[filepath.Join(userRoot, v.relativePath())] = true
	}
	var result []snapshotUserVolume
	err = filepath.WalkDir(userRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if path == userRoot || !entry.IsDir() || known[path] {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if st, ok := info.Sys().(*syscall.Stat_t); !ok || st.Ino != btrfsSubvolumeRootInode {
			return nil
		}
		rel, err := filepath.Rel(userRoot, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		module := strings.SplitN(rel, "/", 2)[0]
		if !snapshotVolumeModule.MatchString(module) {
			module = "userdata"
		}
		result = append(result, snapshotUserVolume{ID: pathVolumeID(rel), Module: module, Path: rel})
		return nil
	})
	return result, err
}

func validPathVolume(v snapshotUserVolume) bool {
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(v.Path)))
	return clean == v.Path && v.Path != "." && !strings.HasPrefix(v.Path, "/") && v.Path != ".." && !strings.HasPrefix(v.Path, "../") &&
		v.OwnerAnchor == "" && v.StorageID == "" && v.Directory == "" && v.QuotaBytes == 0 && v.ID == pathVolumeID(v.Path)
}
func userVolumesPath(root string) string    { return filepath.Join(root, "user-volumes") }
func userVolumePath(root, id string) string { return filepath.Join(userVolumesPath(root), id) }
func userVolumeStreamPath(root, id string) string {
	return filepath.Join(userVolumesPath(root), id+".stream")
}
func userVolumeID(storage, dir string) string {
	s := sha256.Sum256([]byte(storage + "\x00" + dir))
	return hex.EncodeToString(s[:16])
}

func registeredSnapshotVolumes(userRoot string) ([]snapshotUserVolume, error) {
	records, err := privatefiles.RegisteredVolumes(userRoot)
	if err != nil {
		return nil, err
	}
	result := make([]snapshotUserVolume, 0, len(records))
	for _, r := range records {
		result = append(result, snapshotUserVolume{ID: userVolumeID(r.StorageID, r.Directory), OwnerAnchor: r.OwnerAnchor, StorageID: r.StorageID, Directory: r.Directory, Module: r.Policy.Module, QuotaBytes: r.Policy.QuotaBytes})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}
func validateSnapshotVolumes(volumes []snapshotUserVolume, requireDigest bool) error {
	last := ""
	owners := map[string]string{}
	for _, v := range volumes {
		if v.Path != "" {
			if !validPathVolume(v) || !snapshotVolumeID.MatchString(v.ID) || v.ID <= last || !snapshotVolumeModule.MatchString(v.Module) || requireDigest && !snapshotVolumeDigest.MatchString(v.Digest) || !requireDigest && v.Digest != "" && !snapshotVolumeDigest.MatchString(v.Digest) {
				return fmt.Errorf("invalid nested user-volume coverage")
			}
			last = v.ID
			continue
		}
		g := privatefiles.Grant{OwnerAnchor: v.OwnerAnchor, StorageID: v.StorageID, Directory: v.Directory, Service: "recovery", Target: "/recovery", Access: "write"}
		if (&privatefiles.Declaration{Schema: privatefiles.Schema, Grants: []privatefiles.Grant{g}}).Validate() != nil || !snapshotVolumeID.MatchString(v.ID) || v.ID != userVolumeID(v.StorageID, v.Directory) || v.ID <= last || v.QuotaBytes < 0 || !snapshotVolumeModule.MatchString(v.Module) || requireDigest && !snapshotVolumeDigest.MatchString(v.Digest) || !requireDigest && v.Digest != "" && !snapshotVolumeDigest.MatchString(v.Digest) {
			return fmt.Errorf("invalid managed user-volume coverage")
		}
		if prior := owners[v.StorageID]; prior != "" && prior != v.OwnerAnchor {
			return fmt.Errorf("conflicting managed volume owner")
		}
		owners[v.StorageID] = v.OwnerAnchor
		last = v.ID
	}
	return nil
}
// Only registered private volumes have a registry to compare. Nested Path
// volumes appear as empty placeholders inside a parent capture.
func verifyVolumeRegistry(userRoot string, all []snapshotUserVolume) error {
	volumes := make([]snapshotUserVolume, 0, len(all))
	for _, v := range all {
		if v.Path == "" {
			volumes = append(volumes, v)
		}
	}
	records, err := registeredSnapshotVolumes(userRoot)
	if err != nil || len(records) != len(volumes) {
		return fmt.Errorf("managed volume registry missing or inconsistent")
	}
	for i, r := range records {
		v := volumes[i]
		v.Digest = ""
		v.TransferDigest = ""
		v.TransferBytes = 0
		if r != v {
			return fmt.Errorf("managed volume ownership or policy mismatch")
		}
	}
	return nil
}

// Hash the immutable capture after writers can resume. Names, types, modes,
// link targets and regular file contents are delimited JSON records; links are
// never followed. No full file buffer or second task database is created.
// Paths and link targets use hex bytes so invalid UTF-8 cannot collapse into
// the replacement character during JSON encoding.
func userVolumeTreeDigest(ctx context.Context, root string) (string, error) {
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("managed volume root is not a directory")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	h := sha256.New()
	encode := json.NewEncoder(h)
	buf := make([]byte, 32<<10)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		record := struct {
			Path        string
			Mode        uint32
			Kind, Value string
		}{Path: hex.EncodeToString([]byte(filepath.ToSlash(rel))), Mode: uint32(info.Mode().Perm())}
		switch {
		case info.IsDir():
			record.Kind = "directory"
		case info.Mode()&os.ModeSymlink != 0:
			record.Kind = "symlink"
			var link string
			link, err = os.Readlink(path)
			record.Value = hex.EncodeToString([]byte(link))
		case info.Mode().IsRegular():
			record.Kind = "file"
			var file *os.File
			file, err = os.Open(path)
			if err == nil {
				sum := sha256.New()
				for err == nil {
					if ctx.Err() != nil {
						err = ctx.Err()
						break
					}
					var n int
					n, err = file.Read(buf)
					if n > 0 {
						_, _ = sum.Write(buf[:n])
					}
					if err == io.EOF {
						err = nil
						break
					}
				}
				closeErr := file.Close()
				if err == nil {
					err = closeErr
				}
				record.Value = hex.EncodeToString(sum.Sum(nil))
			}
		default:
			return fmt.Errorf("unsupported file in managed volume")
		}
		if err != nil {
			return err
		}
		return encode.Encode(record)
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func verifyCapturedUserVolumes(ctx context.Context, root string, volumes []snapshotUserVolume) error {
	if err := validateSnapshotVolumes(volumes, true); err != nil {
		return err
	}
	if err := verifyVolumeRegistry(snapshotUserDataPath(root), volumes); err != nil {
		return err
	}
	expected := map[string]bool{}
	for _, v := range volumes {
		expected[v.ID] = true
		info, err := os.Lstat(userVolumePath(root, v.ID))
		if err != nil || !info.IsDir() {
			return fmt.Errorf("managed volume capture missing")
		}
		digest, err := userVolumeTreeDigest(ctx, userVolumePath(root, v.ID))
		if err != nil || digest != v.Digest {
			return fmt.Errorf("managed volume content checksum mismatch")
		}
	}
	entries, err := os.ReadDir(userVolumesPath(root))
	if err != nil && len(volumes) > 0 {
		return err
	}
	for _, e := range entries {
		if !expected[e.Name()] || !e.IsDir() {
			return fmt.Errorf("unregistered managed volume content")
		}
	}
	return nil
}

func captureUserVolumes(opts snapshotOptions, root, userSource string, volumes []snapshotUserVolume) ([]snapshotUserVolume, error) {
	if len(volumes) == 0 {
		return nil, nil
	}
	if err := verifyVolumeRegistry(snapshotUserDataPath(root), volumes); err != nil {
		return nil, err
	}
	if err := os.Mkdir(userVolumesPath(root), 0700); err != nil {
		return nil, err
	}
	for _, v := range volumes {
		source := filepath.Join(userSource, v.relativePath())
		if err := btrfsSubvolumeShow(source); err != nil {
			return nil, err
		}
		if err := runSnapshotBtrfs(opts, "subvolume", "snapshot", "-r", source, userVolumePath(root, v.ID)); err != nil {
			return nil, err
		}
	}
	// Every source tree is now frozen. Owners may release their existing stop
	// transaction before hashing potentially large downloads.
	if opts.afterCapture != nil {
		if err := opts.afterCapture(); err != nil {
			return nil, err
		}
	}
	result := append([]snapshotUserVolume{}, volumes...)
	for i := range result {
		digest, err := userVolumeTreeDigest(opts.ctx, userVolumePath(root, result[i].ID))
		if err != nil {
			return nil, err
		}
		result[i].Digest = digest
	}
	return result, nil
}

// A partially captured private temporary tree may not yet have metadata. Only
// fixed opaque children of its own user-volumes container can be reclaimed.
func removeUserVolumeCaptures(root string, opts snapshotOptions) error {
	container := userVolumesPath(root)
	entries, err := os.ReadDir(container)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && e.Type().IsRegular() && filepath.Ext(e.Name()) == ".stream" && snapshotVolumeID.MatchString(e.Name()[:len(e.Name())-len(".stream")]) {
			if err := os.Remove(filepath.Join(container, e.Name())); err != nil {
				return err
			}
			continue
		}
		if !snapshotVolumeID.MatchString(e.Name()) || !e.IsDir() {
			return fmt.Errorf("unknown managed volume cleanup object")
		}
		path := filepath.Join(container, e.Name())
		if btrfsSubvolumeShow(path) == nil {
			if err := runSnapshotBtrfs(opts, "subvolume", "delete", path); err != nil {
				return describeSubvolumeDeleteFailure(path, err)
			}
		} else {
			if err := os.RemoveAll(path); err != nil {
				return err
			}
		}
	}
	return os.Remove(container)
}

func validateSnapshotVolumeVersion(meta snapshotMeta) error {
	for _, v := range meta.UserVolumes {
		if v.TransferDigest != "" || v.TransferBytes != 0 {
			return fmt.Errorf("snapshot cannot carry transfer metadata")
		}
	}
	switch meta.APIVersion {
	case snapshotAPIVersion:
		if len(meta.UserVolumes) > 0 {
			return fmt.Errorf("legacy snapshot cannot carry user volumes")
		}
	case snapshotVolumesAPIVersion:
		if len(meta.UserVolumes) == 0 || !meta.capturedTree(snapshotTreeUserData) {
			return fmt.Errorf("managed snapshot has no user-volume coverage")
		}
	default:
		return fmt.Errorf("unsupported snapshot version")
	}
	return validateSnapshotVolumes(meta.UserVolumes, true)
}
