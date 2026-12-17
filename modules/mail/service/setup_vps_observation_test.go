// TEST_CASES: MAILMOD-T-133
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

func sampleVPSObservation(now time.Time) vpsObservation {
	const host = "mx.relay.example.org"
	verified := smtpProbeProgress{TCP: "connected", Phase: "tls"}
	return vpsObservation{
		Observer: "observer", Domain: "relay.example.org", Host: host,
		StartedAt: now.Add(-2 * time.Second), CheckedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute),
		MX: []sourceproof.DirectMX{{Host: host, Preference: 10, TTL: 120}},
		Addresses: []mxSMTPAddress{
			{smtpProbeProgress: verified, DirectAddress: sourceproof.DirectAddress{Address: "1.1.1.1", TTL: 120, SMTP: "smtp-greeting", TLS: "verified", CheckedAt: now.Add(-time.Second)}},
			{smtpProbeProgress: verified, DirectAddress: sourceproof.DirectAddress{Address: "2606:4700:4700::1111", TTL: 120, SMTP: "smtp-greeting", TLS: "verified", CheckedAt: now.Add(-time.Second)}},
		},
		Status: "reachable",
	}
}

func TestVPSObservationAddressDeadline(t *testing.T) {
	for _, tc := range []struct {
		name                              string
		budget, parent, greeting, elapsed time.Duration
		phase, smtp, tls, reason          string
	}{
		{"slow-ehlo", vpsAddressTimeout, vpsObservationTimeout, 2768 * time.Millisecond, 3152 * time.Millisecond, "ehlo", "smtp-greeting", "not-advertised", ""},
		{"short-budget", 3 * time.Second, vpsObservationTimeout, 2768 * time.Millisecond, 3 * time.Second, "ehlo", "smtp-greeting", "unknown", "timeout"},
		{"stalled", vpsAddressTimeout, vpsObservationTimeout, 13 * time.Second, 12 * time.Second, "greeting", "unknown", "", "timeout"},
		{"earlier-parent", vpsAddressTimeout, time.Second, 2 * time.Second, time.Second, "greeting", "unknown", "", "timeout"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), tc.parent)
				defer cancel()
				client, server := net.Pipe()
				done := make(chan struct{})
				go func() {
					defer close(done)
					defer server.Close()
					time.Sleep(tc.greeting)
					if _, err := io.WriteString(server, "220 mx.example.org\r\n"); err != nil {
						return
					}
					if line, err := bufio.NewReader(server).ReadString('\n'); err != nil || line != "EHLO anas.invalid\r\n" {
						return
					}
					time.Sleep(384 * time.Millisecond)
					_, _ = io.WriteString(server, "250 mx.example.org\r\n")
				}()
				var a mxSMTPAddress
				start := time.Now()
				dial := func(context.Context, string, string) (net.Conn, error) { return client, nil }
				a.probe(ctx, tc.budget, dial, netip.MustParseAddr("1.1.1.1"), "mx.example.org")
				<-done
				if elapsed := a.CheckedAt.Sub(start); elapsed != tc.elapsed || a.TCP != "connected" ||
					a.Phase != tc.phase || a.SMTP != tc.smtp || a.TLS != tc.tls || a.Reason != tc.reason {
					t.Fatalf("after %v: %+v", elapsed, a)
				}
			})
		})
	}
}

func TestVPSObservationCheck(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		name, status, reason string
		edit                 func(*vpsObservation)
	}{
		{"both", "reachable", "", func(*vpsObservation) {}},
		{"tls-independent", "reachable", "", func(r *vpsObservation) { r.Addresses[0].TLS = "invalid-certificate" }},
		{"refused-v6", "partial", "address-results-differ", func(r *vpsObservation) {
			r.Addresses[1].TCP, r.Addresses[1].Phase = "refused", "connect"
			r.Addresses[1].SMTP, r.Addresses[1].TLS = "refused", ""
		}},
		{"greeting-timeout", "partial", "address-results-differ", func(r *vpsObservation) {
			a := &r.Addresses[0]
			a.Phase, a.SMTP, a.TLS, a.Reason = "greeting", "unknown", "", "timeout"
		}},
		{"ehlo-timeout", "partial", "address-results-differ", func(r *vpsObservation) {
			a := &r.Addresses[0]
			a.Phase, a.TLS, a.Reason = "ehlo", "unknown", "timeout"
		}},
		{"timeout-v4", "partial", "address-results-differ", func(r *vpsObservation) { r.Addresses[0].TLS, r.Addresses[0].Reason = "unknown", "timeout" }},
		{"no-smtp", "unreachable", "smtp-unavailable", func(r *vpsObservation) {
			r.Addresses[0].TCP, r.Addresses[0].Phase = "refused", "connect"
			r.Addresses[1].Phase = "greeting"
			r.Addresses[0].SMTP, r.Addresses[0].TLS = "refused", ""
			r.Addresses[1].SMTP, r.Addresses[1].TLS = "unexpected-banner", ""
		}},
		{"observer-network", "unknown", "observation-incomplete", func(r *vpsObservation) {
			for i := range r.Addresses {
				r.Addresses[i].TCP, r.Addresses[i].Phase = "unknown", "connect"
				r.Addresses[i].SMTP, r.Addresses[i].TLS, r.Addresses[i].Reason = "unknown", "", "network-unreachable"
			}
		}},
		{"no-dns", "unknown", "public-dns-unconfirmed", func(r *vpsObservation) {
			r.MX, r.Addresses, r.Reason = nil, nil, "public-dns-unconfirmed"
		}},
		{"expired", "unknown", "observation-stale", func(r *vpsObservation) { r.ExpiresAt = now }},
		{"future", "unknown", "observation-stale", func(r *vpsObservation) { r.CheckedAt = now.Add(time.Hour) }},
		{"extension", "unknown", "observation-stale", func(r *vpsObservation) { r.ExpiresAt = now.Add(time.Hour) }},
		{"changed-mx", "unknown", "observation-invalid", func(r *vpsObservation) { r.MX[0].Host = "other.example.org" }},
		{"short-ttl", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses[0].TTL = 1 }},
		{"duplicate-address", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses[1] = r.Addresses[0] }},
		{"unbound", "unknown", "observation-invalid", func(r *vpsObservation) { r.Domain = "other.example.org" }},
		{"different-node", "unknown", "observation-invalid", func(r *vpsObservation) { r.Observer = "other" }},
		{"missing-address", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses = nil }},
		{"private-address", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses[0].Address = "127.0.0.1" }},
		{"bad-time", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses[1].CheckedAt = now.Add(-time.Hour) }},
		{"raw-error", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses[0].Reason = "private response" }},
		{"false-connect", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses[0].TCP = "refused" }},
		{"early-tls", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses[0].Phase = "greeting" }},
		{"missing-phase", "unknown", "observation-invalid", func(r *vpsObservation) { r.Addresses[0].Phase = "" }},
		{"contradictory-summary", "unknown", "observation-invalid", func(r *vpsObservation) { r.Status = "unknown" }},
		{"old-start", "unknown", "observation-stale", func(r *vpsObservation) { r.StartedAt = now.Add(-time.Hour) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := sampleVPSObservation(now)
			if tc.reason != "observation-invalid" && tc.reason != "observation-stale" {
				r.Status, r.Reason = tc.status, tc.reason
			}
			tc.edit(&r)
			raw, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			got := checkVPSObservation(bytes.NewReader(raw), "observer", "nas", "relay.example.org", "mx.relay.example.org")
			if got.Status != tc.status || got.Reason != tc.reason {
				t.Fatalf("got %s/%s", got.Status, got.Reason)
			}
			if (tc.reason == "observation-invalid" || tc.reason == "observation-stale") && len(got.Addresses) != 0 {
				t.Fatal("rejected data was re-emitted")
			}
			if got.Status == "partial" && (len(got.Addresses) != 2 || got.CheckedAt != r.CheckedAt || got.Addresses[0] != r.Addresses[0] || got.Addresses[1] != r.Addresses[1]) {
				t.Fatal("partial evidence lost")
			}
		})
	}
}

