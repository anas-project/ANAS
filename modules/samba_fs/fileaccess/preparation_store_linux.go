//go:build linux

package fileaccess

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	access "github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/securefs"
	"golang.org/x/sys/unix"
)

const (
	preparationStoreName  = "homes.json"
	preparationStoreLimit = 4 << 20
	preparationStageName  = ".anas-preparing-"
)

type preparationObject struct {
	Device uint64 `json:"device"`
	Inode  uint64 `json:"inode"`
}

type pendingPersonalDirectory struct {
	Object  preparationObject `json:"object"`
	Staging string            `json:"staging"`
}

type preparationHome struct {
	RenameTo string                              `json:"rename_to,omitempty"`
	Claim    HomeClaim                           `json:"claim"`
	Phase    string                              `json:"phase"`
	Pending  map[string]pendingPersonalDirectory `json:"pending"`
}

type preparationCatalog struct {
	Version int                         `json:"version"`
	Homes   map[string]preparationHome  `json:"homes"`
	Shares  map[string]preparationShare `json:"shares,omitempty"`
}

type preparationStore struct {
	catalog  preparationCatalog
	original []byte
	object   preparationObject
	exists   bool
}

func (s *preparationSession) loadStore(create bool) (*preparationStore, error) {
	body, object, err := s.readStore()
	if errors.Is(err, unix.ENOENT) && create {
		return &preparationStore{catalog: preparationCatalog{Version: 1, Homes: map[string]preparationHome{}}}, nil
	}
	if err != nil {
		return nil, preparationBlocked("ownership records are unavailable")
	}
	var catalog preparationCatalog
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&catalog) != nil {
		return nil, preparationBlocked("ownership records are invalid")
	}
	canonical, err := canonicalPreparationCatalog(catalog)
	if err != nil || !bytes.Equal(body, canonical) {
		// Exact canonical encoding also rejects duplicate keys, null maps and
		// missing numeric fields, including an omitted device with zero value.
		return nil, preparationBlocked("ownership records are not canonical")
	}
	return &preparationStore{catalog: catalog, original: body, object: object, exists: true}, nil
}

func (s *preparationSession) readStore() ([]byte, preparationObject, error) {
	file, err := openPreparationFile(s.state, preparationStoreName, unix.O_RDONLY, 0)
	if err != nil {
		return nil, preparationObject{}, err
	}
	defer file.Close()
	st, err := inspectPreparationRecord(file)
	if err != nil || st.Size < 0 || st.Size > preparationStoreLimit {
		return nil, preparationObject{}, preparationBlocked("ownership record metadata is invalid")
	}
	body, err := io.ReadAll(io.LimitReader(file, preparationStoreLimit+1))
	if err != nil || len(body) > preparationStoreLimit || int64(len(body)) != st.Size {
		return nil, preparationObject{}, preparationBlocked("ownership record could not be read")
	}
	after, err := inspectPreparationRecord(file)
	if err != nil || st.Size != after.Size || st.Ctim != after.Ctim ||
		checkPreparationName(s.state, preparationStoreName, file) != nil {
		return nil, preparationObject{}, preparationBlocked("ownership record changed while being read")
	}
	return body, preparationObject{Device: uint64(st.Dev), Inode: st.Ino}, nil
}

