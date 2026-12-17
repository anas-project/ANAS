package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

const vpsObservationTimeout = 30 * time.Second

// Unlike the interactive check, allow time for delayed greetings and TLS.
// Two batches of four addresses still leave six seconds for public DNS.
const vpsAddressTimeout = 12 * time.Second

// The administrator runs this action on the observer over a trusted channel.
// It has no HTTP endpoint, access to Mail state, or authority to enable a route.
type vpsObservation struct {
	Observer  string                 `json:"observer"`
	Domain    string                 `json:"domain"`
	Host      string                 `json:"host"`
	MX        []sourceproof.DirectMX `json:"mx,omitempty"`
	Addresses []mxSMTPAddress        `json:"addresses,omitempty"`
	StartedAt time.Time              `json:"started_at,omitzero"`
	CheckedAt time.Time              `json:"checked_at,omitzero"`
	ExpiresAt time.Time              `json:"expires_at,omitzero"`
	Status    string                 `json:"status"`
	Reason    string                 `json:"reason,omitempty"`
}

func observeVPS(ctx context.Context, observer, domain, host string) vpsObservation {
	r := vpsObservation{Observer: observer, Domain: domain, Host: host, StartedAt: time.Now().UTC(), Status: "unknown"}
	p, err := ingress.ObserveNativeDirectDNS(ctx, domain, host)
	if err != nil {
		r.CheckedAt = time.Now().UTC()
		r.Reason = "public-dns-unconfirmed"
		return r
	}
	r.MX, r.ExpiresAt = p.MX, p.ExpiresAt
	ctx, cancel := context.WithDeadline(ctx, p.ExpiresAt)
	defer cancel()
	r.Addresses = probePublicMX(ctx, host, p.Addresses, vpsAddressTimeout)
	r.CheckedAt = time.Now().UTC()
	r.Status, r.Reason = r.summary(r.CheckedAt)
	return r
}

// The VPS action always uses STARTTLS on port 25. A later phase implies
// that the TCP connection and all preceding protocol steps succeeded.
func (a mxSMTPAddress) validProgress() bool {
	switch a.Phase {
	case "pending":
		return a.TCP == "unknown" && a.SMTP == "unknown" && (a.Reason == smtpProbeReasonTimeout || a.Reason == smtpProbeReasonCanceled)
	case "connect":
		return a.TCP == "refused" && a.SMTP == "refused" ||
			(a.TCP == "unknown" || a.TCP == "connected") && a.SMTP == "unknown"
	case "greeting":
		return a.TCP == "connected" && (a.SMTP == "unexpected-banner" || a.SMTP == "unknown" ||
			a.SMTP == "smtp-greeting" && a.TLS == "unknown" && a.Reason == smtpProbeReasonResponse)
	case "ehlo":
		return a.TCP == "connected" && a.SMTP == "smtp-greeting" && (a.TLS == "unknown" || a.TLS == "not-advertised")
	case "starttls":
		return a.TCP == "connected" && a.SMTP == "smtp-greeting" && a.TLS == "unknown"
	case "tls":
		return a.TCP == "connected" && a.SMTP == "smtp-greeting" && (a.TLS == "unknown" || a.TLS == "verified" || a.TLS == "invalid-certificate")
	}
	return false
}

