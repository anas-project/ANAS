//go:build !linux

package runner

import (
	"errors"
	"os"
	"path/filepath"
)

func rebindBackupInstances(workspace string) error {
	// OIDC-only instances have no file-access preparation records.
	base := filepath.Join(dataDir(workspace), ".user-instances")
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			return errInstanceRegistry
		}
		configs, err := os.ReadDir(filepath.Join(base, entry.Name(), "configs"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if len(configs) > 0 {
			return errors.New("restoring file-access instance ownership requires Linux")
		}
	}
	return nil
}
