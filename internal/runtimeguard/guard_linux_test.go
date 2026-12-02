//go:build linux

package runtimeguard

import (
	"strings"
	"testing"
)

func TestFenceBindsStartupProofAndRejectsRetargeting(t *testing.T) {
	f := fence{nonce: strings.Repeat("a", 64)}
	q := Request{Nonce: f.nonce, Generation: strings.Repeat("b", 64), LimitsDigest: strings.Repeat("c", 64), MinFreeBytes: 4096, Release: true}
	if f.apply(q) != nil || !f.status().Released {
		t.Fatal("startup proof")
	}
	for _, change := range []func(*Request){func(q *Request) { q.Nonce = strings.Repeat("d", 64) }, func(q *Request) { q.Generation = strings.Repeat("d", 64) }, func(q *Request) { q.LimitsDigest = strings.Repeat("d", 64) }, func(q *Request) { q.MinFreeBytes = 0 }, func(q *Request) { q.MinFreeBytes++ }, func(q *Request) { q.Release = false }} {
		bad := q
		change(&bad)
		if f.apply(bad) == nil || !f.released {
			t.Fatal("invalid proof changed active fence")
		}
	}
	if f.apply(Request{Nonce: f.nonce, Revoke: true}) != nil || f.released {
		t.Fatal("revoke")
	}
	if f.apply(q) != nil || !f.released {
		t.Fatal("same bound proof did not resume")
	}
}
func TestFenceProtocolRejectsUnknownOrTrailingInput(t *testing.T) {
	for _, body := range []string{`{"nonce":"a","uid":0}`, `{} {}`, `null`, `{"release":true,"release":false}`} {
		if _, err := DecodeRequest(strings.NewReader(body)); err == nil {
			t.Fatal("untrusted frame accepted", body)
		}
	}
}
