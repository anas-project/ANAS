//go:build !linux

package runner

// anasd runs only on Linux; elsewhere every command runs here.
func forwardToAnasd([]string) (bool, error) { return false, nil }
