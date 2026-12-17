// TEST_CASES: MAILMOD-T-005
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
	"github.com/anas-project/ANAS/modules/mail/store"
)

type readinessHTTPStore struct {
	*setupHTTPStore
	evidence store.SetupReadinessEvidence
	err      error
	after    func()
	reads    int
}

func (s *readinessHTTPStore) SetupRuntimeReadiness(context.Context) (store.SetupReadinessEvidence, error) {
	s.reads++
	if s.after != nil {
		s.after()
	}
	return s.evidence, s.err
}

// This is synthetic unit evidence, not a captured provider or delivery result.
func readinessProofFixture(t *testing.T) (*loginHandler, *readinessHTTPStore, *setupHTTPDirectory, *verificationSource) {
	t.Helper()
	h, base, directory, source := verificationFixture(t)
	base.state.Draft.Domain = "example.net"
	base.state.Draft.SourceURL = "https://source.example.net"
	id := "10000000-0000-4000-8000-000000000001"
	generation := "20000000-0000-4000-8000-000000000002"
	source.reports[0].ID, source.reports[0].Generation = id, generation
	source.reports[0].Domains = []string{base.state.Draft.Domain}
	source.reports[0].binding = &ingress.SourceSpec{
		ID: id, Generation: generation, Provider: "worker-r2", Mode: "active",
		Origin: base.state.Draft.SourceURL, Domains: []string{base.state.Draft.Domain},
		CapacityBytes: 4096, DeliveredDays: 7,
	}
	binding := ledgerHostResult().Binding
	binding.Limits.Domains = []string{base.state.Draft.Domain}
	binding.IngressCapacityBytes = 4096
	binding.Sources = []application.MailVerificationSource{{
		ID: id, Generation: generation, Provider: "worker-r2", Mode: "active",
		Origin: base.state.Draft.SourceURL, Domains: []string{base.state.Draft.Domain},
		CapacityBytes: 4096, DeliveredDays: 7,
	}}
	now := time.Now().UTC()
	sourceAt, nativeAt, publicAt := now.Add(-5*time.Second), now.Add(-4*time.Second), now.Add(-2*time.Second)
	fact := sourceproof.Fact{State: "observed", StartedAt: now.Add(-3 * time.Second), CheckedAt: publicAt, ExpiresAt: now.Add(30 * time.Second)}
	scope := sourceproof.Scope{
		SourceID: id, Generation: generation, Provider: "worker-r2", Path: sourceproof.PathWorker,
		Address: "person@example.net", MailboxID: "30000000-0000-4000-8000-000000000003",
		OwnerAnchor: "40000000-0000-4000-8000-000000000004", ClaimVersion: "50000000-0000-4000-8000-000000000005",
		RuleID: strings.Repeat("a", 32),
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{scope.SourceID, scope.Generation, scope.Address, scope.ClaimVersion, scope.MailboxID, scope.OwnerAnchor}, "\x00")))
	scope.BindingID = hex.EncodeToString(sum[:])
	mx := []sourceproof.MXRecord{{Host: "mx.example.net", Preference: 10, TTL: 60}}
	public := sourceproof.PublicObservation{
		Scope: scope, StartedAt: fact.StartedAt, CheckedAt: fact.CheckedAt, ExpiresAt: fact.ExpiresAt,
		Peer: sourceproof.PublicPeer{Host: "mx.example.net", Address: netip.MustParseAddr("1.1.1.1")},
		DNS: sourceproof.DNSObservation{
			Fact: fact, Domain: base.state.Draft.Domain, AddressHost: "mx.example.net", MX: mx,
			Addresses: []sourceproof.AddressRecord{{Address: netip.MustParseAddr("1.1.1.1"), TTL: 60}},
		},
		ProviderDNS: fact, ProviderMX: mx,
		Rule:        sourceproof.RuleObservation{Fact: fact, ID: scope.RuleID, Address: scope.Address, Action: "worker", Target: "fixture-worker"},
		Destination: sourceproof.DestinationObservation{Fact: sourceproof.Fact{State: "not-applicable"}},
		Artifact:    sourceproof.ArtifactObservation{Fact: fact, WorkerID: "fixture-worker-id", WorkerName: "fixture-worker", VersionID: "fixture-version", Bucket: "fixture-bucket", EntryVersion: "worker-email/v1"},
	}
	evidence := store.SetupReadinessEvidence{
		Setup: base.state, CheckedAt: now.Add(-time.Second), ExpiresAt: now.Add(25 * time.Second),
		Binding: binding, Public: public, SourceID: id, Generation: generation,
		GateVersion: 4, ProbeVersion: 2, RunVersion: 9, Reason: "current-inbound-proof",
		InboundProofAt: &sourceAt, PublicProofAt: &publicAt, NativeProofAt: &nativeAt,
	}
	if !evidence.Current(base.state, now) {
		t.Fatal("invalid synthetic fixture")
	}
	data := &readinessHTTPStore{setupHTTPStore: base, evidence: evidence}
	h.store = data
	h.lookupMX = func(context.Context, string) ([]*net.MX, error) {
		return []*net.MX{{Host: "mx.example.net.", Pref: 10}}, nil
	}
	h.lookupIP = func(_ context.Context, family, _ string) ([]net.IP, error) {
		if family == "ip4" {
			return []net.IP{net.ParseIP("1.1.1.1")}, nil
		}
		return nil, &net.DNSError{IsNotFound: true}
	}
	return h, data, directory, source
}

