// anas-file-access-prepare is a one-shot image entry point, not a host service.
// Its only writable mounts are the three Core-selected application roots.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anas-project/ANAS/internal/fileaccess"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stopRead := context.AfterFunc(ctx, func() { _ = os.Stdin.Close() })
	defer stopRead()
	body, err := io.ReadAll(io.LimitReader(os.Stdin, fileaccess.MaxJSONBytes+1))
	if len(os.Args) != 1 || err != nil || ctx.Err() != nil {
		fmt.Fprintln(os.Stderr, "invalid application preparation input")
		os.Exit(2)
	}
	if environment := os.Getenv("ANAS_FILE_ACCESS_APPLICATION_REQUEST"); environment != "" {
		if len(body) != 0 {
			fmt.Fprintln(os.Stderr, "application preparation has multiple input sources")
			os.Exit(2)
		}
		body = []byte(environment)
	}
	plan, err := fileaccess.ParseApplicationPlan(body)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid application preparation plan")
		os.Exit(2)
	}
	if err := fileaccess.PrepareApplication(ctx, plan); err != nil {
		fmt.Fprintln(os.Stderr, "application directories could not be safely prepared")
		os.Exit(1)
	}
	fmt.Println(`{"prepared":true}`)
}
