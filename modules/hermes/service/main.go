package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/iamoidc"
	"github.com/anas-project/ANAS/internal/securefs"
	"github.com/anas-project/ANAS/internal/userinstance"
	"github.com/anas-project/ANAS/internal/userinstance/auth"
	"github.com/anas-project/ANAS/internal/userinstance/control"
	"github.com/anas-project/ANAS/internal/userinstance/instanceclient"
	"github.com/anas-project/ANAS/modules/hermes/gateway"
)

func number(key string) int64 {
	n, _ := strconv.ParseInt(os.Getenv(key), 10, 32)
	return n
}

func restore(runtimeDir string, settings *control.Settings, memory int64) ([]control.Binding, map[string]bool, error) {
	f, err := securefs.OpenExistingNamedFileReadOnly(filepath.Join(runtimeDir, "instance-registry.json"), "instance registry")
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, userinstance.RegistryLimit+1))
	if err != nil {
		return nil, nil, err
	}
	registry, err := userinstance.DecodeRegistry(raw, "hermes")
	if err != nil || int64(len(registry.People)) > number("MAX_USERS") {
		return nil, nil, control.ErrSettings
	}
	enrolled := map[string]bool{}
	var bindings []control.Binding
	for anchor, r := range registry.People {
		enrolled[anchor] = !r.Disabled
		if r.Stage != "ready" {
			continue
		}
		token, e := userinstance.ReadToken(filepath.Join(runtimeDir, "instance-tokens"), "hermes", anchor, r.ID)
		if e != nil || userinstance.TokenDigest(token) != r.TokenDigest {
			return nil, nil, control.ErrDenied
		}
		settings.Users[anchor] = control.User{Anchor: anchor, Enabled: true, MemoryLimitBytes: memory, RunPolicy: "always"}
		bindings = append(bindings, control.Binding{Anchor: anchor, Instance: r.ID})
	}
	return bindings, enrolled, nil
}

func recovery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'")
	if r.URL.Path == "/_anas/recovery.js" {
		w.Header().Set("Content-Type", "application/javascript")
		io.WriteString(w, `document.querySelector('button').onclick=async()=>{const s=await (await fetch('/_anas/session')).json();if(!s.stop_pending && (await fetch('/_anas/resume',{method:'POST',headers:{'X-CSRF-Token':s.csrf_token}})).ok)location.replace('/');else document.querySelector('p').textContent='尚未完成停机或授权核验，请稍后重试。'}`)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	io.WriteString(w, `<!doctype html><title>Hermes</title><p>登录权限已重新核验。确认后可恢复你的 Hermes 实例。</p><button>确认恢复</button><script src="/_anas/recovery.js"></script>`)
}

func run(ctx context.Context, runtimeDir, state string, listener net.Listener) error {
	defer listener.Close()
	ca, err := os.ReadFile(filepath.Join(runtimeDir, "ca.pem"))
	pool, pe := x509.SystemCertPool()
	if pe != nil {
		pool = x509.NewCertPool()
	}
	if err != nil || !pool.AppendCertsFromPEM(ca) {
		return control.ErrSettings
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	api, err := instanceclient.NewClient(instanceclient.Options{Module: "hermes", Dashboard: true, Origin: os.Getenv("SERVICE_URL"), Workspace: os.Getenv("WORKSPACE"), DeploymentID: os.Getenv("DEPLOYMENT"), DeploymentFile: filepath.Join(runtimeDir, "controller", "deployment-id"), TokenFile: filepath.Join(runtimeDir, "service/token"), HTTPClient: client})
	if err != nil {
		return err
	}
	memory := number("MEMORY_MIB") << 20
	timeout := number("REVOKE_SECONDS")
	settings := control.Settings{Users: map[string]control.User{}, MaxRunningUsers: number("MAX_RUNNING"), IdleTimeoutSeconds: number("IDLE_SECONDS"), StartupTimeoutSeconds: 120, StopTimeoutSeconds: 30, ControllerMemoryLimitBytes: number("CONTROLLER_MIB") << 20, RuntimeMemoryBudgetBytes: number("BUDGET_MIB") << 20}
	if memory <= 0 || timeout <= 0 || settings.Validate() != nil {
		return control.ErrSettings
	}
	bindings, enrollment, err := restore(runtimeDir, &settings, memory)
	if err != nil {
		return err
	}
	h := &gateway.Handler{Provision: api.Provision, MemoryBytes: memory, Origin: os.Getenv("ORIGIN"), Issuer: os.Getenv("ISSUER")}
	var server *auth.Server
	pages := auth.Pages{Views: map[string]string{"instance": auth.ConsolePath}, Recovery: http.HandlerFunc(recovery),
		Console: func(ctx context.Context, a, action string) (string, error) {
			return h.Lifecycle.OwnerAction(ctx, a, action)
		},
		Policy: func(ctx context.Context, a, action string) (userinstance.Preferences, error) {
			return h.Lifecycle.OwnerPolicy(ctx, a, action)
		}}
	server, err = auth.New(ctx, auth.Options{Module: "hermes", Origin: h.Origin, StateDirectory: state, HTTPClient: client, Next: h, Pages: pages,
		OIDC: iamoidc.OIDCConfig{Issuer: h.Issuer, ClientID: "anas-hermes", Callback: h.Origin + "/oidc/callback"}, Enabled: userinstance.ValidAnchor,
		Resume: func(ctx context.Context, a string) error { return h.Lifecycle.Readmit(ctx, a, server.CheckFresh) }})
	if err != nil {
		return err
	}
	defer server.Close()
	if err = server.ReconcileEnrollment(enrollment); err != nil {
		return err
	}
	h.Logout = server.EndApplicationSession
	h.Lifecycle, err = control.NewLifecycle(ctx, settings, bindings, api, server.Check)
	if err != nil {
		return err
	}
	h.Lifecycle.SetPreferenceAccess(api.Preferences)
	mux := http.NewServeMux()
	mux.Handle("/", server)
	mux.HandleFunc("/_anas/health", func(w http.ResponseWriter, r *http.Request) {
		if !server.Healthy() {
			w.WriteHeader(503)
		}
	})
	srv := http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10}
	worker, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	wg.Go(func() {
		control.RunPendingStops(worker, server, h.Lifecycle.Revoke, time.Duration(timeout)*time.Second)
	})
	wg.Go(func() {
		control.RunIdleStops(worker, h.Lifecycle, func(ctx context.Context, a string) { _, _ = h.Lifecycle.StopIfIdle(ctx, a, nil) })
	})
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	wg.Go(func() {
		for _, b := range bindings {
			if worker.Err() != nil {
				return
			}
			if e := h.Lifecycle.RestorePolicy(worker, b.Anchor, server.AllowUnattended); e != nil && worker.Err() == nil {
				fmt.Fprintln(os.Stderr, "Hermes startup policy unverified")
			}
		}
	})
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		return srv.Shutdown(shutdown)
	}
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		c := http.Client{Timeout: 3 * time.Second}
		r, e := c.Get("http://127.0.0.1:8080/_anas/health")
		if e != nil || r.StatusCode != 200 {
			os.Exit(1)
		}
		r.Body.Close()
		return
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	listener, err := net.Listen("tcp", ":8080")
	if err != nil || run(ctx, "/run/anas", "/state/auth", listener) != nil {
		fmt.Fprintln(os.Stderr, "Hermes gateway unavailable")
		os.Exit(1)
	}
}
