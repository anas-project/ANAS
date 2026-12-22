package runner

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"gopkg.in/yaml.v3"
)

const managedOriginsEnv = "ANAS_MANAGED_INSTANCE_ORIGINS"

// Selective retention is explicit, not inferred from a Compose service name.
// The Hook commits its per-instance application input; Core independently
// compares service/network definitions, referenced environment, file intent,
// limits, code/assets and selected Providers before freezing an origin.
func selectiveManagedModule(m deploymentModule) bool {
	return m.RuntimeType == "compose" && m.ManagedInstances.Validate() == nil && m.ManagedInstances.ConfigurationDigests != nil && m.FileAccess != nil && m.RuntimeLimits.Validate() == nil && m.PrivateFiles == nil && len(m.TemporaryDirectories) == 0 && len(m.Providers) == 0 && len(m.LocalAccounts) == 0 && len(m.CredentialProviders) == 0 && len(m.CredentialConsumers) == 0 && m.UseHostLAN == "" && contains(m.Consumes, managedOriginsEnv) && !hookSupportsPhase(m.Hook, "before_stop")
}

func (a *app) freezeManagedInstanceOrigins(target *deploymentManifest) error {
	active, err := loadActiveState(a.base)
	if err != nil {
		return err
	}
	if active.ActiveDeployment == "" || active.RuntimeStatus != "running" {
		return nil
	}
	current, err := loadDeploymentManifest(deploymentArtifactDir(a.base, active.ActiveDeployment))
	if err != nil {
		return err
	}
	oldApp, _, _, err := loadDeploymentApp(a.base, current.ID, a.compose)
	if err != nil {
		return err
	}
	for name, next := range target.Modules {
		previous, exists := current.Modules[name]
		if exists && previous.UserInstance != nil && next.UserInstance != nil {
			next.InstanceOrigins, err = oldApp.guardedOrigins(current, target, name, filepath.Join(a.base, "staging", target.ID, "modules", name))
			if err != nil {
				return err
			}
			target.Modules[name] = next
			continue
		}
		if !exists || !selectiveManagedModule(next) || !selectiveManagedModule(previous) {
			continue
		}
		oldDir := oldApp.reg[name].SourceDir
		newDir := filepath.Join(a.base, "staging", target.ID, "modules", name)
		ids, err := managedRetainCandidates(current, target, name, oldDir, newDir)
		if err != nil {
			return fmt.Errorf("module %s selective comparison could not be verified", name)
		}
		if len(ids) == 0 {
			continue
		}
		state, err := oldApp.loadFileAccessRuntime(oldApp.reg[name])
		if err != nil {
			return fmt.Errorf("module %s current file bindings unavailable for selective update", name)
		}
		next.InstanceOrigins = map[string]deployment.InstanceOrigin{}
		for _, id := range ids {
			origin := previous.InstanceOrigin(current.ID, id)
			set, ok := state.Instances[id]
			if !ok || set.DeploymentID != origin.Deployment {
				return fileaccess.ErrUnverified
			}
			next.InstanceOrigins[id] = origin
		}
		target.Modules[name] = next
		if target.APIVersion != deployment.UserInstanceManifestAPIVersion {
			target.APIVersion = deployment.SelectiveManagedManifestAPIVersion
		}
	}
	return deployment.ValidateInstanceOrigins(target)
}

