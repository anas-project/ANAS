package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"io"
	"net/netip"
	"sort"
	"strings"
	"time"
)

// These are explicit private persistence projections, not public response DTOs.
// sourceproof deliberately serializes to{}; marshaling it directly would erase
// every fact and could not support a later activation decision.
type publicScopeWire struct{ SourceID, Generation, Provider, Path, Address, MailboxID, OwnerAnchor, ClaimVersion, BindingID, RuleID, DestinationID string }
type publicPeerWire struct{ Host, Address string }
type publicFactWire struct {
	State, Reason                   string
	StartedAt, CheckedAt, ExpiresAt time.Time
}
type publicMXWire struct {
	Host       string
	Preference uint16
	TTL        uint32
}
type publicAddressWire struct {
	Address string
	TTL     uint32
}
type publicDNSWire struct {
	Fact                publicFactWire
	Domain, AddressHost string
	MX                  []publicMXWire
	Addresses           []publicAddressWire
}
type publicRuleWire struct {
	Fact                        publicFactWire
	ID, Address, Action, Target string
}
type publicDestinationWire struct {
	Fact        publicFactWire
	ID, Address string
}
type publicArtifactWire struct {
	Fact                                                  publicFactWire
	WorkerID, WorkerName, VersionID, Bucket, EntryVersion string
}
type publicObservationWire struct {
	Schema                          string
	Scope                           publicScopeWire
	StartedAt, CheckedAt, ExpiresAt time.Time
	Peer                            publicPeerWire
	DNS                             publicDNSWire
	ProviderDNS                     publicFactWire
	ProviderMX                      []publicMXWire
	Rule                            publicRuleWire
	Destination                     publicDestinationWire
	Artifact                        publicArtifactWire
	ForwardDNS                      publicDNSWire
	ForwardPeer                     *publicPeerWire
}

