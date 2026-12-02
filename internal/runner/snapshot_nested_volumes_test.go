package runner

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestNestedPathVolumesValidateStrictly(t *testing.T) {
	digest := strings.Repeat("a", 64)
	home := snapshotUserVolume{ID: pathVolumeID("samba_fs/Home/alice"), Module: "samba_fs", Path: "samba_fs/Home/alice", Digest: digest}
	share := snapshotUserVolume{ID: pathVolumeID("samba_fs/Share"), Module: "samba_fs", Path: "samba_fs/Share", Digest: digest}
	volumes := []snapshotUserVolume{home, share}
	if volumes[0].ID > volumes[1].ID {
		volumes[0], volumes[1] = volumes[1], volumes[0]
	}
	if err := validateSnapshotVolumes(volumes, true); err != nil {
		t.Fatal(err)
	}
	if got := home.relativePath(); got != filepath.FromSlash("samba_fs/Home/alice") {
		t.Fatal("path volume relative path", got)
	}
	for name, edit := range map[string]func(*snapshotUserVolume){
		"absolute":  func(v *snapshotUserVolume) { v.Path = "/samba_fs/Home/alice"; v.ID = pathVolumeID(v.Path) },
		"escape":    func(v *snapshotUserVolume) { v.Path = "../outside"; v.ID = pathVolumeID(v.Path) },
		"unclean":   func(v *snapshotUserVolume) { v.Path = "samba_fs//Home"; v.ID = pathVolumeID(v.Path) },
		"wrong-id":  func(v *snapshotUserVolume) { v.ID = pathVolumeID("other") },
		"quota":     func(v *snapshotUserVolume) { v.QuotaBytes = 1 },
		"owner":     func(v *snapshotUserVolume) { v.OwnerAnchor = "x" },
		"no-digest": func(v *snapshotUserVolume) { v.Digest = "" },
	} {
		v := home
		edit(&v)
		if err := validateSnapshotVolumes([]snapshotUserVolume{v}, true); err == nil {
			t.Fatal("invalid path volume accepted:", name)
		}
	}
}

func TestNestedVolumeDiscoverySkipsNonBtrfs(t *testing.T) {
	root := t.TempDir()
	volumes, err := snapshotVolumes(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if btrfs, _ := filesystemIsBtrfs(root); !btrfs && len(volumes) != 0 {
		t.Fatal("non-Btrfs directory reported nested subvolumes", volumes)
	}
}
