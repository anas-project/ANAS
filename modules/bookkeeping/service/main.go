package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

func run() error {
	if len(os.Args) == 3 && os.Args[1] == "healthcheck" {
		return healthcheck(os.Args[2])
	}
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: bookkeeping PRIVATE_CONFIG_JSON")
	}
	c, err := loadConfig(os.Args[1])
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	startup, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	store, err := ledger.Open(startup, c.DatabaseURL)
	if err != nil {
		return err
	}
	defer store.Close()
	client, err := identityClient(c)
	if err != nil {
		return err
	}
	iam, err := newOIDC(startup, c, client)
	if err != nil {
		return fmt.Errorf("bookkeeping IAM initialization failed")
	}
	handler := newHandler(c, store, iam).(*handler)
	if c.ANAS && c.MailAccess != nil {
		go handler.mailDeliveryLoop(ctx, store)
	}
	server := &http.Server{Addr: c.Listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			shutdown, finish := context.WithTimeout(context.Background(), 10*time.Second)
			defer finish()
			_ = server.Shutdown(shutdown)
		case <-done:
		}
	}()
	err = server.ListenAndServe()
	if err == http.ErrServerClosed {
		return nil
	}
	if err != nil {
		return fmt.Errorf("bookkeeping HTTP listener failed")
	}
	return nil
}

// Probe the running HTTP service and its database without invoking OIDC startup
// again. Always use loopback; a private config must not turn the probe into a
// request to an arbitrary public endpoint.
func healthcheck(path string) error {
	c, err := loadConfig(path)
	if err != nil {
		return err
	}
	_, port, _ := net.SplitHostPort(c.Listen)
	req, err := http.NewRequest("GET", "http://"+net.JoinHostPort("127.0.0.1", port)+"/health", nil)
	if err != nil {
		return errConfig
	}
	u, _ := url.Parse(c.URL)
	req.Host = u.Host
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("bookkeeping healthcheck failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("bookkeeping healthcheck failed")
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