func publicFactEncode(f sourceproof.Fact) publicFactWire {
	return publicFactWire{f.State, f.Reason, f.StartedAt, f.CheckedAt, f.ExpiresAt}
}
func (f publicFactWire) decode() sourceproof.Fact {
	return sourceproof.Fact{State: f.State, Reason: f.Reason, StartedAt: f.StartedAt, CheckedAt: f.CheckedAt, ExpiresAt: f.ExpiresAt}
}
func publicPeerEncode(p sourceproof.PublicPeer) publicPeerWire {
	return publicPeerWire{p.Host, p.Address.String()}
}
func (p publicPeerWire) decode() sourceproof.PublicPeer {
	a, _ := netip.ParseAddr(p.Address)
	return sourceproof.PublicPeer{Host: p.Host, Address: a}
}
func publicMXEncode(v []sourceproof.MXRecord) []publicMXWire {
	out := []publicMXWire{}
	for _, r := range v {
		out = append(out, publicMXWire{r.Host, r.Preference, r.TTL})
	}
	return out
}
func publicMXDecode(v []publicMXWire) []sourceproof.MXRecord {
	out := []sourceproof.MXRecord{}
	for _, r := range v {
		out = append(out, sourceproof.MXRecord{Host: r.Host, Preference: r.Preference, TTL: r.TTL})
	}
	return out
}
func publicDNSEncode(v sourceproof.DNSObservation) publicDNSWire {
	out := publicDNSWire{Fact: publicFactEncode(v.Fact), Domain: v.Domain, AddressHost: v.AddressHost, MX: publicMXEncode(v.MX), Addresses: []publicAddressWire{}}
	for _, a := range v.Addresses {
		out.Addresses = append(out.Addresses, publicAddressWire{a.Address.String(), a.TTL})
	}
	return out
}
func (v publicDNSWire) decode() sourceproof.DNSObservation {
	out := sourceproof.DNSObservation{Fact: v.Fact.decode(), Domain: v.Domain, AddressHost: v.AddressHost, MX: publicMXDecode(v.MX), Addresses: []sourceproof.AddressRecord{}}
	for _, r := range v.Addresses {
		a, _ := netip.ParseAddr(r.Address)
		out.Addresses = append(out.Addresses, sourceproof.AddressRecord{Address: a, TTL: r.TTL})
	}
	return out
}
func encodePublicObservation(v sourceproof.PublicObservation) ([]byte, error) {
	s := v.Scope
	out := publicObservationWire{Schema: "anas.mail-public-ingress-private/v1", Scope: publicScopeWire{s.SourceID, s.Generation, s.Provider, s.Path, s.Address, s.MailboxID, s.OwnerAnchor, s.ClaimVersion, s.BindingID, s.RuleID, s.DestinationID}, StartedAt: v.StartedAt, CheckedAt: v.CheckedAt, ExpiresAt: v.ExpiresAt, Peer: publicPeerEncode(v.Peer), DNS: publicDNSEncode(v.DNS), ProviderDNS: publicFactEncode(v.ProviderDNS), ProviderMX: publicMXEncode(v.ProviderMX), Rule: publicRuleWire{publicFactEncode(v.Rule.Fact), v.Rule.ID, v.Rule.Address, v.Rule.Action, v.Rule.Target}, Destination: publicDestinationWire{publicFactEncode(v.Destination.Fact), v.Destination.ID, v.Destination.Address}, Artifact: publicArtifactWire{publicFactEncode(v.Artifact.Fact), v.Artifact.WorkerID, v.Artifact.WorkerName, v.Artifact.VersionID, v.Artifact.Bucket, v.Artifact.EntryVersion}, ForwardDNS: publicDNSEncode(v.ForwardDNS)}
	if v.ForwardPeer != nil {
		p := publicPeerEncode(*v.ForwardPeer)
		out.ForwardPeer = &p
	}
	return activationJSON(out)
}
func decodePublicObservation(raw []byte) (sourceproof.PublicObservation, error) {
	var out sourceproof.PublicObservation
	var wire publicObservationWire
	if len(raw) == 0 || len(raw) > 32768 {
		return out, ErrSetupVerificationInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(&wire) != nil || decoder.Decode(&extra) != io.EOF || wire.Schema != "anas.mail-public-ingress-private/v1" {
		return out, ErrSetupVerificationInvalid
	}
	s := wire.Scope
	out = sourceproof.PublicObservation{Scope: sourceproof.Scope{SourceID: s.SourceID, Generation: s.Generation, Provider: s.Provider, Path: s.Path, Address: s.Address, MailboxID: s.MailboxID, OwnerAnchor: s.OwnerAnchor, ClaimVersion: s.ClaimVersion, BindingID: s.BindingID, RuleID: s.RuleID, DestinationID: s.DestinationID}, StartedAt: wire.StartedAt, CheckedAt: wire.CheckedAt, ExpiresAt: wire.ExpiresAt, Peer: wire.Peer.decode(), DNS: wire.DNS.decode(), ProviderDNS: wire.ProviderDNS.decode(), ProviderMX: publicMXDecode(wire.ProviderMX), Rule: sourceproof.RuleObservation{Fact: wire.Rule.Fact.decode(), ID: wire.Rule.ID, Address: wire.Rule.Address, Action: wire.Rule.Action, Target: wire.Rule.Target}, Destination: sourceproof.DestinationObservation{Fact: wire.Destination.Fact.decode(), ID: wire.Destination.ID, Address: wire.Destination.Address}, Artifact: sourceproof.ArtifactObservation{Fact: wire.Artifact.Fact.decode(), WorkerID: wire.Artifact.WorkerID, WorkerName: wire.Artifact.WorkerName, VersionID: wire.Artifact.VersionID, Bucket: wire.Artifact.Bucket, EntryVersion: wire.Artifact.EntryVersion}, ForwardDNS: wire.ForwardDNS.decode()}
	if wire.ForwardPeer != nil {
		p := wire.ForwardPeer.decode()
		out.ForwardPeer = &p
	}
	if out.Scope.Validate() != nil {
		return sourceproof.PublicObservation{}, ErrSetupVerificationInvalid
	}
	return out, nil
}

func ingressDNSMatches(v sourceproof.DNSObservation, domain string, peer sourceproof.PublicPeer, now time.Time) bool {
	return ingressDNSProblem(v, domain, peer, now) == ""
}

// ingressDNSProblem names the first DNS check that fails, or returns "".
func ingressDNSProblem(v sourceproof.DNSObservation, domain string, peer sourceproof.PublicPeer, now time.Time) string {
	switch {
	case !v.Fact.FreshAt(now):
		return "dns-not-fresh"
	case v.Domain != domain:
		return "dns-domain-mismatch"
	case peer.Validate() != nil:
		return "peer-invalid"
	case v.AddressHost != peer.Host:
		return "dns-address-host-mismatch"
	case len(v.MX) == 0 || len(v.MX) > 64:
		return "dns-mx-count"
	case len(v.Addresses) == 0 || len(v.Addresses) > 64:
		return "dns-address-count"
	}
	matchedHost, matchedIP := false, false
	seen := map[string]bool{}
	for _, r := range v.MX {
		if !sourceproof.PublicHostname(r.Host) || r.TTL == 0 || seen[r.Host] {
			return "dns-mx-invalid"
		}
		seen[r.Host] = true
		if r.Host == peer.Host {
			matchedHost = true
		}
	}
	seen = map[string]bool{}
	for _, r := range v.Addresses {
		if !sourceproof.GloballyRoutable(r.Address) || r.TTL == 0 || seen[r.Address.String()] {
			return "dns-address-invalid"
		}
		seen[r.Address.String()] = true
		if r.Address == peer.Address {
			matchedIP = true
		}
	}
	if !matchedHost {
		return "peer-not-in-mx"
	}
	if !matchedIP {
		return "peer-address-not-in-dns"
	}
	return ""
}
func ingressMXEqual(a, b []sourceproof.MXRecord) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	key := func(v []sourceproof.MXRecord) []string {
		out := []string{}
		for _, r := range v {
			out = append(out, r.Host+"\x00"+string(rune(r.Preference)))
		}
		sort.Strings(out)
		return out
	}
	x, y := key(a), key(b)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// A complete public observation has independently observed every applicable
// layer. No overall browser/provider pass flag is accepted; SMTP and the source
// origin/raw/native chain are additional requirements checked by activation.
func ValidatePublicIngressObservation(scope sourceproof.Scope, v sourceproof.PublicObservation, now time.Time) bool {
	return PublicIngressObservationProblem(scope, v, now) == ""
}

// PublicIngressObservationProblem names the first check that rejects a public
// observation, or returns "". The name is for logs and errors only.
func PublicIngressObservationProblem(scope sourceproof.Scope, v sourceproof.PublicObservation, now time.Time) string {
	switch {
	case scope.Validate() != nil:
		return "scope-invalid"
	case v.Scope != scope:
		return "scope-mismatch"
	case v.StartedAt.IsZero() || v.CheckedAt.Before(v.StartedAt) || v.CheckedAt.After(now):
		return "observation-time-invalid"
	case v.ExpiresAt.Before(now):
		return "observation-expired"
	case v.ExpiresAt.After(v.CheckedAt.Add(sourceproof.PublicObservationMaxAge)):
		return "observation-expiry-too-far"
	}
	_, domain, _ := strings.Cut(scope.Address, "@")
	if p := ingressDNSProblem(v.DNS, domain, v.Peer, now); p != "" {
		return p
	}
	ruleOK := func(action, target string) string {
		switch {
		case scope.RuleID == "":
			return "rule-id-missing"
		case !v.ProviderDNS.FreshAt(now):
			return "provider-dns-not-fresh"
		case !ingressMXEqual(v.DNS.MX, v.ProviderMX):
			return "provider-mx-differs-from-public-mx"
		case !v.Rule.Fact.FreshAt(now):
			return "rule-not-fresh"
		case v.Rule.ID != scope.RuleID || v.Rule.Address != scope.Address:
			return "rule-mismatch"
		case v.Rule.Action != action || v.Rule.Target != target:
			return "rule-target-mismatch"
		}
		return ""
	}
	switch scope.Path {
	case sourceproof.PathWorker:
		if p := ruleOK("worker", v.Artifact.WorkerName); p != "" {
			return p
		}
		switch {
		case v.Artifact.WorkerName == "" || v.Artifact.WorkerID == "" || v.Artifact.VersionID == "" || v.Artifact.Bucket == "" || v.Artifact.EntryVersion != "worker-email/v1":
			return "worker-artifact-incomplete"
		case !v.Artifact.Fact.FreshAt(now):
			return "worker-artifact-not-fresh"
		case v.Destination.Fact.State != "not-applicable" || v.ForwardPeer != nil:
			return "unexpected-forward-facts"
		}
		return ""
	case sourceproof.PathCloudflareForward:
		_, forwardDomain, ok := strings.Cut(v.Destination.Address, "@")
		if !ok || scope.DestinationID == "" {
			return "destination-missing"
		}
		if p := ruleOK("forward", v.Destination.Address); p != "" {
			return p
		}
		switch {
		case !v.Destination.Fact.FreshAt(now):
			return "destination-not-fresh"
		case v.Destination.ID != scope.DestinationID:
			return "destination-mismatch"
		case v.ForwardPeer == nil:
			return "forward-peer-missing"
		case v.Artifact.Fact.State != "not-applicable":
			return "unexpected-worker-facts"
		}
		if p := ingressDNSProblem(v.ForwardDNS, forwardDomain, *v.ForwardPeer, now); p != "" {
			return "forward-" + p
		}
		return ""
	case sourceproof.PathSelfManagedRelay:
		if v.ProviderDNS.State != "not-applicable" || v.Rule.Fact.State != "not-applicable" || v.Destination.Fact.State != "not-applicable" || v.Artifact.Fact.State != "not-applicable" || v.ForwardPeer != nil {
			return "unexpected-provider-facts"
		}
		return ""
	}
	return "path-unknown"
}

// publicObservationRejected wraps ErrIngressActivationRequired with the
// failing check so the service can log why a step was refused.
func publicObservationRejected(stage string, scope sourceproof.Scope, v sourceproof.PublicObservation, now time.Time) error {
	if p := PublicIngressObservationProblem(scope, v, now); p != "" {
		return fmt.Errorf("%w: %s public observation: %s", ErrIngressActivationRequired, stage, p)
	}
	return nil
}
