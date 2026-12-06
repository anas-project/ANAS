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
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimeguard"
	"github.com/anas-project/ANAS/internal/securefs"
	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/gopeed/auth"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
	"github.com/anas-project/ANAS/modules/gopeed/gateway"
	"path/filepath"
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
	stage = "file-bindings"
	engineUIDs := map[string]uint32{}
	for _, instance := range c.Instances {
		receipt, err := fileaccess.ReadRuntimeConfiguration(filepath.Join("/run/anas/file-bindings", instance.ID, "runtime-binding.json"))
		if err != nil || c.VerifyFileBindings(instance, receipt, uint32(os.Geteuid())) != nil {
			return gateway.ErrConfig
		}
		engineUIDs[instance.Anchor] = receipt.Bindings[0].Result.Identity.UID
	}
	var lifecycle *control.Lifecycle
	var proxy http.Handler
	var authentication *auth.Server
	options := auth.Options{Origin: c.Origin, StateDirectory: c.StateDirectory, OIDC: c.OIDC, HTTPClient: client, Enabled: func(anchor string) bool {
		_, enabled, exists := c.Policy.EffectivePolicy(anchor)
		return exists && enabled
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
	stage = "authentication"
	authentication, err = auth.New(ctx, options)
	if err != nil {
		return err
	}
	defer authentication.Close()
	enrollment := map[string]bool{}
	for _, user := range c.Policy.Users {
		enrollment[user.Anchor] = user.Enabled
	}
	stage = "enrollment"
	if err := authentication.ReconcileEnrollment(enrollment); err != nil {
		return err
	}
	bindings := make([]control.Binding, 0, len(c.Instances))
	for _, v := range c.Instances {
		bindings = append(bindings, control.Binding{Anchor: v.Anchor, Instance: v.ID})
	}
	observers := map[string]*native.Client{}
	defer func() {
		for _, observer := range observers {
			observer.Close()
		}
	}()
	stage = "engine-clients"
	instanceIDs := map[string]string{}
	for _, binding := range c.Instances {
		observer, e := native.New(binding.Socket, binding.Token)
		if e != nil {
			return e
		}
		observers[binding.Anchor] = observer
		instanceIDs[binding.Anchor] = binding.ID
	}
	stage = "lifecycle"
	lifecycle, err = control.NewLifecycleWithEngine(ctx, c.Policy, bindings, api, authentication.Check, func(ctx context.Context, anchor string) error {
		policy, _, exists := c.Policy.EffectivePolicy(anchor)
		if !exists {
			return control.ErrDenied
		}
		return observers[anchor].Prepare(ctx, policy.MaxRunningTasks)
	})
	if err != nil {
		return err
	}
	lifecycle.SetWorkObserver(control.AnchorObserver(func(ctx context.Context, anchor string) (control.Work, error) {
		if observer := observers[anchor]; observer != nil {
			return observer.Observe(ctx)
		}
		return control.Work{}, control.ErrTransition
	}))
	proxy = gateway.New(c, lifecycle, func(ctx context.Context, anchor string) error {
		// This demand-driven read is diagnostic. Only the host-verified startup
		// action can grant authority; socket status cannot establish that proof.
		path := filepath.Join("/run/anas/engines", instanceIDs[anchor], runtimeguard.SocketName)
		status, e := runtimeguard.ReadStatus(ctx, path, engineUIDs[anchor])
		if e != nil || status.Generation != lifecycle.Generation(anchor) || !status.Released || !status.SpaceKnown {
			return control.ErrTransition
		}
		if !status.SpaceOK {
			return gateway.ErrSpaceLow
		}
		if !status.Running {
			return control.ErrTransition
		}
		return nil
	}, observers)
	stage = "listener"
	workerCtx, cancelWorker := context.WithCancel(ctx)
	defer cancelWorker()
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		runPendingStops(workerCtx, authentication, lifecycle.Revoke, time.Duration(c.Policy.RevocationMaxSeconds)*time.Second)
	}()
	idleDone := make(chan struct{})
	go func() { defer close(idleDone); runIdleStops(workerCtx, lifecycle, observers) }()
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