func TestSetupReadinessProjectsOriginalInboundProofWithoutInventingFinalOutbound(t *testing.T) {
	h, data, _, _ := readinessProofFixture(t)
	w := verificationRequest(h, `{"revision":3}`, nil)
	var result setupVerification
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal("verification response", w.Code, w.Body.String())
	}
	for _, id := range []string{"limits", "dns", "cloud_storage", "routing", "routing_access", "local_delivery", "activation"} {
		c := verificationCheck(t, result, id)
		if c.State != "passed" || c.ObservedAt == nil || c.ObservedAt.After(c.CheckedAt) {
			t.Fatal("missing configuration-bound positive layer", id, c)
		}
	}
	if verificationCheck(t, result, "outbound_delivery").State != "unknown" || result.Enabled || result.CanEnable {
		t.Fatal("inbound/native/upstream evidence became final outbound delivery")
	}
	if !result.InboundEnabled || result.OutboundVerified {
		t.Fatal("missing independent receiver hid a proven inbound path")
	}
	if data.reads != 1 || data.saves != 0 {
		t.Fatal("readiness projection became a writer or repeated producer")
	}
}

func TestSetupReadinessCurrentPublicationRetainsOriginalExpiredCanaryTime(t *testing.T) {
	h, data, _, _ := readinessProofFixture(t)
	shift := func(v *time.Time) { *v = v.Add(-time.Hour) }
	fact := func(v *sourceproof.Fact) { shift(&v.StartedAt); shift(&v.CheckedAt); shift(&v.ExpiresAt) }
	p := &data.evidence.Public
	shift(&p.StartedAt)
	shift(&p.CheckedAt)
	shift(&p.ExpiresAt)
	fact(&p.DNS.Fact)
	fact(&p.ProviderDNS)
	fact(&p.Rule.Fact)
	fact(&p.Artifact.Fact)
	shift(data.evidence.InboundProofAt)
	shift(data.evidence.NativeProofAt)
	shift(data.evidence.PublicProofAt)
	w := verificationRequest(h, `{"revision":3}`, nil)
	var result setupVerification
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.InboundEnabled || result.OutboundVerified {
		t.Fatal("expired human/canary observation withdrew current activated inbound")
	}
	for _, id := range []string{"activation", "cloud_storage", "local_delivery", "dns"} {
		check := verificationCheck(t, result, id)
		if check.State != "passed" || check.ObservedAt == nil || check.ObservedAt.After(time.Now().Add(-59*time.Minute)) {
			t.Fatal("historical proof time was renewed", id)
		}
	}
}

