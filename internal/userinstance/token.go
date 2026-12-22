package userinstance

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/anas-project/ANAS/internal/securefs"
)

var ErrInstanceToken = errors.New("instance credential unavailable")

type credential struct {
	Module string `json:"module"`
	Anchor string `json:"anchor"`
	ID     string `json:"id"`
	Token  string `json:"token"`
}

// ReadToken only reads an existing private projection. A gateway never
// creates credentials, even when a backup is incomplete.
func ReadToken(dir, module, anchor, id string) (string, error) {
	if !ValidID(id) || !ValidAnchor(anchor) || module == "" {
		return "", ErrInstanceToken
	}
	info, err := os.Lstat(dir)
	if err != nil || securefs.ValidateDirectoryInfo(info, "credentials") != nil {
		return "", ErrInstanceToken
	}
	path := filepath.Join(dir, id+".json")
	f, err := securefs.OpenExistingNamedFileReadOnly(path, "credential")
	if err != nil {
		return "", ErrInstanceToken
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 1025))
	var c credential
	if err != nil || len(raw) > 1024 || json.Unmarshal(raw, &c) != nil || c.Module != module || c.Anchor != anchor || c.ID != id || len(c.Token) != 64 {
		return "", ErrInstanceToken
	}
	canonical, _ := json.Marshal(c)
	key, err := hex.DecodeString(c.Token)
	if err != nil || hex.EncodeToString(key) != c.Token || !bytes.Equal(raw, canonical) || securefs.VerifyOpenNamedFile(f, path, "credential") != nil {
		return "", ErrInstanceToken
	}
	return c.Token, nil
}

// EnsureToken runs as the workspace owner under the registration lock.
// Only a registration with no committed fingerprint may issue a new token.
func EnsureToken(dir, module, anchor, id string) (string, error) {
	if !ValidID(id) || !ValidAnchor(anchor) || module == "" {
		return "", ErrInstanceToken
	}
	d, created, err := securefs.OpenDirectory(dir, "credentials")
	if err != nil {
		return "", ErrInstanceToken
	}
	defer d.Close()
	if securefs.SyncCreatedDirectoryEntries(created) != nil {
		return "", ErrInstanceToken
	}
	if _, err := os.Lstat(filepath.Join(dir, id+".json")); errors.Is(err, os.ErrNotExist) {
		var key [32]byte
		rand.Read(key[:])
		if ProjectToken(dir, module, anchor, id, hex.EncodeToString(key[:])) != nil {
			return "", ErrInstanceToken
		}
	}
	return ReadToken(dir, module, anchor, id)
}

// ProjectToken writes an existing credential to the controller's private
// read-only projection. Only the owner-side writer calls this function.
func ProjectToken(dir, module, anchor, id, token string) error {
	key, err := hex.DecodeString(token)
	if !ValidID(id) || !ValidAnchor(anchor) || module == "" || err != nil || len(key) != 32 || hex.EncodeToString(key) != token {
		return ErrInstanceToken
	}
	raw, _ := json.Marshal(credential{module, anchor, id, token})
	if securefs.ReplaceFile(dir, id+".json", raw) != nil {
		return ErrInstanceToken
	}
	return nil
}

func TokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
