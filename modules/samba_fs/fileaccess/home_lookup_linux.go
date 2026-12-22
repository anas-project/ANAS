//go:build linux

package fileaccess

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// ErrHomeUnknown means the Provider has no ownership record for the anchor.
var ErrHomeUnknown = errors.New("Home has no ownership record")

// ReadHomeClaim reads the Provider's ownership record for one anchor without
// taking its preparation lock or changing anything. Callers (the host's
// usage-limit action) must still open the recorded Home themselves and check
// its device and inode against the claim before acting on it.
func ReadHomeClaim(stateRoot, anchor string) (HomeClaim, error) {
	file, err := os.OpenFile(filepath.Join(stateRoot, preparationStoreName), os.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return HomeClaim{}, err
	}
	defer file.Close()
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFREG || st.Uid != 0 || st.Mode&0022 != 0 || st.Size > preparationStoreLimit {
		return HomeClaim{}, preparationBlocked("ownership record metadata is invalid")
	}
	body, err := io.ReadAll(io.LimitReader(file, preparationStoreLimit+1))
	if err != nil || len(body) > preparationStoreLimit {
		return HomeClaim{}, preparationBlocked("ownership record could not be read")
	}
	var catalog preparationCatalog
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&catalog) != nil {
		return HomeClaim{}, preparationBlocked("ownership records are invalid")
	}
	record, ok := catalog.Homes[anchor]
	if !ok || record.Claim.Anchor != anchor {
		return HomeClaim{}, ErrHomeUnknown
	}
	if record.RenameTo != "" {
		return HomeClaim{}, preparationBlocked("Home rename pending")
	}
	return record.Claim, nil
}
