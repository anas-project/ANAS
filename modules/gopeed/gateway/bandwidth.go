package gateway

import (
	"context"
	"errors"
	"io"
	"math"
	"sync"
	"time"

	"github.com/anas-project/ANAS/modules/gopeed/config"
	"github.com/anas-project/ANAS/modules/gopeed/control"
	native "github.com/anas-project/ANAS/modules/gopeed/engine/client"
)

var ErrLimits = errors.New("Gopeed limits unavailable")

const fileBurst = 32 << 10

type bucket struct {
	rate   int64
	tokens float64
	last   time.Time
}

// FileBandwidth counts response-body bytes, including Range/multipart bodies.
// All file streams share one global bucket and one bucket per identity. A
// request or browser never gets its own independent allowance.
type FileBandwidth struct {
	mu     sync.Mutex
	global bucket
	users  map[string]bucket
}

func burst(rate int64) int {
	if rate == 0 || rate > fileBurst {
		return fileBurst
	}
	return int(rate)
}

func NewFileBandwidth(c config.Config) (*FileBandwidth, error) {
	if c.Validate() != nil {
		return nil, ErrLimits
	}
	now := time.Now()
	l := &FileBandwidth{global: bucket{rate: c.GlobalFileServeBPS, tokens: float64(burst(c.GlobalFileServeBPS)), last: now}, users: map[string]bucket{}}
	for _, user := range c.Users {
		if !user.Enabled {
			continue
		}
		p, _, _ := c.EffectivePolicy(user.Anchor)
		l.users[user.Anchor] = bucket{rate: p.FileServeBPS, tokens: float64(burst(p.FileServeBPS)), last: now}
	}
	return l, nil
}

func refill(b bucket, now time.Time) bucket {
	seconds := now.Sub(b.last).Seconds()
	if b.rate > 0 {
		b.tokens = math.Min(float64(burst(b.rate)), b.tokens+seconds*float64(b.rate))
	}
	b.last = now
	return b
}

func (l *FileBandwidth) quantum(anchor string) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	u, ok := l.users[anchor]
	if !ok {
		return 0, ErrLimits
	}
	return min(burst(l.global.rate), burst(u.rate)), nil
}

func (l *FileBandwidth) wait(ctx context.Context, anchor string, size int) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		l.mu.Lock()
		u, ok := l.users[anchor]
		if !ok || size < 0 || size > min(burst(l.global.rate), burst(u.rate)) {
			l.mu.Unlock()
			return ErrLimits
		}
		now := time.Now()
		l.global = refill(l.global, now)
		u = refill(u, now)
		l.users[anchor] = u
		delay := float64(0)
		for _, b := range []bucket{l.global, u} {
			if b.rate > 0 {
				delay = math.Max(delay, (float64(size)-b.tokens)/float64(b.rate))
			}
		}
		if delay <= 0 {
			if l.global.rate > 0 {
				l.global.tokens -= float64(size)
			}
			if u.rate > 0 {
				u.tokens -= float64(size)
				l.users[anchor] = u
			}
			l.mu.Unlock()
			return ctx.Err()
		}
		l.mu.Unlock()
		timer := time.NewTimer(time.Duration(math.Ceil(delay * float64(time.Second))))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

type limitedBody struct {
	io.ReadCloser
	ctx     context.Context
	limiter *FileBandwidth
	anchor  string
	chunk   int
}

func (l *FileBandwidth) Body(ctx context.Context, anchor string, body io.ReadCloser) (io.ReadCloser, error) {
	n, err := l.quantum(anchor)
	if err != nil {
		return nil, err
	}
	return &limitedBody{ReadCloser: body, ctx: ctx, limiter: l, anchor: anchor, chunk: n}, nil
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := b.ReadCloser.Read(p[:min(len(p), b.chunk)])
	if n > 0 {
		if waitErr := b.limiter.wait(b.ctx, b.anchor, n); waitErr != nil {
			return 0, waitErr
		}
	}
	if contextErr := b.ctx.Err(); contextErr != nil {
		return 0, contextErr
	}
	return n, err
}

// ForInstance shares the global bucket with every registered engine.
// Repeated admission never replenishes an existing user's allowance.
func (l *FileBandwidth) ForInstance(c Config, lifecycle *control.Lifecycle, enforce func(context.Context, string) error, engine *native.Client) (*Gateway, error) {
	if len(c.Instances) != 1 || engine == nil || l == nil {
		return nil, ErrConfig
	}
	anchor := c.Instances[0].Anchor
	g := New(c, lifecycle, enforce, map[string]*native.Client{anchor: engine})
	if g.bandwidth == nil {
		return nil, ErrLimits
	}
	b, ok := g.bandwidth.users[anchor]
	if !ok {
		return nil, ErrConfig
	}
	l.mu.Lock()
	if _, exists := l.users[anchor]; !exists {
		l.users[anchor] = b
	}
	l.mu.Unlock()
	g.bandwidth = l
	return g, nil
}
