package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

func run() error {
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
	server := &http.Server{Addr: c.Listen, Handler: newHandler(c, store, iam), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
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
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