func TestSetupReadinessConsumesIndependentReceiverForCurrentConfiguration(t *testing.T) {
	for _, mode := range []string{"complete", "receiver-absent", "configuration-changed", "publication-expired", "receiver-future", "notification-pending"} {
		t.Run(mode, func(t *testing.T) {
			h, data, _, source := readinessProofFixture(t)
			readinessNativeStatusFixture(t, h)
			at := time.Now().UTC().Add(-30 * time.Second)
			data.evidence.OutboundProofAt = &at
			switch mode {
			case "receiver-absent":
				data.evidence.OutboundProofAt = nil
			case "configuration-changed":
				data.evidence.Setup.Draft.Outbound.Provider = "smtp"
			case "publication-expired":
				data.evidence.ExpiresAt = time.Now().Add(-time.Second)
			case "receiver-future":
				at = time.Now().Add(time.Hour)
			case "notification-pending":
				data.state.Draft.NotificationURL = "https://notify.example.net"
				data.state.Draft.NotificationSecretRef = "secrets.MAIL_NOTIFY"
				data.evidence.Setup = data.state
				data.evidence.Binding.Sources[0].Notifications = true
				source.reports[0].binding.Notifications = true
			}
			w := verificationRequest(h, `{"revision":3}`, nil)
			var result setupVerification
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal("receiver readiness response", w.Code)
			}
			want := mode == "complete"
			if result.Enabled != want || result.CanEnable != want {
				t.Fatal("overall readiness accepted wrong layer", mode, result.Checks)
			}
			inbound := mode != "configuration-changed" && mode != "publication-expired"
			if result.InboundEnabled != inbound {
				t.Fatal("inbound state coupled to receiver/notification", mode)
			}
			outbound := mode == "complete" || mode == "notification-pending"
			if result.OutboundVerified != outbound {
				t.Fatal("outbound receiver binding ignored", mode)
			}
			if outbound && verificationCheck(t, result, "outbound_delivery").ObservedAt == nil {
				t.Fatal("original final receiver time omitted")
			}
		})
	}
}

// The existing private DMS client makes its actual bounded status request to
// this local fixture. It is not a native delivery observation or provider test.
func readinessNativeStatusFixture(t *testing.T, h *loginHandler) {
	t.Helper()
	token := strings.Repeat("d", 64)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/outbound/status" || r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unexpected fixture request", 400)
			return
		}
		_, _ = w.Write([]byte(`{"status":"unverified"}`))
	}))
	t.Cleanup(server.Close)
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	original := http.DefaultTransport
	transport := original.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "mail.example.test:9443" {
			return nil, errors.New("unexpected fixture address")
		}
		return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
	}
	http.DefaultTransport = transport
	client, err := dms.NewClient(dms.ClientConfig{URL: "https://mail.example.test:9443", ServiceToken: token}, &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: server.Certificate().DNSNames[0]})
	http.DefaultTransport = original
	if err != nil {
		t.Fatal("construct fixture native status client")
	}
	h.dms = client
}

func TestSetupReadinessHTTPStatusFollowsCompleteCurrentProof(t *testing.T) {
	for _, mode := range []string{"complete", "receiver-missing", "publication-expired", "dependency-stale", "database-unavailable"} {
		t.Run(mode, func(t *testing.T) {
			h, data, _, source := readinessProofFixture(t)
			readinessNativeStatusFixture(t, h)
			spec := *source.reports[0].binding
			h.sources = &ingressRuntime{entries: map[string]ingressEntry{spec.ID: {spec: spec}}}
			at := time.Now().UTC().Add(-30 * time.Second)
			data.evidence.OutboundProofAt = &at
			var trace []string
			sqlState := &canaryIntegrationSQL{trace: &trace}
			db := sql.OpenDB(canaryIntegrationConnector{state: sqlState})
			defer db.Close()
			switch mode {
			case "receiver-missing":
				data.evidence.OutboundProofAt = nil
			case "publication-expired":
				data.evidence.ExpiresAt = time.Now().Add(-time.Second)
			case "dependency-stale":
				h.coordinator.lastSuccess = time.Now().Add(-3 * time.Minute)
			case "database-unavailable":
				_ = db.Close()
			}
			w := httptest.NewRecorder()
			readiness(w, httptest.NewRequest("GET", "https://mail.example.test/readyz", nil), db, h)
			var result struct {
				Status   string `json:"status"`
				Enabled  bool   `json:"enabled"`
				Inbound  bool   `json:"inbound_enabled"`
				Outbound bool   `json:"outbound_verified"`
			}
			if json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal("invalid public readiness response")
			}
			want := http.StatusServiceUnavailable
			if mode == "complete" {
				want = http.StatusOK
			}
			if w.Code != want || result.Enabled != (mode == "complete") {
				t.Fatal("public readiness did not follow exact current proofs", mode, w.Code)
			}
			if mode == "receiver-missing" && (!result.Inbound || result.Outbound) {
				t.Fatal("missing receiver disabled proven inbound")
			}
			if mode == "database-unavailable" && result.Inbound {
				t.Fatal("failed current dependency presented as active")
			}
			if source.calls != 0 || data.reads != 1 || sqlState.queries != 0 {
				t.Fatal("readiness restarted producer or provider")
			}
		})
	}
}

