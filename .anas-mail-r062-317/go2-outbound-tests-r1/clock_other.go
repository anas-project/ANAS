//go:build !linux

package main

// Non-Linux builds support pure tests only. Actual execution requires the
// original Linux guest domain and must never substitute a host clock.
func currentGuestMonotonic(_ map[string]any) (float64,error) {
    return 0,fail("actual-Linux-guest-clock-required")
}
