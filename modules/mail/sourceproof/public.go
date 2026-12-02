package sourceproof

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"strings"
	"time"

	"github.com/anas-project/ANAS/internal/directorymail"
)

const (
	PathWorker              = "worker"
	PathCloudflareForward   = "cloudflare-forward"
	PathSelfManagedRelay    = "self-managed-relay"
	PublicSMTPPort          = 25
	PublicObservationMaxAge = 5 * time.Minute
)

// Scope comes only from the original stored canary/claim and owned external
// operation. No public handler decodes it. Provider configuration, endpoints,
// credentials, nonce and MIME are deliberately not caller-settable fields.
type Scope struct {
	SourceID      string `json:"-"`
	Generation    string `json:"-"`
	Provider      string `json:"-"`
	Path          string `json:"-"`
	Address       string `json:"-"`
	MailboxID     string `json:"-"`
	OwnerAnchor   string `json:"-"`
	ClaimVersion  string `json:"-"`
	BindingID     string `json:"-"`
	RuleID        string `json:"-"`
	DestinationID string `json:"-"`
}

func (Scope) String() string   { return "[private public ingress scope]" }
func (Scope) GoString() string { return "[private public ingress scope]" }

func (s Scope) Validate() error {
	for _, id := range []string{s.SourceID, s.Generation, s.MailboxID, s.OwnerAnchor, s.ClaimVersion} {
		if !uuid.MatchString(id) {
			return ErrInvalid
		}
	}
	local, domain, ok := strings.Cut(s.Address, "@")
	address, err := directorymail.Address(local, domain)
	if !ok || err != nil || address != s.Address || len(address) > 254 || !PublicHostname(domain) {
		return ErrInvalid
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{s.SourceID, s.Generation, s.Address, s.ClaimVersion, s.MailboxID, s.OwnerAnchor}, "\x00")))
	if s.BindingID != hex.EncodeToString(sum[:]) || s.RuleID != "" && !providerID.MatchString(s.RuleID) || s.DestinationID != "" && !providerID.MatchString(s.DestinationID) {
		return ErrInvalid
	}
	switch s.Path {
	case PathWorker:
		if s.Provider != "worker-r2" || s.DestinationID != "" {
			return ErrInvalid
		}
	case PathCloudflareForward:
		if s.Provider != "cloud-relay" {
			return ErrInvalid
		}
	case PathSelfManagedRelay:
		if s.Provider != "cloud-relay" || s.RuleID != "" || s.DestinationID != "" {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

// PublicPeer contains the one actual MX/address chosen before dispatch. The
// post-observation validates this same pair; it cannot select a replacement.
type PublicPeer struct {
	Host    string     `json:"-"`
	Address netip.Addr `json:"-"`
}

func (PublicPeer) String() string   { return "[private public SMTP peer]" }
func (PublicPeer) GoString() string { return "[private public SMTP peer]" }
func (p PublicPeer) Validate() error {
	if !PublicHostname(p.Host) || !GloballyRoutable(p.Address) {
		return ErrInvalid
	}
	return nil
}

type Fact struct {
	State     string    `json:"-"`
	Reason    string    `json:"-"`
	StartedAt time.Time `json:"-"`
	CheckedAt time.Time `json:"-"`
	ExpiresAt time.Time `json:"-"`
}

func (Fact) String() string   { return "[private public ingress fact]" }
func (Fact) GoString() string { return "[private public ingress fact]" }

// FreshAt validates an individual observed layer. It is not a complete-public
// success predicate: the Store must still require every applicable layer and
// the original transport/source/raw/native/authority chain.
func (f Fact) FreshAt(now time.Time) bool {
	return f.State == "observed" && f.Reason == "" && !f.StartedAt.IsZero() && !f.CheckedAt.Before(f.StartedAt) && !f.CheckedAt.After(now) && f.ExpiresAt.After(now) && !f.ExpiresAt.After(f.CheckedAt.Add(PublicObservationMaxAge))
}

type MXRecord struct {
	Host       string `json:"-"`
	Preference uint16 `json:"-"`
	TTL        uint32 `json:"-"`
}
type AddressRecord struct {
	Address netip.Addr `json:"-"`
	TTL     uint32     `json:"-"`
}
type DNSObservation struct {
	Fact        Fact            `json:"-"`
	Domain      string          `json:"-"`
	AddressHost string          `json:"-"`
	MX          []MXRecord      `json:"-"`
	Addresses   []AddressRecord `json:"-"`
}
type RuleObservation struct {
	Fact    Fact   `json:"-"`
	ID      string `json:"-"`
	Address string `json:"-"`
	Action  string `json:"-"`
	Target  string `json:"-"`
}
type DestinationObservation struct {
	Fact    Fact   `json:"-"`
	ID      string `json:"-"`
	Address string `json:"-"`
}
type ArtifactObservation struct {
	Fact         Fact   `json:"-"`
	WorkerID     string `json:"-"`
	WorkerName   string `json:"-"`
	VersionID    string `json:"-"`
	Bucket       string `json:"-"`
	EntryVersion string `json:"-"`
}

// Every field is private in-process evidence. There is deliberately no overall
// pass/ready field and JSON marshaling exposes none of these values. Safe UI
// projection belongs to the independently authorized durable ledger.
type PublicObservation struct {
	Scope       Scope                  `json:"-"`
	StartedAt   time.Time              `json:"-"`
	CheckedAt   time.Time              `json:"-"`
	ExpiresAt   time.Time              `json:"-"`
	Peer        PublicPeer             `json:"-"`
	DNS         DNSObservation         `json:"-"`
	ProviderDNS Fact                   `json:"-"`
	ProviderMX  []MXRecord             `json:"-"`
	Rule        RuleObservation        `json:"-"`
	Destination DestinationObservation `json:"-"`
	Artifact    ArtifactObservation    `json:"-"`
	ForwardDNS  DNSObservation         `json:"-"`
	ForwardPeer *PublicPeer            `json:"-"`
}

func (PublicObservation) String() string   { return "[private public ingress observation]" }
func (PublicObservation) GoString() string { return "[private public ingress observation]" }

type PublicObserver interface {
	ObservePublicIngress(context.Context, Scope, *PublicPeer) (PublicObservation, error)
}

// PublicHostname accepts only canonical DNS names, never numeric endpoints,
// single-label host-file names, URL syntax or reserved local/test suffixes.
func PublicHostname(name string) bool {
	if len(name) < 3 || len(name) > 253 || strings.ToLower(name) != name || strings.HasSuffix(name, ".") {
		return false
	}
	if _, err := netip.ParseAddr(name); err == nil {
		return false
	}
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if len(part) < 1 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, c := range part {
			if c != '-' && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
				return false
			}
		}
	}
	switch parts[len(parts)-1] {
	case "localhost", "local", "lan", "internal", "test", "invalid", "example":
		return false
	}
	return true
}

var nonPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.31.196.0/24"), netip.MustParsePrefix("192.52.193.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("192.175.48.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}
var globalIPv6Allocation = netip.MustParsePrefix("2000::/3")

// GloballyRoutable is deliberately conservative. Mapped/translated, special,
// private, documentation and transition addresses are not dial candidates.
func GloballyRoutable(address netip.Addr) bool {
	if !address.IsValid() || address.Zone() != "" || address.Is4In6() || !address.IsGlobalUnicast() || address.IsPrivate() || address.Is6() && !globalIPv6Allocation.Contains(address) {
		return false
	}
	for _, prefix := range nonPublicPrefixes {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}
