package runner

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/config"
	"github.com/anas-project/ANAS/internal/consoleconfig"
	"github.com/anas-project/ANAS/internal/deployment"
)

const restorePublicationKey = "pending_backup_publication"

// Callers own the target runtime lock through both data installation and
// activation. Retrying the same publication must not replace the data again.
func restoreAndPublish(ctx context.Context, workspace, dest string, m *backupManifest, all []backupManifest, jsonMode bool, copier *registeredBackupCopy, moduleRoot string) (*backupRestoreOutcome, error) {
	base := stateDir(workspace)
	active, e := loadActiveState(base)
	if e != nil {
		return nil, e
	}
	var pending string
	source := active.ActiveDeployment
	if source == "" && active.RuntimeStatus == "stopped" && deployment.ValidateID(m.DeploymentID) == nil && exists(deploymentStatePath(base, m.DeploymentID)) {
		source = m.DeploymentID
	}
	if source != "" {
		s, e := loadDeploymentState(base, source)
		if e != nil {
			return nil, e
		}
		pending, _ = s.FailureDetail[restorePublicationKey].(string)
	}
	var out *backupRestoreOutcome
	if pending == "" {
		out, e = restoreBackupWithCopy(workspace, dest, m, all, jsonMode, copier, true)
		if e != nil {
			return nil, e
		}
	} else {
		if source != m.DeploymentID || active.RuntimeStatus != "stopped" {
			return nil, preconditionErrorf("restore_failed", "pending deployment changed")
		}
		key, e := restorePublicationIdentity(workspace, dest, m)
		if e != nil || pending != key {
			return nil, preconditionErrorf("restore_failed", "pending backup, destination or restored configuration changed")
		}
		if active.ActiveDeployment == "" {
			if foreign, e := deploymentWorkspaceIsForeign(base, source); e != nil || !foreign {
				return nil, preconditionErrorf("restore_failed", "unexpected detached source")
			}
			active.ActiveDeployment = source
			if e := saveActiveState(base, active); e != nil {
				return nil, e
			}
		}
		out = &backupRestoreOutcome{Workspace: workspace, BackupID: m.BackupID, Mode: m.Mode, DeploymentID: m.DeploymentID, Verify: verifyRestoredWorkspace(workspace, m)}
	}
	if !out.Verify.OK {
		return nil, preconditionErrorf("restore_failed", "restored workspace verification failed")
	}
	if e = bindRestoreServices(workspace, copier, deploymentArtifactDir(base, m.DeploymentID), m.DeploymentID, "verify"); e != nil {
		return nil, preconditionErrorf("restore_binding_failed", "controller grant changed: %v", e)
	}
	service := newCLIDeploymentPlanService(workspace, workspaceConfigPath(workspace), moduleRoot, nil)
	service.jsonMode = jsonMode
	emitProgress(jsonMode, "restore-apply", 0, 1, "deployments")
	if _, e = service.planLocked(ctx); e != nil {
		return nil, failuref("restore_plan_failed", "restored data retained, publication plan failed: %v", e)
	}
	result, e := service.applyLocked(ctx, application.ApplyRequest{Confirmed: true, NoSnapshot: true}, true)
	if e != nil {
		// A late failure may follow the active pointer write. Shut down only
		// the new local deployment, never a foreign artifact from the backup.
		now, readErr := loadActiveState(base)
		if readErr != nil {
			return nil, failuref("restore_failed", "cannot verify activation after failure: %v", readErr)
		}
		if now.ActiveDeployment == "" {
			now.ActiveDeployment = m.DeploymentID
			now.RuntimeStatus = "stopped"
			if err := saveActiveState(base, now); err != nil {
				return nil, err
			}
		} else if now.ActiveDeployment != m.DeploymentID {
			if stopErr := stopActiveDeployment(base); stopErr != nil {
				return nil, failuref("restore_failed", "new deployment shutdown not confirmed: %v", stopErr)
			}
			now.ActiveDeployment = m.DeploymentID
			now.RuntimeStatus = "stopped"
			now.PreviousDeployments = removeString(now.PreviousDeployments, m.DeploymentID)
			if err := saveActiveState(base, now); err != nil {
				return nil, err
			}
		}
		return nil, failuref("restore_apply_failed", "restored data retained, publication failed: %v", e)
	}
	out.DeploymentID = result.DeploymentID
	out.NextSteps = []string{}
	out.Restored = append(out.Restored, "apply")
	return out, nil
}

