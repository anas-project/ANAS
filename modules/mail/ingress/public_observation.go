package ingress

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

const publicObservationTimeout = 60 * time.Second

// PublicIngressObserver has no browser-supplied endpoint, proof or transport.
// Protected configuration fixes the source/provider identity. Public addresses
// come only from the fixed verified DoH channel. It implements reads only.
type PublicIngressObserver struct {
	source     RuntimeSource
	mailOrigin string
	dns        *publicDNS
	provider   *publicProvider
	closed     atomic.Bool
}

func NewPublicIngressObserver(source RuntimeSource, mailOrigin string) (*PublicIngressObserver, error) {
	if ValidateSources([]RuntimeSource{source}, source.Domains) != nil {
		return nil, ErrConfiguration
	}
	// Keep private immutable values, not references to a mutable deployment
	// slice or optional descriptor.
	raw, err := json.Marshal(source)
	if err != nil {
		return nil, ErrConfiguration
	}
	var copied RuntimeSource
	if json.Unmarshal(raw, &copied) != nil {
		return nil, ErrConfiguration
	}
	observer := &PublicIngressObserver{source: copied}
	if source.PublicIngress == nil {
		return observer, nil
	}
	if source.Notifications && source.Provider == "worker-r2" {
		u, err := url.Parse(mailOrigin)
		if err != nil || u.Scheme != "https" || !sourceproof.PublicHostname(u.Hostname()) || u.User != nil ||
			u.Path != "" && u.Path != "/" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
			u.Port() != "" && u.Port() != "443" || len(mailOrigin) > 300 {
			return nil, ErrConfiguration
		}
		observer.mailOrigin = "https://" + u.Hostname()
	}
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		return nil, ErrConfiguration
	}
	observer.dns = newPublicDNS(roots)
	if source.Cloudflare != nil || source.CloudflareForward != nil {
		observer.provider = newPublicProvider(roots, observer.dns)
	}
	return observer, nil
}
func (o *PublicIngressObserver) Close() {
	if o == nil || o.closed.Swap(true) {
		return
	}
	o.dns.close()
	o.provider.close()
}
func (o *PublicIngressObserver) String() string { return "[private public ingress observer]" }