func (s *preparationSession) saveStore(ctx context.Context, store *preparationStore) error {
	body, err := canonicalPreparationCatalog(store.catalog)
	if err != nil {
		return err
	}
	unchanged := func() error {
		if err := s.check(ctx); err != nil {
			return err
		}
		current, object, err := s.readStore()
		if !store.exists && errors.Is(err, unix.ENOENT) {
			return nil
		}
		if err != nil || !store.exists || object != store.object || !bytes.Equal(current, store.original) {
			return preparationBlocked("ownership store changed outside its lock")
		}
		return nil
	}
	if err := unchanged(); err != nil {
		return err
	}
	name, err := preparationRandomName(".store-")
	if err != nil {
		return err
	}
	file, err := openPreparationFile(s.state, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL, 0600)
	if err != nil {
		return preparationBlocked("ownership record staging failed")
	}
	defer file.Close()
	defer unix.Unlinkat(int(s.state.Fd()), name, 0)
	if file.Chmod(0600) != nil || securefs.WriteAll(file, body) != nil || file.Sync() != nil {
		return preparationBlocked("ownership record is not durable")
	}
	st, err := inspectPreparationRecord(file)
	if err != nil || checkPreparationName(s.state, name, file) != nil {
		return preparationBlocked("ownership record staging changed")
	}
	if err := unchanged(); err != nil {
		return err
	}
	if unix.Renameat(int(s.state.Fd()), name, int(s.state.Fd()), preparationStoreName) != nil || s.state.Sync() != nil {
		return preparationBlocked("ownership record commit is uncertain")
	}
	if err := checkPreparationName(s.state, preparationStoreName, file); err != nil {
		return err
	}
	store.original, store.object, store.exists = body, preparationObject{Device: uint64(st.Dev), Inode: st.Ino}, true
	return s.check(ctx)
}

func canonicalPreparationCatalog(catalog preparationCatalog) ([]byte, error) {
	if catalog.Version != 1 || catalog.Homes == nil {
		return nil, preparationBlocked("ownership record version is unsupported")
	}
	for name, share := range catalog.Shares {
		if err := share.validate(name); err != nil {
			return nil, err
		}
	}
	paths := make(map[string]bool, len(catalog.Homes))
	for anchor, home := range catalog.Homes {
		claim := home.Claim
		id := access.Identity{Anchor: claim.Anchor, Authority: claim.Authority, Principal: claim.Principal,
			UID: claim.UID, GID: claim.GID, Groups: []uint32{}}
		name := strings.TrimPrefix(claim.Relative, "Home/")
		if anchor != claim.Anchor || id.Validate() != nil || !validHomeLabel(name) ||
			claim.Relative != "Home/"+name || paths[claim.Relative] || claim.Inode == 0 ||
			access.ValidateSourcePath("/userdata/"+claim.Relative, "/userdata") != nil ||
			(home.Phase != "pending" && home.Phase != "prepared") || home.Pending == nil ||
			len(home.Pending) > 3 || home.Phase == "pending" && len(home.Pending) != 0 {
			return nil, preparationBlocked("ownership record binding is invalid")
		}
		paths[claim.Relative] = true
		if home.RenameTo != "" {
			name := strings.TrimPrefix(home.RenameTo, "Home/")
			if home.Phase != "prepared" || len(home.Pending) != 0 || !validHomeLabel(name) || home.RenameTo != "Home/"+name || paths[home.RenameTo] || access.ValidateSourcePath("/userdata/"+home.RenameTo, "/userdata") != nil {
				return nil, preparationBlocked("invalid pending Home rename")
			}
			paths[home.RenameTo] = true
		}
		for directory, pending := range home.Pending {
			if (directory != "Downloads" && directory != "Documents" && directory != "Media") ||
				pending.Object.Inode == 0 || !validPreparationStagingName(pending.Staging) {
				return nil, preparationBlocked("pending directory record is invalid")
			}
		}
	}
	body, err := json.Marshal(catalog)
	if err != nil || len(body)+1 > preparationStoreLimit {
		return nil, preparationBlocked("ownership store exceeds its limit")
	}
	return append(body, '\n'), nil
}

func preparationRandomName(prefix string) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", preparationBlocked("directory staging name is unavailable")
	}
	return prefix + hex.EncodeToString(random[:]), nil
}

func validPreparationStagingName(name string) bool {
	if !strings.HasPrefix(name, preparationStageName) || len(name) != len(preparationStageName)+32 {
		return false
	}
	raw := strings.TrimPrefix(name, preparationStageName)
	value, err := hex.DecodeString(raw)
	return err == nil && hex.EncodeToString(value) == raw
}

func preparationObjectOf(file *os.File) (preparationObject, error) {
	var st unix.Stat_t
	if unix.Fstat(int(file.Fd()), &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFDIR || st.Ino == 0 {
		return preparationObject{}, preparationBlocked("directory object is unavailable")
	}
	return preparationObject{Device: uint64(st.Dev), Inode: st.Ino}, nil
}
