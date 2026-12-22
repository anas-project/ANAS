package runner

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"github.com/anas-project/ANAS/internal/deployment"
	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/userinstance"
)

// Restore runs under the workspace lock before publishing the active state.
// A restored Docker container and a file receipt cannot be assumed valid on
// the destination. Keep the registration and credential, then use the normal
// authorized retry path. Restore itself never provisions an engine.
func resetRestoredInstances(workspace, deploymentID string) error {
	m, err := loadDeploymentManifest(deploymentArtifactDir(stateDir(workspace), deploymentID))
	if err != nil {
		return err
	}
	for name, mod := range m.Modules {
		if u := mod.UserInstance; u != nil && (u.Guard != nil || u.OIDC != nil) {
			if err := resetRegistryWithTemplate(workspace, name, u.MaxUsers, u); err != nil {
				return err
			}
		}
	}
	return nil
}

func resetRestoredRegistry(workspace, module string, limit int) error {
	return resetRegistryWithTemplate(workspace, module, limit, nil)
}

func resetRegistryWithTemplate(workspace, module string, limit int, u *deployment.UserInstanceTemplate) error {
	raw, err := registryLocal(workspace, module, registryChange{ExistingOnly: true})
	if err != nil {
		return err
	}
	reg, err := userinstance.DecodeRegistry(raw, module)
	if err != nil || len(reg.People) > limit {
		return errInstanceRegistry
	}
	tokens := filepath.Join(dataDir(workspace), ".user-instances", module, "tokens")
	changed := false
	for anchor, r := range reg.People {
		// An interrupted deletion may already have unlinked the token.
		// It cannot be enabled or started, even after a restore.
		if r.Stage == "deleting" || r.Stage == "directory" && r.TokenDigest == "" {
			continue
		}
		token, err := userinstance.ReadToken(tokens, module, anchor, r.ID)
		if err != nil || r.TokenDigest == "" || userinstance.TokenDigest(token) != r.TokenDigest {
			return userinstance.ErrInstanceToken
		}
		if u != nil && u.Guard != nil && r.Stage == "ready" {
			if err := checkRestoredConfig(workspace, module, anchor, r.ID, token, u); err != nil {
				return err
			}
		}
		if r.Engine != nil {
			r.Engine = nil
			reg.People[anchor] = r
			changed = true
		}
		if r.Stage != "ready" {
			continue
		}
		state := instanceRoots(workspace, module, r.ID)[0]
		for _, path := range []string{filepath.Dir(state), state} {
			info, err := os.Lstat(path)
			if err != nil || !info.IsDir() {
				return errInstanceRegistry
			}
		}
		r.Stage = "directory"
		reg.People[anchor] = r
		changed = true
	}
	if !changed {
		return nil
	}
	next, err := json.Marshal(reg)
	if err != nil {
		return err
	}
	_, err = registryLocal(workspace, module, registryChange{ExistingOnly: true, Previous: raw, Update: next})
	return err
}

// A previously ready engine must have its original private configuration.
// The receipt identifies the owner, but cannot authorize a new mount.
func checkRestoredConfig(workspace, module, anchor, id, token string, u *deployment.UserInstanceTemplate) error {
	dir := instanceRoots(workspace, module, id)[1]
	set, e := fileaccess.ReadRuntimeConfiguration(filepath.Join(dir, "runtime-binding.json"))
	if e != nil || set.Consumer != module || len(set.Bindings) == 0 {
		return errInstanceRegistry
	}
	for _, b := range set.Bindings {
		if b.Request.Spec.Actor != anchor || b.Result.Identity.Anchor != anchor {
			return errInstanceRegistry
		}
	}
	expected, e := u.ForAnchor(anchor).PrivateConfig(token)
	if e != nil {
		return errInstanceRegistry
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return errInstanceRegistry
	}
	defer root.Close()
	for name, want := range expected {
		info, e := root.Lstat(name)
		if e != nil || !info.Mode().IsRegular() || info.Size() != int64(len(want)) {
			return errInstanceRegistry
		}
		f, e := root.Open(name)
		if e != nil {
			return errInstanceRegistry
		}
		got, e := io.ReadAll(io.LimitReader(f, int64(len(want))+1))
		f.Close()
		if e != nil || !bytes.Equal(got, want) {
			return errInstanceRegistry
		}
	}
	return nil
}
