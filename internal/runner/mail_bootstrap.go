package runner

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/directorymail"
)

// The published Samba hook persists this reference in its completion marker.
// It identifies an empty initial state, never a restorable deployment snapshot.
const freshMailBaseline = "fresh-empty-v1"

const mailBaselineSetting = "modules.samba_dc.config.mail_initial_snapshot_id"

// checkFreshMailWorkspace accepts a workspace that never completed a
// deployment and holds no data ANAS did not write itself. Failed attempts keep
// their records and directories: a prepared deployment binds those directories
// and can still be applied by ID. So the check tolerates them instead:
//   - a tree of directories without any file is empty;
//   - files are accepted only after a failed activation that was itself
//     prepared with the fresh baseline, because this check passed before it
//     could write anything. The Samba import resumes under the same marker.
func checkFreshMailWorkspace(workspace string) error {
	active, err := WorkspaceHasActiveDeployment(workspace)
	if err != nil || active || workspaceSettingsApplied(workspace) {
		return errors.New("mail bootstrap requires a never-deployed workspace")
	}
	for _, path := range []string{dataDir(workspace), userDataDir(workspace), filepath.Join(stateDir(workspace), "deployments")} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() {
			return errors.New("mail bootstrap requires real workspace directories")
		}
	}
	resumed, err := unfinishedMailBootstrap(stateDir(workspace))
	if err != nil || resumed {
		return err
	}
	for _, path := range []string{dataDir(workspace), userDataDir(workspace)} {
		// WalkDir does not follow symlinks; one counts as an existing file.
		if err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				err = errors.New("mail bootstrap requires data and userdata without files")
			}
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// unfinishedMailBootstrap reports whether a failed first attempt started from
// the fresh baseline.
func unfinishedMailBootstrap(base string) (bool, error) {
	attempts, err := failedFirstAttempts(base)
	if err != nil {
		return false, err
	}
	for _, manifest := range attempts {
		if manifest.Settings[mailBaselineSetting].Fingerprint == hashSetting(freshMailBaseline) {
			return true, nil
		}
	}
	return false, nil
}

// failedFirstAttempts returns the deployments that failed while activating in
// a workspace where none ever became active. It rejects any other history, so
// data in such a workspace cannot come from a completed or restored deployment.
func failedFirstAttempts(base string) ([]*deploymentManifest, error) {
	states, err := listDeploymentStates(base)
	if err != nil {
		return nil, err
	}
	statuses := map[string]string{}
	for _, state := range states {
		restoring := state.FailureDetail[dataRestoreGuardKey] != nil
		if state.Status != "ready" && state.Status != "failed" || state.ActivatedAt != "" || restoring {
			return nil, errors.New("the workspace has completed or restored deployments")
		}
		statuses[state.ID] = state.Status
	}
	artifacts, err := os.ReadDir(filepath.Join(base, "deployments"))
	if err != nil {
		return nil, err
	}
	var failed []*deploymentManifest
	for _, artifact := range artifacts {
		status, recorded := statuses[artifact.Name()]
		if !recorded {
			return nil, errors.New("the workspace has a deployment without a record")
		}
		if status != "failed" {
			continue
		}
		manifest, err := loadDeploymentManifest(filepath.Join(base, "deployments", artifact.Name()))
		if err != nil {
			return nil, err
		}
		failed = append(failed, manifest)
	}
	return failed, nil
}

// Called under the configuration lock on both validation and save. Never
// derive a snapshot reference for an import into an existing directory.
func prepareBootstrapMail(workspace string, doc application.ConfigDocument) error {
	modules, _ := doc["modules"].(map[string]any)
	selected := doc.ModuleSelected("mail")
	samba, _ := modules["samba_dc"].(map[string]any)
	params, _ := samba["config"].(map[string]any)
	if !selected {
		if params["mail_initial_snapshot_id"] == freshMailBaseline {
			for _, k := range []string{"mail_directory_enabled", "mail_initial_source_domain", "mail_initial_snapshot_id"} {
				delete(params, k)
			}
		}
		return nil
	}
	if samba == nil || params == nil && samba["config"] != nil {
		return errors.New("missing Samba directory")
	}
	if params == nil {
		params = map[string]any{}
	}
	if ref := params["mail_initial_snapshot_id"]; ref != nil && ref != "" && ref != freshMailBaseline {
		// An operator-managed migration keeps all its explicit inputs.
		return nil
	}
	if err := checkFreshMailWorkspace(workspace); err != nil {
		return err
	}
	env, _ := doc["env"].(map[string]any)
	if env["SAMBA_DC_DOMAIN_ACTION"] == "join" || params["domain_action"] == "join" {
		return errors.New("cannot bootstrap a joined directory")
	}
	global, _ := doc["global"].(map[string]any)
	base, _ := global["base_domain"].(string)
	ad, _ := params["domain"].(string)
	domain, _ := params["mail_domain"].(string)
	if ad == "" {
		ad = base
	}
	domain, err := directorymail.Domain(domain, ad)
	if err != nil {
		return err
	}
	raw, ok := params["mail_management_policy"].(string)
	if !ok && params["mail_management_policy"] != nil {
		return directorymail.ErrDenied
	}
	if raw == "" {
		data, err := json.Marshal(directorymail.Policy{Domains: []string{domain}, Protected: []string{}, MaxAdditional: 2, MaxAliases: 10, CapacityBytes: 2 << 30, SendPerMinute: 30})
		if err != nil {
			return err
		}
		raw = string(data)
	}
	policy, err := directorymail.ParsePolicyJSON(raw)
	if err != nil || !slices.Contains(policy.Domains, domain) {
		return directorymail.ErrDenied
	}
	params["mail_management_policy"] = raw
	params["mail_directory_enabled"] = true
	params["mail_initial_source_domain"] = domain
	params["mail_initial_snapshot_id"] = freshMailBaseline
	samba["config"] = params
	return nil
}

func (a *app) checkMailBaseline() error {
	if a.base == "" || a.env["SAMBA_DC_MAIL_INITIAL_SNAPSHOT_ID"] != freshMailBaseline {
		return nil
	}
	if a.env["SAMBA_DC_DOMAIN_ACTION"] == "join" {
		return errors.New("cannot bootstrap a joined directory")
	}
	appliedAt, applied, err := appliedSettingFingerprints(a.base)
	if err != nil {
		return err
	}
	// Ordinary updates after a successful first activation retain the original
	// marker. They do not initiate a second import.
	if appliedAt != "" && applied[mailBaselineSetting] == hashSetting(freshMailBaseline) {
		return nil
	}
	return checkFreshMailWorkspace(workspaceOf(a.base))
}
