package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"syscall"

	"github.com/anas-project/ANAS/internal/api/httpapi"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/consoleconfig"
)

// The root-owned console store, never a writable workspace config, authorizes
// this registration. Pin the registered path and controller's Unix identity.
// Without Gopeed only Workspace and Domain are set: the console then takes its
// HTTPS certificate from the workspace and no service access is granted.
type gopeedRegistration struct {
	Workspace     consoleconfig.Workspace
	Domain        string
	UID, GID      int
	ClientDir     string
	ManagedClient bool
}

type gopeedBootstrap struct {
	base    consoleconfig.Config
	active  gopeedRegistration
	reload  func() (consoleconfig.Config, error)
	restart func()
	logger  *log.Logger
}

func gopeedRecord(c consoleconfig.Config) string {
	return filepath.Join(c.ConsoleStore, "gopeed-bootstrap.json")
}

func gopeedOwner(ws consoleconfig.Workspace) (int, int, error) {
	path, err := filepath.EvalSymlinks(ws.Path)
	if err != nil || path != ws.Path {
		return 0, 0, errors.New("invalid Gopeed workspace path")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return 0, 0, errors.New("Gopeed workspace is unavailable")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid == 0 || st.Gid == 0 {
		return 0, 0, errors.New("Gopeed requires a non-root workspace owner")
	}
	return int(st.Uid), int(st.Gid), nil
}

func loadGopeedRegistration(c consoleconfig.Config) (consoleconfig.Config, gopeedRegistration, error) {
	var reg gopeedRegistration
	path := gopeedRecord(c)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, reg, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 8192 {
		return c, reg, errors.New("invalid Gopeed registration file")
	}
	if err := consoleconfig.RootOwnedFilePolicy().Validate(path, info); err != nil {
		return c, reg, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, reg, err
	}
	if err = json.Unmarshal(raw, &reg); err != nil {
		return c, reg, err
	}
	return reg.apply(c)
}

func (reg gopeedRegistration) apply(c consoleconfig.Config) (consoleconfig.Config, gopeedRegistration, error) {
	if reg.ClientDir == "" {
		// An administrator may unregister the workspace or configure tls.lego
		// later. Either supersedes this record and must not stop the daemon.
		if c.TLS.Lego != nil || !slices.ContainsFunc(c.Workspaces, func(w consoleconfig.Workspace) bool {
			return w.ID == reg.Workspace.ID && w.Path == reg.Workspace.Path
		}) {
			return c, gopeedRegistration{}, nil
		}
		next, err := c.WithLegoWorkspace(reg.Workspace, reg.Domain)
		return next, reg, err
	}
	uid, gid, err := gopeedOwner(reg.Workspace)
	if err != nil || uid != reg.UID || gid != reg.GID {
		return c, reg, errors.New("Gopeed workspace identity changed")
	}
	next, dir, err := c.WithGopeed(reg.Workspace, reg.Domain, uid, gid)
	if err != nil {
		return c, reg, err
	}
	if dir != reg.ClientDir || reg.ManagedClient != addsGopeedClient(c, next) {
		return c, reg, errors.New("Gopeed service registration changed")
	}
	return next, reg, nil
}

func addsGopeedClient(base, next consoleconfig.Config) bool {
	return base.ServiceAPI == nil || len(base.ServiceAPI.Clients) != len(next.ServiceAPI.Clients)
}

func (b *gopeedBootstrap) publish(reg gopeedRegistration) error {
	// Refuse to publish over a concurrent administrator change.
	current, err := b.reload()
	if err != nil || !reflect.DeepEqual(current, b.base) {
		return errors.New("host configuration changed")
	}
	path := gopeedRecord(current)
	if reg.Workspace.ID == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else {
		f, err := os.CreateTemp(current.ConsoleStore, ".gopeed-*")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		err = json.NewEncoder(f).Encode(reg)
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
		if err = os.Rename(f.Name(), path); err != nil {
			return err
		}
	}
	dir, err := os.Open(current.ConsoleStore)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err = dir.Sync(); err != nil {
		return err
	}
	b.restart()
	return nil
}

func (b *gopeedBootstrap) prepare(id string, doc application.ConfigDocument, fill bool) (httpapi.GopeedSetup, error) {
	mods, _ := doc["modules"].(map[string]any)
	raw, selected := mods["gopeed"], doc.ModuleSelected("gopeed")
	var reg gopeedRegistration
	setup := httpapi.GopeedSetup{Status: "available"}
	gopeedActive := b.active.ClientDir != ""
	if !selected && gopeedActive && b.active.Workspace.ID != id {
		return setup, nil
	}
	global, _ := doc["global"].(map[string]any)
	reg.Domain, _ = global["base_domain"].(string)
	if !selected {
		// The first deployment always needs the console certificate, with or
		// without Gopeed. An administrator's own tls.lego is left alone.
		reg.Workspace.ID = id
		for _, w := range b.base.Workspaces {
			if w.ID == id {
				reg.Workspace.Path = w.Path
			}
		}
		if b.base.TLS.Lego != nil {
			reg = gopeedRegistration{}
		} else if _, err := b.base.WithLegoWorkspace(reg.Workspace, reg.Domain); err != nil {
			return setup, &application.Error{Kind: application.ErrorKindInvalidArgument, Code: "config_candidate_invalid", Message: "global.base_domain is invalid", Cause: err}
		}
		if reg == b.active {
			return setup, nil
		}
	}
	if selected {
		if gopeedActive && b.active.Workspace.ID != id {
			return setup, errors.New("Gopeed already bound to another workspace")
		}
		for _, w := range b.base.Workspaces {
			if w.ID == id {
				reg.Workspace = w
				break
			}
		}
		uid, gid, err := gopeedOwner(reg.Workspace)
		if err != nil {
			return setup, err
		}
		reg.UID, reg.GID = uid, gid
		next, dir, err := b.base.WithGopeed(reg.Workspace, reg.Domain, uid, gid)
		if err != nil {
			return setup, err
		}
		reg.ClientDir, reg.ManagedClient = dir, addsGopeedClient(b.base, next)
		origin, err := configuredEnrollmentOrigin(next)
		if err != nil {
			return setup, err
		}
		module, ok := raw.(map[string]any)
		if !ok {
			return setup, errors.New("invalid Gopeed module")
		}
		params, ok := module["config"].(map[string]any)
		if !ok && module["config"] != nil {
			return setup, errors.New("invalid Gopeed settings")
		}
		if params == nil {
			params = map[string]any{}
		}
		if fill {
			params["service_api_url"] = origin
			params["service_api_workspace"] = id
			params["service_api_credentials_dir"] = dir
			module["config"] = params
		}
		if params["service_api_url"] != origin || params["service_api_workspace"] != id || params["service_api_credentials_dir"] != dir {
			return httpapi.GopeedSetup{Status: "pending"}, nil
		}
		if reg == b.active || reflect.DeepEqual(b.base, next) && b.active.Workspace.ID == "" {
			return httpapi.GopeedSetup{Status: "ready"}, nil
		}
	}
	setup.Status = "pending"
	setup.Commit = func() error {
		err := b.publish(reg)
		if err != nil && b.logger != nil {
			b.logger.Printf("console workspace registration: %v", err)
		}
		return err
	}
	return setup, nil
}
