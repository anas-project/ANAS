package main

import (
	"context"
	"fmt"
	"os"

	"github.com/anas-project/ANAS/internal/fileaccess"
)

func main() {
	if err := fileaccess.LaunchVerified(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "file identity, mount or runtime receipt verification failed")
		os.Exit(1)
	}
}
