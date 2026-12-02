package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	samba "github.com/anas-project/ANAS/modules/samba_fs/fileaccess"
)

// rebindRestoredFileOwnership lets the Samba file Provider re-verify its
// recorded Homes and shared directories after a restore. A restore recreates
// them with new device numbers; without this every Home would be refused.
// The Provider checks each recorded path and owner before updating anything.
func rebindRestoredFileOwnership(ctx context.Context, workspace string) error {
	state := filepath.Join(dataDir(workspace), "samba_fs", "var", "anas-file-access")
	if _, err := os.Lstat(filepath.Join(state, "homes.json")); os.IsNotExist(err) {
		return nil
	}
	if _, err := samba.RebindRestored(ctx, filepath.Join(userDataDir(workspace), "samba_fs"), state); err != nil {
		return fmt.Errorf("refresh restored Home ownership records: %w", err)
	}
	return nil
}
