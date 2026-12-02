package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/anas-project/ANAS/internal/fileaccess"
	"github.com/anas-project/ANAS/internal/runtimeguard"
)

func main() {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(context.Canceled)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(signals)
	go func() {
		select {
		case <-signals:
			cancel(runtimeguard.ErrShutdownRequested)
		case <-ctx.Done():
		}
	}()
	if len(os.Args) != 1 {
		os.Exit(2)
	}
	receipt, err := fileaccess.LoadRuntimeConfiguration()
	if err != nil {
		os.Exit(1)
	}
	socketEvents, err := fileaccess.WatchSocketController(ctx, "/run/gopeed/api.sock", receipt.ControllerUID)
	if err != nil {
		os.Exit(1)
	}
	watchDone := make(chan struct{})
	go func() { defer close(watchDone); <-socketEvents; cancel(runtimeguard.ErrGuard) }()
	additional := []string{}
	for _, binding := range receipt.Bindings {
		if binding.Request.Spec.Target != "/downloads" && binding.Request.Spec.Access == "read_write" {
			additional = append(additional, binding.Request.Spec.Target)
		}
	}
	err = runtimeguard.RunWithObserver(ctx, "/run/anas/guard/guard.sock", "/downloads", "/gopeed", []string{"-c", "/run/anas/file-access/config.json"}, receipt.ControllerUID, additional...)
	cancel(context.Canceled)
	<-watchDone
	if err != nil {
		os.Exit(1)
	}
}
