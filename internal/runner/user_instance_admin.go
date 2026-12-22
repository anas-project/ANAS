package runner

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// Admin commands use a daemon-selected Docker ID and the generation shown
// in the console. No stop, disable or enable operation removes any files.
func AdministerWorkspaceInstances(ctx context.Context, workspace string, q userinstance.AdminRequest) ([]userinstance.AdminEntry, error) {
	if !q.Valid() {
		return nil, errInstanceRegistry
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	unlock, verify, err := acquireManagedRuntimeLock(ctx, workspace)
	if err != nil {
		return nil, err
	}
	defer unlock()
	s := workspaceManagedInstances{workspace: workspace}
	a, m, err := s.loadManagedDeployment(ctx, q.Deployment, false)
	if err != nil {
		return nil, err
	}
	rows := []userinstance.AdminEntry{}
	for module, mod := range a.reg {
		u := mod.UserInstance
		if u == nil || u.Guard == nil && u.OIDC == nil || q.Action != "list" && module != q.Module {
			continue
		}
		raw, err := registryAccess(ctx, workspace, module, registryChange{ExistingOnly: true})
		if err != nil {
			return nil, err
		}
		reg, err := userinstance.DecodeRegistry(raw, module)
		if err != nil {
			return nil, err
		}
		env := a.moduleEnv(mod.SourceDir)
		project, err := composeProjectName(module, env)
		if err != nil || a.ensureComposeProjectOwnerBounded(ctx, project) != nil {
			return nil, errInstanceRegistry
		}
		for owner, r := range reg.People {
			if q.Action != "list" && q.Instance != r.ID {
				continue
			}
			policy, err := u.ResolvePolicy(nil, r.Policy)
			if err != nil {
				return nil, err
			}
			row := userinstance.AdminEntry{DefaultOnly: r.DefaultOnly, Module: module, Owner: owner, Instance: r.ID, Deployment: m.ID, Policy: policy, State: r.Stage, Access: "unknown", Disabled: r.Disabled, ManualStop: r.ManualStop, LastVisit: r.LastVisit}
			if r.Disabled || !u.AllowsAnchor(owner) {
				row.Access = "denied"
			}
			if u.OIDC != nil && q.Action == "list" && row.Access == "unknown" && a.verifyDashboardAccess(ctx, m, module, owner) == nil {
				row.Access = "allowed"
			}
			if u.Guard != nil && q.Action == "list" && row.Access == "unknown" && a.verifyGuardedServices(ctx, m, module) == nil {
				request, err := a.instanceFileRequest(module, m.ID, owner, u.Service, "instance_identity", u.ForAnchor(owner).Files[0])
				if err == nil {
					if _, err := a.fileAccessResourceAtDeployment(request, a.artifactRoot, "inspect_identity", false, m.ID); err == nil {
						row.Access = "allowed"
					}
				}
			}
			current := mod
			var observed managedContainerObservation
			var hash string
			// Incomplete enrollment has no start authority. It can still be
			// suspended without selecting any container for a Docker action.
			if r.Stage == "ready" {
				hash, _, err = s.resolveGuardedControl(ctx, a, m, &current, r.ID, project, false)
				if err == nil {
					observed, err = a.observeManagedContainerHash(ctx, current, env, project, current.ManagedInstances.Instances[r.ID], hash)
				}
				if err != nil {
					if q.Action != "list" {
						return nil, err
					}
					row.State = "unknown"
					rows = append(rows, row)
					continue
				}
				row.State = observed.State
			}
			row.Generation = adminGeneration(r, observed)
			if q.Action == "list" {
				if observed.State == "running" {
					mem, err := a.managedDockerOutput(ctx, env, "stats", "--no-stream", "--format", "{{.MemUsage}}", observed.ID)
					if err == nil {
						row.Memory = strings.TrimSpace(strings.SplitN(string(mem), "/", 2)[0])
					}
				}
				rows = append(rows, row)
				continue
			}
			if verify() != nil || ctx.Err() != nil {
				return nil, errInstanceRegistry
			}
			r, err = adminTransition(r, observed, q)
			if err != nil {
				return nil, err
			}
			if r.Stage == "deleting" {
				return rows, a.deleteInstance(ctx, mod, env, project, owner, r, reg, raw, verify)
			}
			reg.People[owner] = r
			next, err := json.Marshal(reg)
			if err != nil {
				return nil, err
			}
			if _, err = registryAccess(ctx, workspace, module, registryChange{ExistingOnly: true, Previous: raw, Update: next}); err != nil {
				return nil, err
			}
			if r.Stage == "ready" && (q.Action == "disable" || q.Action == "stop") {
				if err := a.stopVerifiedEngine(ctx, current, env, project, r.ID, hash, observed); err != nil {
					return nil, err
				}
			}
			return rows, nil
		}
	}
	if q.Action != "list" || verify() != nil {
		return nil, errInstanceRegistry
	}
	slices.SortFunc(rows, func(a, b userinstance.AdminEntry) int {
		return strings.Compare(a.Module+"/"+a.Owner, b.Module+"/"+b.Owner)
	})
	return rows, nil
}

func (a *app) stopVerifiedEngine(ctx context.Context, current Module, env map[string]string, project, id, hash string, observed managedContainerObservation) error {
	service := current.ManagedInstances.Instances[id]
	if observed.State == "running" {
		if _, err := a.managedDockerOutput(ctx, env, "stop", "--timeout", "30", observed.ID); err != nil {
			return err
		}
	}
	after, err := a.observeManagedContainerHash(ctx, current, env, project, service, hash)
	if err != nil || after.ID != observed.ID || after.PID != 0 || (after.State != "exited" && after.State != "created") {
		return fileaccess.ErrUnverified
	}
	return nil
}

// Docker start time does not change when an administrator disables a
// stopped engine. Include the registration in the confirmation as well.
func adminGeneration(r userinstance.Record, observed managedContainerObservation) string {
	body, _ := json.Marshal(r)
	return fmt.Sprintf("%x", sha256.Sum256(append(body, observed.generation()+"/"+observed.State...)))
}

func adminTransition(r userinstance.Record, observed managedContainerObservation, q userinstance.AdminRequest) (userinstance.Record, error) {
	if q.Instance != r.ID || q.Generation != adminGeneration(r, observed) {
		return r, errInstanceRegistry
	}
	if r.Stage == "deleting" && q.Action != "delete" {
		return r, errInstanceRegistry
	}
	switch q.Action {
	case "delete":
		if !q.Valid() || !r.Disabled || !r.ManualStop || r.Engine == nil || r.Stage != "deleting" && (r.Stage != "ready" || observed.ID != r.Engine.Container || observed.PID != 0 || observed.State != "exited" && observed.State != "created") {
			return r, errInstanceRegistry
		}
		r.Stage = "deleting"
	case "restrict", "unrestrict":
		if r.Stage != "ready" || observed.PID != 0 || (observed.State != "exited" && observed.State != "created") {
			return r, errInstanceRegistry
		}
		r.DefaultOnly = q.Action == "restrict"
		if r.DefaultOnly {
			r.Policy = ""
		}
	case "disable":
		r.Disabled = true
		r.ManualStop = true
	case "enable":
		r.Disabled = false
	case "stop":
		if r.Stage != "ready" {
			return r, errInstanceRegistry
		}
		r.ManualStop = true
	default:
		return r, errInstanceRegistry
	}
	return r, nil
}

// The workspace lock spans confirmation, the durable deletion marker and
// cleanup. A retry after a lost Docker response may find no container.
func (a *app) deleteInstance(ctx context.Context, mod Module, env map[string]string, project, owner string, r userinstance.Record, reg userinstance.Registry, raw []byte, verify func() error) error {
	original, ok := reg.People[owner]
	if !ok || r.Stage != "deleting" || !original.Disabled || original.ID != r.ID || r.Engine == nil || mod.Name != reg.Module {
		return errInstanceRegistry
	}
	var service string
	if mod.UserInstance.OIDC != nil {
		service = dashboardService(mod.UserInstance, r.ID)
	} else {
		intent, err := userinstance.FileIntent(mod.UserInstance, owner, r.ID)
		if err != nil {
			return err
		}
		service = intent.Service
	}
	save := func() error {
		next, err := json.Marshal(reg)
		if err != nil || verify() != nil || ctx.Err() != nil {
			return errInstanceRegistry
		}
		if _, err = registryAccess(ctx, a.workspace, mod.Name, registryChange{ExistingOnly: true, Previous: raw, Update: next}); err != nil {
			return err
		}
		raw = next
		return nil
	}
	if original.Stage != "deleting" {
		reg.People[owner] = r
		if err := save(); err != nil {
			return err
		}
	}
	ids := func() (string, error) {
		body, err := a.managedDockerOutput(ctx, env, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label=com.docker.compose.project="+project, "--filter", "label=com.docker.compose.service="+service)
		return strings.TrimSpace(string(body)), err
	}
	id, err := ids()
	if err != nil {
		return err
	}
	if id != "" {
		c, err := a.stoppedEngine(ctx, mod, env, service, r.Engine)
		if err != nil || c.ID != id || id != r.Engine.Container || verify() != nil {
			return errInstanceRegistry
		}
		if _, err = a.managedDockerOutput(ctx, env, "rm", id); err != nil {
			return err
		}
	}
	if remaining, err := ids(); err != nil || remaining != "" || verify() != nil || ctx.Err() != nil {
		return errInstanceRegistry
	}
	if mod.UserInstance.OIDC != nil {
		if err := a.removeDashboardBridges(ctx, mod, env, project, r.ID); err != nil {
			return err
		}
	}
	if err := removePrivateInstance(a.workspace, mod.Name, r.ID); err != nil {
		return err
	}
	delete(reg.People, owner)
	return save()
}
