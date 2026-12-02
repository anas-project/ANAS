// TEST_CASES: GPD-T-001
// gopeed-config validates a normalized module configuration from stdin.
// It has no network, runtime or filesystem-write capabilities.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/anas-project/ANAS/modules/gopeed/config"
)

func run(args []string, input io.Reader, output, diagnostics io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(diagnostics, "usage: gopeed-config < normalized-config.json")
		return 2
	}
	body, err := io.ReadAll(io.LimitReader(input, config.MaxConfigBytes+1))
	if err != nil {
		fmt.Fprintln(diagnostics, "cannot read Gopeed configuration")
		return 2
	}
	c, err := config.Decode(body)
	if err != nil {
		fmt.Fprintln(diagnostics, err)
		return 2
	}
	enabled := 0
	for _, u := range c.Users {
		if u.Enabled {
			enabled++
		}
	}
	result := struct {
		Valid           bool  `json:"valid"`
		ConfiguredUsers int   `json:"configured_users"`
		EnabledUsers    int   `json:"enabled_users"`
		MaxRunningUsers int64 `json:"max_running_users"`
	}{true, len(c.Users), enabled, c.MaxRunningUsers}
	if json.NewEncoder(output).Encode(result) != nil {
		return 1
	}
	return 0
}

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