// Reachability describes SMTP at this observer. TLS has a separate result.
// Neither a missing observation nor an observer's own network error is a refusal.
func (r vpsObservation) summary(now time.Time) (string, string) {
	if r.Reason == "public-dns-unconfirmed" && len(r.Addresses) == 0 && len(r.MX) == 0 {
		return "unknown", r.Reason
	}
	fact := sourceproof.Fact{State: "observed", StartedAt: r.StartedAt, CheckedAt: r.CheckedAt, ExpiresAt: r.ExpiresAt}
	if !fact.FreshAt(now) || r.CheckedAt.Sub(r.StartedAt) > vpsObservationTimeout {
		return "unknown", "observation-stale"
	}
	if len(r.MX) != 1 || r.MX[0].Host != r.Host || len(r.Addresses) < 1 || len(r.Addresses) > 8 ||
		r.ExpiresAt.After(r.CheckedAt.Add(time.Duration(r.MX[0].TTL)*time.Second)) {
		return "unknown", "observation-invalid"
	}
	seen := map[netip.Addr]bool{}
	reached, failed := 0, 0
	for _, a := range r.Addresses {
		ip, err := netip.ParseAddr(a.Address)
		if err != nil || !sourceproof.GloballyRoutable(ip) || seen[ip] || !a.validProgress() || a.CheckedAt.Before(r.StartedAt) ||
			a.CheckedAt.After(r.CheckedAt) || r.ExpiresAt.After(r.CheckedAt.Add(time.Duration(a.TTL)*time.Second)) {
			return "unknown", "observation-invalid"
		}
		seen[ip] = true
		switch {
		case a.SMTP == "smtp-greeting" && a.Reason == "" && (a.TLS == "verified" || a.TLS == "not-advertised" || a.TLS == "invalid-certificate"):
			reached++
		case (a.SMTP == "refused" || a.SMTP == "unexpected-banner") && a.TLS == "" && a.Reason == "":
			failed++
		case (a.SMTP == "unknown" && a.TLS == "") || (a.SMTP == "smtp-greeting" && a.TLS == "unknown"):
			switch a.Reason {
			case smtpProbeReasonTimeout, smtpProbeReasonCanceled, smtpProbeReasonNetwork, smtpProbeReasonHost,
				smtpProbeReasonConnect, smtpProbeReasonResponse, smtpProbeReasonTLS:
			default:
				return "unknown", "observation-invalid"
			}
		default:
			return "unknown", "observation-invalid"
		}
	}
	switch {
	case reached == len(r.Addresses):
		return "reachable", ""
	case reached > 0:
		return "partial", "address-results-differ"
	case failed == len(r.Addresses):
		return "unreachable", "smtp-unavailable"
	default:
		return "unknown", "observation-incomplete"
	}
}

// Check the exact one-shot output on the receiving host. The channel, not
// the reported hostname, authenticates the operator's chosen observer.
func checkVPSObservation(in io.Reader, expected, local, domain, host string) vpsObservation {
	failure := vpsObservation{Observer: expected, Domain: domain, Host: host, Status: "unknown", Reason: "observer-unavailable"}
	if strings.EqualFold(expected, local) || strings.EqualFold(expected, host) {
		failure.Reason = "observer-not-independent"
		return failure
	}
	raw, err := io.ReadAll(io.LimitReader(in, 16385))
	if err != nil || len(raw) == 0 {
		return failure
	}
	var r vpsObservation
	failure.Reason = "observation-invalid"
	if len(raw) > 16384 || json.Unmarshal(raw, &r) != nil || r.Observer != expected || r.Domain != domain || r.Host != host {
		return failure
	}
	encoded, err := json.Marshal(r)
	if err != nil || !bytes.Equal(encoded, bytes.TrimSpace(raw)) {
		return failure
	}
	status, reason := r.summary(time.Now().UTC())
	if reason == "observation-stale" {
		failure.CheckedAt, failure.ExpiresAt, failure.Reason = r.CheckedAt, r.ExpiresAt, reason
		return failure
	}
	if reason == "observation-invalid" || r.Status != status || r.Reason != reason {
		return failure
	}
	return r
}

func vpsObservationCommand(args []string, in io.Reader, out io.Writer) error {
	usage := errors.New("usage: mail-observe-vps [--check OBSERVER] DOMAIN MX_HOST")
	check := len(args) == 4 && args[0] == "--check"
	expected := ""
	if check {
		expected, args = args[1], args[2:]
		if expected == "" || len(expected) > 253 || strings.ContainsAny(expected, " \t\r\n/") {
			return usage
		}
	}
	if len(args) != 2 || !sourceproof.PublicHostname(args[0]) || !sourceproof.PublicHostname(args[1]) {
		return usage
	}
	local, err := os.Hostname()
	if err != nil || local == "" {
		return errors.New("observer hostname unavailable")
	}
	if check {
		if f, ok := in.(*os.File); ok {
			// Bound a stalled pipe. A regular results file has no deadline support.
			_ = f.SetReadDeadline(time.Now().Add(vpsObservationTimeout + 5*time.Second))
		}
		return json.NewEncoder(out).Encode(checkVPSObservation(in, expected, local, args[0], args[1]))
	}
	ctx, cancel := context.WithTimeout(context.Background(), vpsObservationTimeout)
	defer cancel()
	return json.NewEncoder(out).Encode(observeVPS(ctx, local, args[0], args[1]))
}
