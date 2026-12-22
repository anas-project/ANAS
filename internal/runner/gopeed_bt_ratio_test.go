package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Count only validated payload received after a matching request on the same
// connection. Native upload counters, requests alone, foreign torrents and
// repeated records cannot establish a ratio threshold witness.
func btRatioVerifiedUpload(body []byte) (int, error) {
	invalid := errors.New("unverified BT ratio evidence")
	if len(body) == 0 || len(body) > 1<<20 {
		return 0, invalid
	}
	type connection struct {
		next    int
		pending bool
	}
	connections := map[uint64]*connection{}
	total := 0
	for _, line := range bytes.Split(body, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		var record struct {
			Kind, File     string
			Connection     uint64
			Offset, Length int
		}
		if json.Unmarshal(line, &record) != nil {
			return 0, invalid
		}
		if record.File != btRatioName {
			continue
		}
		if record.Connection == 0 {
			return 0, invalid
		}
		c := connections[record.Connection]
		if record.Kind == "handshake" {
			if c != nil {
				return 0, invalid
			}
			connections[record.Connection] = &connection{}
			continue
		}
		if c == nil || record.Kind == "invalid-upload" || record.Kind == "invalid-request" {
			return 0, invalid
		}
		if record.Kind != "ratio-request" && record.Kind != "received-upload" {
			continue
		}
		if record.Length != 16384 || record.Offset != c.next || record.Offset < 0 || record.Offset > btFixtureSize-16384 {
			return 0, invalid
		}
		if record.Kind == "ratio-request" {
			if c.pending {
				return 0, invalid
			}
			c.pending = true
			continue
		}
		if !c.pending {
			return 0, invalid
		}
		c.pending = false
		c.next = (c.next + record.Length) % btFixtureSize
		total += record.Length
	}
	return total, nil
}

// TEST_CASES: GPD-T-020
func TestBTRatioWitnessRequiresReceivedMatchingPayload(t *testing.T) {
	row := func(kind, name string, id, offset, length int) string {
		raw, _ := json.Marshal(map[string]any{"kind": kind, "file": name, "connection": id, "offset": offset, "length": length})
		return string(raw) + "\n"
	}
	h := row("handshake", btRatioName, 1, 0, 0)
	q := row("ratio-request", btRatioName, 1, 0, 16384)
	r := row("received-upload", btRatioName, 1, 0, 16384)
	for _, test := range []struct {
		name, body string
		want       int
		invalid    bool
	}{
		{"valid", h + q + r, 16384, false},
		{"connect-before-handshake", `{"kind":"receiver-connected","target":"bt-ratio.bin"}` + "\n" + h + q + r, 16384, false},
		{"connect-is-not-handshake", `{"kind":"receiver-connected","target":"bt-ratio.bin"}` + "\n" + q + r, 0, true},
		{"request-only", h + q, 0, false},
		{"foreign", row("received-upload", btFixtureNames[0], 1, 0, 16384), 0, false},
		{"missing-handshake", q + r, 0, true},
		{"unsolicited", h + r, 0, true},
		{"duplicate-receipt", h + q + r + r, 0, true},
		{"cross-connection", h + q + row("handshake", btRatioName, 2, 0, 0) + row("received-upload", btRatioName, 2, 0, 16384), 0, true},
		{"duplicate-handshake", h + h, 0, true},
		{"late-request", h + r + q, 0, true},
		{"wrong-offset", h + row("ratio-request", btRatioName, 1, 16384, 16384), 0, true},
		{"wrong-size", h + row("ratio-request", btRatioName, 1, 0, 1), 0, true},
		{"overlapping-request", h + q + q, 0, true},
		{"corrupt-block", h + q + row("invalid-upload", btRatioName, 1, 0, 0), 0, true},
		{"truncated-record", h + q + `{"kind":`, 0, true},
		{"oversize", strings.Repeat(" ", (1<<20)+1), 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := btRatioVerifiedUpload([]byte(test.body))
			if (err != nil) != test.invalid || !test.invalid && got != test.want {
				t.Fatal("invalid evidence classification", got, err)
			}
		})
	}
}

// TEST_CASES: GPD-T-020
func TestBTRatioRequestGateIsGlobalAndCancellationBounded(t *testing.T) {
	source := &btFixtureSource{root: t.TempDir(), seeding: true}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	results := make(chan error, 32)
	var workers sync.WaitGroup
	for range 32 {
		workers.Add(1)
		go func() { defer workers.Done(); results <- source.waitRatioRequest(ctx) }()
	}
	workers.Wait()
	close(results)
	allowed := 0
	for err := range results {
		if err == nil {
			allowed++
		} else if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	}
	if allowed != 16 || source.ratioReserved != 256<<10 {
		t.Fatal("per-connection gate multiplied the below-threshold allowance", allowed)
	}
	if err := os.WriteFile(filepath.Join(source.root, "ratio-release"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if source.waitRatioRequest(t.Context()) != nil {
		t.Fatal("explicit source release failed")
	}
	closed, stop := context.WithCancel(t.Context())
	stop()
	if !errors.Is(source.waitRatioRequest(closed), context.Canceled) {
		t.Fatal("release bypassed cancellation")
	}
}
