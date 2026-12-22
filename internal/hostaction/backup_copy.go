package hostaction

import "regexp"

const BackupVolumeFile = "registered-userdata.json"
const BackupVolumeMaxBytes = 8 << 20

var backupDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

const ActionBackupCopy = "backup.copy"
const BackupCopySchema = "anas.host-action.backup-copy/v1"

type BackupCopyParameters struct {
	VolumeDigest string `json:"volume_digest,omitempty"`
	Schema       string `json:"schema"`
	WorkspaceID  string `json:"workspace_id"`
	TargetID     string `json:"target_id"`
	BackupID     string `json:"backup_id"`
	Direction    string `json:"direction"`
	Tree         string `json:"tree"`
}

var backupCopyID = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[a-f0-9]{8}$`)

func DecodeBackupCopyParameters(body []byte) (BackupCopyParameters, error) {
	var p BackupCopyParameters
	if strictDecode(body, &p) != nil || p.Schema != BackupCopySchema || !runtimeWorkspaceID.MatchString(p.WorkspaceID) || !runtimeWorkspaceID.MatchString(p.TargetID) || !backupCopyID.MatchString(p.BackupID) || !p.validOperation() {
		return BackupCopyParameters{}, ErrRequest
	}
	return p, nil
}

func (p BackupCopyParameters) validOperation() bool {
	if p.Direction == "restore" && p.Tree == "userdata" {
		return backupDigest.MatchString(p.VolumeDigest)
	}
	if p.VolumeDigest != "" {
		return false
	}
	if p.Direction == "rebind" {
		return p.Tree == "samba_fs"
	}
	return (p.Direction == "save" || p.Direction == "restore") && (p.Tree == "data" || p.Tree == "userdata")
}
