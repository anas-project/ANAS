package gateway

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/gopeed/config"
)

func fixturePolicy(t *testing.T) config.Config {
	t.Helper()
	raw, err := os.ReadFile("../testdata/config.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := config.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func TestSharedFileBandwidthAcrossConcurrentUsers(t *testing.T) {
	c := fixturePolicy(t)
	c.GlobalFileServeBPS = 128 << 10
	c.DefaultUserPolicy.FileServeBPS = 0
	limiter, err := NewFileBandwidth(c)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	var wg sync.WaitGroup
	for _, u := range c.Users {
		for range 2 {
			wg.Add(1)
			go func(anchor string) {
				defer wg.Done()
				body, err := limiter.Body(t.Context(), anchor, io.NopCloser(strings.NewReader(strings.Repeat("x", 32<<10))))
				if err != nil {
					t.Error(err)
					return
				}
				defer body.Close()
				n, err := io.Copy(io.Discard, body)
				if err != nil || n != 32<<10 {
					t.Error("transfer failed", n, err)
				}
			}(u.Anchor)
		}
	}
	wg.Wait()
	// 128 KiB / 128 KiB/s minus the one shared 32 KiB burst = 750 ms.
	if time.Since(start) < 700*time.Millisecond {
		t.Fatal("parallel users received independent global limits")
	}
}
func TestPersonalLimitAndExplicitUnlimited(t *testing.T) {
	c := fixturePolicy(t)
	c.GlobalFileServeBPS = 0
	c.DefaultUserPolicy.FileServeBPS = 32 << 10
	limiter, _ := NewFileBandwidth(c)
	anchor := c.Users["record_b"].Anchor
	start := time.Now()
	body, err := limiter.Body(t.Context(), anchor, io.NopCloser(strings.NewReader(strings.Repeat("x", 64<<10))))
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	n, err := io.Copy(io.Discard, body)
	if err != nil || n != 64<<10 || time.Since(start) < 950*time.Millisecond {
		t.Fatal("personal limit bypassed", n, err)
	}
	c.DefaultUserPolicy.FileServeBPS = 0
	limiter, _ = NewFileBandwidth(c)
	body, err = limiter.Body(t.Context(), anchor, io.NopCloser(strings.NewReader("unlimited")))
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	out, err := io.ReadAll(body)
	if err != nil || string(out) != "unlimited" {
		t.Fatal(err)
	}
}
func TestFileBandwidthCancellationAndUnknownUser(t *testing.T) {
	c := fixturePolicy(t)
	c.GlobalFileServeBPS = 1
	c.DefaultUserPolicy.FileServeBPS = 0
	l, _ := NewFileBandwidth(c)
	anchor := c.Users["record_b"].Anchor
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer cancel()
	body, _ := l.Body(ctx, anchor, io.NopCloser(strings.NewReader("abc")))
	defer body.Close()
	buf := make([]byte, 32)
	if n, err := body.Read(buf); n != 1 || err != nil {
		t.Fatal("initial bounded burst failed")
	}
	if n, err := body.Read(buf); n != 0 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("waiting body ignored cancellation", n, err)
	}
	if _, err := l.Body(t.Context(), "forged", io.NopCloser(strings.NewReader("x"))); err == nil {
		t.Fatal("unregistered identity got bandwidth")
	}
}
