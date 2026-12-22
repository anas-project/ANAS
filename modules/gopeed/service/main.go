package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
)

func run(ctx context.Context, args []string) (result error) {
	stage := "configuration"
	defer func() {
		if result != nil {
			fmt.Fprintf(os.Stderr, "Gopeed service unavailable: stage=%s\n", stage)
		}
	}()
	if len(args) == 2 && args[0] == "healthcheck" {
		c := http.Client{Timeout: 3 * time.Second}
		r, err := c.Get("http://127.0.0.1:8080/_anas/health")
		if err != nil {
			return err
		}
		defer r.Body.Close()
		if r.StatusCode != 200 {
			return auth.ErrState
		}
		return nil
	}
	if len(args) != 1 || os.Geteuid() == 0 {
		return gateway.ErrConfig
	}
	f, err := securefs.OpenExistingNamedFileReadOnly(args[0], "Gopeed runtime configuration")
	if err != nil {
		return gateway.ErrConfig
	}
	raw, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	f.Close()
	if err != nil {
		return gateway.ErrConfig
	}
	c, err := gateway.Decode(raw)
	if err != nil {
		return err
	}
	stage = "engine-credentials"
	enrollment := map[string]bool{}
	if err := restoreInstances(&c, enrollment); err != nil {
		return err
	}
	stage = "trust"
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	ca, err := os.ReadFile(c.CAFile)
	if err != nil || !pool.AppendCertsFromPEM(ca) {
		return gateway.ErrConfig
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	api, err := engineRuntime.NewClient(engineRuntime.Options{Module: "gopeed", Origin: c.ServiceOrigin, Workspace: c.Workspace, DeploymentID: c.DeploymentID, DeploymentFile: c.DeploymentFile, TokenFile: c.TokenFile, HTTPClient: client})
	if err != nil {
		return err
	}
	active := c.Policy
	active.Users = map[string]config.User{}
	var bindings []control.Binding
	for _, v := range c.Instances {
		active.Users[strings.ReplaceAll(v.ID, "-", "_")] = policyUser(c, v.Anchor)
		bindings = append(bindings, control.Binding{Anchor: v.Anchor, Instance: v.ID})
	}
	if err := active.Validate(); err != nil {
		return err
	}
	var lifecycle *control.Lifecycle
	var proxy *instances
	var authentication *auth.Server
	options := auth.Options{Console: func(ctx context.Context, anchor, action string) (string, error) {
		if proxy == nil {
			return "", control.ErrTransition
		}
		return proxy.ownerAction(ctx, anchor, action)
	}, Origin: c.Origin, StateDirectory: c.StateDirectory, OIDC: c.OIDC, HTTPClient: client, Enabled: func(anchor string) bool {
		return policyUser(c, anchor).Enabled
	}, Next: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if proxy == nil {
			http.Error(w, "Download service unavailable", 503)
			return
		}
		proxy.ServeHTTP(w, r)
	}), Resume: func(ctx context.Context, anchor string) error {
		if lifecycle == nil {
			return control.ErrTransition
		}
		return lifecycle.Readmit(ctx, anchor, authentication.CheckFresh)
	}}
	if c.Automatic {
		options.Policy = func(ctx context.Context, anchor, action string) (userinstance.Preferences, error) {
			if lifecycle == nil {
				return userinstance.Preferences{}, control.ErrTransition
			}
			return lifecycle.OwnerPolicy(ctx, anchor, action)
		}
	}
	stage = "authentication"
	authentication, err = auth.New(ctx, options)
	if err != nil {
		return err
	}
	defer authentication.Close()
	for _, user := range active.Users {
		enrollment[user.Anchor] = user.Enabled
	}
	stage = "enrollment"
	if err := authentication.ReconcileEnrollment(enrollment); err != nil {
		return err
	}
	bandwidth, err := gateway.NewFileBandwidth(active)
	if err != nil {
		return err
	}
	routes := &instances{cfg: c, check: authentication.Check, provision: api.Provision, verifyAdmin: api.VerifyAdministrator, readHome: api.HomeUsage, bandwidth: bandwidth}
	defer routes.close()
	stage = "lifecycle"
	lifecycle, err = control.NewLifecycleWithEngine(ctx, active, bindings, api, authentication.Check, func(ctx context.Context, anchor string) error {
		r := routes.get(anchor)
		if r == nil {
			return control.ErrDenied
		}
		return routes.prepareRates(ctx, anchor, r)
	})
	if err != nil {
		return err
	}
	if c.Automatic {
		lifecycle.SetPreferenceAccess(api.Preferences)
	}
	routes.lifecycle = lifecycle
	stage = "file-bindings"
	for _, v := range c.Instances {
		if policyUser(c, v.Anchor).Enabled {
			if err := routes.install(ctx, v, false); err != nil {
				return err
			}
		}
	}
	proxy = routes
	stage = "listener"
	workerCtx, cancelWorker := context.WithCancel(ctx)
	defer cancelWorker()
	rateDone := make(chan struct{})
	go func() { defer close(rateDone); routes.runRates(workerCtx) }()
	defer func() { cancelWorker(); <-rateDone }()
	restoreDone := make(chan struct{})
	go func() {
		defer close(restoreDone)
		if !c.Automatic {
			return
		}
		for _, v := range c.Instances {
			if workerCtx.Err() != nil {
				return
			}
			if routes.get(v.Anchor) == nil {
				continue
			}
			if err := lifecycle.RestorePolicy(workerCtx, v.Anchor, authentication.AllowUnattended); err != nil && workerCtx.Err() == nil {
				fmt.Fprintln(os.Stderr, "startup policy could not be applied")
			}
		}
	}()
	defer func() { cancelWorker(); <-restoreDone }()
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		runPendingStops(workerCtx, authentication, lifecycle.Revoke, time.Duration(c.Policy.RevocationMaxSeconds)*time.Second)
	}()
	idleDone := make(chan struct{})
	go func() {
		defer close(idleDone)
		runIdleStops(workerCtx, lifecycle, func(anchor string) *native.Client {
			if r := routes.get(anchor); r != nil {
				return r.observer
			}
			return nil
		})
	}()
	mux := http.NewServeMux()
	mux.HandleFunc("/_anas/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !authentication.Healthy() {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	})
	mux.Handle("/", authentication)
	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		cancelWorker()
		authentication.Close()
		<-workerDone
		<-idleDone
		return err
	case <-ctx.Done():
	}
	cancelWorker()
	authentication.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = server.Shutdown(shutdownCtx)
	<-workerDone
	<-idleDone
	return err
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Gopeed service unavailable")
		os.Exit(1)
	}
}
