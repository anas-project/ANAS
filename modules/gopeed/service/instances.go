package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimeguard"
	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

const instanceTokens = "/run/anas/instance-tokens"

// A read-only file bind captures the registration snapshot at container start.
// New registrations after startup come only from authenticated Core replies.
func restoreInstances(c *gateway.Config, enrollment map[string]bool) error {
	if !c.Automatic {
		return c.LoadTokens("/run/anas/gopeed/controller/tokens")
	}
	f, err := securefs.OpenExistingNamedFileReadOnly("/run/anas/instance-registry.json", "instance registry")
	if err != nil {
		return gateway.ErrConfig
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, userinstance.RegistryLimit+1))
	if err != nil {
		return gateway.ErrConfig
	}
	reg, err := userinstance.DecodeRegistry(raw, "gopeed")
	if err != nil || int64(len(reg.People)) > c.Policy.MaxUsers {
		return gateway.ErrConfig
	}
	for anchor, r := range reg.People {
		// After a restore an existing owner must repeat preparation. Absence
		// of a route during that interval is not administrative removal.
		enrollment[anchor] = policyUser(*c, anchor).Enabled
		if r.Stage == "ready" {
			// A previous deployment's receipt must be refreshed by Core
			// on an authorized visit before installing the route.
			set, err := fileaccess.ReadRuntimeConfiguration(filepath.Join("/run/anas/file-bindings", r.ID, "runtime-binding.json"))
			if err != nil {
				return gateway.ErrConfig
			}
			v := instance(anchor, r.ID, r.TokenDigest)
			if set.DeploymentID != c.DeploymentID {
				if set.DeploymentID == "" || c.RetainedBindings[r.ID] != set.DeploymentID {
					continue
				}
				v.BindingDeployment = set.DeploymentID
			}
			c.Instances = append(c.Instances, v)
		}
	}
	return c.LoadTokens(instanceTokens)
}

func instance(anchor, id, digest string) gateway.Instance {
	return gateway.Instance{Anchor: anchor, ID: id, Socket: "/run/anas/engines/" + id + "/api.sock", TokenDigest: digest}
}

func policyUser(c gateway.Config, anchor string) config.User {
	for _, u := range c.Policy.Users {
		if u.Anchor == anchor {
			return u
		}
	}
	return config.User{Anchor: anchor, Enabled: c.Automatic && userinstance.ValidAnchor(anchor)}
}

type route struct {
	id           string
	applied      native.Rates
	temporary    native.Rates
	appliedTasks int64
	observer     *native.Client
	proxy        http.Handler
	maxTasks     int64
}

type instances struct {
	verifyAdmin func(context.Context) error
	readHome    func(context.Context, string) (userinstance.HomeUsage, error)
	rateMu      sync.Mutex
	havePolicy  bool
	cfg         gateway.Config
	lifecycle   *control.Lifecycle
	bandwidth   *gateway.FileBandwidth
	check       control.Admission
	provision   func(context.Context) (string, error)
	mu          sync.Mutex
	routes      sync.Map
}

func (s *instances) get(anchor string) *route {
	v, _ := s.routes.Load(anchor)
	r, _ := v.(*route)
	return r
}

func (s *instances) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes.Range(func(_, v any) bool { v.(*route).observer.Close(); return true })
}

func (s *instances) needsEnrollment(anchor string) bool {
	r := s.get(anchor)
	if r == nil {
		return true
	}
	if !s.cfg.Automatic || !userinstance.ValidID(r.id) {
		return false
	}
	_, err := os.Lstat(filepath.Join(instanceTokens, r.id+".json"))
	return errors.Is(err, os.ErrNotExist)
}

