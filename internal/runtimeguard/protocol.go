// Package runtimeguard is the fixed engine startup and write fence. The
// container's PID 1 waits for hostd startup proofs over its private Unix
// socket. Neither a browser nor the non-root gateway can release this fence.
package runtimeguard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"regexp"
	"time"
)

var ErrGuard = errors.New("runtime guard unavailable")

const SocketName = "guard.sock"
const PollInterval = 100 * time.Millisecond

var digest = regexp.MustCompile(`^[0-9a-f]{64}$`)

type Request struct {
	Nonce        string `json:"nonce,omitempty"`
	Generation   string `json:"generation,omitempty"`
	LimitsDigest string `json:"limits_digest,omitempty"`
	MinFreeBytes uint64 `json:"min_free_bytes,omitempty"`
	Release      bool   `json:"release,omitempty"`
	Revoke       bool   `json:"revoke,omitempty"`
}
type Status struct {
	Nonce        string `json:"nonce"`
	Generation   string `json:"generation"`
	LimitsDigest string `json:"limits_digest"`
	Released     bool   `json:"released"`
	SpaceKnown   bool   `json:"space_known"`
	SpaceOK      bool   `json:"space_ok"`
	Running      bool   `json:"running"`
}

func DecodeRequest(r io.Reader) (Request, error) {
	var q Request
	raw, err := io.ReadAll(io.LimitReader(r, 4097))
	if err != nil || len(raw) > 4096 || !json.Valid(raw) || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return q, ErrGuard
	}
	// Protocol requests are canonical frames produced by the compiled peer.
	var probe Request
	if json.Unmarshal(raw, &probe) != nil {
		return q, ErrGuard
	}
	canonical, _ := json.Marshal(probe)
	var compact bytes.Buffer
	if json.Compact(&compact, raw) != nil || !bytes.Equal(canonical, compact.Bytes()) {
		return q, ErrGuard
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil {
		return q, ErrGuard
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return q, ErrGuard
	}
	return q, nil
}

// Exchange pins the actual kernel PID/UID of the listener, not a filename or
// caller-reported identity. The host executor derives these from Docker.
func Exchange(ctx context.Context, path string, pid int, uid uint32, q Request) (Status, error) {
	if pid <= 1 {
		return Status{}, ErrGuard
	}
	return exchange(ctx, path, q, func(c *net.UnixConn) error { return verifyServer(c, pid, uid) })
}

// ReadStatus is diagnostic only. Sibling containers cannot observe the host
// PID through SO_PEERCRED. It authenticates the service UID and cannot send a
// release/revoke frame; callers must already hold the host startup proof.
func ReadStatus(ctx context.Context, path string, uid uint32) (Status, error) {
	if uid == 0 {
		return Status{}, ErrGuard
	}
	return exchange(ctx, path, Request{}, func(c *net.UnixConn) error { return verifyStatusServer(c, uid) })
}
func exchange(ctx context.Context, path string, q Request, verify func(*net.UnixConn) error) (Status, error) {
	var out Status
	d := net.Dialer{Timeout: time.Second}
	address, closeAddress, err := socketAddress(path)
	if err != nil {
		return out, ErrGuard
	}
	defer closeAddress()
	raw, err := d.DialContext(ctx, "unix", address)
	if err != nil {
		return out, ErrGuard
	}
	defer raw.Close()
	c, ok := raw.(*net.UnixConn)
	if !ok || verify(c) != nil {
		return out, ErrGuard
	}
	deadline := time.Now().Add(2 * time.Second)
	if v, ok := ctx.Deadline(); ok && v.Before(deadline) {
		deadline = v
	}
	c.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if json.NewEncoder(c).Encode(q) != nil || c.CloseWrite() != nil {
		return out, ErrGuard
	}
	decoder := json.NewDecoder(io.LimitReader(c, 4097))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&out) != nil || !digest.MatchString(out.Nonce) {
		return Status{}, ErrGuard
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return Status{}, ErrGuard
	}
	return out, nil
}
