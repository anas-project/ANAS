package runner

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/anas-project/ANAS/internal/hostaction"
)

func TestRegisteredVolumeIndexRequiredAndBoundToCopy(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, hostaction.BackupVolumeFile)
	m := backupManifest{Mode: backupModeCopy, Channels: []string{backupChannelData, backupChannelMetadata, backupChannelUserData}}
	if !validRegisteredVolumeIndex(root, m) {
		t.Fatal("ordinary copy required a host index")
	}
	if e := os.WriteFile(name, []byte("fixture"), 0444); e != nil {
		t.Fatal(e)
	}
	if validRegisteredVolumeIndex(root, m) {
		t.Fatal("unlisted index accepted")
	}
	digest, e := registeredVolumeDigest(root)
	if e != nil {
		t.Fatal(e)
	}
	m.RegisteredVolumeDigest = digest
	if !validRegisteredVolumeIndex(root, m) {
		t.Fatal("valid index refused")
	}
	if _, e := restoreBackupWithCopy(root, root, &m, nil, false, nil, false); e == nil {
		t.Fatal("restored without hostd")
	}
	invalid := m
	invalid.Mode = backupModeSnapshot
	if validRegisteredVolumeIndex(root, invalid) {
		t.Fatal("index accepted on snapshot")
	}
	invalid = m
	invalid.Channels = []string{backupChannelData}
	if validRegisteredVolumeIndex(root, invalid) {
		t.Fatal("index accepted without userdata")
	}
	if e = os.Rename(name, name+".old"); e != nil {
		t.Fatal(e)
	}
	if validRegisteredVolumeIndex(root, m) {
		t.Fatal("missing index accepted")
	}
	if e = os.Symlink(name+".old", name); e != nil {
		t.Fatal(e)
	}
	if validRegisteredVolumeIndex(root, m) {
		t.Fatal("linked index accepted")
	}
	if e = os.Remove(name); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(name, []byte("changed"), 0444); e != nil {
		t.Fatal(e)
	}
	if validRegisteredVolumeIndex(root, m) {
		t.Fatal("substituted index accepted")
	}
}