func restorePublicationIdentity(workspace, dest string, m *backupManifest) (string, error) {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode([]any{workspace, dest, m}); err != nil {
		return "", err
	}
	for _, path := range []string{workspaceConfigPath(workspace), projectLockPath(workspaceConfigPath(workspace)), filepath.Join(stateDir(workspace), "secrets.yml")} {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%x", sha256.Sum256(b))
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Bind controllers only to a dedicated grant from the destination host.
// The backup cannot choose the service token directory on a new machine.
func bindRestoreServices(workspace string, c *registeredBackupCopy, artifact, expectedID, phase string) error {
	manifest, e := readDeploymentManifest(artifact, expectedID)
	if e != nil {
		return e
	}
	var host *consoleconfig.Config
	path := workspaceConfigPath(workspace)
	for name, mod := range manifest.Modules {
		if mod.UserInstance == nil {
			continue
		}
		if host == nil {
			if c != nil && c.authority != nil {
				host = c.authority
			} else {
				cfg, e := consoleconfig.LoadService("/etc/anas/anasd.yml")
				if e != nil {
					return e
				}
				host = &cfg
			}
		}
		id, dir, e := restoreServiceGrant(host, workspace, name, mod.UserInstance.Guard != nil)
		if e != nil {
			return e
		}
		if c != nil && c.workspaceID != id {
			return fmt.Errorf("no unique dedicated controller grant for %s", name)
		}
		if phase == "verify" {
			fields, e := config.Settings(path)
			prefix := "modules." + name + ".config.service_api_"
			if e != nil || fields[prefix+"workspace"] != id || fields[prefix+"credentials_dir"] != dir {
				return fmt.Errorf("mismatched controller grant for %s", name)
			}
		}
		if phase != "install" {
			continue
		}
		for key, value := range map[string]string{"service_api_workspace": id, "service_api_credentials_dir": dir} {
			if e = config.SetString(path, []string{"modules", name, "config", key}, value); e != nil {
				return e
			}
		}
	}
	if host != nil && phase == "install" {
		return writeManagedConfigState(workspace, "backup-restore")
	}
	return nil
}
func restoreServiceGrant(host *consoleconfig.Config, ws, name string, guarded bool) (string, string, error) {
	id, dir := "", ""
	if host != nil && host.ServiceAPI != nil && filepath.IsAbs(host.ServiceAPI.Directory) {
		for _, w := range host.Workspaces {
			if w.Path == ws {
				if guarded && (!host.HostActions || w.RuntimeFileAccessRoot != userDataDir(ws)) {
					return "", "", fmt.Errorf("missing registered userdata root for %s", name)
				}
				id = w.ID
			}
		}
		for _, cl := range host.ServiceAPI.Clients {
			if !cl.Enabled || len(cl.Grants) != 1 {
				continue
			}
			g := cl.Grants[0]
			if id != "" && g.Workspace == id && g.Permission == "runtime.instances.control" && len(g.Resources) == 1 && g.Resources[0] == name {
				if dir != "" {
					return "", "", fmt.Errorf("ambiguous grant")
				}
				dir = filepath.Join(host.ServiceAPI.Directory, cl.ID)
			}
		}
	}
	if dir == "" {
		return "", "", fmt.Errorf("missing controller grant")
	}
	return id, dir, nil
}

func requireNoPendingPublication(base string) error {
	active, e := loadActiveState(base)
	if e != nil || active.ActiveDeployment == "" {
		return e
	}
	state, e := loadDeploymentState(base, active.ActiveDeployment)
	if e != nil {
		return e
	}
	if state.FailureDetail[restorePublicationKey] != nil {
		return preconditionErrorf("restore_publication_pending", "retry the confirmed backup restore before starting services")
	}
	return nil
}
