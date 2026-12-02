package main

import (
	"slices"
	"testing"
)

// TERMINAL-R-015: the caller contributes only locale and terminal settings.
func TestTerminalEnvironment(t *testing.T) {
	env := terminalEnv(
		[]string{"PATH=/usr/bin", "ANAS_MODULE_CACHE=/var/cache/anas/modules", "LANG=C", "ANAS_WORKSPACE=/elsewhere", "ANAS_TERMINAL_RELAY=0"},
		map[string]string{"LANG": "zh_CN.UTF-8", "TERM": "xterm", "PATH": "/evil", "LD_PRELOAD": "/x.so", "ANAS_WORKSPACE": "/evil"},
		"/data/anas")
	want := []string{"ANAS_MODULE_CACHE=/var/cache/anas/modules", "ANAS_TERMINAL_RELAY=1", "ANAS_WORKSPACE=/data/anas", "LANG=zh_CN.UTF-8", "PATH=/usr/bin", "TERM=xterm"}
	if !slices.Equal(env, want) {
		t.Fatalf("env = %v", env)
	}
}