func TestVPSObservationInput(t *testing.T) {
	r := sampleVPSObservation(time.Now().UTC())
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "{}", string(raw) + string(raw), strings.Replace(string(raw), "{", "{\"observer\":\"observer\",", 1), strings.Repeat("x", 16385)} {
		got := checkVPSObservation(strings.NewReader(bad), r.Observer, "nas", r.Domain, r.Host)
		if got.Status != "unknown" || got.Reason == "" || len(got.Addresses) != 0 {
			t.Fatal("invalid input accepted")
		}
	}
	for _, args := range [][]string{nil, {"127.0.0.1", r.Host}, {r.Domain, "localhost"}, {r.Domain, r.Host, "587"}, {"--check", "", r.Domain, r.Host}} {
		if vpsObservationCommand(args, bytes.NewReader(nil), &bytes.Buffer{}) == nil {
			t.Fatal("unexpected arguments accepted", args)
		}
	}
	here, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := vpsObservationCommand([]string{"--check", here, r.Domain, r.Host}, bytes.NewReader(raw), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "observer-not-independent") {
		t.Fatal("local output counted as independent")
	}
}

func TestVPSObservationNoPrivateDial(t *testing.T) {
	addresses := []sourceproof.DirectAddress{{Address: "127.0.0.1"}, {Address: "::1"}, {Address: "::ffff:192.168.1.1"}, {Address: "invalid"}}
	for _, a := range probePublicMX(t.Context(), "mx.relay.example.org", addresses, vpsAddressTimeout) {
		if a.SMTP != "unknown" || a.Reason != "dns-incomplete" || !a.CheckedAt.IsZero() {
			t.Fatal("invalid or non-public target probed")
		}
	}
}

// The peer name is supplied independently of the file, from the authorized
// observer connection. Never take it from the observation under test.
func TestRelayObservationNansLive(t *testing.T) {
	name, path := os.Getenv("MAIL_VPS_OBSERVER"), os.Getenv("MAIL_VPS_REPORT")
	if name == "" && path == "" {
		t.Skip("requires a fresh observation over the authorized external test connection")
	}
	local, err := os.Hostname()
	if err != nil || local != "nans" || name == "" || path == "" {
		t.Fatal("expected nans with both the trusted observer name and its report")
	}
	const domain = "vps.nan.hlong.wang"
	const host = "mx." + domain
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out bytes.Buffer
	if err := vpsObservationCommand([]string{"--check", name, domain, host}, f, &out); err != nil {
		t.Fatal(err)
	}
	var r vpsObservation
	if json.Unmarshal(out.Bytes(), &r) != nil || r.Status != "reachable" || r.Observer != name ||
		r.Domain != domain || r.Host != host || len(r.MX) != 1 || r.MX[0].Host != host || r.MX[0].Preference != 10 ||
		len(r.Addresses) != 1 || r.Addresses[0].Address != "140.238.244.119" || r.Addresses[0].SMTP != "smtp-greeting" ||
		r.Addresses[0].TCP != "connected" || r.Addresses[0].Phase != "tls" || r.Addresses[0].TLS != "verified" || !r.ExpiresAt.After(time.Now()) {
		t.Fatalf("external observation of test MX incomplete: %s/%s", r.Status, r.Reason)
	}
	t.Logf("verified observer %s, checked %s, expires %s", r.Observer, r.CheckedAt, r.ExpiresAt)
}
