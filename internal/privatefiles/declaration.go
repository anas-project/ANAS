// Package privatefiles owns private-file allocation and grants. Applications
// consume frozen grants; usernames and directory names never establish owners.
package privatefiles

import (
	"errors"
	"path"
	"regexp"
	"strings"

	"github.com/anas-project/ANAS/internal/actionabi"
)

const Schema = "anas.private-files/v1"

var ErrInvalid = errors.New("invalid private-file declaration")
var ErrUnavailable = errors.New("private-file ownership or grant unavailable")
var anchorPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
var servicePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

type Grant struct {
	OwnerAnchor string `json:"owner_anchor" yaml:"owner_anchor"`
	StorageID   string `json:"storage_id" yaml:"storage_id"`
	Directory   string `json:"directory" yaml:"directory"`
	Access      string `json:"access" yaml:"access"`
	Service     string `json:"service" yaml:"service"`
	Target      string `json:"target" yaml:"target"`
}
type Declaration struct {
	Schema string  `json:"schema" yaml:"schema"`
	Grants []Grant `json:"grants" yaml:"grants"`
}

func validAnchor(s string) bool {
	return anchorPattern.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}
func (d *Declaration) Validate() error {
	if d == nil || d.Schema != Schema || d.Grants == nil {
		return ErrInvalid
	}
	owners := map[string]string{}
	ids := map[string]string{}
	targets := map[string]bool{}
	for _, g := range d.Grants {
		if !validAnchor(g.OwnerAnchor) || !idPattern.MatchString(g.StorageID) || !namePattern.MatchString(g.Directory) || !servicePattern.MatchString(g.Service) || (g.Access != "read" && g.Access != "write") || !path.IsAbs(g.Target) || path.Clean(g.Target) != g.Target || g.Target == "/" || strings.ContainsAny(g.Target, "\\\x00\r\n$") {
			return ErrInvalid
		}
		if old := owners[g.OwnerAnchor]; old != "" && old != g.StorageID {
			return ErrInvalid
		}
		if old := ids[g.StorageID]; old != "" && old != g.OwnerAnchor {
			return ErrInvalid
		}
		key := g.Service + ":" + g.Target
		if targets[key] {
			return ErrInvalid
		}
		targets[key] = true
		owners[g.OwnerAnchor] = g.StorageID
		ids[g.StorageID] = g.OwnerAnchor
	}
	return nil
}
func Parse(raw []byte) (*Declaration, error) {
	var d Declaration
	if actionabi.DecodeTypedObject(raw, &d) != nil || d.Validate() != nil {
		return nil, ErrInvalid
	}
	return &d, nil
}
func (d *Declaration) Clone() *Declaration {
	if d == nil {
		return nil
	}
	out := *d
	out.Grants = append([]Grant{}, d.Grants...)
	return &out
}
