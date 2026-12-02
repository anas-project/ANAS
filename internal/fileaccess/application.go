package fileaccess

import (
	"encoding/json"
	"fmt"
	"regexp"
)

const ApplicationSchema = "anas.file-access-application/v1"

var applicationFileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// ObjectReference is observed by the trusted lifecycle before assigning a
// narrow bind to the preparation container. It is never a user-selected path.
type ObjectReference struct {
	Device uint64 `json:"device" yaml:"device"`
	Inode  uint64 `json:"inode" yaml:"inode"`
}

// ApplicationPlan may only be delivered by Core to a fixed, one-shot helper.
// The helper sees /state, /config and /ipc; it never receives DATA_PATH,
// userdata, a Docker socket, a shell command or another user's directories.
type ApplicationPlan struct {
	Schema        string            `json:"schema"`
	Instance      string            `json:"instance"`
	Runtime       RuntimeSet        `json:"runtime"`
	ControllerGID uint32            `json:"controller_gid"`
	State         ObjectReference   `json:"state"`
	Config        ObjectReference   `json:"config"`
	IPC           ObjectReference   `json:"ipc"`
	Files         map[string][]byte `json:"files"`
}

func ParseApplicationPlan(body []byte) (ApplicationPlan, error) {
	var result ApplicationPlan
	if err := decode(body, &result); err != nil {
		return ApplicationPlan{}, err
	}
	return result, result.Validate()
}

func (p ApplicationPlan) Validate() error {
	if p.Schema != ApplicationSchema || !servicePattern.MatchString(p.Instance) || p.Runtime.Validate() != nil ||
		!validID(p.ControllerGID) || p.State.Inode == 0 || p.Config.Inode == 0 || p.IPC.Inode == 0 ||
		p.State == p.Config || p.State == p.IPC || p.Config == p.IPC || p.Files == nil || len(p.Files) > 16 {
		return fmt.Errorf("%w: application preparation plan", ErrInvalid)
	}
	identity := p.Runtime.Bindings[0].Result.Identity
	if p.Runtime.ControllerUID == identity.UID {
		return fmt.Errorf("%w: application control and file identities must be distinct", ErrInvalid)
	}
	for name, data := range p.Files {
		if !applicationFileName.MatchString(name) || name == "runtime-binding.json" || len(data) > 32<<10 {
			return fmt.Errorf("%w: application configuration file", ErrInvalid)
		}
	}
	body, err := json.Marshal(p)
	if err != nil || len(body) > MaxJSONBytes {
		return fmt.Errorf("%w: application preparation size", ErrInvalid)
	}
	return nil
}