func managedRetainCandidates(current, target *deploymentManifest, name, oldDir, newDir string) ([]string, error) {
	old, oldOK := current.Modules[name]
	next, nextOK := target.Modules[name]
	if !oldOK || !nextOK || !selectiveManagedModule(old) || !selectiveManagedModule(next) {
		return nil, nil
	}
	if old.Version != next.Version || old.Revision != next.Revision || old.AppVersion != next.AppVersion || !reflect.DeepEqual(old.Dependencies, next.Dependencies) || !reflect.DeepEqual(current.Bindings[name], target.Bindings[name]) || !reflect.DeepEqual(old.ManagedInstances.Instances, next.ManagedInstances.Instances) || old.ManagedInstances.ControllerService != next.ManagedInstances.ControllerService || !reflect.DeepEqual(old.FileAccess, next.FileAccess) {
		return nil, nil
	}
	// A shared free-space floor affects every engine. It is not a one-user update.
	if old.RuntimeLimits.MinFreeBytes != next.RuntimeLimits.MinFreeBytes {
		return nil, nil
	}
	for _, dependency := range old.Dependencies {
		a, ok := current.Modules[dependency]
		b, exists := target.Modules[dependency]
		if !ok || !exists || a.RenderDigest == "" || a.RenderDigest != b.RenderDigest {
			return nil, nil
		}
	}
	a, err := managedStaticAssets(oldDir, name)
	if err != nil {
		return nil, err
	}
	b, err := managedStaticAssets(newDir, name)
	if err != nil {
		return nil, err
	}
	if a != b {
		return nil, nil
	}
	oldEnv, err := parseEnvFile(filepath.Join(oldDir, ".env"))
	if err != nil {
		return nil, err
	}
	newEnv, err := parseEnvFile(filepath.Join(newDir, ".env"))
	if err != nil {
		return nil, err
	}
	var oldDoc, newDoc map[string]any
	for _, item := range []struct {
		dir, file string
		doc       *map[string]any
	}{{oldDir, old.ComposeFile, &oldDoc}, {newDir, next.ComposeFile, &newDoc}} {
		raw, e := os.ReadFile(filepath.Join(item.dir, item.file))
		if e != nil {
			return nil, e
		}
		if yaml.Unmarshal(raw, item.doc) != nil {
			return nil, fileaccess.ErrInvalid
		}
	}
	oldServices, ok := oldDoc["services"].(map[string]any)
	newServices, ok2 := newDoc["services"].(map[string]any)
	if !ok || !ok2 {
		return nil, fileaccess.ErrInvalid
	}
	delete(oldDoc, "services")
	delete(newDoc, "services")
	if !managedRenderedEqual(oldDoc, newDoc, oldEnv, newEnv) {
		return nil, nil
	}
	ids := []string{}
	for id, service := range next.ManagedInstances.Instances {
		if next.ManagedInstances.ConfigurationDigests[id] != old.ManagedInstances.ConfigurationDigests[id] {
			continue
		}
		x, e := old.RuntimeLimits.InstanceDigest(id)
		y, e2 := next.RuntimeLimits.InstanceDigest(id)
		if e != nil || e2 != nil || x != y {
			continue
		}
		serviceA, ok := oldServices[service].(map[string]any)
		serviceB, ok2 := newServices[service].(map[string]any)
		if !ok || !ok2 {
			continue
		}
		// File-backed or externally extended service configuration requires its
		// own provenance model. Never silently treat it as an unchanged engine.
		unsafe := false
		for _, key := range []string{"env_file", "configs", "secrets", "extends", "volumes_from", "links", "depends_on"} {
			if serviceA[key] != nil || serviceB[key] != nil {
				unsafe = true
			}
		}
		if unsafe || !managedRenderedEqual(serviceA, serviceB, oldEnv, newEnv) {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids, nil
}

var managedEnvReference = regexp.MustCompile(`\$(?:\{([A-Za-z_][A-Za-z0-9_]*)(?::[-+?][^}]*)?\}|([A-Za-z_][A-Za-z0-9_]*))`)

func managedRenderedEqual(a, b any, oldEnv, newEnv map[string]string) bool {
	x, e := json.Marshal(a)
	y, e2 := json.Marshal(b)
	if e != nil || e2 != nil || !bytes.Equal(x, y) {
		return false
	}
	// Static text must match before evaluating references. This avoids an
	// ad-hoc Compose evaluator and rejects unsupported interpolation forms.
	text := strings.ReplaceAll(string(x), "$$", "")
	for _, m := range managedEnvReference.FindAllStringSubmatch(text, -1) {
		key := m[1]
		if key == "" {
			key = m[2]
		}
		if key == "ANAS_DEPLOYMENT_ID" || key == "ANAS_MODULE_RUNTIME_STATE_PATH" {
			return false
		}
		v, ok := oldEnv[key]
		w, ok2 := newEnv[key]
		if ok != ok2 || v != w {
			return false
		}
	}
	return !strings.Contains(managedEnvReference.ReplaceAllString(text, ""), "$")
}

func managedStaticAssets(dir, name string) (string, error) {
	mod, err := loadModuleManifest(dir, name)
	if err != nil {
		return "", err
	}
	excluded := map[string]bool{".env": true, mod.ComposeFile: true, mod.InstancesFile: true, mod.UserInstanceFile: true, mod.RuntimeLimitsFile: true, mod.FileAccessFile: true}
	paths := []string{}
	if err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, e := filepath.Rel(dir, path)
		if e != nil {
			return e
		}
		if !d.Type().IsRegular() {
			return fileaccess.ErrInvalid
		}
		if !excluded[filepath.ToSlash(rel)] {
			paths = append(paths, path)
		}
		return nil
	}); err != nil {
		return "", err
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, path := range paths {
		rel, _ := filepath.Rel(dir, path)
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		h.Write([]byte(filepath.ToSlash(rel)))
		h.Write([]byte{0})
		h.Write(raw)
		h.Write([]byte{0})
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (a *app) configureManagedPreservation(current, target *deploymentManifest, candidate *app) error {
	if current == nil || target == nil {
		return nil
	}
	for name, next := range target.Modules {
		if len(next.InstanceOrigins) == 0 {
			continue
		}
		old, ok := current.Modules[name]
		if !ok {
			return managedApplyUnconfirmed(name)
		}
		keep := map[string]bool{}
		if next.UserInstance != nil {
			expected, err := a.guardedOrigins(current, target, name, candidate.reg[name].SourceDir)
			if err != nil || !reflect.DeepEqual(expected, next.InstanceOrigins) {
				return managedApplyUnconfirmed(name)
			}
			for id := range expected {
				keep[id] = true
			}
		} else {
			ids, err := managedRetainCandidates(current, target, name, a.reg[name].SourceDir, candidate.reg[name].SourceDir)
			if err != nil {
				return managedApplyUnconfirmed(name)
			}
			permitted := map[string]bool{}
			for _, id := range ids {
				permitted[id] = true
			}

			for id, origin := range next.InstanceOrigins {
				if !permitted[id] || origin != old.InstanceOrigin(current.ID, id) {
					return managedApplyUnconfirmed(name)
				}
				if _, err := a.verifyFileAccessInstance(a.reg[name], id); err != nil {
					return managedApplyUnconfirmed(name)
				}
				keep[id] = true
			}
		}
		if a.managedPreserve == nil {
			a.managedPreserve = map[string]map[string]bool{}
		}
		if candidate.managedPreserve == nil {
			candidate.managedPreserve = map[string]map[string]bool{}
		}
		a.managedPreserve[name], candidate.managedPreserve[name] = keep, keep
		if old.RenderDigest == next.RenderDigest {
			if a.managedRefreshOnly == nil {
				a.managedRefreshOnly = map[string]bool{}
			}
			if candidate.managedRefreshOnly == nil {
				candidate.managedRefreshOnly = map[string]bool{}
			}
			a.managedRefreshOnly[name], candidate.managedRefreshOnly[name] = true, true
		}
	}
	if len(a.managedPreserve) > 0 {
		a.managedActivationSelection = changedOrRemovedModules(current, target)
		candidate.managedActivationSelection = changedOrAddedModules(current, target)
		for name := range candidate.managedRefreshOnly {
			a.managedActivationSelection = append(a.managedActivationSelection, name)
			candidate.managedActivationSelection = append(candidate.managedActivationSelection, name)
		}
	}
	return nil
}

func (a *app) preservesManagedInstance(module, id string) bool { return a.managedPreserve[module][id] }

// Stop only the changed services; no Compose down, orphan removal or network
// deletion is allowed while another registered instance is retained.
func (a *app) stopManagedSelection(name string) (bool, error) {
	keep := a.managedPreserve[name]
	if len(keep) == 0 {
		return false, nil
	}
	if a.managedRefreshOnly[name] {
		return true, nil
	}
	mod := a.reg[name]
	env := a.moduleEnv(mod.SourceDir)
	services, _, err := temporaryComposeServices(filepath.Join(mod.SourceDir, mod.ComposeFile))
	if err != nil {
		return true, err
	}
	retained := map[string]bool{}
	var prepare string
	if mod.UserInstance != nil {
		if mod.UserInstance.Guard != nil {
			prepare = mod.UserInstance.Guard.PreparationService
		}
	} else {
		prepare = mod.FileAccess.PreparationService
		for id := range keep {
			retained[mod.ManagedInstances.Instances[id]] = true
		}
	}
	selected := []string{}
	for service := range services {
		if !retained[service] && service != prepare {
			selected = append(selected, service)
		}
	}
	sort.Strings(selected)
	if len(selected) == 0 {
		return true, nil
	}
	if err := a.runCompose(mod.SourceDir, name, mod.ComposeFile, env, append([]string{"stop", "--timeout", "30"}, selected...)...); err != nil {
		return true, err
	}
	return true, a.runCompose(mod.SourceDir, name, mod.ComposeFile, env, append([]string{"rm", "--force"}, selected...)...)
}