func TestSetupReadinessInboundPolicyDoesNotDependOnUnverifiedSendingRoute(t *testing.T) {
	for _, mode := range []string{"complete", "outbound-missing", "inbound-limits", "limits-unconfirmed"} {
		t.Run(mode, func(t *testing.T) {
			h, data, _, _ := readinessProofFixture(t)
			e := data.evidence
			switch mode {
			case "outbound-missing":
				e.Binding.Outbound.Default = ""
				e.Binding.Outbound.Profiles = []application.MailVerificationOutboundProfile{}
			case "inbound-limits":
				e.Binding.Limits.CapacityBytes++
			case "limits-unconfirmed":
				e.Setup.Draft.LimitsConfirmed = false
			}
			claim := store.SetupVerificationChecksClaim{Host: store.SetupVerificationClaim{Binding: e.Binding}, Input: store.SetupVerificationChecksInput{Draft: e.Setup.Draft, Source: &e.Binding.Sources[0]}}
			if (verificationPolicy(claim).State == "passed") != (mode == "complete") {
				t.Fatal("original combined policy result changed", mode)
			}
			if setupReadinessPolicy(e) != (mode == "complete" || mode == "outbound-missing") {
				t.Fatal("receiving policy depends on missing sending route", mode)
			}
			if setupReadinessOutboundPolicy(e) != (mode != "outbound-missing") {
				t.Fatal("sending policy result changed", mode)
			}
			if mode == "outbound-missing" {
				data.evidence = e
				w := verificationRequest(h, `{"revision":3}`, nil)
				var result setupVerification
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || !result.InboundEnabled || result.OutboundVerified || result.Enabled {
					t.Fatal("missing sending route withdrew proven receiving")
				}
			}
		})
	}
}

func TestSetupReadinessRejectsExpiredOrChangedProofAtUse(t *testing.T) {
	for _, mode := range []string{"revision", "draft", "source", "generation", "source-binding", "publication-expired", "public-expired", "nested-fact-expired", "native-missing", "activation-only", "source-read-failed", "database-unavailable"} {
		t.Run(mode, func(t *testing.T) {
			h, data, _, source := readinessProofFixture(t)
			switch mode {
			case "revision":
				data.evidence.Setup.Revision++
			case "draft":
				data.evidence.Setup.Draft.Limits.MailboxBytes++
			case "source":
				source.reports[0].ID = "60000000-0000-4000-8000-000000000006"
			case "generation":
				source.reports[0].Generation = "60000000-0000-4000-8000-000000000006"
			case "source-binding":
				source.reports[0].binding.Origin = "https://changed.example.net"
			case "publication-expired":
				data.evidence.ExpiresAt = time.Now().Add(-time.Second)
			case "public-expired":
				data.evidence.Public.ExpiresAt = data.evidence.Public.CheckedAt.Add(-time.Second)
			case "nested-fact-expired":
				data.evidence.Public.Artifact.Fact.ExpiresAt = data.evidence.Public.CheckedAt.Add(-time.Second)
			case "native-missing":
				data.evidence.NativeProofAt = nil
			case "activation-only":
				data.evidence.Public = sourceproof.PublicObservation{}
			case "source-read-failed":
				source.reports[0].CloudCheck = "authentication-failed"
			case "database-unavailable":
				data.err = errors.New("private proof error")
			}
			w := verificationRequest(h, `{"revision":3}`, nil)
			var result setupVerification
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal("verification response", w.Code)
			}
			for _, id := range []string{"cloud_storage", "routing", "local_delivery", "activation"} {
				if verificationCheck(t, result, id).State == "passed" {
					t.Fatal("invalid evidence promoted", mode, id)
				}
			}
			if result.Enabled || result.CanEnable || strings.Contains(w.Body.String(), "private proof error") {
				t.Fatal("invalid readiness result")
			}
		})
	}
}

