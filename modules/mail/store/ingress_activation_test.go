// TEST_CASES: MAILMOD-T-119
// Focused isolated E contracts. Public fixtures are values only: no DNS or SMTP.
package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

const activationSource = "10000000-0000-4000-8000-000000000001"
const activationGeneration = "20000000-0000-4000-8000-000000000002"
const activationMailbox = "30000000-0000-4000-8000-000000000003"
const activationOwner = "40000000-0000-4000-8000-000000000004"
const activationClaimVersion = "50000000-0000-4000-8000-000000000005"

func activationPublicFixture(path string, now time.Time) (sourceproof.Scope, sourceproof.PublicObservation) {
	scope := sourceproof.Scope{SourceID: activationSource, Generation: activationGeneration, MailboxID: activationMailbox, OwnerAnchor: activationOwner, ClaimVersion: activationClaimVersion, Address: "canary@example.com", Provider: "cloud-relay", Path: path}
	scope.BindingID = (IngressBinding{SourceID: scope.SourceID, Generation: scope.Generation, MailboxID: scope.MailboxID, OwnerAnchor: scope.OwnerAnchor, ClaimVersion: scope.ClaimVersion, Address: scope.Address}).Key()
	fact := sourceproof.Fact{State: "observed", StartedAt: now.Add(-2 * time.Second), CheckedAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Minute)}
	na := sourceproof.Fact{State: "not-applicable"}
	peer := sourceproof.PublicPeer{Host: "mx.example.com", Address: netip.MustParseAddr("8.8.8.8")}
	dns := sourceproof.DNSObservation{Fact: fact, Domain: "example.com", AddressHost: peer.Host, MX: []sourceproof.MXRecord{{Host: peer.Host, Preference: 10, TTL: 60}}, Addresses: []sourceproof.AddressRecord{{Address: peer.Address, TTL: 60}}}
	out := sourceproof.PublicObservation{StartedAt: fact.StartedAt, CheckedAt: fact.CheckedAt, ExpiresAt: fact.ExpiresAt, Peer: peer, DNS: dns, ProviderDNS: na, ProviderMX: []sourceproof.MXRecord{}, ForwardDNS: sourceproof.DNSObservation{MX: []sourceproof.MXRecord{}, Addresses: []sourceproof.AddressRecord{}}, Rule: sourceproof.RuleObservation{Fact: na}, Destination: sourceproof.DestinationObservation{Fact: na}, Artifact: sourceproof.ArtifactObservation{Fact: na}}
	switch path {
	case sourceproof.PathWorker:
		scope.Provider = "worker-r2"
		scope.RuleID = strings.Repeat("1", 32)
		out.ProviderDNS = fact
		out.ProviderMX = append([]sourceproof.MXRecord{}, dns.MX...)
		out.Rule = sourceproof.RuleObservation{Fact: fact, ID: scope.RuleID, Address: scope.Address, Action: "worker", Target: "actual-worker-script"}
		out.Artifact = sourceproof.ArtifactObservation{Fact: fact, WorkerID: strings.Repeat("2", 32), WorkerName: "actual-worker-script", VersionID: strings.Repeat("3", 32), Bucket: "actual-source-bucket", EntryVersion: "worker-email/v1"}
	case sourceproof.PathCloudflareForward:
		scope.RuleID = strings.Repeat("1", 32)
		scope.DestinationID = strings.Repeat("2", 32)
		target := "forward@forward.example.com"
		out.ProviderDNS = fact
		out.ProviderMX = append([]sourceproof.MXRecord{}, dns.MX...)
		out.Rule = sourceproof.RuleObservation{Fact: fact, ID: scope.RuleID, Address: scope.Address, Action: "forward", Target: target}
		out.Destination = sourceproof.DestinationObservation{Fact: fact, ID: scope.DestinationID, Address: target}
		forward := sourceproof.PublicPeer{Host: "smtp.example.com", Address: netip.MustParseAddr("1.1.1.1")}
		out.ForwardPeer = &forward
		out.ForwardDNS = sourceproof.DNSObservation{Fact: fact, Domain: "forward.example.com", AddressHost: forward.Host, MX: []sourceproof.MXRecord{{Host: forward.Host, Preference: 10, TTL: 60}}, Addresses: []sourceproof.AddressRecord{{Address: forward.Address, TTL: 60}}}
	}
	out.Scope = scope
	return scope, out
}
func activationPrivateClaim(now time.Time) SetupVerificationInboundClaim {
	proof := verificationTestResult(now)
	proof.Binding.IngressCapacityBytes = 1 << 30
	proof.Binding.Sources = []application.MailVerificationSource{{ID: activationSource, Generation: activationGeneration, Provider: "cloud-relay", Mode: "active", Origin: "https://source.example.com", Domains: []string{"example.test"}, CapacityBytes: 1 << 30, DeliveredDays: 7}}
	return SetupVerificationInboundClaim{Host: SetupVerificationClaim{RunID: "60000000-0000-4000-8000-000000000006", OperationID: "verify-" + strings.Repeat("a", 32), Version: 4, Lease: "70000000-0000-4000-8000-000000000007", LeaseUntil: now.Add(300 * time.Second), Action: "revalidate", Receipt: proof.Receipt, Binding: proof.Binding, BindingExpiresAt: proof.ExpiresAt}, CanaryID: "80000000-0000-4000-8000-000000000008", StepID: "90000000-0000-4000-8000-000000000009", SourceID: activationSource, Generation: activationGeneration, Owner: activationOwner, Mode: InboundAutomaticPublic, Action: "public-send", GateVersion: 2, StartedAt: now, Target: SetupVerificationTarget{MailboxID: activationMailbox, Address: "canary@example.com", ClaimVersion: activationClaimVersion, AuthorizationEpoch: 1}}
}
func TestIngressActivationChallengeIsBodyAndOneOriginalMaterial(t *testing.T) {
	now := time.Now().UTC()
	id := "80000000-0000-4000-8000-000000000008"
	nonce, raw, digest, e := inboundMaterial(id, "canary@example.com", "canary@example.com", now)
	if e != nil || len(nonce) != 64 || digest != ingressHash(string(raw)) || !inboundChallengeMatch(raw, id, nonce) {
		t.Fatal("original trusted body rejected")
	}
	other, _, _, e := inboundMaterial(id, "canary@example.com", "canary@example.com", now)
	if e != nil || other == nonce {
		t.Fatal("independent material reused nonce")
	}
	for _, tc := range []struct {
		name      string
		raw       []byte
		id, nonce string
		want      bool
	}{
		{"transport-newline-normalization", bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), id, nonce, true},
		{"different-id", raw, activationSource, nonce, false},
		{"different-nonce", raw, id, other, false},
		{"header-only", []byte("X-Challenge: " + nonce + "\r\nContent-Type: text/plain\r\n\r\nordinary body\r\n"), id, nonce, false},
		{"quoted-old-body", bytes.Replace(raw, []byte("ANAS inbound verification v1\r\n"), []byte("> ANAS inbound verification v1\r\n"), 1), id, nonce, false},
		{"append-content", append(append([]byte{}, raw...), []byte("extra\r\n")...), id, nonce, false},
		{"duplicate-marker", append(append([]byte{}, raw...), []byte("Challenge: "+nonce+"\r\n")...), id, nonce, false},
		{"duplicate-content-type", bytes.Replace(raw, []byte("Content-Type:"), []byte("Content-Type: text/plain\r\nContent-Type:"), 1), id, nonce, false},
		{"multipart", bytes.Replace(raw, []byte("text/plain; charset=utf-8"), []byte("multipart/mixed; boundary=x"), 1), id, nonce, false},
		{"base64-claim", bytes.Replace(raw, []byte("7bit"), []byte("base64"), 1), id, nonce, false},
		{"bare-cr", append(append([]byte{}, raw...), '\r'), id, nonce, false},
		{"oversized", bytes.Repeat([]byte("x"), (25<<20)+1), id, nonce, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if inboundChallengeMatch(tc.raw, tc.id, tc.nonce) != tc.want {
				t.Fatal("body provenance boundary")
			}
		})
	}
	if _, _, _, e = inboundMaterial(id, "one@example.com\r\nBcc: foreign@example.com", "canary@example.com", now); e == nil {
		t.Fatal("header injection accepted")
	}
}
func TestIngressActivationPublicObservationRequiresEveryActualLayer(t *testing.T) {
	now := time.Now().UTC()
	for _, path := range []string{sourceproof.PathWorker, sourceproof.PathCloudflareForward, sourceproof.PathSelfManagedRelay} {
		t.Run(path, func(t *testing.T) {
			scope, good := activationPublicFixture(path, now)
			if !ValidatePublicIngressObservation(scope, good, now) {
				t.Fatal("complete scoped layers rejected")
			}
			raw, e := encodePublicObservation(good)
			if e != nil {
				t.Fatal(e)
			}
			back, e := decodePublicObservation(raw)
			if e != nil || !reflect.DeepEqual(good, back) || !ValidatePublicIngressObservation(scope, back, now) {
				t.Fatal("private persistence lost actual facts", e)
			}
			public, _ := json.Marshal(good)
			if string(public) != "{}" {
				t.Fatal("private public-origin fields escaped")
			}
		})
	}
	for _, tc := range []struct {
		name, path string
		change     func(*sourceproof.Scope, *sourceproof.PublicObservation)
	}{
		{"foreign-target", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.Scope.Address = "other@example.com" }},
		{"private-peer", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) {
			v.Peer.Address = netip.MustParseAddr("127.0.0.1")
		}},
		{"peer-not-in-dns", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) {
			v.Peer.Address = netip.MustParseAddr("1.1.1.1")
		}},
		{"mx-not-in-dns", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.Peer.Host = "other.example.com" }},
		{"expired-dns", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.DNS.Fact.ExpiresAt = now }},
		{"duplicate-mx", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.DNS.MX = append(v.DNS.MX, v.DNS.MX[0]) }},
		{"provider403", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) {
			v.ProviderDNS.State = "forbidden"
			v.ProviderDNS.Reason = "provider-forbidden"
		}},
		{"mx-preference-drift", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.ProviderMX[0].Preference++ }},
		{"worker-id-not-name", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.Rule.Target = v.Artifact.WorkerID }},
		{"unknown-worker-artifact", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.Artifact.Fact.State = "unknown" }},
		{"missing-artifact-version", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.Artifact.VersionID = "" }},
		{"wrong-email-entry", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) {
			v.Artifact.EntryVersion = "generic-fetch/v1"
		}},
		{"wrong-rule", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.Rule.ID = strings.Repeat("4", 32) }},
		{"unverified-destination", sourceproof.PathCloudflareForward, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.Destination.Fact.State = "unknown" }},
		{"forward-target-drift", sourceproof.PathCloudflareForward, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) {
			v.Rule.Target = "other@forward.example.com"
		}},
		{"forward-peer-missing", sourceproof.PathCloudflareForward, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.ForwardPeer = nil }},
		{"forward-dns-unobserved", sourceproof.PathCloudflareForward, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.ForwardDNS.Fact.State = "unknown" }},
		{"relay-provider-claim", sourceproof.PathSelfManagedRelay, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) { v.Rule.Fact.State = "observed" }},
		{"browser-scope", sourceproof.PathWorker, func(s *sourceproof.Scope, v *sourceproof.PublicObservation) {
			s.BindingID = strings.Repeat("e", 64)
			v.Scope = *s
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, v := activationPublicFixture(tc.path, now)
			tc.change(&s, &v)
			if ValidatePublicIngressObservation(s, v, now) {
				t.Fatal("partial or foreign public evidence accepted")
			}
			if want := map[string]string{"peer-not-in-dns": "peer-address-not-in-dns", "mx-not-in-dns": "dns-address-host-mismatch", "expired-dns": "dns-not-fresh", "mx-preference-drift": "provider-mx-differs-from-public-mx", "forward-peer-missing": "forward-peer-missing"}[tc.name]; want != "" {
				if got := PublicIngressObservationProblem(s, v, now); got != want {
					t.Fatalf("problem = %q, want %q", got, want)
				}
			}
		})
	}
	_, v := activationPublicFixture(sourceproof.PathWorker, now)
	raw, _ := encodePublicObservation(v)
	for _, bad := range [][]byte{nil, []byte("{}"), append(append([]byte{}, raw...), []byte("{}")...), bytes.Replace(raw, []byte(`"Schema":`), []byte(`"browser_pass":true,"Schema":`), 1), bytes.Repeat([]byte(" "), 32769)} {
		if _, e := decodePublicObservation(bad); e == nil {
			t.Fatal("unbounded/unknown private persistence accepted")
		}
	}
}
func TestIngressActivationMachineProbeCannotRenewHumanOrReceiveRights(t *testing.T) {
	now := time.Now().UTC()
	c := activationPrivateClaim(now)
	probe := IngressPublicationClaim{SourceID: c.SourceID, Generation: c.Generation, OperationID: c.Host.OperationID, Handle: "mpb-" + strings.Repeat("c", 64), GateVersion: 4, ProbeVersion: 2, Binding: c.Host.Binding}
	until := now.Add(time.Minute)
	good := application.MailPublicationBindingResult{Schema: "anas.mail-publication-binding/v1", State: "complete", Reason: "bound", Handle: probe.Handle, CheckedAt: now, ExpiresAt: &until, Binding: probe.Binding}
	if !ValidateIngressPublicationResult(probe, good, now) {
		t.Fatal("actual machine result rejected")
	}
	for _, tc := range []struct {
		name   string
		change func(*IngressPublicationClaim, *application.MailPublicationBindingResult)
	}{
		{"expired-five-second-admission", func(_ *IngressPublicationClaim, r *application.MailPublicationBindingResult) {
			r.CheckedAt = now.Add(-6 * time.Second)
			x := r.CheckedAt.Add(time.Minute)
			r.ExpiresAt = &x
		}},
		{"future-proof", func(_ *IngressPublicationClaim, r *application.MailPublicationBindingResult) {
			r.CheckedAt = now.Add(time.Second)
		}},
		{"receipt-renewal-in-probe", func(_ *IngressPublicationClaim, r *application.MailPublicationBindingResult) {
			r.Verification = &application.MailVerificationBindingResult{}
		}},
		{"wrong-handle", func(_ *IngressPublicationClaim, r *application.MailPublicationBindingResult) {
			r.Handle = "mpb-" + strings.Repeat("d", 64)
		}},
		{"sixty-one-seconds", func(_ *IngressPublicationClaim, r *application.MailPublicationBindingResult) {
			x := now.Add(61 * time.Second)
			r.ExpiresAt = &x
		}},
		{"public-identity-only", func(_ *IngressPublicationClaim, r *application.MailPublicationBindingResult) { r.Binding = nil }},
		{"other-generation", func(p *IngressPublicationClaim, _ *application.MailPublicationBindingResult) {
			p.Generation = activationOwner
		}},
		{"terminal-core", func(_ *IngressPublicationClaim, r *application.MailPublicationBindingResult) {
			r.State = "unknown"
			r.Reason = "publication_binding_unknown"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, r := probe, good
			tc.change(&p, &r)
			if ValidateIngressPublicationResult(p, r, now) {
				t.Fatal("untrusted publication permission accepted")
			}
		})
	}
	pg := now.Add(-time.Hour)
	g := ingressGate{policy: "activated", activatedPG: &pg, postgres: pg, publicationState: "observed", publicationExpires: &until, now: now}
	if !ingressGateOrdinary(g) || !ingressGateMayPublish(g) {
		t.Fatal("valid existing receive/new publication split")
	}
	for _, mode := range []string{"core-terminal", "expired-probe", "postgres-restarted"} {
		t.Run(mode, func(t *testing.T) {
			x := g
			switch mode {
			case "core-terminal":
				x.publicationState = "terminal"
			case "expired-probe":
				x.now = until
			case "postgres-restarted":
				x.postgres = pg.Add(time.Second)
			}
			if !ingressGateOrdinary(x) || ingressGateMayPublish(x) {
				t.Fatal("lost publication authority rewrote accepted receive claim or published new route")
			}
		})
	}
	if ingressGateOrdinary(ingressGate{policy: "staged"}) || ingressGateMayPublish(ingressGate{policy: "staged"}) {
		t.Fatal("staged source got ordinary permit")
	}
	for _, x := range []any{probe, c, IngressRoutePermission{LeaseToken: c.Host.Lease}, IngressAdmission{CanaryID: c.CanaryID}, SetupVerificationPublicDispatch{Claim: c, Raw: []byte("private MIME")}} {
		raw, e := json.Marshal(x)
		if e != nil || string(raw) != "{}" {
			t.Fatal("private capability serialized")
		}
		if strings.Contains(fmt.Sprintf("%v %#v", x, x), c.Host.Receipt) {
			t.Fatal("private receipt formatted")
		}
	}
}
func TestIngressActivationPublicSMTPIsOnlyAcceptanceAndNeverReplayProof(t *testing.T) {
	now := time.Now().UTC().Add(-2 * time.Second)
	c := activationPrivateClaim(now)
	scope, obs := activationPublicFixture(sourceproof.PathSelfManagedRelay, now)
	d := SetupVerificationPublicDispatch{Claim: c, Scope: scope, Peer: obs.Peer, StartedAt: now, Sender: scope.Address, Recipient: scope.Address, Raw: []byte("fixed original bytes\r\n")}
	if !ValidSetupVerificationPublicDispatch(d, now) {
		t.Fatal("valid single dispatch rejected")
	}
	good := SetupVerificationPublicSMTPResult{State: "accepted", Reason: "public-mx-accepted", Stage: "ack", SMTPCode: 250, Bytes: int64(len(d.Raw)), StartedAt: now, FinishedAt: now.Add(time.Second)}
	if !validPublicSMTP(d, good) {
		t.Fatal("actual SMTP acceptance rejected")
	}
	for _, tc := range []struct {
		name   string
		change func(*SetupVerificationPublicSMTPResult)
	}{
		{"mailbox-delivered", func(r *SetupVerificationPublicSMTPResult) { r.State = "delivered" }},
		{"auth250", func(r *SetupVerificationPublicSMTPResult) { r.Stage = "starttls" }},
		{"partial-mime", func(r *SetupVerificationPublicSMTPResult) { r.Bytes-- }},
		{"postdata-not-submitted", func(r *SetupVerificationPublicSMTPResult) {
			r.State = "not-submitted"
			r.Reason = "public-smtp-unavailable"
			r.SMTPCode = 0
			r.Bytes = 0
		}},
		{"raw-peer-reason", func(r *SetupVerificationPublicSMTPResult) { r.Reason = "250 private reply" }},
		{"unbounded-exchange", func(r *SetupVerificationPublicSMTPResult) { r.StartedAt = now.Add(-time.Minute) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := good
			tc.change(&r)
			if validPublicSMTP(d, r) {
				t.Fatal("unsupported delivery/protocol proof accepted")
			}
		})
	}
	for _, state := range []string{"unknown", "rejected", "not-submitted"} {
		r := good
		r.State = state
		switch state {
		case "unknown":
			r.Reason = "public-smtp-outcome-unknown"
			r.SMTPCode = 0
		case "rejected":
			r.Reason = "public-smtp-rejected"
			r.SMTPCode = 451
		case "not-submitted":
			r.Reason = "public-tls-unverified"
			r.Stage = "starttls"
			r.SMTPCode = 0
			r.Bytes = 0
		}
		if !validPublicSMTP(d, r) {
			t.Fatal("actual bounded negative cannot be retained", state)
		}
	}
	// Recipient retries during rule propagation may span the wait plus one
	// exchange, never more.
	long := d
	for _, tc := range []struct {
		span  time.Duration
		valid bool
	}{{InboundPublicRecipientWait + InboundPublicSMTPTimeout, true}, {InboundPublicRecipientWait + InboundPublicSMTPTimeout + 2*time.Second, false}} {
		long.StartedAt = now.Add(-tc.span)
		r := good
		r.StartedAt, r.FinishedAt = long.StartedAt, now
		if validPublicSMTP(long, r) != tc.valid {
			t.Fatal("recipient wait bound not enforced", tc.span)
		}
	}
	if IngressActivationActionBudget("prepare") != 120*time.Second || IngressActivationActionBudget("public-send") != 300*time.Second || IngressActivationActionBudget("activate") != 180*time.Second || SetupVerificationLeaseDuration != time.Minute || SetupVerificationChecksLeaseDuration != 2*time.Minute {
		t.Fatal("existing/new lease boundaries changed")
	}
}
