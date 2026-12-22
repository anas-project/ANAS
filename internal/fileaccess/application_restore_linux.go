package fileaccess

import (
	"encoding/json"
	"os"

	"golang.org/x/sys/unix"
)

// RebindRestoredApplication is only for an offline, restored copy. It never
// claims an unrecorded directory, repairs permissions or grants a new mount.
// The normal preparation path still requires a newly authorized receipt.
func RebindRestoredApplication(state, config *os.File, consumer, instance, anchor string, controller uint32) error {
	if os.Geteuid() != 0 || !validID(controller) {
		return ErrUnverified
	}
	r, ok, err := readApplicationRecord(config)
	if err != nil || !ok || r.Version != 1 || r.Phase != "prepared" || r.Consumer != consumer || r.Instance != instance || r.Anchor != anchor || r.ControllerUID != controller || !validID(r.ControllerGID) || r.State.Inode == 0 || r.Config.Inode == 0 || r.State == r.Config || r.IPC.Inode == 0 {
		return ErrUnverified
	}
	set, err := readRuntimeAt(int(config.Fd()), "runtime-binding.json", unix.RESOLVE_NO_XDEV)
	if err != nil || set.Consumer != consumer || set.ControllerUID != controller || len(set.Bindings) == 0 {
		return ErrUnverified
	}
	for _, b := range set.Bindings {
		id := b.Result.Identity
		if b.Request.Spec.Actor != anchor || id.Anchor != anchor || id.Authority != r.Authority || id.Principal != r.Principal || id.UID != r.UID || id.GID != r.GID || id.UID == controller {
			return ErrUnverified
		}
	}
	acl := applicationACL(7, map[uint32]uint16{controller: 5, r.UID: 5})
	if checkApplicationDirectory(state, r.UID, r.GID, 0700, nil, nil) != nil || checkApplicationDirectory(config, 0, 0, 0750, acl, nil) != nil {
		return ErrUnverified
	}
	s, c := applicationObject(int(state.Fd())), applicationObject(int(config.Fd()))
	if s.Inode == 0 || c.Inode == 0 || s == c {
		return ErrUnverified
	}
	if r.State == s && r.Config == c {
		return nil
	}
	r.State, r.Config = s, c
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return replaceApplicationFile(config, applicationRecordName, body, nil)
}