func (s *instances) install(ctx context.Context, v gateway.Instance, register bool) error {
	u := policyUser(s.cfg, v.Anchor)
	c := s.cfg
	c.Instances = []gateway.Instance{v}
	c.Policy.Users = map[string]config.User{"owner": u}
	receipt, err := fileaccess.ReadRuntimeConfiguration(filepath.Join("/run/anas/file-bindings", v.ID, "runtime-binding.json"))
	if err == nil && receipt.DeploymentID != c.DeploymentID && c.RetainedBindings[v.ID] == receipt.DeploymentID {
		v.BindingDeployment = receipt.DeploymentID
	}
	if err != nil || c.VerifyFileBindings(v, receipt, uint32(os.Geteuid())) != nil {
		return gateway.ErrConfig
	}
	if !u.Enabled {
		return control.ErrDenied
	}
	uid := receipt.Bindings[0].Result.Identity.UID
	observer, err := native.New(v.Socket, v.Token)
	if err != nil {
		return err
	}
	enforce := func(ctx context.Context, anchor string) error {
		if anchor != v.Anchor {
			return control.ErrDenied
		}
		status, e := runtimeguard.ReadStatus(ctx, filepath.Join("/run/anas/engines", v.ID, runtimeguard.SocketName), uid)
		if e != nil || status.Generation != s.lifecycle.Generation(anchor) || !status.Released || !status.SpaceKnown {
			return control.ErrTransition
		}
		if !status.SpaceOK {
			return gateway.ErrSpaceLow
		}
		if !status.Running {
			return control.ErrTransition
		}
		return nil
	}
	proxy, err := s.bandwidth.ForInstance(c, s.lifecycle, enforce, observer)
	if err == nil && register {
		user := control.Settings(c.Policy).Users["owner"]
		if old := s.get(v.Anchor); old != nil {
			err = s.lifecycle.ReplaceDeleted(ctx, user, old.id, v.ID)
			if err == nil {
				old.observer.Close()
			}
		} else {
			err = s.lifecycle.RegisterProvisioned(user, v.ID)
		}
	}
	if err != nil {
		observer.Close()
		return err
	}
	s.routes.Store(v.Anchor, &route{id: v.ID, observer: observer, proxy: proxy, maxTasks: u.Overrides.Apply(c.Policy.DefaultUserPolicy).MaxRunningTasks})
	return nil
}

// Only cold requests serialize. The verified session stays in ctx through
// provisioning. A failed attempt publishes no route and can be retried.
func (s *instances) enroll(ctx context.Context, anchor string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.needsEnrollment(anchor) {
		return nil
	}
	if !s.cfg.Automatic || s.check(ctx, anchor) != nil {
		return control.ErrDenied
	}
	id, err := s.provision(ctx)
	if err != nil {
		return err
	}
	if s.check(ctx, anchor) != nil {
		return control.ErrDenied
	}
	token, err := userinstance.ReadToken(instanceTokens, "gopeed", anchor, id)
	if err != nil {
		return err
	}
	v := instance(anchor, id, userinstance.TokenDigest(token))
	v.Token = token
	return s.install(ctx, v, true)
}

func (s *instances) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a, ok := auth.Current(r.Context())
	if !ok {
		http.Error(w, "Unauthorized", 401)
		return
	}
	switch r.URL.Path {
	case accountPath, accountPath + ".js", accountPath + "/state", accountPath + "/limit":
		s.account(w, r, a.Anchor)
		return
	case adminPath + "/usage", adminPath, adminPath + ".js", adminPath + "/state", adminPath + "/pause", adminPath + "/limit":
		s.administrator(w, r)
		return
	}
	if s.needsEnrollment(a.Anchor) {
		if err := s.enroll(r.Context(), a.Anchor); err != nil {
			w.Header().Set("Cache-Control", "no-store")
			if errors.Is(err, userinstance.ErrEnrollmentLimit) {
				http.Error(w, "Application enrollment limit reached", 409)
				return
			}
			http.Error(w, "Download service unavailable", 503)
			return
		}
	}
	s.get(a.Anchor).proxy.ServeHTTP(w, r)
}

func (s *instances) ownerAction(ctx context.Context, anchor, action string) (string, error) {
	if s.check(ctx, anchor) != nil {
		return "", control.ErrDenied
	}
	if s.needsEnrollment(anchor) {
		if action == "status" {
			return "new", nil
		}
		if action != "start" {
			return "", control.ErrDenied
		}
		if err := s.enroll(ctx, anchor); err != nil {
			return "", err
		}
	}
	return s.lifecycle.OwnerAction(ctx, anchor, action)
}