func TestSetupReadinessRequiresConfiguredDirectVPSHostForMXConflict(t *testing.T) {
	for _, tc := range []struct {
		name, host, state, reason string
	}{
		{"matching", "mx.example.test", "pending", "dns-observed-not-route-verified"},
		{"no-smtp-binding", "", "pending", "dns-observed-not-route-verified"},
		{"forward-domain", "mx.delivery.example.test", "pending", "dns-observed-not-route-verified"},
		{"different", "different.example.test", "failed", "dns-mx-conflict"},
		{"mixed", "mx.example.test", "failed", "dns-mx-conflict"},
		{"unavailable", "different.example.test", "unknown", "dns-unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, data, _, source := verificationFixture(t)
			data.state.Draft.Inbound = "vps-direct"
			report := &source.reports[0]
			report.Provider, report.binding.Provider = "cloud-relay", "cloud-relay"
			if tc.host != "" {
				report.binding.PublicIngress = &ingress.PublicIngressSpec{SMTPHost: tc.host}
			}
			switch tc.name {
			case "forward-domain":
				data.state.Draft.Inbound = "cloud-relay"
				report.binding.CloudflareForward = &ingress.CloudflareForwardSpec{Domain: "delivery.example.test"}
			case "mixed":
				h.lookupMX = func(context.Context, string) ([]*net.MX, error) {
					return []*net.MX{{Host: "mx.example.test.", Pref: 10}, {Host: "other.example.test.", Pref: 20}}, nil
				}
			case "unavailable":
				h.lookupMX = func(context.Context, string) ([]*net.MX, error) { return nil, &net.DNSError{IsTimeout: true} }
			}
			w := verificationRequest(h, `{"revision":3}`, nil)
			var result setupVerification
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal("verification response", w.Code)
			}
			if got := verificationCheck(t, result, "dns"); got.State != tc.state || got.Reason != tc.reason || got.Action != "check-receiving-dns" || result.InboundEnabled {
				t.Fatal("incorrect DNS verdict before a public proof", got)
			}
		})
	}
}

func TestSetupReadinessAcceptsSameMXSetAndRetainedIPv6Peer(t *testing.T) {
	h, data, _, _ := readinessProofFixture(t)
	public := &data.evidence.Public
	public.DNS.MX = append([]sourceproof.MXRecord{{Host: "other.example.net", Preference: 20, TTL: 60}}, public.DNS.MX...)
	public.ProviderMX = public.DNS.MX
	public.Peer.Address = netip.MustParseAddr("2606:4700:4700::1111")
	public.DNS.Addresses[0].Address = public.Peer.Address
	h.lookupMX = func(context.Context, string) ([]*net.MX, error) {
		return []*net.MX{{Host: "mx.example.net.", Pref: 10}, {Host: "other.example.net.", Pref: 20}}, nil
	}
	h.lookupIP = func(_ context.Context, family, _ string) ([]net.IP, error) {
		if family == "ip6" {
			return []net.IP{net.ParseIP("2606:4700:4700::1001"), net.ParseIP("2606:4700:4700::1111")}, nil
		}
		return nil, &net.DNSError{IsNotFound: true}
	}
	w := verificationRequest(h, `{"revision":3}`, nil)
	var result setupVerification
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal("verification response", w.Code)
	}
	if got := verificationCheck(t, result, "dns"); got.State != "passed" || got.Reason != "current-dns-matches-original-public-proof" || !result.InboundEnabled {
		t.Fatal("unchanged MX set and retained peer should remain verified", got)
	}
}