func notApplicablePublicFact(now time.Time) sourceproof.Fact {
	return sourceproof.Fact{State: "not-applicable", StartedAt: now, CheckedAt: now}
}
func emptyPublicObservation(scope sourceproof.Scope, start time.Time) sourceproof.PublicObservation {
	missing := unavailableFact(start, "unconfigured", "public-unconfigured")
	return sourceproof.PublicObservation{Scope: scope, StartedAt: start, DNS: sourceproof.DNSObservation{Fact: missing},
		ProviderDNS: missing, Rule: sourceproof.RuleObservation{Fact: missing},
		Destination: sourceproof.DestinationObservation{Fact: missing}, Artifact: sourceproof.ArtifactObservation{Fact: missing},
		ForwardDNS: sourceproof.DNSObservation{Fact: missing}}
}
func (o *PublicIngressObserver) ObservePublicIngress(ctx context.Context, scope sourceproof.Scope, expectedPeer *sourceproof.PublicPeer) (sourceproof.PublicObservation, error) {
	start := time.Now().UTC()
	result := emptyPublicObservation(scope, start)
	finishMissing := func() (sourceproof.PublicObservation, error) {
		result.CheckedAt = time.Now().UTC()
		return result, ErrPublicObservation
	}
	if o == nil || o.closed.Load() || scope.Validate() != nil || scope.SourceID != o.source.ID || scope.Generation != o.source.Generation || scope.Provider != o.source.Provider {
		return finishMissing()
	}
	source := o.source
	_, domain, _ := strings.Cut(scope.Address, "@")
	allowed := false
	for _, d := range source.Domains {
		if d == domain {
			allowed = true
		}
	}
	if !allowed || source.PublicIngress == nil || o.dns == nil {
		return finishMissing()
	}
	switch scope.Path {
	case sourceproof.PathWorker:
		if source.Cloudflare == nil || source.CloudflareForward != nil || o.provider == nil {
			return finishMissing()
		}
		result.Destination.Fact = notApplicablePublicFact(start)
		result.ForwardDNS.Fact = notApplicablePublicFact(start)
	case sourceproof.PathCloudflareForward:
		if source.CloudflareForward == nil || source.Cloudflare != nil || o.provider == nil {
			return finishMissing()
		}
		result.Artifact.Fact = notApplicablePublicFact(start)
	case sourceproof.PathSelfManagedRelay:
		if source.Cloudflare != nil || source.CloudflareForward != nil {
			return finishMissing()
		}
		result.ProviderDNS = notApplicablePublicFact(start)
		result.Rule.Fact = notApplicablePublicFact(start)
		result.Destination.Fact = notApplicablePublicFact(start)
		result.Artifact.Fact = notApplicablePublicFact(start)
		result.ForwardDNS.Fact = notApplicablePublicFact(start)
	default:
		return finishMissing()
	}
	ctx, cancel := context.WithTimeout(ctx, publicObservationTimeout)
	defer cancel()
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	wg.Add(1)
	go func() {
		defer wg.Done()
		required := ""
		if scope.Path == sourceproof.PathSelfManagedRelay {
			required = source.PublicIngress.SMTPHost
		}
		var err error
		result.DNS, result.Peer, err = o.dns.observe(ctx, domain, required, expectedPeer)
		if err != nil {
			errs <- err
		}
	}()
	if scope.Path != sourceproof.PathSelfManagedRelay {
		wg.Add(2)
		go func() {
			defer wg.Done()
			var err error
			result.ProviderDNS, result.ProviderMX, err = o.provider.mx(ctx, source, scope)
			if err != nil {
				errs <- err
			}
		}()
		go func() {
			defer wg.Done()
			var err error
			result.Rule, err = o.provider.rule(ctx, source, scope)
			if err != nil {
				errs <- err
			}
		}()
	}
	switch scope.Path {
	case sourceproof.PathWorker:
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			result.Artifact, err = o.provider.artifact(ctx, source, o.mailOrigin)
			if err != nil {
				errs <- err
			}
		}()
	case sourceproof.PathCloudflareForward:
		wg.Add(2)
		go func() {
			defer wg.Done()
			var err error
			result.Destination, err = o.provider.destination(ctx, source, scope)
			if err != nil {
				errs <- err
			}
		}()
		go func() {
			defer wg.Done()
			observation, peer, err := o.dns.observe(ctx, source.CloudflareForward.Domain, source.PublicIngress.SMTPHost, nil)
			result.ForwardDNS = observation
			if err != nil {
				errs <- err
			} else {
				result.ForwardPeer = &peer
			}
		}()
	}
	wg.Wait()
	close(errs)
	failed := ctx.Err() != nil || o.closed.Load()
	for range errs {
		failed = true
	}
	now := time.Now().UTC()
	if scope.Path != sourceproof.PathSelfManagedRelay && result.ProviderDNS.State == "observed" {
		if result.DNS.Fact.State != "observed" || !mxSetEqual(result.ProviderMX, result.DNS.MX) {
			result.ProviderDNS = unavailableFact(result.ProviderDNS.StartedAt, "conflict", "provider-conflict")
			failed = true
		} else {
			// This final comparison uses the actual public and provider reads
			// from this observation group; provider data never replaces DoH.
			result.ProviderDNS.CheckedAt = now
		}
	}
	result.CheckedAt = now
	facts := []sourceproof.Fact{result.DNS.Fact, result.ProviderDNS, result.Rule.Fact, result.Destination.Fact, result.Artifact.Fact, result.ForwardDNS.Fact}
	for _, fact := range facts {
		if fact.State == "not-applicable" {
			continue
		}
		if !fact.FreshAt(now) {
			failed = true
			continue
		}
		if result.ExpiresAt.IsZero() || fact.ExpiresAt.Before(result.ExpiresAt) {
			result.ExpiresAt = fact.ExpiresAt
		}
	}
	if failed {
		result.ExpiresAt = time.Time{}
		return result, publicObservationFailure(result, now, ctx.Err())
	}
	return result, nil
}

// publicObservationFailure wraps ErrPublicObservation with each layer's fixed
// state/reason class so a log line can say which read failed. It never carries
// provider text, addresses or credentials.
func publicObservationFailure(r sourceproof.PublicObservation, now time.Time, ctxErr error) error {
	parts := []string{}
	for _, layer := range []struct {
		name string
		fact sourceproof.Fact
	}{{"dns", r.DNS.Fact}, {"provider-mx", r.ProviderDNS}, {"rule", r.Rule.Fact}, {"destination", r.Destination.Fact}, {"artifact", r.Artifact.Fact}, {"forward-dns", r.ForwardDNS.Fact}} {
		if layer.fact.State == "not-applicable" {
			continue
		}
		state := layer.fact.State
		if state == "" {
			state = "missing"
		}
		if layer.fact.Reason != "" {
			state += "/" + layer.fact.Reason
		}
		if layer.fact.State == "observed" && !layer.fact.FreshAt(now) {
			state += "/stale"
		}
		parts = append(parts, layer.name+"="+state)
	}
	if ctxErr != nil {
		parts = append(parts, "deadline="+ctxErr.Error())
	}
	return fmt.Errorf("%w: %s", ErrPublicObservation, strings.Join(parts, " "))
}