func TestSetupReadinessDoesNotMaskFreshDNSFailureOrChangedPeer(t *testing.T) {
	for _, tc := range []struct {
		name, state, reason string
	}{
		{"mx-failed", "failed", "dns-no-receiving-route"},
		{"mx-changed", "failed", "dns-mx-conflict"},
		{"extra-mx", "failed", "dns-mx-conflict"},
		{"preference-changed", "failed", "dns-mx-conflict"},
		{"peer-removed", "failed", "dns-target-conflict"},
		{"address-unknown", "unknown", "dns-unavailable"},
		{"address-not-found", "unknown", "dns-unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _, _, _ := readinessProofFixture(t)
			switch tc.name {
			case "mx-failed":
				h.lookupMX = func(context.Context, string) ([]*net.MX, error) { return nil, &net.DNSError{IsNotFound: true} }
			case "mx-changed":
				h.lookupMX = func(context.Context, string) ([]*net.MX, error) {
					return []*net.MX{{Host: "other.example.net.", Pref: 10}}, nil
				}
			case "extra-mx":
				h.lookupMX = func(context.Context, string) ([]*net.MX, error) {
					return []*net.MX{{Host: "mx.example.net.", Pref: 10}, {Host: "other.example.net.", Pref: 20}}, nil
				}
			case "preference-changed":
				h.lookupMX = func(context.Context, string) ([]*net.MX, error) {
					return []*net.MX{{Host: "mx.example.net.", Pref: 20}}, nil
				}
			case "peer-removed":
				h.lookupIP = func(context.Context, string, string) ([]net.IP, error) { return []net.IP{net.ParseIP("8.8.8.8")}, nil }
			case "address-unknown":
				h.lookupIP = func(context.Context, string, string) ([]net.IP, error) { return nil, &net.DNSError{IsTimeout: true} }
			case "address-not-found":
				h.lookupIP = func(context.Context, string, string) ([]net.IP, error) { return nil, &net.DNSError{IsNotFound: true} }
			}
			w := verificationRequest(h, `{"revision":3}`, nil)
			var result setupVerification
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
				t.Fatal("verification response", w.Code)
			}
			got := verificationCheck(t, result, "dns")
			if got.State != tc.state || got.Reason != tc.reason || got.Action != "check-receiving-dns" || got.ObservedAt != nil ||
				result.InboundEnabled || result.CanEnable || result.Enabled {
				t.Fatal("older positive proof masked new DNS observation", got)
			}
		})
	}
}

func TestSetupReadinessRetainsFinalAdministratorCheck(t *testing.T) {
	h, data, directory, _ := readinessProofFixture(t)
	data.after = func() { directory.admin = false }
	w := verificationRequest(h, `{"revision":3}`, nil)
	if w.Code != http.StatusForbidden || data.reads != 1 || strings.Contains(w.Body.String(), "current-inbound-proof") {
		t.Fatal("read-only proof escaped revoked administrator", w.Code)
	}
}

func TestSetupReadinessResponseDoesNotSerializePrivateProof(t *testing.T) {
	h, data, _, _ := readinessProofFixture(t)
	w := verificationRequest(h, `{"revision":3}`, nil)
	for _, private := range []string{data.evidence.SourceID, data.evidence.Generation, data.evidence.Public.Scope.Address,
		data.evidence.Public.Scope.BindingID, data.evidence.Binding.DesiredConfigVersion, "secrets.MAIL_SOURCE", "session-secret"} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatal("private readiness material serialized")
		}
	}
	raw, err := json.Marshal(data.evidence)
	if err != nil || string(raw) != "{}" {
		t.Fatal("private Store projection acquired public fields")
	}
}

func TestReadinessUsesCurrentInProcessSourceWithoutAdditionalProviderProbe(t *testing.T) {
	h, data, _, source := readinessProofFixture(t)
	spec := *source.reports[0].binding
	h.sources = &ingressRuntime{entries: map[string]ingressEntry{spec.ID: {spec: spec}}}
	w := httptest.NewRecorder()
	readiness(w, httptest.NewRequest("GET", "https://mail.example.test/readyz", nil), nil, h)
	var result struct {
		Enabled, CanEnable bool
		Checks             []setupVerificationCheck
	}
	if w.Code != http.StatusServiceUnavailable || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal("readiness response", w.Code)
	}
	for _, id := range []string{"activation", "cloud_storage", "routing", "local_delivery", "dns"} {
		if !setupReadinessCheckPassed(result.Checks, id) {
			t.Fatal("current production proof not projected", id)
		}
	}
	if result.Enabled || result.CanEnable || data.reads != 1 || source.calls != 0 {
		t.Fatal("coarse readiness invented final delivery or issued a provider read")
	}
	for _, private := range []string{spec.ID, spec.Generation, spec.Origin, data.evidence.Public.Scope.Address} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatal("public readiness exposed private identity")
		}
	}
}
